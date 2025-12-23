# Distributed Traffic Shaping Service

A high-performance distributed traffic shaping service built with Go and Redis that enforces per-user and per-service request quotas to protect backend systems from overload and abusive traffic patterns.

## Features

- **Token-Bucket Rate Limiting**: Smooth rate limiting with configurable capacity and refill rate
- **Sliding-Window Rate Limiting**: Precise rate limiting based on time windows
- **Sharded Counters**: Distributed counters using Redis sharding for high concurrency
- **Atomic Operations**: Lua scripts ensure correctness under high concurrency
- **Per-User & Per-Service Quotas**: Fine-grained quota management
- **High Performance**: Designed to handle 5M+ requests/sec with sub-1ms P99 latency

## Architecture

The service uses Redis as a distributed data store with:
- **Sharded counters** to distribute load across multiple Redis keys
- **Lua scripts** for atomic operations to prevent race conditions
- **Efficient data structures** (sorted sets for sliding window, hashes for token bucket)

## Prerequisites

- Go 1.21 or later
- Redis 6.0 or later

## Installation

1. Clone the repository:
```bash
git clone <repository-url>
cd global-traffic-shaping
```

2. Install dependencies:
```bash
go mod download
```

3. Start Redis (if not already running):
```bash
redis-server
```

## Usage

### Start the Service

```bash
go run . -redis localhost:6379 -port 8080 -shards 16
```

Options:
- `-redis`: Redis server address (default: localhost:6379)
- `-port`: HTTP server port (default: 8080)
- `-shards`: Number of shards for distributed counters (default: 16)

### Register a Quota

Register a quota configuration for a user-service combination:

```bash
curl -X POST http://localhost:8080/quota/register \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user123",
    "service_id": "api-service",
    "limit": 100,
    "window": "1m",
    "algorithm": "sliding-window"
  }'
```

For token-bucket algorithm:

```bash
curl -X POST http://localhost:8080/quota/register \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user123",
    "service_id": "api-service",
    "limit": 100,
    "refill_rate": 10.0,
    "algorithm": "token-bucket"
  }'
```

### Check Quota

Check if a request is allowed:

```bash
curl -X POST http://localhost:8080/quota/check \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user123",
    "service_id": "api-service"
  }'
```

Response:
```json
{
  "allowed": true,
  "remaining": 99
}
```

### Get Remaining Quota

Get the remaining quota for a user-service combination:

```bash
curl "http://localhost:8080/quota/remaining?user_id=user123&service_id=api-service"
```

### Health Check

```bash
curl http://localhost:8080/health
```

## Rate Limiting Algorithms

### Token Bucket

The token bucket algorithm allows bursts of traffic up to the bucket capacity while maintaining a steady average rate. Tokens are refilled at a constant rate.

**Configuration:**
- `limit`: Maximum number of tokens (bucket capacity)
- `refill_rate`: Tokens refilled per second
- `algorithm`: "token-bucket"

### Sliding Window

The sliding window algorithm tracks requests within a time window and enforces a strict limit.

**Configuration:**
- `limit`: Maximum number of requests allowed
- `window`: Time window (e.g., "1m", "1h")
- `algorithm`: "sliding-window"

## Performance Optimizations

1. **Sharded Counters**: Distributes load across multiple Redis keys to reduce contention
2. **Lua Scripts**: Ensures atomic operations without multiple round trips
3. **Connection Pooling**: Efficient Redis connection management
4. **Short Timeouts**: 100ms timeout for quota checks to maintain low latency
5. **Efficient Data Structures**: Uses Redis sorted sets and hashes for optimal performance

## Testing

Example load test with Apache Bench:

```bash
ab -n 10000 -c 100 -p quota_check.json -T application/json \
  http://localhost:8080/quota/check
```

## Production Considerations

- Use Redis Cluster for high availability and scalability
- Monitor Redis memory usage and set appropriate TTLs
- Configure appropriate connection pool sizes based on load
- Use Redis persistence (AOF/RDB) for durability
- Consider using Redis Sentinel for failover
- Implement metrics and monitoring (Prometheus, Grafana)
- Add authentication and authorization for API endpoints
- Use TLS for secure communication

## License

MIT

