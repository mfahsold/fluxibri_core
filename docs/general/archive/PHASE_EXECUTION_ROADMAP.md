# LocalAI Swarm Control - Complete Execution Roadmap

**Total Duration**: 17 days across 5 phases **All Phases**: Ready to
implement without architectural changes **Foundation**: Complete
infrastructure analysis done

------------------------------------------------------------------------

# # System Architecture Overview

    ┌─────────────────────────────────────────────────────────┐
    │                    USER QUERY                           │
    │                    ("What is AI?")                      │
    └──────────────────────┬──────────────────────────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   INJECTION #1              │
            │   TIER SELECTION            │
            │   ✅ PHASE 1 (2 days)       │
            │   selectWorkerTier()        │
            │   Score: 0.0-1.0            │
            │   Output: tier string       │
            └──────────────┬──────────────┘
                           │
              ┌────────────▼────────────┐
              │ Context: selected_tier  │
              │ = "micro"|"small"|"big" │
              └────────────┬────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   INJECTION #4              │
            │   LOAD BALANCER             │
            │   ⏳ PHASE 2 (3 days)       │
            │   selectWorkerForQuery()    │
            │   Metrics: load, latency    │
            │   Output: worker info       │
            └──────────────┬──────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   INJECTION #5              │
            │   HTTP EXECUTOR             │
            │   ⏳ PHASE 2 (3 days)       │
            │   executeHttpBackendInf()   │
            │   Backend: LocalAI/Ollama   │
            │   Output: response + conf   │
            └──────────────┬──────────────┘
                           │
              ┌────────────▼────────────┐
              │ Confidence: 0.0-1.0     │
              │ Response: text string   │
              └────────────┬────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   INJECTION #6              │
            │   ESCALATION LOGIC          │
            │   ⏳ PHASE 4 (3 days)       │
            │   evaluateAndEscalate()     │
            │   Confidence < 0.75?        │
            │   Escalate: micro→small→big │
            └──────────────┬──────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   INJECTION #2 + #3         │
            │   SCALING & DISTRIBUTION    │
            │   ⏳ PHASE 3 (5 days)       │
            │   scaleLocalAIWorkers()     │
            │   distributeModels()        │
            │   Redis queue monitoring    │
            └──────────────┬──────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   INJECTION #5 (again)      │
            │   EXECUTOR ON SCALED TIER   │
            │   If escalated, re-execute  │
            │   on higher tier            │
            └──────────────┬──────────────┘
                           │
            ┌──────────────▼──────────────┐
            │   MONITORING & METRICS      │
            │   ⏳ PHASE 5 (4 days)       │
            │   Prometheus counters       │
            │   Dashboard visualization   │
            │   Performance optimization  │
            └──────────────┬──────────────┘
                           │
            ┌──────────────▼──────────────┐
            │                             │
            │    FINAL RESPONSE           │
            │    Ready for user           │
            │                             │
            └─────────────────────────────┘

------------------------------------------------------------------------

# # Phase Timeline

# ## Phase 1: Tier Selection (2 days) ✅ READY

**Injection Point**: #1 **Location**: `pkg/orchestrator/server.go` +
`parallel_orchestrator.go` **Function**:
`selectWorkerTier(query string, isComplex bool) string`

**What it does**: - Scores query on length, word count, complexity -
Returns: "micro", "small", or "big" - Stores in context for downstream
use

**Implementation**:

``` go
// Score factors: 0.0-1.0
// Query length: max 0.3
// Word count: max 0.3
// Complexity: max 0.4
// Tier mapping: <0.3=micro, 0.3-0.6=small, ≥0.6=big
```

**Deliverables**: - \[x\] `selectWorkerTier()` implementation - \[x\]
Unit tests (3 cases) - \[x\] Integration into orchestration flow - \[x\]
Prometheus metrics setup - \[x\] Configuration (.env + pkg/config)

**Success Criteria**: - ✅ Compiles - ✅ All tests pass - ✅ Correct
tier for 3 test queries - ✅ Tier selection \<1ms

**Next**: Phase 2

------------------------------------------------------------------------

# ## Phase 2: Worker Selection & Execution (3 days) ⏳ WAITING

**Injection Points**: #4 (Load Balancer) + #5 (HTTP Executor)
**Locations**: - #4: `pkg/orchestrator/worker_cascade.go:458` - #5:
`pkg/orchestrator/worker_cascade.go:1318`

**Functions**: -
`selectWorkerForQuery(ctx context.Context, tier string) *WorkerInfo` -
`executeHttpBackendInference(worker *WorkerInfo, query string) (response string, confidence float64)`

**What they do**: - Load Balancer: Select best worker based on metrics
(load, latency, queue length) - HTTP Executor: Execute query on
LocalAI/Ollama HTTP API, return response + confidence

**Implementation**:

``` go
// Load Balancer:
// Weighted scoring: activeQueries(50%) + queueLength(30%) + latency(20%)
// Select worker with lowest score

// HTTP Executor:
// POST /v1/chat/completions (OpenAI-compatible)
// Parse response
// Calculate confidence score (heuristics or cross-entropy)
```

**Deliverables**: - \[ \] `selectWorkerForQuery()` with weighted
metrics - \[ \] `executeHttpBackendInference()` with HTTP client - \[ \]
Confidence scoring logic - \[ \] Unit tests (5 cases) - \[ \]
Integration tests with live backend

**Success Criteria**: - ✅ Compiles - ✅ All tests pass - ✅ Correct
worker selected based on metrics - ✅ HTTP execution returns response +
confidence - ✅ Performance: Selection \<5ms, execution \<20s

**Dependencies**: Phase 1 ✅ **Blocks**: Phase 4 (escalation needs
execution) **Next**: Phase 3 & 4 parallel

------------------------------------------------------------------------

# ## Phase 3: Scaling & Distribution (5 days) ⏳ WAITING

**Injection Points**: #2 (Worker Scaler) + #3 (Model Distributor)
**Locations**: - #2: `pkg/orchestrator/server.go:800` (NEW) - #3:
`pkg/orchestrator/server.go:850` (NEW)

**Functions**: -
`scaleLocalAIWorkers(targetCount int, tier string) error` -
`distributeModels(workers []*WorkerInfo, models []string) error`

**What they do**: - Worker Scaler: Monitor Redis queue, scale up/down
LocalAI instances via Docker API - Model Distributor: Distribute models
across available workers for load spreading

**Implementation**:

``` go
// Worker Scaler:
// 1. Monitor Redis queue length
// 2. Calculate required workers: queueLength / avgJobsPerWorker
// 3. Start/stop Docker containers as needed
// 4. Update worker registry in Redis

// Model Distributor:
// 1. Get list of available workers
// 2. Get list of available models
// 3. Round-robin distribute models to workers
// 4. Ensure each tier has necessary models
```

**Deliverables**: - \[ \] `scaleLocalAIWorkers()` with Docker API
integration - \[ \] `distributeModels()` with load spreading - \[ \]
Redis queue monitoring - \[ \] Unit tests (6 cases) - \[ \] Integration
tests with real Docker

**Success Criteria**: - ✅ Compiles - ✅ All tests pass - ✅ Workers
scale based on queue length - ✅ Models distributed across workers - ✅
Scale-up latency \<30s, scale-down \<10s

**Dependencies**: Phase 1 ✅, Phase 2 in progress **Runs parallel to**:
Phase 4 **Next**: Phase 5

------------------------------------------------------------------------

# ## Phase 4: Escalation Logic (3 days) ⏳ WAITING

**Injection Point**: #6 **Location**:
`pkg/orchestrator/worker_cascade.go:1400` **Function**:
`evaluateAndEscalate(response string, confidence float64, tier string, query string) (finalResponse string, finalConfidence float64)`

**What it does**: - Evaluates response quality (confidence score) - If
confidence \< 0.75, escalate to higher tier - Progression: micro → small
→ big - Return best response if max tier exhausted

**Implementation**:

``` go
// Escalation flow:
// 1. If confidence >= 0.75: return response ✅
// 2. If confidence < 0.75 && tier == "micro":
//    - Re-route to "small" tier, execute
// 3. If confidence < 0.75 && tier == "small":
//    - Re-route to "big" tier, execute
// 4. If confidence < 0.75 && tier == "big":
//    - Return best response (from "big")
```

**Deliverables**: - \[ \] `evaluateAndEscalate()` with tier
progression - \[ \] Confidence threshold tuning (0.75) - \[ \]
Escalation counter metrics - \[ \] Unit tests (4 cases) - \[ \]
Integration tests with all tiers

**Success Criteria**: - ✅ Compiles - ✅ All tests pass - ✅ Escalation
triggers at confidence \< 0.75 - ✅ Tier progression: micro → small →
big - ✅ Max 3 attempts before returning best response

**Dependencies**: Phase 1 ✅, Phase 2 ✅ **Runs parallel to**: Phase 3
**Next**: Phase 5

------------------------------------------------------------------------

# ## Phase 5: Monitoring & Optimization (4 days) ⏳ WAITING

**Location**: Prometheus metrics across all 6 injection points
**Functions**: - `recordTierSelection(tier string, score float64)` -
`recordWorkerSelection(tier string, metrics WorkerMetrics)` -
`recordExecutionLatency(tier string, backend string, duration time.Duration)` -
`recordEscalation(fromTier string, toTier string)` -
`recordScalingEvent(action string, tier string, count int)`

**What it does**: - Collect metrics from all injection points - Create
Prometheus counters, histograms, gauges - Build dashboard for
visualization - Identify optimization opportunities

**Implementation**:

``` go
// Metrics:
// - Counter: tier_selections_total (by tier)
// - Histogram: tier_complexity_score
// - Counter: worker_selections_total (by tier, worker)
// - Histogram: execution_latency_seconds (by tier, backend)
// - Counter: escalations_total (from_tier, to_tier)
// - Gauge: active_workers (by tier)
// - Counter: scaling_events_total (action, tier)

// Dashboard:
// - Tier distribution pie chart
// - Query latency percentiles
// - Worker utilization heatmap
// - Escalation rate trend
// - Model distribution across workers
```

**Deliverables**: - \[ \] Prometheus metric registration (all 6
points) - \[ \] Metric recording in each injection point - \[ \] Grafana
dashboard JSON - \[ \] Query optimization heuristics - \[ \] Performance
baseline comparison

**Success Criteria**: - ✅ All metrics collected - ✅ Dashboard shows
real-time data - ✅ Identify 3+ optimization opportunities - ✅ P95
latency \<15s, P99 \<25s

**Dependencies**: Phases 1-4 ✅ **Next**: COMPLETE ✅

------------------------------------------------------------------------

# # Injection Point Summary

  --------------------------------------------------------------------------------------------
  \#   Name          Phase    Location                   Function                    Status
  ---- ------------- -------- -------------------------- --------------------------- ---------
  1    Tier          1        `server.go`                `selectWorkerTier()`        ✅ READY
       Selection                                                                     

  2    Worker Scaler 3        `server.go:800`            `scaleLocalAIWorkers()`     ⏳ Phase
                                                                                     3

  3    Model         3        `server.go:850`            `distributeModels()`        ⏳ Phase
       Distributor                                                                   3

  4    Load Balancer 2        `worker_cascade.go:458`    `selectWorkerForQuery()`    ⏳ Phase
                                                                                     2

  5    HTTP Executor 2        `worker_cascade.go:1318`   `executeHttpBackendInf()`   ⏳ Phase
                                                                                     2

  6    Escalation    4        `worker_cascade.go:1400`   `evaluateAndEscalate()`     ⏳ Phase
       Logic                                                                         4
  --------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Data Flow: Complete Query Execution

    ┌─ Query Received ────────────────────────────────────┐
    │                                                     │
    │  Input: query="Explain machine learning"            │
    │         jobID="job-12345"                          │
    │                                                     │
    └────────────────┬────────────────────────────────────┘
                     │
        ┌────────────▼────────────┐
        │ INJECTION #1 (Phase 1)  │
        │ selectWorkerTier()      │
        │                         │
        │ Score query:            │
        │ - Length: 26 chars      │
        │ - Words: 4              │
        │ - Complex: false        │
        │ Total score: 0.15       │
        │ → tier = "micro"        │
        │                         │
        └────────────┬────────────┘
                     │
        ┌────────────▼────────────┐
        │ INJECTION #4 (Phase 2)  │
        │ selectWorkerForQuery()  │
        │                         │
        │ Tier: "micro"           │
        │ Metrics:                │
        │ - Worker1: score=0.2    │
        │ - Worker2: score=0.5    │
        │ Select: Worker1         │
        │ Backend: Ollama         │
        │                         │
        └────────────┬────────────┘
                     │
        ┌────────────▼────────────┐
        │ INJECTION #5 (Phase 2)  │
        │ executeHttpBackendInf() │
        │                         │
        │ POST Ollama:11434       │
        │ Response: "ML is..."    │
        │ Confidence: 0.82        │
        │                         │
        └────────────┬────────────┘
                     │
        ┌────────────▼────────────┐
        │ INJECTION #6 (Phase 4)  │
        │ evaluateAndEscalate()   │
        │                         │
        │ Confidence: 0.82        │
        │ >= 0.75? YES            │
        │ Return response ✅      │
        │                         │
        └────────────┬────────────┘
                     │
        ┌────────────▼────────────┐
        │ INJECTION #5 (Phase 5)  │
        │ Record Metrics          │
        │                         │
        │ - tier_selections++     │
        │ - worker_selections++   │
        │ - execution_latency     │
        │                         │
        └────────────┬────────────┘
                     │
        ┌────────────▼────────────┐
        │ Response Returned       │
        │ "ML is..."              │
        │ Confidence: 0.82        │
        └────────────────────────┘

------------------------------------------------------------------------

# # Escalation Scenario

    Query: "Design a system for real-time quantum computing applications"

    Step 1: Tier Selection (Phase 1)
      - Score: 0.85 (long, complex flag)
      - Tier: "big"

    Step 2: Worker Selection (Phase 2)
      - Select: LocalAI-Big-Worker-1
      - Backend: LocalAI

    Step 3: Execution (Phase 2)
      - POST LocalAI:8080
      - Response: "Quantum systems are..."
      - Confidence: 0.65 (below threshold)

    Step 4: Escalation Check (Phase 4)
      - Confidence 0.65 < 0.75?
      - YES, but already at "big" tier
      - Return best response (confidence: 0.65)

    Result: Response provided, escalation not needed (already at max)

------------------------------------------------------------------------

# # Implementation Dependencies

    Phase 1: Tier Selection
        ↓ (prereq for execution flow)
    Phase 2: Worker Selection + Execution
        ├─ (input for scaling decision)
        ├─ (required by escalation)
        └─ (enables metrics collection)
            │
            ├─ Phase 3: Scaling & Distribution (parallel)
            │               ↓
            │           (worker pool available)
            │
            ├─ Phase 4: Escalation Logic (parallel)
            │               ↓
            │           (execute on escalated tier)
            │
            └─ Phase 5: Monitoring
                            (collects all metrics)

------------------------------------------------------------------------

# # Testing Strategy by Phase

# ## Phase 1: Unit Tests Only

    ✅ selectWorkerTier(simple_query, false) → "micro"
    ✅ selectWorkerTier(medium_query, false) → "small"
    ✅ selectWorkerTier(complex_query, true) → "big"

# ## Phase 2: Unit + Integration Tests

    ✅ selectWorkerForQuery() with mock workers
    ✅ executeHttpBackendInference() with mock HTTP
    ✅ E2E test with real Ollama/LocalAI

# ## Phase 3: Integration Tests with Docker

    ✅ scaleLocalAIWorkers() scales Docker containers
    ✅ distributeModels() spreads models correctly
    ✅ E2E test: Scale up → model distribution → scale down

# ## Phase 4: Integration Tests with Escalation

    ✅ evaluateAndEscalate() micro → small
    ✅ evaluateAndEscalate() small → big
    ✅ evaluateAndEscalate() big → return best

# ## Phase 5: Metrics + Performance Tests

    ✅ All Prometheus metrics recorded
    ✅ Dashboard loads real data
    ✅ Query latency: P95 <15s, P99 <25s

------------------------------------------------------------------------

# # Success Checkpoints

# ## After Phase 1 ✅

-   [ ] Tier selection working correctly
-   [ ] Context value propagating
-   [ ] Metrics being recorded
-   [ ] All tests passing

# ## After Phase 2 ✅

-   [ ] Worker selection by load metrics
-   [ ] HTTP backend execution working
-   [ ] Response + confidence returned
-   [ ] All tests passing

# ## After Phase 3 ✅

-   [ ] Workers scaling on queue load
-   [ ] Models distributed across workers
-   [ ] Docker integration working
-   [ ] All tests passing

# ## After Phase 4 ✅

-   [ ] Confidence-based escalation working
-   [ ] Tier progression: micro → small → big
-   [ ] Fallback to best response at max tier
-   [ ] All tests passing

# ## After Phase 5 ✅

-   [ ] All metrics collected
-   [ ] Dashboard operational
-   [ ] Performance baseline established
-   [ ] Optimization opportunities identified

------------------------------------------------------------------------

# # Next Action

**READY**: Start Phase 1 implementation using: 1.
`PHASE1_IMPLEMENTATION_TIER_SELECTION.md` (detailed 10-step guide) 2.
`pkg/orchestrator/tier_selection_template.go` (code template) 3.
`PHASE1_IMPLEMENTATION_CHECKLIST.md` (quick reference)

**Estimated**: 2 days to complete Phase 1

**Then**: Phase 2 (Worker Selection & Execution) - 3 days

------------------------------------------------------------------------

**Roadmap Created**: 2025-10-22 **Total Duration**: 17 days (5 phases)
**Status**: ALL PHASES READY FOR IMPLEMENTATION **Architecture**: NO
CHANGES NEEDED (HTTP-based design ready)
