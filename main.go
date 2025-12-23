package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	redisAddr := flag.String("redis", "localhost:6379", "Redis server address")
	port := flag.String("port", "8080", "HTTP server port")
	shardCount := flag.Int("shards", 16, "Number of shards for distributed counters")
	flag.Parse()

	// Create traffic shaping service
	service, err := NewTrafficShapingService(*redisAddr, *shardCount)
	if err != nil {
		log.Fatalf("Failed to create traffic shaping service: %v", err)
	}
	defer service.Close()

	// Create HTTP server
	server := NewServer(service)
	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%s", *port),
		Handler:      server,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("Starting traffic shaping service on port %s", *port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Setup graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	if err := httpServer.Close(); err != nil {
		log.Printf("Error closing server: %v", err)
	}
}

