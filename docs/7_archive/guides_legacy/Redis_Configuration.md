---
title: "Redis Configuration Guide"
updated: 2026-01-09
---

# Redis Configuration Guide

This comprehensive guide covers Redis installation, configuration,
connection management, and best practices for Fluxibri's data backbone.

# # Table of Contents

-   [Overview](#overview)
-   [Installation](#installation)
-   [Configuration](#configuration)
-   [Connection Management](#connection-management)
-   [Redis Streams](#redis-streams)
-   [Performance Tuning](#performance-tuning)
-   [Monitoring](#monitoring)
-   [Troubleshooting](#troubleshooting)

# # Overview

Fluxibri uses Redis as its primary data backbone for:

-   **Job queuing**: Redis Streams for worker task distribution
-   **Caching**: Model metadata, session data, retrieval results
-   **Pub/Sub**: Real-time job status updates and token streaming
-   **Vector search**: RediSearch module for semantic retrieval (when
    enabled)

# ## Architecture Diagram

``` mermaid
flowchart TB
    Orchestrator[🎯 Orchestrator] --> Streams[Redis Streams<br/>jobs.small/jobs.big]
    Orchestrator --> PubSub[Redis Pub/Sub<br/>status:* / stream:*]
    Workers[⚙️ Workers] --> Streams
    Workers --> PubSub
    Retriever[📚 Retriever] --> Cache[Redis Cache<br/>Context & Metadata]
    Retriever --> Search[RediSearch<br/>Vector Indexes]
    API[🌐 API Server] --> Chat[Redis Hashes<br/>Chat History]

    style Streams fill:#e1f5fe
    style PubSub fill:#fff3e0
    style Cache fill:#e8f5e9
    style Search fill:#f3e5f5
    style Chat fill:#fce4ec
```

# # Installation

# ## Docker (Recommended for Development)

The easiest method is using Docker Compose, which Fluxibri uses by
default:

``` bash
# Redis is included in the standard stack
docker compose -f deploy/compose/docker-compose.yml up -d

# Or start only Redis
docker run -d --name fluxibri-redis \
  -p 6379:6379 \
  redis/redis-stack-server:latest
```

# ## System Package (Production)

For production deployments with persistent host service:

**Ubuntu/Debian:**

``` bash
# Add Redis repository
curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o /usr/share/keyrings/redis-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/redis-archive-keyring.gpg] https://packages.redis.io/deb $(lsb_release -cs) main" | sudo tee /etc/apt/sources.list.d/redis.list

# Install Redis Stack (includes RediSearch)
sudo apt-get update
sudo apt-get install redis-stack-server

# Start service
sudo systemctl enable redis-stack-server
sudo systemctl start redis-stack-server
```

**Fedora/RHEL/CentOS:**

``` bash
# Add Redis repository
curl -fsSL https://packages.redis.io/gpg | sudo rpm --import -
sudo yum install epel-release
sudo yum install redis-stack-server

# Start service
sudo systemctl enable redis-stack-server
sudo systemctl start redis-stack-server
```

**Manual Installation:**

``` bash
# Download and extract
wget https://download.redis.io/redis-stack/redis-stack-server-7.2.0-v10.linux-x64.tar.gz
tar xzf redis-stack-server-7.2.0-v10.linux-x64.tar.gz
sudo mv redis-stack-server-7.2.0-v10 /opt/redis-stack

# Add to PATH
export PATH=$PATH:/opt/redis-stack/bin

# Set binary location
echo "REDIS_SERVER_BIN=/opt/redis-stack/bin/redis-stack-server" >> .env.local
```

# ## Quickstart Automatic Installation

The Fluxibri quickstart handles Redis automatically:

``` bash
# Quickstart installs Redis if missing
./scripts/quickstart.sh

# Or install prerequisites only
./scripts/bootstrap/install_system_prereqs.sh
```

Quickstart detects if Redis is already running on the configured port
(default: 6379). If not, it starts a Docker container and persists the
port to `.env.local`.

# # Configuration

# ## Basic Configuration

Configure Redis connection via environment variables in `.env` or
`.env.local`:

``` bash
# Connection settings
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_DB=0
REDIS_PASSWORD=          # Leave empty for no auth

# Server binary (for host installation)
REDIS_SERVER_BIN=/opt/redis-stack/bin/redis-stack-server

# Skip auto-start if using external Redis
REDIS_SKIP_START=1       # Set to skip starting Redis container
```

# ## Configuration File

Use a custom Redis configuration file:

``` bash
# Default: uses redis.conf in project root
REDIS_CONF=./redis.conf

# Custom path (must be absolute or prefixed with ./ for Docker mount)
REDIS_CONF=/path/to/custom/redis.conf
```

**Important**: When overriding `REDIS_CONF`, ensure the path is: -
Absolute (e.g., `/etc/redis/redis.conf`), OR - Prefixed with `./` (e.g.,
`./config/redis.conf`)

This ensures Docker mounts the file instead of creating a named volume.

# ## Example redis.conf

``` conf
# Persistence
save 900 1
save 300 10
save 60 10000
dir /var/lib/redis-stack

# Memory
maxmemory 2gb
maxmemory-policy allkeys-lru

# Network
bind 0.0.0.0
port 6379
tcp-backlog 511

# Performance
timeout 0
tcp-keepalive 300

# Modules (Redis Stack)
loadmodule /opt/redis-stack/lib/redisearch.so
loadmodule /opt/redis-stack/lib/redistimeseries.so
loadmodule /opt/redis-stack/lib/rejson.so
```

# # Connection Management

# ## Client Creation Pattern

All Fluxibri services use [go-redis](https://github.com/redis/go-redis)
with a consistent pattern:

``` go
import "github.com/redis/go-redis/v9"

// Create Redis client
rdb := redis.NewClient(&redis.Options{
    Addr:     fmt.Sprintf("%s:%s", host, port),
    Password: password,
    DB:       db,
})

// Verify connectivity
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

if err := rdb.Ping(ctx).Err(); err != nil {
    log.Fatalf("Redis connection failed: %v", err)
}
```

# ## Connection Pooling

Configure connection pool settings for high-concurrency scenarios:

``` bash
# Connection pool settings
REDIS_POOL_SIZE=50              # Max connections per client (default: 20)
REDIS_POOL_TIMEOUT_MS=2000      # Wait time for idle connection (default: 1000)
```

These map directly to `redis.Options`:

``` go
rdb := redis.NewClient(&redis.Options{
    Addr:        addr,
    PoolSize:    poolSize,        // REDIS_POOL_SIZE
    PoolTimeout: poolTimeout,     // REDIS_POOL_TIMEOUT_MS
})
```

**Tuning Guidelines:** - **Low concurrency** (1-5 workers): Default
`PoolSize=10` is sufficient - **Medium concurrency** (5-20 workers):
Increase to `PoolSize=20-30` - **High concurrency** (20+ workers): Use
`PoolSize=50` or higher - **Timeout**: Keep `PoolTimeout` short (1-3
seconds) for fast failure

# ## Service-Specific Clients

Each Fluxibri service creates its own Redis client:

  Service        Usage                              Typical Pool Size
  -------------- ---------------------------------- -------------------
  Orchestrator   Job queuing, status pub/sub        20-30
  Workers        Job claims, result publishing      10-20 per worker
  Retriever      Context caching, RediSearch        15-25
  API Server     Chat history, session management   10-20

Environment variables like `REDIS_HOST` and `REDIS_PORT` provide the
address for all services.

# # Redis Streams

# ## Overview

Redis Streams provide reliable job queuing with consumer groups. Workers
claim tasks from streams and acknowledge them upon completion.

``` mermaid
sequenceDiagram
    participant O as Orchestrator
    participant S as Redis Stream<br/>jobs.small
    participant W1 as Worker 1
    participant W2 as Worker 2

    O->>S: XADD job_123 (prompt, model, etc)
    W1->>S: XREADGROUP GROUP workers CONSUMER w1
    S-->>W1: job_123
    Note over W1: Processing...
    W1->>S: XACK jobs.small workers job_123

    O->>S: XADD job_456
    W2->>S: XREADGROUP (crash before ACK)
    Note over W2: ❌ Crash!

    Note over S: job_456 remains<br/>in pending list

    W1->>S: XAUTOCLAIM (MinIdle: 5min)
    S-->>W1: job_456 (reclaimed)
    Note over W1: Retry processing
    W1->>S: XACK jobs.small workers job_456
```

# ## Stream Configuration

Fluxibri uses separate streams for different worker tiers:

``` bash
# Stream names (configured in code)
jobs.small      # For small/micro workers
jobs.big        # For big workers
jobs.dead       # Dead letter queue for failed jobs
```

# ## Consumer Groups

Workers join consumer groups to claim jobs:

``` bash
# Create consumer group (done automatically on first run)
redis-cli XGROUP CREATE jobs.small workers 0 MKSTREAM

# List consumer groups
redis-cli XINFO GROUPS jobs.small
```

# ## Auto-Reclaim Pattern

When a worker crashes before acknowledging a job, `XAutoClaim`
automatically reassigns pending entries:

``` go
// Reclaim jobs idle for more than 5 minutes
res, next, err := rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
    Stream:   "jobs.small",
    Group:    "workers",
    Consumer: "worker-1",
    MinIdle:  5 * time.Minute,  // Configurable via WORKER_CLAIM_MIN_IDLE_MS
    Start:    "0-0",
    Count:    10,
}).Result()

if err != nil {
    log.Printf("Auto-claim failed: %v", err)
    return
}

for _, msg := range res {
    // Process reclaimed job
    if err := processJob(msg); err != nil {
        log.Printf("Job %s failed: %v", msg.ID, err)
        continue
    }

    // Acknowledge after successful processing
    rdb.XAck(ctx, "jobs.small", "workers", msg.ID)
}
```

**Configuration:**

``` bash
# Minimum idle time before reclaim (milliseconds)
WORKER_CLAIM_MIN_IDLE_MS=500    # Default: 500ms

# Higher values prevent double-claims of running jobs
# Lower values enable faster recovery after crashes
```

# ## Dead Letter Queue

Failed jobs move to the dead letter queue after exhausting retries:

``` bash
# Configure retries and DLQ
WORKER_MAX_RETRIES=2         # Number of automatic retries (default: 0)
JOB_DEAD_STREAM=jobs.dead    # Dead letter stream name
```

Inspect failed jobs:

``` bash
# View dead letter queue
redis-cli XRANGE jobs.dead - +

# Get specific job details
redis-cli HGETALL job_status:<job_id>
```

# # Performance Tuning

# ## High Concurrency Tuning

For workloads with dozens of concurrent workers:

``` bash
# Increase pool size for all services
REDIS_POOL_SIZE=50
REDIS_POOL_TIMEOUT_MS=2000

# Worker-specific tuning
WORKER_THREADS=$(nproc)           # Use all CPU cores
GOMAXPROCS=$(nproc)               # Match Go scheduler
```

Add to `.env.local` and restart services:

``` bash
echo "REDIS_POOL_SIZE=50" >> .env.local
echo "REDIS_POOL_TIMEOUT_MS=2000" >> .env.local
./fluxibri up
```

# ## Memory Management

Configure Redis memory limits and eviction policy:

``` conf
# In redis.conf
maxmemory 4gb
maxmemory-policy allkeys-lru    # Evict least recently used keys

# Alternative policies:
# volatile-lru   - Evict LRU keys with TTL
# allkeys-lfu    - Evict least frequently used
# volatile-ttl   - Evict keys with shortest TTL
```

# ## Persistence Options

Balance durability vs. performance:

**Option 1: RDB Snapshots (Better Performance)**

``` conf
save 900 1       # Save if 1 key changed in 15 min
save 300 10      # Save if 10 keys changed in 5 min
save 60 10000    # Save if 10k keys changed in 1 min
```

**Option 2: AOF (Better Durability)**

``` conf
appendonly yes
appendfsync everysec    # Fsync every second (balanced)
# appendfsync always    # Fsync every write (safest, slower)
# appendfsync no        # Let OS decide (fastest, less safe)
```

**Option 3: Both (Maximum Durability)**

``` conf
save 900 1
appendonly yes
appendfsync everysec
```

# # Monitoring

# ## Prometheus Metrics

Fluxibri services export Redis connection metrics:

**Pool Metrics:**

    redis_pool_size{service="orchestrator"}      # Total connections in pool
    redis_pool_in_use{service="orchestrator"}    # Connections currently busy

**Custom Metrics:**

    worker_claim_pending_idle_seconds    # Histogram of pending entry idle times
    worker_claim_retries_total           # Counter of reclaim attempts

Scrape from service endpoints:

``` bash
# View metrics
curl http://localhost:8000/metrics | grep redis
```

# ## Redis INFO Command

Monitor Redis health directly:

``` bash
# General stats
redis-cli INFO stats

# Memory usage
redis-cli INFO memory

# Replication status
redis-cli INFO replication

# Check specific metrics
redis-cli INFO | grep connected_clients
redis-cli INFO | grep used_memory_human
```

# ## Stream Monitoring

Monitor job queue status:

``` bash
# List pending jobs
redis-cli XPENDING jobs.small workers

# Get detailed pending info
redis-cli XPENDING jobs.small workers - + 10

# Count entries in stream
redis-cli XLEN jobs.small

# View recent entries
redis-cli XRANGE jobs.small - + COUNT 10
```

# # Troubleshooting

# ## Problem: Redis Connection Failed

**Symptoms**: Services fail to start with connection timeout errors

**Solution:**

``` bash
# Check if Redis is running
redis-cli ping
# Expected: PONG

# Check port
netstat -tlnp | grep 6379
# or
ss -tlnp | grep 6379

# Check Docker container (if using Docker)
docker ps | grep redis
docker logs fluxibri-redis

# Restart Redis
sudo systemctl restart redis-stack-server
# or
docker restart fluxibri-redis
```

# ## Problem: Container Unhealthy

**Symptoms**: `docker ps` shows Redis container as "unhealthy"

**Solution:**

``` bash
# Check container logs
docker logs redis-stack

# Verify health check
docker inspect redis-stack | jq '.[0].State.Health'

# Manual health check
docker exec redis-stack redis-cli ping

# Use wait script for automated checks
scripts/wait_for_redis.sh
```

# ## Problem: Pool Exhaustion

**Symptoms**: "connection pool timeout" errors, high latency

**Solution:**

``` bash
# Check current pool usage (Prometheus metrics)
curl http://localhost:8000/metrics | grep redis_pool

# Increase pool size
echo "REDIS_POOL_SIZE=50" >> .env.local
echo "REDIS_POOL_TIMEOUT_MS=3000" >> .env.local

# Restart services
./fluxibri down
./fluxibri up
```

# ## Problem: RediSearch Module Not Loaded

**Symptoms**: Workers warn "RediSearch module not loaded"

**Solution:**

``` bash
# Check loaded modules
redis-cli MODULE LIST

# Expected output should include:
# 1) 1) "name"
# 2) "search"
# 3) "ver"
# 4) <version>

# If missing, ensure you're using redis-stack-server
docker pull redis/redis-stack-server:latest
docker run -d --name fluxibri-redis \
  -p 6379:6379 \
  redis/redis-stack-server:latest

# Or install Redis Stack package (not plain Redis)
sudo apt-get install redis-stack-server  # Not redis-server
```

# ## Problem: Pending Jobs Stuck

**Symptoms**: Jobs remain in pending list, no workers processing

**Solution:**

``` bash
# Check pending entries
redis-cli XPENDING jobs.small workers

# Manually reclaim stuck jobs
redis-cli XAUTOCLAIM jobs.small workers worker-recovery 300000 0-0 COUNT 10

# Or increase claim idle time
echo "WORKER_CLAIM_MIN_IDLE_MS=1000" >> .env.local

# Restart workers
./fluxibri down
./fluxibri up
```

# ## Problem: Memory Usage High

**Symptoms**: Redis using excessive memory, OOM errors

**Solution:**

``` bash
# Check memory usage
redis-cli INFO memory | grep used_memory_human

# Identify large keys
redis-cli --bigkeys

# Set memory limit in redis.conf
maxmemory 2gb
maxmemory-policy allkeys-lru

# Clear caches (development only!)
redis-cli FLUSHDB  # Clear current DB
redis-cli FLUSHALL # Clear all DBs (dangerous!)

# Set TTLs on cache keys (in code)
rdb.Set(ctx, key, value, 1*time.Hour)  # Auto-expire after 1 hour
```

# ## Problem: Can't Write to Data Directory

**Symptoms**: "Can't save in background" errors in logs

**Solution:**

``` bash
# Check permissions
ls -ld /var/lib/redis-stack
# Should be owned by redis user

# Fix permissions (Docker)
docker exec -it fluxibri-redis sh -c "chmod 755 /data"

# Fix permissions (host)
sudo chown -R redis:redis /var/lib/redis-stack
sudo chmod 755 /var/lib/redis-stack

# Check disk space
df -h /var/lib/redis-stack
```

# # Production Considerations

# ## High Availability

For production deployments, consider:

**Redis Sentinel** (automatic failover):

``` bash
# Monitor master with Sentinel
redis-sentinel /etc/redis/sentinel.conf

# Configure in sentinel.conf:
sentinel monitor mymaster 127.0.0.1 6379 2
sentinel down-after-milliseconds mymaster 5000
sentinel failover-timeout mymaster 10000
```

**Redis Cluster** (horizontal scaling):

``` bash
# Create 6-node cluster (3 masters + 3 replicas)
redis-cli --cluster create \
  127.0.0.1:7000 127.0.0.1:7001 127.0.0.1:7002 \
  127.0.0.1:7003 127.0.0.1:7004 127.0.0.1:7005 \
  --cluster-replicas 1
```

# ## Backup Strategy

**Automated backups:**

``` bash
# RDB backup script
# !/bin/bash
BACKUP_DIR="/backup/redis"
DATE=$(date +%Y%m%d-%H%M%S)

# Trigger RDB save
redis-cli BGSAVE

# Wait for save to complete
while [ $(redis-cli LASTSAVE) -eq $LAST_SAVE ]; do
  sleep 1
done

# Copy RDB file
cp /var/lib/redis-stack/dump.rdb "$BACKUP_DIR/dump-$DATE.rdb"

# Keep last 7 days
find "$BACKUP_DIR" -name "dump-*.rdb" -mtime +7 -delete
```

# # See Also

-   [Environment Variables
    Reference](../../3_reference/Environment_Variables_Complete.md#redis-configuration) -
    Complete Redis variable list
-   [Environment Setup](../dev/Environment_Setup.md) -
    Initial Redis setup
-   [System Requirements](System_Requirements.md) - Redis installation
    prerequisites
-   [Troubleshooting Guide](Troubleshooting.md) - General
    troubleshooting tips

------------------------------------------------------------------------

**Last Updated**: 2025-10-01 **Maintainer**: Fluxibri Core Team
