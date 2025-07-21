---
title: Cobra Redis Overview
summary: Outline of command folders and how Redis clients are created.
updated: 2026-09-01
---

*A humble hummingbird ushers us in.*

# Command and Redis Overview

*Tiny wings beat over our code garden, guiding each command to its perch.*

Fluxibri splits its services into many binaries under `cmd/`. The root `fluxibri` command exposes helpers like `fluxibri up` while the other directories build standalone services such as the orchestrator, retriever and workers.

## Directory map

- `cmd/fluxibri` – Cobra entry point with subcommands like `fluxibri up` and `model`.
- `cmd/orchestrator` – gRPC server scheduling jobs across workers.
- `cmd/retriever` – Supplies context via gRPC from Redis or Memvid.
- `cmd/worker_small` and `cmd/worker_big` – Run the LLM with different models.
- `cmd/apifetcher` and `cmd/api_server` – Fetch external pages and mimic the OpenAI API.

Each folder contains a small `main.go` that parses flags and environment variables before starting the service.

## Using redis.NewClient

All services rely on [go-redis](https://github.com/redis/go-redis) for storage and messaging. A helper pattern occurs throughout the code:

```go
rdb := redis.NewClient(&redis.Options{
    Addr:     host + ":" + port,
    Username: os.Getenv("REDIS_USERNAME"),
    Password: os.Getenv("REDIS_PASSWORD"),
    DB:       db,
})
```

`REDIS_HOST`, `REDIS_PORT` and `REDIS_DB` provide the address. Optional variables configure embedded Redis when `fluxibri up` launches its own instance. Most commands ping the database with a short timeout to verify connectivity before proceeding.

This setup keeps the hummingbird CLI light while reusing a single Redis instance for queues and caching.

`REDIS_POOL_SIZE` sets the maximum connections held by each client, while `REDIS_POOL_TIMEOUT_MS` controls how long a request waits for an idle slot. These map directly to `redis.Options` so tuning is familiar for go-redis users.

## High concurrency tuning

*When the workload swells the hummingbird spreads its wings.* Increase the pool
size when dozens of workers hit Redis at once. The default `go-redis` limit of
10 connections may stall under heavy load.

Add the following lines to `.env` and restart the stack:

```bash
REDIS_POOL_SIZE=50
REDIS_POOL_TIMEOUT_MS=2000
```

Higher values allow more parallel commands at the cost of open file handles.
Keep the timeout short so idle requests fail quickly.

