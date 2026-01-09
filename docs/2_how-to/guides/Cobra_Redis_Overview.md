---
title: "Cobra Redis Overview → Redis Configuration Guide"
updated: 2026-01-09
---

# Cobra Redis Overview → Redis Configuration Guide

**This document has been merged into the comprehensive [Redis
Configuration Guide](Redis_Configuration.md).**

# # Quick Links

-   **Full Redis Guide**:
    [Redis_Configuration.md](Redis_Configuration.md)
-   **Connection Management**:
    [Redis_Configuration.md#connection-management](Redis_Configuration.md#connection-management)
-   **Connection Pooling**:
    [Redis_Configuration.md#connection-pooling](Redis_Configuration.md#connection-pooling)
-   **Performance Tuning**:
    [Redis_Configuration.md#performance-tuning](Redis_Configuration.md#performance-tuning)

# # Directory map

-   `cmd/fluxibri` -- Cobra entry point with subcommands like
    `fluxibri up` and `model`.
-   `cmd/orchestrator` -- gRPC server scheduling jobs across workers.
-   `cmd/retriever` -- Supplies context via gRPC from Redis or Memvid.
-   `cmd/worker_small` and `cmd/worker_big` -- Run the LLM with
    different models.
-   `cmd/apifetcher` and `cmd/api_server` -- Fetch external pages and
    mimic the OpenAI API.

Each folder contains a small `main.go` that parses flags and environment
variables before starting the service.

# # Using redis.NewClient

All services rely on [go-redis](https://github.com/redis/go-redis) for
storage and messaging. A helper pattern occurs throughout the code:

``` go
rdb := redis.NewClient(&redis.Options{Addr: host + ":" + port, DB: db})
```

`REDIS_HOST`, `REDIS_PORT` and `REDIS_DB` provide the address. Optional
variables configure embedded Redis when `fluxibri up` launches its own
instance. Most commands ping the database with a short timeout to verify
connectivity before proceeding.

This setup keeps the hummingbird CLI light while reusing a single Redis
instance for queues and caching.

`REDIS_POOL_SIZE` sets the maximum connections held by each client,
while `REDIS_POOL_TIMEOUT_MS` controls how long a request waits for an
idle slot. These map directly to `redis.Options` so tuning is familiar
for go-redis users.

# # High concurrency tuning

*When the workload swells the hummingbird spreads its wings.* Increase
the pool size when dozens of workers hit Redis at once. Fluxibri raises
the pool size to 20 by default so the cache keeps humming.

Add the following lines to `.env` and restart the stack:

``` bash
REDIS_POOL_SIZE=50
REDIS_POOL_TIMEOUT_MS=2000
```

Higher values allow more parallel commands at the cost of open file
handles. Keep the timeout short so idle requests fail quickly.

# # Monitoring Redis connections

*Our tiny guardian watches every link in the chain.*

Workers and the orchestrator expose two Prometheus gauges:

-   `redis_pool_size` -- open connections in the client's pool
-   `redis_pool_in_use` -- connections currently busy

Each metric is labelled with the `service` name so you can pinpoint
pressure on a specific component.

**Takeaway:** scrape these values to verify the pool is large enough and
spot saturation early.
