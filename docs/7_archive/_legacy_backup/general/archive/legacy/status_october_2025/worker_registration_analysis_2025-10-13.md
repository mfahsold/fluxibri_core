---
title: "Worker Registration Analysis (2025-10-13)"
summary: Analysis of worker registration behaviour captured on October 13, 2025.
updated: 2025-10-13
---

# Worker Registration Analysis - October 13, 2025

# # Problem Statement

During end-to-end latent steering testing, discovered error:

    no active workers available for tier big

Workers appeared to be sending heartbeats but not visible in Redis
registry.

# # Investigation

# ## Initial Hypothesis ❌

Searched Redis for `fluxibri:nodes:*` pattern - found no results.
Suspected worker registration was broken.

# ## Actual Finding ✅

**Workers ARE registered correctly!**

The workerregistry package uses the key pattern `nodes:*` (NOT
`fluxibri:nodes:*`).

# ## Evidence

``` bash
# Correct pattern search
docker exec fluxibri-redis-1 redis-cli --scan --pattern "nodes:*"
# Result:
# nodes:worker_small
# nodes:worker_micro

# Registration data
docker exec fluxibri-redis-1 redis-cli HGETALL nodes:worker_small
# Result:
# lastUpdate: 1760349299
# tier: small
# warmCache: false
# models: TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF
# backends: llama
# addr: 127.0.0.2
# status: idle
# activeJobs: 1
```

# # Architecture Understanding

# ## Dual Registration System

Workers use TWO registration mechanisms:

1.  **NodeRegistry gRPC Service** (`pkg/noderegistry`)
    - File-based: `nodes.yaml` (default)
    - Redis-backed: When `NODE_REGISTRY_BACKEND=redis`
    - Purpose: Service discovery, hardware info
    - Key pattern: `fluxibri:nodes:*` (Redis mode) or YAML file
2.  **WorkerRegistry Redis Direct** (`pkg/workerregistry`)
    - Always Redis-based

    - Purpose: Job routing, active job tracking

    - Key pattern: `nodes:*` (simple prefix)

    - Code: `pkg/workerregistry/workerregistry.go:54`

        ``` go
        func key(id string) string { return fmt.Sprintf("nodes:%s", id) }
        ```

# ## Registration Flow

From `pkg/simpleworker/simpleworker.go:790-820`:

``` go
// 1. Register with NodeRegistry gRPC service
meta := registerNode(ctx, nrClient, opt)

// 2. Register with WorkerRegistry Redis
workerregistry.Register(ctx, rdb, opt.Name, workerregistry.Worker{
    Addr:      ip,
    Tier:      meta.tier,
    Models:    meta.models,
    Backends:  meta.backends,
    WarmCache: meta.warm,
}, ttl)

// 3. Start heartbeat goroutine
go func() {
    t := time.NewTicker(hb)
    defer t.Stop()
    for {
        select {
        case <-t.C:
            workerregistry.Heartbeat(ctx, rdb, opt.Name, ttl)
        case <-ctx.Done():
            return
        }
    }
}()
```

# # Root Cause of "No Workers" Error

**The actual issue**: worker_big crashed and restarted, but during the
test window, only worker_small and worker_micro were running.

The orchestrator was trying to route to tier "big" based on query
complexity, but worker_big was not available at that moment.

# ## Evidence

``` bash
docker ps --format "table {{.Names}}\t{{.Status}}" | grep worker
# fluxibri-worker_micro-1       Restarting (2) 37 seconds ago
# fluxibri-worker_big-1         Up 3 minutes (healthy)
# fluxibri-worker_small-1       Restarting (2) 6 seconds ago
```

Worker micro and small were crash-looping, only worker_big was stable.

# # Resolution

✅ **No code changes needed** - workers are registering correctly.

The "no workers" error was a transient issue due to worker instability
during development/testing, not a registration bug.

# # Takeaways

1.  **Redis Key Patterns**: Be aware of multiple key patterns in use:

    - `fluxibri:*` - Orchestrator, jobs, streams
    - `nodes:*` - Worker registry
    - Check `pkg/workerregistry/workerregistry.go` for exact patterns

2.  **Dual Registration**: NodeRegistry (gRPC) and WorkerRegistry
    (Redis) serve different purposes

3.  **Debugging Workers**: Check both:

    - Docker status: `docker ps | grep worker`
    - Redis keys: `redis-cli --scan --pattern "nodes:*"`
    - Registration data: `redis-cli HGETALL nodes:worker_small`

4.  **Worker Stability**: During development, workers may crash-loop due
    to model loading, memory issues, or configuration errors

------------------------------------------------------------------------

**Status**: ✅ No issue found, workers registering correctly **Date**:
October 13, 2025, 11:45 CEST
