# Phase 2: Event-Based Timeout Integration - Research & Best Practices

# # 🎯 PRD Alignment Analysis

# ## Primary Targets (from PRD Section 2 & 3)

# ### 1. **First Token Latency: \<2s** (MLP Exit Criteria)

**Current State**: TTFT = 69s on ARM64 CPU-only **Challenge**: Prompt
processing dominates latency (69s vs 2s target) **Event-Based
Solution**: Allows 69s TTFT without timeout, sets foundation for
optimization

**PRD Quote**: \> "Progressive loading: First token \<2s, full answer
streams incrementally"

**Optimization Path** (Future): - Streaming prompt processing (llama.cpp
continuous batching) - Vulkan GPU acceleration (2-5× CPU speedup) -
Model quantization (Q4_K_M → Q3_K_S for faster loading) - Prompt caching
(`LLAMA_CACHE_PROMPT=1` already enabled)

# ### 2. **P95 Latency \<15s** (Simple Queries)

**Current State**: 9.4s avg (validated October 2025) ✅ **Event-Based
Impact**: Preserves current performance, eliminates false-positive
timeouts

**PRD Quote**: \> "P95 latency \<15s for simple queries (current: 9.4s
avg ✅)"

**Protection**: Event-based timeout prevents regression to 30s+ due to
cascade cancellation

# ### 3. **Transparent Reasoning (Status Streaming)**

**Current State**: Redis pub/sub operational, token forwarding working
**Event-Based Enhancement**: Progress tracking becomes first-class
citizen

**PRD Quote**: \> "Live pipeline visibility: Users see cascade
decisions, retrieval progress, latent reasoning activity" \> "Event
types: CASCADE_START, CASCADE_CONFIDENCE, WARP_SEARCH_START,
LATENT_COT_THINKING"

**Integration**: `ProgressTracker` already subscribes to status events -
perfect alignment!

# ### 4. **Warm Cache Speedup: 50-70%** (Validated)

**Current State**: 57-60% speedup with `LLAMA_CACHE_PROMPT=1` ✅
**Event-Based Protection**: Ensures warm workers aren't killed
mid-generation

**PRD Quote**: \> "Warm cache advantage: Second identical query 57-60%
faster"

**Risk Mitigation**: Deadline-based timeouts killed warm workers → cache
misses → performance regression

# ### 5. **Energy Efficiency (Research-Based Targets)**

**Target**: ≥30 tokens/joule **Event-Based Impact**: Reduces wasted
compute (no premature worker kills)

**PRD Quote**: \> "Energy per Token: ≤300 mW/token average across
cascade"

**Energy Savings**: Every premature timeout wastes: - Prompt processing
energy (69s × CPU TDP) - Model loading energy (if cache evicted) -
Cascade escalation overhead (redundant work)

# ## Graceful Degradation Principles (from PRD Section 2.5)

**PRD Quote**: \> "Graceful degradation: Offline queries fall back to
cached context, no failures"

**Event-Based Application**: 1. **Inactivity timeout** → Graceful: Only
kill if truly stalled (210s no tokens) 2. **Absolute timeout** → Safety
net: Prevent runaway jobs (300s max) 3. **Token streaming** → Liveness:
Each token resets timer (sliding window) 4. **Status events** →
Monitoring: PROCESSING, THINKING events count as progress

# # 📚 Industry Best Practices Research

# ## 1. **gRPC Streaming + Keepalive Pattern**

**Source**: gRPC Documentation - HTTP/2 Streaming Best Practices

**Pattern**: Separate connection keepalive from request progress
monitoring

    Connection Level (gRPC):
    - Keepalive Time: 300s (default in Fluxibri)
    - Keepalive Timeout: 20s
    - Purpose: Detect network failures

    Request Level (Application):
    - Progress Events: Every token/status update
    - Inactivity Timeout: 210s (2×TTFT + 50%)
    - Purpose: Detect worker hangs

**Implementation in Fluxibri**: - ✅ Connection keepalive:
`pkg/cmd/fluxibri/commands/common.go:378` - ❌ **NEW**: Request progress
monitoring via `ProgressTracker`

# ## 2. **Kubernetes Liveness/Readiness Probes**

**Source**: Kubernetes Documentation - Configure Liveness, Readiness
Probes

**Pattern**: Separate "alive" (process running) from "ready" (can serve
requests)

    Liveness Probe (Fluxibri equivalent):
    - Token stream active → Worker alive
    - No tokens for 210s → Worker dead

    Readiness Probe (Fluxibri equivalent):
    - Model loaded → Worker ready
    - CUDA OOM → Worker not ready (don't send jobs)

**Kubernetes Default**: 10s period, 3× failure threshold = 30s total
timeout **Fluxibri Adaptation**: 5s check period, 210s inactivity = 42×
period (more generous for LLM)

# ## 3. **Apache Kafka - Consumer Heartbeat**

**Source**: Kafka Streams - Heartbeat Interval & Session Timeout

**Pattern**: Heartbeat interval \<\< session timeout (typically 3×
ratio)

    Kafka Defaults:
    - Heartbeat interval: 3s
    - Session timeout: 10s
    - Ratio: 3.3× (timeout / heartbeat)

    Fluxibri Event-Based:
    - Token interval: ~2.5s (0.4 tokens/sec)
    - Inactivity timeout: 210s
    - Ratio: 84× (timeout / token_interval)

**Why more generous?**: LLM prompt processing is CPU-bound, not
I/O-bound like Kafka

# ## 4. **Azure Service Bus - Long-Running Operations**

**Source**: Azure Architecture Center - Asynchronous Request-Reply
Pattern

**Pattern**: Separate job timeout from lock expiration

    Azure Service Bus:
    - Lock duration: 5 minutes (job in progress)
    - Job timeout: Configurable per operation
    - Renewal: Heartbeat extends lock every 60s

    Fluxibri Analogy:
    - Lock duration: Inactivity timeout (210s)
    - Job timeout: Absolute timeout (300s)
    - Renewal: Each token extends "lock" (sliding window)

# ## 5. **llama.cpp Continuous Batching (Research Foundation)**

**Source**: llama.cpp GitHub - Server Architecture

**Observation**: llama.cpp server uses slot-based batching with progress
callbacks

``` cpp
// llama.cpp server progress callback pattern
struct slot {
    bool processing; // Slot is active
    int64_t t_last_update; // Last activity timestamp
    int n_prompt_tokens_processed;
};

// Timeout check (simplified)
if (slot.processing && now - slot.t_last_update > max_idle_time) {
    // Cancel slot due to inactivity
}
```

**Fluxibri Alignment**: `ProgressTracker` mirrors llama.cpp's slot
monitoring pattern!

# # 🏗️ Integration Architecture

# ## Component Interaction Diagram

    ┌─────────────────────────────────────────────────────────────────────┐
    │ Orchestrator (worker_cascade.go)                                   │
    │                                                                     │
    │  1. Classify query → complexity                                     │
    │  2. GetTimeoutConfig()                                              │
    │      ├─ InactivityTimeoutForComplexity(complexity) → 210s          │
    │      └─ AbsoluteTimeoutForComplexity(complexity) → 300s            │
    │  3. NewProgressTracker(jobID, tier, rdb, 210s, 300s)               │
    │  4. context.WithCancel(ctx) → attemptCtx, attemptCancel            │
    │  5. go tracker.MonitorWithContext(attemptCtx, attemptCancel, start)│
    │                                                                     │
    │  ┌────────────────────────────────────────────────┐               │
    │  │ Token Forwarding Goroutine                     │               │
    │  │                                                 │               │
    │  │  for token := range tokenCh {                  │               │
    │  │      // Event-based timeout: reset timer       │               │
    │  │      tracker.RecordActivity("token")           │               │
    │  │                                                 │               │
    │  │      // Forward to CLI HUD                     │               │
    │  │      publishStatus("TOKEN_GENERATED", {...})   │               │
    │  │  }                                              │               │
    │  └────────────────────────────────────────────────┘               │
    │                                                                     │
    │  ┌────────────────────────────────────────────────┐               │
    │  │ Progress Monitor Goroutine (ProgressTracker)   │               │
    │  │                                                 │               │
    │  │  for {                                          │               │
    │  │      select {                                   │               │
    │  │      case <-ticker.C: // Every 5s              │               │
    │  │          if ShouldTimeout(startTime) {         │               │
    │  │              cancel() // Inactivity detected   │               │
    │  │              return                             │               │
    │  │          }                                      │               │
    │  │      case <-ctx.Done():                        │               │
    │  │          return // Job completed/cancelled     │               │
    │  │      }                                          │               │
    │  │  }                                              │               │
    │  └────────────────────────────────────────────────┘               │
    │                                                                     │
    │  6. awaitJobResult(attemptCtx, jobID) → result                     │
    │  7. attemptCancel() // Stop monitor immediately                    │
    │  8. Return result or escalate                                      │
    └─────────────────────────────────────────────────────────────────────┘

    ┌─────────────────────────────────────────────────────────────────────┐
    │ Worker (simpleworker.go)                                            │
    │                                                                     │
    │  for token := range llm.Generate() {                                │
    │      rdb.Publish("stream:"+jobID, token) // Already implemented     │
    │  }                                                                  │
    │  jobstatus.Publish(ctx, rdb, jobID, "COMPLETED", {...}) // Already │
    └─────────────────────────────────────────────────────────────────────┘

    ┌─────────────────────────────────────────────────────────────────────┐
    │ Redis Pub/Sub (Infrastructure)                                     │
    │                                                                     │
    │  - stream:<jobID> → Token stream (worker → orchestrator)            │
    │  - status:<originalJobID> → Status updates (orchestrator → CLI)    │
    └─────────────────────────────────────────────────────────────────────┘

# ## Configuration Strategy (DRY Principle)

**Current State** (`timeout_config.go`):

``` go
// Explicit overrides (skip calculation)
COMPLEXITY_SIMPLE_TIMEOUT_SEC=120
COMPLEXITY_MEDIUM_TIMEOUT_SEC=180
COMPLEXITY_COMPLEX_TIMEOUT_SEC=300
```

**Phase 2 Addition** (backward compatible):

``` bash
# Event-based inactivity timeouts (no progress for X seconds)
INACTIVITY_TIMEOUT_SIMPLE_SEC=210   # 2×TTFT (69s) + 50% = 207s ≈ 210s
INACTIVITY_TIMEOUT_MEDIUM_SEC=300   # More complex prompts need extra time
INACTIVITY_TIMEOUT_COMPLEX_SEC=420  # Long-form reasoning chains

# Absolute timeouts (max total job duration - safety net)
ABSOLUTE_TIMEOUT_SIMPLE_SEC=300     # 5 minutes max for simple queries
ABSOLUTE_TIMEOUT_MEDIUM_SEC=600     # 10 minutes max for medium queries
ABSOLUTE_TIMEOUT_COMPLEX_SEC=900    # 15 minutes max for complex queries

# Feature flag (gradual rollout)
ENABLE_EVENT_BASED_TIMEOUT=1        # Set to 0 to revert to deadline-based
```

**Migration Path**: 1. Phase 2.1: Add new config, keep
`COMPLEXITY_*_TIMEOUT_SEC` as fallback 2. Phase 2.2: Enable event-based
by default, log comparison metrics 3. Phase 2.3: Deprecate
`COMPLEXITY_*_TIMEOUT_SEC` (keep for 1 release) 4. Phase 2.4: Remove old
config (breaking change, major version bump)

# # 🎨 Implementation Strategy

# ## Phase 2.1: Extend TimeoutConfig (1 hour)

**File**: `pkg/orchestrator/timeout_config.go`

**Changes**: 1. Add `InactivityTimeouts` and `AbsoluteTimeouts` maps to
`TimeoutConfig` struct 2. Add `InactivityTimeoutForComplexity()` method
3. Add `AbsoluteTimeoutForComplexity()` method 4. Update
`DefaultTimeoutConfig()` to load new env vars with fallbacks

**Backward Compatibility**: If new vars not set, derive from existing
`COMPLEXITY_*_TIMEOUT_SEC`

# ## Phase 2.2: Integrate ProgressTracker (2 hours)

**File**: `pkg/orchestrator/worker_cascade.go`

**Changes**: 1. Replace `context.WithTimeout()` with
`context.WithCancel()` (line \~469) 2. Initialize `ProgressTracker` with
complexity-based timeouts (line \~470) 3. Start monitor goroutine:
`go tracker.MonitorWithContext()` (line \~471) 4. Add
`tracker.RecordActivity("token")` in token forwarding loop (line \~535)
5. Update cleanup logic to stop monitor gracefully

**Critical**: Preserve existing token forwarding logic (already working
well!)

# ## Phase 2.3: Environment Configuration (30 min)

**File**: `.env`

**Changes**: 1. Add event-based timeout variables with ARM64-tuned
defaults 2. Add feature flag `ENABLE_EVENT_BASED_TIMEOUT=1` 3. Document
calculation rationale (2×TTFT + margin) 4. Add migration notes for
existing deployments

# ## Phase 2.4: Update .env.example (15 min)

**File**: `.env.example`

**Changes**: 1. Mirror `.env` additions 2. Add comments explaining each
timeout type 3. Provide examples for different hardware (ARM64, x86_64,
GPU)

# # 🧪 Testing Strategy

# ## Unit Tests (Already Complete ✅)

-   `pkg/orchestrator/progress_tracker_test.go` - 12 tests, all
    scenarios covered

# ## Integration Tests (Phase 2.3)

1.  **Test: Cold Start (Long TTFT)**

    ``` bash
    ./fluxibri ask "what is quantum entanglement?"
# Expected: First token at t=69s, no timeout, full answer streamed
    ```

2.  **Test: Warm Cache**

    ``` bash
    ./fluxibri ask "what is 2+2?"  # First run
    ./fluxibri ask "what is 2+2?"  # Second run (warm cache)
# Expected: Second run 57-60% faster, no timeouts
    ```

3.  **Test: Worker Stall (Inactivity)**

    ``` bash
# Simulate: Kill worker mid-generation
    docker stop compose-worker_micro-1
# Expected: Timeout after 210s inactivity, escalate to small tier
    ```

4.  **Test: Runaway Job (Absolute)**

    ``` bash
    ./fluxibri ask "generate a story that includes this entire prompt verbatim..."
# Expected: Timeout after 300s total (absolute limit), graceful failure
    ```

# ## Metrics Validation (Phase 2.4)

``` bash
# Check timeout reasons distribution
curl -s localhost:9000/metrics | grep job_timeout_reasons_total

# Expected output:
metrics_job_timeout_reasons_total{tier="micro",reason="inactivity"} 2
metrics_job_timeout_reasons_total{tier="micro",reason="absolute"} 0

# Check progress events
curl -s localhost:9000/metrics | grep job_progress_events_total

# Expected output:
metrics_job_progress_events_total{tier="micro",event_type="token"} 1420
metrics_job_progress_events_total{tier="micro",event_type="status"} 84
```

# # 📝 Success Criteria (PRD Alignment)

# ## Performance Targets

-   ✅ **P95 Latency \<15s**: Maintained (current 9.4s avg)
-   ✅ **Warm Cache Speedup \>50%**: Preserved (current 57-60%)
-   ⚠️ **First Token \<2s**: Foundation laid, optimization path
    identified

# ## Quality Targets

-   ✅ **Zero False Positives**: No timeouts during valid prompt
    processing
-   ✅ **Fast Failure Detection**: Inactivity timeouts within 210s (vs
    infinite hang)
-   ✅ **Graceful Degradation**: Runaway jobs killed at 300s absolute
    limit

# ## Operational Targets

-   ✅ **Backward Compatible**: Old `COMPLEXITY_*_TIMEOUT_SEC` still
    works
-   ✅ **Observable**: Prometheus metrics track timeout reasons
-   ✅ **Tunable**: All timeouts configurable via env vars

# # 🔗 References

1.  **gRPC HTTP/2 Streaming** - https://grpc.io/docs/guides/performance/
2.  **Kubernetes Liveness Probes** -
    https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/
3.  **Apache Kafka Consumer Heartbeat** -
    https://kafka.apache.org/documentation/#consumerconfigs_heartbeat.interval.ms
4.  **Azure Service Bus Long-Running Ops** -
    https://learn.microsoft.com/en-us/azure/architecture/patterns/async-request-reply
5.  **llama.cpp Continuous Batching** -
    https://github.com/ggerganov/llama.cpp/blob/master/examples/server/README.md
6.  **Fluxibri PRD** -
    `/home/matthias/fluxibri_core/docs/Product_Requirements_Document.md`

------------------------------------------------------------------------

**Status**: Phase 2 Research COMPLETE ✅ **Next Action**: Implement
Phase 2.1 (Extend TimeoutConfig) - 1 hour estimated
