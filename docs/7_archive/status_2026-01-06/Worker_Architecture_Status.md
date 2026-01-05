# Worker Architecture Status

# # 📊 Executive Summary

**Current State (2025-10-19):** - ✅ **Production workers** use
`pkg/simpleworker` (proven Redis XREADGROUP implementation) - 🚧 **New
framework** `pkg/worker/runner` + `pkg/worker/operations` is
**incomplete** - ⚠️ **DO NOT** use `pkg/worker/runner` in production -
it's a **stub without Redis integration**

# # 🏗️ Architecture Overview

# ## Production Implementation (CURRENT - USE THIS)

    cmd/worker_small/main.go ───┐
    cmd/worker_big/main.go   ───┼──→ pkg/simpleworker.Run()
    cmd/worker_micro/main.go ───┘       │
                                        ├─→ Redis XREADGROUP loop
                                        ├─→ Job parsing (JSON unmarshal)
                                        ├─→ Model loading (pkg/llm_service)
                                        ├─→ Inference execution
                                        ├─→ Result publishing (Redis)
                                        ├─→ ACK/NACK handling
                                        └─→ Error handling, retries, backoff

**File:** `pkg/simpleworker/simpleworker.go` lines 1287-1450 **Status:**
✅ **Production-ready** (used since 2024-Q3) **Features:** - Complete
Redis Streams consumer (`XREADGROUP`) - Job queue processing
(`jobs.micro`, `jobs.small`, `jobs.big`) - Exponential backoff on
errors - Prometheus metrics integration - Worker registry (heartbeats) -
Streaming token support (Redis pub/sub)

# ## New Framework (INCOMPLETE - DO NOT USE IN PRODUCTION)

    cmd/worker/main.go (unified binary)
        │
        └──→ pkg/worker/runner.NewRunner(tier)
                │
                ├─→ pkg/worker/init.LoadConfig()
                ├─→ pkg/worker/operations.OperationsFactory(tier)
                │       │
                │       ├─→ MicroOperations  (Perceiver-lite latent)
                │       ├─→ StandardOperations (7B-13B LLMs)
                │       ├─→ BigOperations     (13B+ LLMs)
                │       └─→ PicoOperations    (ultra-lightweight)
                │
                └─→ runner.Run(ctx)
                        │
                        └─→ runWorkerLoop()  ❌ STUB - NO REDIS INTEGRATION

**Status:** 🚧 **Under Construction** **Missing:** 1. Redis client
initialization 2. `XREADGROUP` consumer loop 3. Job payload parsing 4.
Result publishing 5. Error handling, retries

# # 📝 Worker Implementation Matrix

  -------------------------------------------------------------------------------------------------------------
  Worker         Binary Path                  Implementation         Status   Redis         Notes
                                                                              Integration   
  -------------- ---------------------------- ---------------------- -------- ------------- -------------------
  worker_micro   `cmd/worker_micro/main.go`   `simpleworker.Run()`   ✅ Prod  ✅ Yes        Custom latent setup

  worker_small   `cmd/worker_small/main.go`   `simpleworker.Run()`   ✅ Prod  ✅ Yes        Standard LLM
                                                                                            (7B-13B)

  worker_big     `cmd/worker_big/main.go`     `simpleworker.Run()`   ✅ Prod  ✅ Yes        Large models (13B+)

  worker_pico    `cmd/worker_pico/main.go`    `simpleworker.Run()`   ✅ Prod  ✅ Yes        Ultra-lightweight

  worker         `cmd/worker/main.go`         `runner.Run()`         ❌ Stub  ❌ No         Unified binary
                                                                                            (future)
  -------------------------------------------------------------------------------------------------------------

# # 🚨 Critical Issues (2025-10-19)

# ## Issue #1: Worker Queries Hang (ACTIVE)

**Symptom:**

``` bash
$ ./fluxibri ask "What is 2+2?"
[ask] Waiting for response...
[hangs indefinitely, no CPU activity]
```

**Root Cause:** `pkg/worker/runner/runner.go` line 129-148: **Stub
implementation** with only heartbeat logging.

**Evidence:**

``` bash
$ docker logs compose-worker_micro-1 | grep job
{"msg":"🔄 Worker loop started","tier":"micro","queue":"jobs.micro"}
# NO subsequent job processing logs

$ docker exec compose-redis-1 redis-cli XLEN jobs.micro
6  # Jobs queued but not consumed
```

**Impact:** - All queries timeout (no results) - Workers appear
"healthy" (Docker health checks pass) - Jobs accumulate in Redis (never
consumed)

**Fix Applied:** - Reverted `worker_small`, `worker_big`, `worker_micro`
to use `simpleworker.Run()` - Added **LOUD logging** at ERROR level to
make failures visible - Updated `runner.runWorkerLoop()` with explicit
error message

# ## Issue #2: Silent Failures (FIXED)

**Problem:** Workers failed silently without visible errors.

**Solution Applied:**

``` go
// OLD (silent failure)
logging.Logger.Sugar().Infow("💓 Worker heartbeat", "tier", r.tier)

// NEW (loud errors)
logging.Logger.Sugar().Errorw("❌ [WORKER_LOOP_INCOMPLETE] Redis integration not implemented",
    "tier", r.tier,
    "error", "pkg/worker/runner is a STUB - missing XREADGROUP consumer",
    "workaround", "Use pkg/simpleworker.Run() directly until migration complete",
)
```

**Result:** - Workers now log clearly when they're not processing jobs -
Operators can see the issue immediately in logs - Errors use structured
logging with context

# # 🗺️ Migration Roadmap

# ## Phase 1: Stabilize Production (COMPLETED ✅)

-   [x] Revert workers to `simpleworker.Run()`
-   [x] Add comprehensive logging (ERROR level for failures)
-   [x] Document current architecture
-   [x] Update AGENTS.md with worker status

# ## Phase 2: Complete New Framework (IN PROGRESS 🚧)

**Blockers:** 1. **Redis Integration** (`pkg/worker/runner/runner.go`) -
Port XREADGROUP loop from `simpleworker.go:1287-1450` - Add Redis client
initialization (Viper-based config) - Implement job parsing (JSON →
`operations.Job` struct)

2.  **Job Processing** (`pkg/worker/runner/runner.go`)
    - Call `r.operations.ProcessJob(ctx, job)`
    - Publish result to Redis (status channel + result hash)
    - ACK/NACK message handling
    - Error handling, retries, exponential backoff
3.  **Testing**
    - Unit tests for Redis consumer
    - Integration tests with real Redis
    - Load testing (100+ concurrent jobs)
    - Validate tier cascade (micro → small → big)

**Estimated Effort:** 2-3 days (1 developer)

# ## Phase 3: Gradual Rollout (FUTURE)

1.  Deploy new framework to staging
2.  Run parallel (old + new workers)
3.  Compare metrics (latency, throughput, errors)
4.  Gradual production rollout (10% → 50% → 100%)
5.  Deprecate `pkg/simpleworker` after 2 weeks

# # 🎯 Current Workarounds

# ## For Developers

**❌ DO NOT:**

``` go
// BROKEN - uses incomplete framework
runner, _ := runner.NewRunner("small")
runner.Run(ctx)
```

**✅ DO:**

``` go
// WORKING - uses proven implementation
opts := simpleworker.Options{
    Name:         "worker_small",
    DefaultQueue: "jobs.small",
    // ... config ...
}
simpleworker.Run(ctx, opts, nil)
```

# ## For Operators

**Health Check:**

``` bash
# Check if workers are processing jobs
docker logs compose-worker_small-1 | grep -E "job_id|CLAIMED|processing"

# Check Redis queue depth
docker exec compose-redis-1 redis-cli XLEN jobs.small
```

**If queue depth is growing:** 1. Check worker logs for errors 2. Verify
worker containers are running (`docker ps`) 3. Restart workers if needed
(`docker compose restart worker_small`)

# # 📚 References

-   **Production Implementation:** `pkg/simpleworker/simpleworker.go`
    (lines 1287-1450)
-   **New Framework (incomplete):** `pkg/worker/runner/runner.go` (lines
    129-178)
-   **Operations Interface:** `pkg/worker/operations/interface.go`
-   **Configuration:** `pkg/worker/init/init.go`

# # 🔗 Related Documents

-   [AGENTS.md](../../../AGENTS.md) - Canonical integration rules
-   [DRY_WORKER_CONSOLIDATION_DESIGN.md](../guides/DRY_WORKER_CONSOLIDATION_DESIGN.md) -
    Original design
-   [Testing_Enhanced_Cascade.md](../guides/Testing_Enhanced_Cascade.md) -
    Worker testing guide

# # ⚠️ Critical Warnings

1.  **DO NOT** deploy `pkg/worker/runner` to production without Redis
    integration
2.  **DO NOT** remove `pkg/simpleworker` until new framework is proven
    in production
3.  **ALWAYS** check worker logs for errors (silent failures are no
    longer acceptable)
4.  **NEVER** assume "healthy" containers mean workers are processing
    jobs

------------------------------------------------------------------------

**Last Updated:** 2025-10-19 **Next Review:** After Phase 2 completion
**Owner:** @mfahsold
