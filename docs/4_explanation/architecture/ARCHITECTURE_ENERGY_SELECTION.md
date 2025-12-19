---
title: "ARCHITECTURE ENERGY SELECTION"
summary: "ARCHITECTURE ENERGY SELECTION documentation for Fluxibri."
updated: 2025-12-19
---

# # Overview

Fluxibri implements energy-aware backend selection using a **three-layer
estimation model**:

1.  **Query Complexity Analysis** → Predicted output tokens
2.  **Energy Estimation** → Expected power consumption (mW·s)
3.  **Backend Ranking** → Optimal selection based on priority

This document describes the complete architecture for Energy Header
support (see `docs/2_how-to/guides/Energy_API_Headers.md` for HTTP
specification).

------------------------------------------------------------------------

# # Architecture Layers

# ## Layer 1: Query Complexity Classification

**Purpose**: Predict approximate output token count based on query
characteristics.

**Source**:
`pkg/orchestrator/query_complexity.go:evaluateQueryComplexity()`

**Complexity Tiers** (aligned with FrugalGPT cascade research):

  ------------------------------------------------------------------------------
  Tier          Token Range          Use Case         Output Estimate
  ------------- -------------------- ---------------- --------------------------
  **Simple**    \< 100               FAQ, factual     30-80 tokens
                                     lookup, single   
                                     fact             

  **Medium**    100-500              Summarization,   100-200 tokens
                                     analysis, RAG    

  **Complex**   500+                 Generation,      200-500+ tokens
                                     multi-step       
                                     reasoning        
  ------------------------------------------------------------------------------

**Example Classification**:

    "What is AI?"
    → Pattern match: "What is <word>?" (simple FAQ pattern)
    → Complexity = Simple
    → Output estimate: 50 tokens

**Modifiers** (adjust base estimate):

  Modifier            Adjustment   Reasoning
  ------------------- ------------ -----------------------------
  RAG enabled         +30%         Adds reasoning over context
  Structured output   +10%         JSON formatting overhead
  Voice mode          -30%         Speech synthesis limits

------------------------------------------------------------------------

# ## Layer 2: Energy Estimation

**Purpose**: Predict energy consumption for a given query + backend
combination.

**Source**: `pkg/orchestrator/energy_estimation.go`

**Formula**:

    energy (mW·s) = tokens_out × backend.EnergyPerTokenMW

**Breakdown Example** (llama-cpu, 200 input tokens, 100 output tokens):

    Tokenization:     100 tokens × 0.4 ms/token = 40 ms
    Embedding:        100 tokens × 1.0 ms/token = 100 ms
    Generation:       100 tokens ÷ 50 tok/s × 1000 = 2000 ms
    Postprocessing:   30 ms
    ─────────────────────────────────────────────────
    Estimated latency: ~2170 ms

    Energy = 100 output tokens × 2.0 mW/token = 200 mW·s

**Struct: `EstimatedEnergyMetrics`**

``` go
type EstimatedEnergyMetrics struct {
    TokensOutEstimate    int       // Predicted output tokens
    LatencyEstimateMS    float64   // Round-trip latency (ms)
    EnergyEstimateMWs    float64   // Total energy (mW·s)
    TokensPerSecEstimate float64   // Throughput (tokens/sec)
    EfficiencyEstimate   float64   // Energy efficiency (tokens/mW)
}
```

------------------------------------------------------------------------

# ## Layer 3: Multi-Criteria Backend Ranking

**Purpose**: Select optimal backend based on energy constraints and
priorities.

**Selection Pipeline** (6-phase):

    Phase 1: Hard Constraints (air-gap, hardware)
        ↓ candidates
    Phase 2: Selection Rules (voice mode, structured output, complexity routing)
        ↓ candidates
    Phase 3: Feature Matching (required capabilities)
        ↓ candidates
    Phase 4: Energy Budget Filtering (validate against X-Energy-Budget)
        ↓ candidates
    Phase 5: Latency SLA Enforcement (validate against X-Energy-Budget sla-ms)
        ↓ candidates
    Phase 6: Score & Rank (weighted scoring by X-Energy-Priority)
        ↓ backend
    Final: Selected Backend

**Source**: `pkg/orchestrator/backend_selector.go:SelectBackend()`

------------------------------------------------------------------------

# # Energy Header Integration

# ## Request Headers → Selection Options

When orchestrator receives HTTP request with Energy Headers:

``` http
POST /v1/completions HTTP/1.1
X-Energy-Budget: 50000; mode=dynamic; sla-ms=5000
X-Energy-Priority: latency; weight=70
X-Energy-Telemetry-Opt: both
```

↓ **Parse into SelectionOptions**:

``` go
SelectionOptions{
    EnergyBudgetMWs:      50000,
    EnergyMode:           EnergyModeDynamic,
    LatencySLAMs:         5000,
    EnergyPriority:       PriorityLatency,
    EnergyPriorityWeight: 70,
}
```

# ## Energy Budget Modes

# ### Mode: Strict

**Behavior**: Reject (503 Service Unavailable) if budget exceeded.

**Use Case**: Hard power limits (battery-powered devices, SLA
enforcement).

**Implementation**:

``` go
if estimated > budget {
    return 503 "insufficient energy budget"
}
```

# ### Mode: Dynamic

**Behavior**: If primary backend exceeds budget, fall back to most
efficient alternative.

**Use Case**: Interactive queries with flexible backend selection.

**Implementation**:

``` go
candidates = filterByEnergyBudget(candidates, budget, strict=false)
if len(candidates) == 0 {
    // Return most efficient
    candidates = [most_efficient_backend]
}
```

# ### Mode: Advisory

**Behavior**: Allow overrun, log warning.

**Use Case**: Monitoring, best-effort queries.

**Implementation**:

``` go
// No filtering, return all candidates
// Log warning if estimated > budget
```

------------------------------------------------------------------------

# # Scoring Algorithm

# ## Energy Priority Weights

When multiple backends satisfy constraints, rank by
**X-Energy-Priority**:

# ### Priority: Latency

**Goal**: Minimize response time.

**Score**: `1.0 - (latency_ms / max_latency_ms)`

**Example**: - Backend A: 200ms latency - Backend B: 500ms latency -
Max: 1000ms - Score A: 1.0 - (200/1000) = 0.8 - Score B: 1.0 -
(500/1000) = 0.5 - **→ Select Backend A** (lower latency)

# ### Priority: Efficiency

**Goal**: Maximize tokens per milliwatt.

**Score**: `efficiency / max_efficiency`

**Example**: - Backend A: 20 tokens/mW - Backend B: 5 tokens/mW - Max:
50 tokens/mW - Score A: 20/50 = 0.4 - Score B: 5/50 = 0.1 - **→ Select
Backend A** (more efficient)

# ### Priority: Throughput

**Goal**: Maximize tokens/sec.

**Score**: `tokens_per_sec / max_tokens_per_sec`

**Example**: - Backend A: 100 tokens/sec - Backend B: 50 tokens/sec -
Max: 500 tokens/sec - Score A: 100/500 = 0.2 - Score B: 50/500 = 0.1 -
**→ Select Backend A** (higher throughput)

# ### Priority: Balanced

**Goal**: Split energy and latency equally (50/50).

**Score**: `0.5 × efficiency_score + 0.5 × latency_score`

# ## Weight Modulation (0-100)

The `weight` parameter modulates how strictly the priority is enforced:

-   **weight=0**: Energy (efficiency) absolute priority, ignore latency
-   **weight=50**: Balanced (default)
-   **weight=100**: Ignore energy if 50%+ latency improvement available

**Formula**:

    final_score = base_score × (1.0 + (weight / 100.0))

**Example**: - Efficiency score: 0.8 - Weight: 100 (maximize latency
benefit) - Final: 0.8 × 2.0 = 1.6 (double-weighted)

------------------------------------------------------------------------

# # Implementation Examples

# ## Example 1: Mobile Client (Battery-Constrained)

**Request**:

    X-Energy-Budget: 10000; mode=strict
    X-Energy-Priority: efficiency; weight=100

**Selection Flow**: 1. Filter all backends 2. Validate against 10 kW·s
budget (strict) 3. If none fit → return 503 "insufficient energy budget"
4. If multiple fit → rank by efficiency (maximize tokens/mW) 5. Select
most efficient

**Expected**: TinyLLM or micro backend selected (lowest power
consumption).

# ## Example 2: API Gateway (Throughput-Focused)

**Request**:

    X-Energy-Budget: 100000; mode=dynamic
    X-Energy-Priority: balanced; weight=50

**Selection Flow**: 1. Filter all backends 2. Validate against 100 kW·s
budget (dynamic fallback allowed) 3. If none fit exactly → fall back to
most efficient 4. Rank remaining by balanced score (50% efficiency + 50%
latency) 5. Select highest score

**Expected**: Depends on available backends; likely mid-tier GPU for
balanced throughput/efficiency.

# ## Example 3: Research (Full Debug)

**Request** (no Energy Headers):

    (Uses defaults from config)

**Selection Flow**: 1. Filter constraints 2. Apply complexity-based
routing 3. No energy filtering (unlimited budget) 4. No energy priority
weighting 5. Select by priority + complexity

**Expected**: Full model selected based on complexity tier.

------------------------------------------------------------------------

# # Fallback Strategy

# ## No Backends Match Constraints

**Error**: `ErrNoBackendsMatchConstraints` **Message**: Lists air-gap
and hardware requirements **Recovery**: Client should: - Request without
specific hardware constraint - Use fallback backend chain - Retry with
different parameters

# ## No Backends Match Energy Budget (Strict Mode)

**Error**: `503 Service Unavailable` **Header**:
`X-Energy-Status: insufficient-budget` **Message**: Includes estimated
minimum energy needed **Recovery**: Client should: - Switch to
`mode=dynamic` for fallback - Increase `X-Energy-Budget` - Request
shorter output (`max_tokens`)

# ## All Backends Exceed Latency SLA

**Behavior**: Return fastest available (graceful degradation)
**Header**: `X-Energy-Status: sla-missed` **Message**: Actual latency
provided **Recovery**: Client should: - Increase `sla-ms` - Reduce
complexity (shorter output) - Disable RAG if enabled

------------------------------------------------------------------------

# # Monitoring & Observability

# ## Prometheus Metrics

# Total energy consumed per backend
    energy_used_mw_s_bucket{backend="llama_cpu",le="10000"} 150
    energy_used_mw_s_bucket{backend="llama_cpu",le="50000"} 890

# Budget compliance rate
    energy_budget_honored{mode="strict"} 0.98
    energy_budget_honored{mode="dynamic"} 0.99
    energy_budget_honored{mode="advisory"} 1.0

# Backend efficiency
    backend_efficiency_tokens_per_mw{backend="llama_gpu"} 3.5
    backend_efficiency_tokens_per_mw{backend="llama_cpu"} 1.2

# Selection counts
    energy_priority_selections{priority="latency"} 1250
    energy_priority_selections{priority="efficiency"} 450
    energy_priority_selections{priority="balanced"} 890

# ## Debug Logging

When `LOG_LEVEL=debug`:

    DEBUG: energy: scoreAndRankWithEnergy: candidates=3 priority=latency weight=70
    DEBUG: energy: llama_cpu: energy_score=2.10 base=5 latency_ms=1000.0 tokens_out=150 mw_s=300.0 efficiency=0.5
    DEBUG: energy: llama_gpu: energy_score=5.40 base=8 latency_ms=250.0 tokens_out=150 mw_s=150.0 efficiency=1.0
    INFO: energy: selected backend=llama_gpu score=14.40 energy=150.0 mw·s efficiency=1.0

------------------------------------------------------------------------

# # Testing Strategy

# ## Unit Tests

File: `pkg/orchestrator/energy_selection_test.go`

**Coverage**:

1.  **Energy Estimation**
    - Simple/Medium/Complex complexity → token output
    - Modifiers (RAG, structured output, voice mode)
    - Latency prediction accuracy (±20%)
2.  **Budget Validation**
    - Within budget (strict/dynamic/advisory)
    - Exceeds budget (mode-specific behavior)
    - Edge cases (zero budget, negative)
3.  **Priority Scoring**
    - Each priority produces consistent ordering
    - Weight modulation (0, 50, 100)
    - Score normalization
4.  **Filtering**
    - Efficiency-based sorting
    - Fallback selection (most efficient)
    - Mode-specific filtering
5.  **Integration**
    - E2E selection with multiple constraints
    - Error handling (no candidates)
    - Logging output

# ## Performance Benchmarks

Target (from PRD): - Selection latency: \< 5ms - Estimation accuracy:
±25% vs actual

Tracked via:

``` go
perf := testutil.NewPerformanceTracker(t)
defer perf.Report() // Logs P50/P95/P99 latencies
```

------------------------------------------------------------------------

# # Future Enhancements

# ## Phase 2: ML-Based Complexity Estimation

**Goal**: Replace heuristics with learned complexity model.

**Implementation**: - Train embedding-based complexity classifier - Use
prompt embeddings (input) → complexity score (0.0-1.0) - Retrain monthly
on production logs

# ## Phase 3: Carbon Footprint Tracking

**Goal**: Add X-Energy-Carbon response header.

**Implementation**: - Integrate grid carbon API (watttime.org) -
Attribute carbon to backend + region - Support carbon-aware routing
(prefer low-carbon backends)

# ## Phase 4: Dynamic Telemetry Weights

**Goal**: Learn optimal priority weights from production data.

**Implementation**: - Log actual energy vs estimated - Feedback loop:
adjust weights based on error - Per-user/per-query customization

------------------------------------------------------------------------

# # References

**Related Documentation**: -
`docs/2_how-to/guides/Energy_API_Headers.md` - HTTP specification -
`../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md` - Backend
architecture - `pkg/orchestrator/backend_selector.go` - Implementation -
`pkg/orchestrator/energy_estimation.go` - Estimation formulas

**Research**: - FrugalGPT (arXiv:2305.05176) - Cascade routing for cost
efficiency - Green Computing (Wikipedia) - Energy metrics and efficiency
strategies - RFC 7231 - HTTP semantics and header conventions

**Configuration**: - `deploy/config/backends.yaml.example` - Backend
definitions with energy metrics

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: "Insufficient Energy Budget" (Strict Mode)

**Symptoms**: Frequent 503 responses with
`X-Energy-Status: insufficient-budget`

**Root Causes**: 1. Budget too tight (estimate mismatch) 2. Backend
configuration outdated (energy per token) 3. Query complexity
misclassified

**Solutions**: - Increase `X-Energy-Budget` by 20% - Switch to
`mode=dynamic` for fallback - Check `X-Energy-Hint-Next` for more
efficient backend - Review debug logs: `LOG_LEVEL=debug`

# ## Issue: "SLA Missed" (Latency Constraint)

**Symptoms**: Queries consistently exceed `sla-ms`

**Root Causes**: 1. SLA too tight for query complexity 2. Backend under
load 3. System overhead not accounted for (+10% buffer)

**Solutions**: - Increase `sla-ms` by estimated latency - Reduce output
tokens - Use `X-Energy-Priority: efficiency` to select faster backend -
Check Prometheus metrics for system state

# ## Issue: Backend Selection Inconsistent

**Symptoms**: Same query routes to different backends

**Root Causes**: 1. Multiple backends with identical scores 2. Weight
rounding differences 3. Floating-point precision

**Solutions**: - Increase priority weight (0→100) for stronger
preference - Adjust backend priority in `backends.yaml` - Check logs for
tie-breaking logic - Add `X-Energy-Priority: efficiency` for
deterministic selection
