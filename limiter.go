package main

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

// RateLimiter defines the interface for rate limiting algorithms
type RateLimiter interface {
	Allow(ctx context.Context, key string) (bool, error)
	GetRemaining(ctx context.Context, key string) (int64, error)
}

// TokenBucketLimiter implements token bucket rate limiting algorithm
type TokenBucketLimiter struct {
	client    *redis.Client
	capacity  int64
	refillRate float64 // tokens per second
	shardCount int
}

// NewTokenBucketLimiter creates a new token bucket rate limiter
func NewTokenBucketLimiter(client *redis.Client, capacity int64, refillRate float64, shardCount int) *TokenBucketLimiter {
	return &TokenBucketLimiter{
		client:     client,
		capacity:   capacity,
		refillRate: refillRate,
		shardCount: shardCount,
	}
}

// Allow checks if a request is allowed based on token bucket algorithm
func (tb *TokenBucketLimiter) Allow(ctx context.Context, key string) (bool, error) {
	now := time.Now().UnixNano()
	shardKey := fmt.Sprintf("tb:%s:%d", key, hashKey(key)%tb.shardCount)
	
	// Use Lua script for atomic operations
	script := `
		local key = KEYS[1]
		local capacity = tonumber(ARGV[1])
		local refillRate = tonumber(ARGV[2])
		local now = tonumber(ARGV[3])
		local tokens = tonumber(ARGV[4])
		
		local bucket = redis.call('HMGET', key, 'tokens', 'lastRefill')
		local currentTokens = tonumber(bucket[1]) or capacity
		local lastRefill = tonumber(bucket[2]) or now
		
		-- Calculate time elapsed in seconds
		local elapsed = (now - lastRefill) / 1000000000
		local newTokens = math.min(capacity, currentTokens + (elapsed * refillRate))
		
		if newTokens >= tokens then
			newTokens = newTokens - tokens
			redis.call('HMSET', key, 'tokens', newTokens, 'lastRefill', now)
			redis.call('EXPIRE', key, 3600)
			return {1, newTokens}
		else
			redis.call('HMSET', key, 'tokens', newTokens, 'lastRefill', now)
			redis.call('EXPIRE', key, 3600)
			return {0, newTokens}
		end
	`
	
	result, err := tb.client.Eval(ctx, script, []string{shardKey},
		tb.capacity, tb.refillRate, now, 1).Result()
	if err != nil {
		return false, err
	}
	
	response := result.([]interface{})
	allowed := response[0].(int64) == 1
	return allowed, nil
}

// GetRemaining returns the number of remaining tokens
func (tb *TokenBucketLimiter) GetRemaining(ctx context.Context, key string) (int64, error) {
	now := time.Now().UnixNano()
	shardKey := fmt.Sprintf("tb:%s:%d", key, hashKey(key)%tb.shardCount)
	
	script := `
		local key = KEYS[1]
		local capacity = tonumber(ARGV[1])
		local refillRate = tonumber(ARGV[2])
		local now = tonumber(ARGV[3])
		
		local bucket = redis.call('HMGET', key, 'tokens', 'lastRefill')
		local currentTokens = tonumber(bucket[1]) or capacity
		local lastRefill = tonumber(bucket[2]) or now
		
		local elapsed = (now - lastRefill) / 1000000000
		local newTokens = math.min(capacity, currentTokens + (elapsed * refillRate))
		
		return math.floor(newTokens)
	`
	
	result, err := tb.client.Eval(ctx, script, []string{shardKey},
		tb.capacity, tb.refillRate, now).Result()
	if err != nil {
		return 0, err
	}
	
	return result.(int64), nil
}

// SlidingWindowLimiter implements sliding window rate limiting algorithm
type SlidingWindowLimiter struct {
	client     *redis.Client
	limit      int64
	windowSize time.Duration
	shardCount int
}

// NewSlidingWindowLimiter creates a new sliding window rate limiter
func NewSlidingWindowLimiter(client *redis.Client, limit int64, windowSize time.Duration, shardCount int) *SlidingWindowLimiter {
	return &SlidingWindowLimiter{
		client:     client,
		limit:      limit,
		windowSize: windowSize,
		shardCount: shardCount,
	}
}

// Allow checks if a request is allowed based on sliding window algorithm
func (sw *SlidingWindowLimiter) Allow(ctx context.Context, key string) (bool, error) {
	now := time.Now().UnixNano()
	windowStart := now - sw.windowSize.Nanoseconds()
	shardKey := fmt.Sprintf("sw:%s:%d", key, hashKey(key)%sw.shardCount)
	
	// Use Lua script for atomic operations
	script := `
		local key = KEYS[1]
		local windowStart = tonumber(ARGV[1])
		local limit = tonumber(ARGV[2])
		local now = tonumber(ARGV[3])
		
		-- Remove old entries
		redis.call('ZREMRANGEBYSCORE', key, 0, windowStart)
		
		-- Count current requests in window
		local count = redis.call('ZCARD', key)
		
		if count < limit then
			-- Add current request
			redis.call('ZADD', key, now, now)
			redis.call('EXPIRE', key, math.ceil(ARGV[4] / 1000000000))
			return {1, count + 1}
		else
			redis.call('EXPIRE', key, math.ceil(ARGV[4] / 1000000000))
			return {0, count}
		end
	`
	
	result, err := sw.client.Eval(ctx, script, []string{shardKey},
		windowStart, sw.limit, now, sw.windowSize.Nanoseconds()).Result()
	if err != nil {
		return false, err
	}
	
	response := result.([]interface{})
	allowed := response[0].(int64) == 1
	return allowed, nil
}

// GetRemaining returns the number of remaining requests allowed in the window
func (sw *SlidingWindowLimiter) GetRemaining(ctx context.Context, key string) (int64, error) {
	now := time.Now().UnixNano()
	windowStart := now - sw.windowSize.Nanoseconds()
	shardKey := fmt.Sprintf("sw:%s:%d", key, hashKey(key)%sw.shardCount)
	
	script := `
		local key = KEYS[1]
		local windowStart = tonumber(ARGV[1])
		
		redis.call('ZREMRANGEBYSCORE', key, 0, windowStart)
		local count = redis.call('ZCARD', key)
		
		return count
	`
	
	result, err := sw.client.Eval(ctx, script, []string{shardKey}, windowStart).Result()
	if err != nil {
		return 0, err
	}
	
	count := result.(int64)
	remaining := sw.limit - count
	if remaining < 0 {
		remaining = 0
	}
	
	return remaining, nil
}

// hashKey generates a simple hash for sharding
func hashKey(key string) int {
	hash := 0
	for _, char := range key {
		hash = hash*31 + int(char)
	}
	if hash < 0 {
		hash = -hash
	}
	return hash
}

