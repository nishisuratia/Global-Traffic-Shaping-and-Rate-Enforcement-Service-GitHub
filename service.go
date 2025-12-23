package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

// QuotaConfig defines quota configuration for a user or service
type QuotaConfig struct {
	UserID    string
	ServiceID string
	Limit     int64
	Window    time.Duration
	Algorithm string // "token-bucket" or "sliding-window"
	RefillRate float64 // for token bucket
}

// TrafficShapingService manages rate limiting for users and services
type TrafficShapingService struct {
	redisClient *redis.Client
	limiters    map[string]RateLimiter
	configs     map[string]*QuotaConfig
	mu          sync.RWMutex
	shardCount  int
}

// NewTrafficShapingService creates a new traffic shaping service
func NewTrafficShapingService(redisAddr string, shardCount int) (*TrafficShapingService, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         redisAddr,
		PoolSize:     100,
		MinIdleConns: 10,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})
	
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}
	
	return &TrafficShapingService{
		redisClient: rdb,
		limiters:    make(map[string]RateLimiter),
		configs:     make(map[string]*QuotaConfig),
		shardCount:  shardCount,
	}, nil
}

// RegisterQuota registers a quota configuration for a user-service combination
func (ts *TrafficShapingService) RegisterQuota(config *QuotaConfig) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	
	key := ts.getKey(config.UserID, config.ServiceID)
	ts.configs[key] = config
	
	var limiter RateLimiter
	switch config.Algorithm {
	case "token-bucket":
		limiter = NewTokenBucketLimiter(
			ts.redisClient,
			config.Limit,
			config.RefillRate,
			ts.shardCount,
		)
	case "sliding-window":
		limiter = NewSlidingWindowLimiter(
			ts.redisClient,
			config.Limit,
			config.Window,
			ts.shardCount,
		)
	default:
		return fmt.Errorf("unsupported algorithm: %s", config.Algorithm)
	}
	
	ts.limiters[key] = limiter
	return nil
}

// CheckQuota checks if a request is allowed for the given user and service
func (ts *TrafficShapingService) CheckQuota(ctx context.Context, userID, serviceID string) (bool, error) {
	ts.mu.RLock()
	key := ts.getKey(userID, serviceID)
	limiter, exists := ts.limiters[key]
	ts.mu.RUnlock()
	
	if !exists {
		// Default: allow if no quota configured
		return true, nil
	}
	
	return limiter.Allow(ctx, key)
}

// GetRemainingQuota returns the remaining quota for a user-service combination
func (ts *TrafficShapingService) GetRemainingQuota(ctx context.Context, userID, serviceID string) (int64, error) {
	ts.mu.RLock()
	key := ts.getKey(userID, serviceID)
	limiter, exists := ts.limiters[key]
	ts.mu.RUnlock()
	
	if !exists {
		return -1, nil // -1 indicates no quota configured
	}
	
	return limiter.GetRemaining(ctx, key)
}

// getKey generates a unique key for user-service combination
func (ts *TrafficShapingService) getKey(userID, serviceID string) string {
	return fmt.Sprintf("%s:%s", userID, serviceID)
}

// Close closes the Redis connection
func (ts *TrafficShapingService) Close() error {
	return ts.redisClient.Close()
}

