# Event-Based Timeout Architecture - Implementation Plan

# # 🎯 Executive Summary

**Problem**: Workers timeout after 30s despite actively processing
prompts (TTFT = 69s on ARM64 CPU). **Root Cause**: Deadline-based
timeouts (`context.WithTimeout`) kill workers during prompt processing
phase before token generation begins. **Solution**: Event-based progress
monitoring using existing Redis pub/sub infrastructure for liveness
detection.

# # 📚 Research Foundation

# ## Industry Best Practices

# ### 1. **Distributed Systems Pattern: Heartbeat + Timeout**

-   **Source**: Google SRE Book, Chapter 32 - "The Evolution of
    Automation at Google"
-   **Pattern**: `lastActivity + inactivityTimeout > now` instead of
    `absoluteDeadline > now`
-   **Example**: Kubernetes uses 10s heartbeat interval with 40s failure
    threshold (4x heartbeat period)

# ### 2. **gRPC Keepalive Semantics**

-   **Source**: gRPC Documentation - HTTP/2 Keepalive

-   **Current Implementation**:
    `pkg/cmd/fluxibri/commands/common.go:378`

    ``` go
    defaultKP := keepalive.ClientParameters{
        Time: config.GRPCKeepaliveTime(),    // 300s default
        Timeout: config.GRPCKeepaliveTimeout(), // 20s default
        PermitWithoutStream: true
    }
    ```

-   **Limitation**: Connection-level keepalive ≠ request-level progress
    monitoring

# ### 3. **Streaming Systems Pattern: Progress Indicators**

-   **Source**: Apache Kafka, Azure Service Bus - Long-Running
    Operations
-   **Pattern**: Update "last seen" timestamp on each progress event
    (token, status update)
-   **Timeout**: Kill only if `now - lastSeen > inactivityThreshold`

# ## Existing Fluxibri Infrastructure (Leverage DRY Principle)

# ### ✅ Already Implemented:

1.  **Token Streaming**: `pkg/simpleworker/simpleworker.go:389`

    ``` go
    rdb.Publish(pubCtx, "stream:"+j.JobID, token)
    ```

2.  **Status Events**: `pkg/jobstatus/jobstatus.go:35`

    ``` go
    Publish(ctx, rdb, jobID, "COMPLETED", map[string]any{
        "duration_ms": durationMs,
        "tokens": emittedTokens,
    })
    ```

3.  **Token Forwarding**: `pkg/orchestrator/worker_cascade.go:484-560`

    ``` go
    streamKey := fmt.Sprintf("stream:%s", j.JobID)
    tokenSub := s.RDB.Subscribe(attemptCtx, streamKey)
    ```

4.  **Heartbeat Infrastructure**:
    `pkg/workerregistry/workerregistry.go:151`

    ``` go
    func Heartbeat(ctx context.Context, rdb *redis.Client, id string, ttl time.Duration) error
    ```

5.  **Metrics**: `pkg/metrics/multinode.go:333`

    ``` go
    func RecordHeartbeat(service, nodeID string, duration float64, success bool)
    ```

# ### ❌ Missing Pieces:

-   **Job-level liveness tracking** (we have node-level heartbeats, need
    job-level progress)
-   **Inactivity-based timeout logic** (currently: hard deadline)
-   **Progress event aggregation** (combine token + status events for
    liveness signal)

# # 🧠 Technical Design

# ## Architecture Pattern: "Sliding Window Timeout"

    Traditional (current):
    ┌─────────────────────────────────────┐
    │ Job Start                           │ Job End (or timeout after 30s)
    │ t=0                                 │ t=30s
    └─────────────────────────────────────┘
         ❌ PROBLEM: Worker killed at t=30s even if TTFT happens at t=69s

    Event-Based (proposed):
    ┌─────────────────────────────────────┐
    │ Job Start    Token 1   Token 2      │ ...
    │ t=0          t=69s     t=70s         │
    │ ↓            ↓         ↓             │
    │ Deadline=90s Deadline=159s Deadline=160s (slides forward)
    └─────────────────────────────────────┘
         ✅ SOLUTION: Deadline extends on each progress event

# ## Core Components

# ### 1. **Progress Tracker** (New: `pkg/orchestrator/progress_tracker.go`)

``` go
package orchestrator

import (
    "context"
    "sync"
    "time"
    "github.com/redis/go-redis/v9"
)

// ProgressTracker monitors job liveness via token stream + status events
type ProgressTracker struct {
    jobID              string
    rdb                *redis.Client
    lastActivity       time.Time
    mu                 sync.RWMutex
    inactivityTimeout  time.Duration // e.g., 90s
    absoluteTimeout    time.Duration // e.g., 300s (safety net)
    tokenCount         int
    statusEventCount   int
}

// NewProgressTracker creates a tracker for a job
func NewProgressTracker(jobID string, rdb *redis.Client, inactivityTimeout, absoluteTimeout time.Duration) *ProgressTracker {
    return &ProgressTracker{
        jobID:             jobID,
        rdb:               rdb,
        lastActivity:      time.Now(),
        inactivityTimeout: inactivityTimeout,
        absoluteTimeout:   absoluteTimeout,
    }
}

// RecordActivity updates last activity timestamp (called on token/status events)
func (pt *ProgressTracker) RecordActivity(eventType string) {
    pt.mu.Lock()
    defer pt.mu.Unlock()
    pt.lastActivity = time.Now()

    if eventType == "token" {
        pt.tokenCount++
    } else if eventType == "status" {
        pt.statusEventCount++
    }
}

// ShouldTimeout checks if job should be killed due to inactivity
func (pt *ProgressTracker) ShouldTimeout(startTime time.Time) (bool, string) {
    pt.mu.RLock()
    defer pt.mu.RUnlock()

    now := time.Now()
    inactivityDuration := now.Sub(pt.lastActivity)
    totalDuration := now.Sub(startTime)

    // Rule 1: Absolute timeout (safety net for runaway jobs)
    if totalDuration > pt.absoluteTimeout {
        return true, fmt.Sprintf("absolute timeout: %v > %v (tokens: %d, status_events: %d)",
            totalDuration, pt.absoluteTimeout, pt.tokenCount, pt.statusEventCount)
    }

    // Rule 2: Inactivity timeout (no progress for X seconds)
    if inactivityDuration > pt.inactivityTimeout {
        return true, fmt.Sprintf("inactivity timeout: %v since last activity (tokens: %d, status_events: %d)",
            inactivityDuration, pt.tokenCount, pt.statusEventCount)
    }

    return false, ""
}

// MonitorWithContext runs a goroutine checking for timeout conditions
func (pt *ProgressTracker) MonitorWithContext(ctx context.Context, cancel context.CancelFunc, startTime time.Time) {
    ticker := time.NewTicker(5 * time.Second) // Check every 5s
    defer ticker.Stop()

    for {
        select {
        case <-ctx.Done():
            return
        case <-ticker.C:
            if shouldTimeout, reason := pt.ShouldTimeout(startTime); shouldTimeout {
                logging.Logger.Sugar().Warnw("⏱️ [PROGRESS_TIMEOUT] Job timed out",
                    "job_id", pt.jobID,
                    "reason", reason,
                )
                cancel() // Cancel context due to inactivity
                return
            }
        }
    }
}
```

# ### 2. **Integration Point** (Modify: `pkg/orchestrator/worker_cascade.go`)

**Current Code (lines 462-485)**:

``` go
timeout := GetTimeoutConfig().TimeoutForComplexity(complexity)
timeoutSec := int(timeout.Seconds())
attemptCtx, attemptCancel := context.WithTimeout(ctx, timeout)
```

**New Code (Event-Based)**:

``` go
// Event-based timeout configuration
inactivityTimeout := GetTimeoutConfig().InactivityTimeoutForComplexity(complexity)
absoluteTimeout := GetTimeoutConfig().AbsoluteTimeoutForComplexity(complexity)

logging.Logger.Sugar().Infow("⏱️ [TIMEOUT_CONFIG_EVENT_BASED] Configuring event-based timeout",
    "job_id", j.JobID,
    "tier", currentTier,
    "inactivity_timeout_sec", int(inactivityTimeout.Seconds()),
    "absolute_timeout_sec", int(absoluteTimeout.Seconds()),
    "complexity_level", complexity.String(),
)

// Create cancellable context (no deadline - we manage timeout ourselves)
attemptCtx, attemptCancel := context.WithCancel(ctx)

// Initialize progress tracker
progressTracker := NewProgressTracker(j.JobID, s.RDB, inactivityTimeout, absoluteTimeout)
startTime := time.Now()

// Start timeout monitor goroutine
go progressTracker.MonitorWithContext(attemptCtx, attemptCancel, startTime)
```

**Token Stream Integration (lines 500-560)**:

``` go
// Existing token forwarding goroutine - ADD progress recording
case msg, ok := <-tokenCh:
    if !ok {
        return
    }
    if msg.Payload == "" {
        continue
    }
    tokenCount++

    // ✨ NEW: Record activity to reset inactivity timer
    progressTracker.RecordActivity("token")

    // Forward token to CLI via status channel (existing code)
    s.publishStatus(attemptCtx, jobID, "TOKEN_GENERATED", map[string]any{
        "tier":  currentTier,
        "token": msg.Payload,
        "count": tokenCount,
    })
```

# ### 3. **Configuration** (Modify: `pkg/orchestrator/timeout_config.go`)

**Add new fields**:

``` go
type TimeoutConfig struct {
    // ... existing fields ...

    // Event-based timeout settings (NEW)
    InactivityTimeoutSimple  time.Duration // No progress for X seconds
    InactivityTimeoutMedium  time.Duration
    InactivityTimeoutComplex time.Duration

    AbsoluteTimeoutSimple  time.Duration // Max total duration (safety net)
    AbsoluteTimeoutMedium  time.Duration
    AbsoluteTimeoutComplex time.Duration
}

func DefaultTimeoutConfig() *TimeoutConfig {
    return &TimeoutConfig{
        // ... existing fields ...

        // Event-based inactivity timeouts (no progress for X seconds)
        // Rule: 2x TTFT + 50% margin (69s TTFT → 138s + 50% = 207s ≈ 210s)
        InactivityTimeoutSimple:  viper.GetDuration("INACTIVITY_TIMEOUT_SIMPLE_SEC") * time.Second,  // Default: 210s
        InactivityTimeoutMedium:  viper.GetDuration("INACTIVITY_TIMEOUT_MEDIUM_SEC") * time.Second,  // Default: 300s
        InactivityTimeoutComplex: viper.GetDuration("INACTIVITY_TIMEOUT_COMPLEX_SEC") * time.Second, // Default: 420s

        // Absolute timeouts (max total job duration - safety net for runaway jobs)
        // Rule: 10x typical generation time (simple: 30s → 300s, complex: 90s → 900s)
        AbsoluteTimeoutSimple:  viper.GetDuration("ABSOLUTE_TIMEOUT_SIMPLE_SEC") * time.Second,  // Default: 300s
        AbsoluteTimeoutMedium:  viper.GetDuration("ABSOLUTE_TIMEOUT_MEDIUM_SEC") * time.Second,  // Default: 600s
        AbsoluteTimeoutComplex: viper.GetDuration("ABSOLUTE_TIMEOUT_COMPLEX_SEC") * time.Second, // Default: 900s
    }
}

func (tc *TimeoutConfig) InactivityTimeoutForComplexity(complexity QueryComplexity) time.Duration {
    switch complexity {
    case QueryComplexitySimple:
        return tc.InactivityTimeoutSimple
    case QueryComplexityMedium:
        return tc.InactivityTimeoutMedium
    case QueryComplexityComplex:
        return tc.InactivityTimeoutComplex
    default:
        return tc.InactivityTimeoutMedium
    }
}

func (tc *TimeoutConfig) AbsoluteTimeoutForComplexity(complexity QueryComplexity) time.Duration {
    switch complexity {
    case QueryComplexitySimple:
        return tc.AbsoluteTimeoutSimple
    case QueryComplexityMedium:
        return tc.AbsoluteTimeoutMedium
    case QueryComplexityComplex:
        return tc.AbsoluteTimeoutComplex
    default:
        return tc.AbsoluteTimeoutMedium
    }
}
```

# ### 4. **Environment Variables** (Update: `.env`)

``` bash
# ============================================================================
# EVENT-BASED TIMEOUT CONFIGURATION (New Architecture)
# ============================================================================
# 
# PHILOSOPHY: Two-tier timeout system
# 1. INACTIVITY_TIMEOUT: Kill if no progress (tokens/status) for X seconds
# 2. ABSOLUTE_TIMEOUT: Safety net for runaway jobs (max total duration)
# 
# RATIONALE (ARM64 CPU-only baseline):
# - TTFT (Time To First Token): ~69s for prompt processing
# - Token generation: ~0.4 tokens/sec (2.5s per token)
# - Inactivity threshold: 2x TTFT + 50% margin (138s + 50% ≈ 210s)
# - Absolute threshold: 10x typical generation time
# 
# BENEFIT: Workers can take 210s for prompt processing without timeout,
# but are killed if stalled for 210s during generation.
# ============================================================================

# Inactivity Timeouts (no progress for X seconds)
INACTIVITY_TIMEOUT_SIMPLE_SEC=210   # 2x TTFT (69s) + 50% margin
INACTIVITY_TIMEOUT_MEDIUM_SEC=300   # More complex prompts need extra processing
INACTIVITY_TIMEOUT_COMPLEX_SEC=420  # Long-form generation with reasoning chains

# Absolute Timeouts (max total job duration - safety net)
ABSOLUTE_TIMEOUT_SIMPLE_SEC=300     # 5 minutes max for simple queries
ABSOLUTE_TIMEOUT_MEDIUM_SEC=600     # 10 minutes max for medium queries
ABSOLUTE_TIMEOUT_COMPLEX_SEC=900    # 15 minutes max for complex queries

# Legacy Configuration (Deprecated - use event-based timeouts above)
# COMPLEXITY_SIMPLE_TIMEOUT_SEC=120   # DEPRECATED: Use INACTIVITY_TIMEOUT_SIMPLE_SEC
# COMPLEXITY_MEDIUM_TIMEOUT_SEC=180   # DEPRECATED: Use INACTIVITY_TIMEOUT_MEDIUM_SEC
# COMPLEXITY_COMPLEX_TIMEOUT_SEC=300  # DEPRECATED: Use ABSOLUTE_TIMEOUT_COMPLEX_SEC
```

# # 📊 Performance Validation

# ## Test Scenarios

# ### Scenario 1: Cold Start (Long TTFT)

``` bash
# ARM64 CPU-only: TTFT = 69s
./fluxibri ask "what is quantum entanglement?"

# Expected behavior:
# - Prompt processing: 0-69s (no timeout, waiting for first token)
# - First token arrives: t=69s (resets inactivity timer)
# - Generation continues: 69s-120s (tokens arriving every 2.5s)
# - Result: ✅ SUCCESS (no premature timeout)
```

# ### Scenario 2: Stalled Worker

``` bash
# Simulate worker hang (kill worker during generation)
docker stop compose-worker_micro-1  # Kill mid-generation

# Expected behavior:
# - Tokens arriving: t=0-60s (worker healthy)
# - Worker dies: t=60s (last token)
# - Inactivity timeout triggers: t=270s (60s + 210s inactivity)
# - Result: ✅ TIMEOUT after 210s of inactivity
```

# ### Scenario 3: Runaway Job

``` bash
# Infinite loop in prompt (e.g., recursive self-reference)
./fluxibri ask "generate a story that includes this entire prompt verbatim..."

# Expected behavior:
# - Tokens arriving slowly: t=0-900s (job generating but not completing)
# - Absolute timeout triggers: t=900s (15 min max for complex)
# - Result: ✅ TIMEOUT after absolute limit
```

# ## Metrics to Track

``` go
// Add to pkg/metrics/multinode.go
jobTimeoutReasons = RegisterCounter(
    "job", "timeout_reasons_total",
    "Reasons for job timeouts (inactivity vs absolute)",
    []string{"tier", "reason"}, // reason: "inactivity", "absolute", "context_cancelled"
)

jobInactivityDuration = RegisterHistogram(
    "job", "inactivity_duration_seconds",
    "Duration of inactivity before timeout",
    []string{"tier"},
)

jobProgressEvents = RegisterCounter(
    "job", "progress_events_total",
    "Progress events (tokens + status updates)",
    []string{"tier", "event_type"}, // event_type: "token", "status"
)
```

# # 🚀 Implementation Phases

# ## Phase 1: Foundation (2-3 hours) - **DO THIS FIRST**

-   ✅ Create `pkg/orchestrator/progress_tracker.go` (base struct +
    methods)
-   ✅ Add event-based timeout config to `.env` (`INACTIVITY_TIMEOUT_*`,
    `ABSOLUTE_TIMEOUT_*`)
-   ✅ Extend `pkg/orchestrator/timeout_config.go` with new methods
-   ✅ Write unit tests for `ProgressTracker.ShouldTimeout()` logic
-   ✅ Add Prometheus metrics for timeout reasons

**Validation**: Unit tests pass, metrics exported to `/metrics` endpoint

# ## Phase 2: Integration (3-4 hours)

-   ✅ Modify `pkg/orchestrator/worker_cascade.go` to use
    `ProgressTracker`
-   ✅ Replace `context.WithTimeout()` with `context.WithCancel()` +
    monitor goroutine
-   ✅ Integrate `RecordActivity("token")` in token forwarding loop
-   ✅ Integrate `RecordActivity("status")` for job status events
-   ✅ Update cleanup logic to stop monitor goroutine gracefully

**Validation**: Compile success, docker-compose stack restarts cleanly

# ## Phase 3: Testing & Tuning (2-3 hours)

-   ✅ Test Scenario 1 (Cold Start):
    `./fluxibri ask "what is quantum physics?"`
-   ✅ Test Scenario 2 (Stalled Worker): Kill worker mid-generation,
    verify timeout
-   ✅ Test Scenario 3 (Runaway Job): Infinite loop prompt, verify
    absolute timeout
-   ✅ Analyze Prometheus metrics (`job_timeout_reasons_total`,
    `job_inactivity_duration_seconds`)
-   ✅ Tune timeout values in `.env` based on P95 TTFT + generation time

**Validation**: All scenarios pass, zero false positives (premature
timeouts)

# ## Phase 4: Documentation & Rollout (1-2 hours)

-   ✅ Update `AGENTS.md` with event-based timeout pattern
-   ✅ Update `docs/technical/guides/Environment.md` with new env vars
-   ✅ Add migration guide for users (old `COMPLEXITY_*_TIMEOUT_SEC` →
    new `INACTIVITY_*`)
-   ✅ Update CHANGELOG.md with event-based timeout feature
-   ✅ Create runbook for timeout tuning
    (`docs/operations/Timeout_Tuning_Guide.md`)

**Validation**: Documentation reviewed, CHANGELOG updated, ready for PR

# # 🎓 Educational Notes (For Future Maintainers)

# ## Why Event-Based \> Deadline-Based?

**Analogy**: Deadline-based timeout is like setting a kitchen timer for
"cooking done in 30 minutes" without checking if the food is actually
cooking. Event-based timeout is like checking if the pot is still
bubbling - if no bubbles for 10 minutes, the stove died.

**Technical**: - **Deadline-based**: `if now > startTime + 30s: kill()`
← Ignores actual progress - **Event-based**:
`if now - lastToken > 210s: kill()` ← Respects active work

# ## PRD Alignment

From `docs/Product_Requirements_Document.md`: - ✅ **"First Token
Latency: \<2s (streaming begins within 2 seconds)"** - Our 210s
inactivity allows for 69s TTFT now, with future optimization path - ✅
**"Event-based status streaming already implemented via Redis
pub/sub"** - Leveraging existing infrastructure (DRY) - ✅ **"92%
latency improvement validated (9.4s avg)"** - Event-based timeout
preserves this gain by not killing warm-cache workers

# ## Common Pitfalls to Avoid

1.  **❌ Setting inactivity timeout \< TTFT**
    - Problem: Worker killed during prompt processing (false positive)
    - Solution: `inactivityTimeout ≥ 2 × P95_TTFT`
2.  **❌ No absolute timeout**
    - Problem: Runaway jobs consume resources forever
    - Solution: Always have
        `absoluteTimeout ≥ 10 × typicalGenerationTime`
3.  **❌ Checking timeout too frequently**
    - Problem: CPU waste on `time.Now()` calls every millisecond
    - Solution: Check every 5s (fast enough to detect hangs, slow
        enough to be cheap)
4.  **❌ Not recording status events**
    - Problem: Only tokens reset inactivity timer (misses STARTING,
        PROCESSING status updates)
    - Solution: Record activity on both tokens + status events

# # 🔗 References

1.  Google SRE Book - "The Evolution of Automation at Google"
    https://sre.google/sre-book/automation-at-google/

2.  gRPC Keepalive Documentation
    https://github.com/grpc/grpc/blob/master/doc/keepalive.md

3.  Kubernetes Liveness/Readiness Probes
    https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/

4.  Fluxibri PRD - Event-Based Streaming Architecture
    `/home/matthias/fluxibri_core/docs/Product_Requirements_Document.md`

5.  Distributed Systems Patterns - Heartbeat
    https://martinfowler.com/articles/patterns-of-distributed-systems/heartbeat.html

------------------------------------------------------------------------

**Next Action**: Start Phase 1 implementation (create
`progress_tracker.go`)
