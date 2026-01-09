---
title: "# Problem Statement"
updated: 2026-01-09
---

# # Problem Statement

**Current State**: Energy-aware backend selection code exists
(energy_estimation.go, backend_selector.go) but is **NOT connected** to
the actual orchestration flow.

**Gap**: - HTTP Energy Headers (`X-Energy-Budget`, `X-Energy-Priority`)
are not parsed - SelectionOptions struct is defined but not populated
from headers - selectWorkerTier() ignores energy budget entirely - Tier
selection uses only query complexity, not power constraints

**Impact**: Users cannot enforce energy constraints on inference
execution

------------------------------------------------------------------------

# # Solution: 5-Step Integration

# ## Step 1: Extend Protocol Buffers (API Interface)

**File**: `proto/fluxibri/orchestrator/grpc_api.proto`

**Change**: Add energy fields to QueryRequest

``` protobuf
message QueryRequest {
  // ... existing fields ...

  // Energy-aware execution hints (new)
  int64 energy_budget_mw_s = 7;      // Energy budget in mW·s (0 = no limit)
  string energy_mode = 8;             // "strict", "dynamic", or "advisory"
  int32 latency_sla_ms = 9;           // Maximum acceptable latency in milliseconds (0 = no SLA)
  string energy_priority = 10;         // "latency", "throughput", "efficiency", or "balanced"
  int32 energy_priority_weight = 11;   // Priority weighting (0-100)
}
```

**Why**: Allows clients to pass energy constraints through the gRPC API

**Regenerate**:
`protoc --go_out=. --go-grpc_out=. proto/fluxibri/orchestrator/grpc_api.proto`

------------------------------------------------------------------------

# ## Step 2: HTTP Header Parsing (API Server)

**File**: `cmd/api_server/main.go`

**Location**: In HTTP request handler, where `askReq` is created (\~line
420)

**Function to Add**: `parseEnergyHeaders()`

``` go
func parseEnergyHeaders(ctx *fasthttp.RequestCtx) (
    energyBudgetMWs float64,
    energyMode string,
    latencySLAMs int32,
    energyPriority string,
    energyPriorityWeight int32,
) {
    // Parse X-Energy-Budget header
    // Format: "50000; mode=dynamic; sla-ms=5000"
    budgetStr := strings.TrimSpace(string(ctx.Request.Header.Peek("X-Energy-Budget")))
    if budgetStr != "" {
        parts := strings.Split(budgetStr, ";")
        if budget, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64); err == nil {
            energyBudgetMWs = budget
        }
        // Parse parameters
        for _, part := range parts[1:] {
            kv := strings.Split(strings.TrimSpace(part), "=")
            if len(kv) == 2 {
                k, v := strings.TrimSpace(kv[0]), strings.TrimSpace(kv[1])
                switch k {
                case "mode":
                    energyMode = v  // strict, dynamic, advisory
                case "sla-ms":
                    if sla, err := strconv.ParseInt(v, 10, 32); err == nil {
                        latencySLAMs = int32(sla)
                    }
                }
            }
        }
    }

    // Parse X-Energy-Priority header
    // Format: "latency; weight=70"
    priorityStr := strings.TrimSpace(string(ctx.Request.Header.Peek("X-Energy-Priority")))
    if priorityStr != "" {
        parts := strings.Split(priorityStr, ";")
        energyPriority = strings.TrimSpace(parts[0])
        // Parse weight
        for _, part := range parts[1:] {
            kv := strings.Split(strings.TrimSpace(part), "=")
            if len(kv) == 2 && strings.TrimSpace(kv[0]) == "weight" {
                if weight, err := strconv.ParseInt(strings.TrimSpace(kv[1]), 10, 32); err == nil {
                    energyPriorityWeight = int32(weight)
                }
            }
        }
    }

    return energyBudgetMWs, energyMode, latencySLAMs, energyPriority, energyPriorityWeight
}
```

**Integration Point**:

``` go
// In HTTP handler, before creating askReq
energyBudgetMWs, energyMode, latencySLAMs, energyPriority, energyPriorityWeight :=
    parseEnergyHeaders(ctx)

askReq := &pb.QueryRequest{
    QueryText: prompt,
    TopK:      10,
    // Add energy fields
    EnergyBudgetMwS:      int64(energyBudgetMWs),
    EnergyMode:           energyMode,
    LatencySlaMs:         latencySLAMs,
    EnergyPriority:       energyPriority,
    EnergyPriorityWeight: energyPriorityWeight,
}
```

------------------------------------------------------------------------

# ## Step 3: Orchestrator Server Enhancement

**File**: `pkg/orchestrator/server.go`

**Location**: In `Ask()` method (gRPC handler, \~line 720)

**Change**: Extract energy fields from QueryRequest and pass to
selectWorkerTier

``` go
// In Ask() method, after queryComplexity analysis
func (s *Server) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    // ... existing code ...

    // Extract energy constraints from request
    selectionOptions := &backend_selector.SelectionOptions{
        EnergyBudgetMWs:      float64(req.GetEnergyBudgetMwS()),
        EnergyMode:           req.GetEnergyMode(),
        LatencySLAMs:         float64(req.GetLatencySlaMs()),
        EnergyPriority:       req.GetEnergyPriority(),
        EnergyPriorityWeight: int(req.GetEnergyPriorityWeight()),
    }

    // EXISTING: Complexity analysis
    queryComplexity := analyzeQueryComplexity(req.QueryText)

    // NEW: Energy-aware tier selection
    // If energy budget is specified, use energy-aware selection instead of pure complexity
    var workerTier string
    if req.GetEnergyBudgetMwS() > 0 {
        // Energy-constrained selection
        workerTier = selectWorkerTierWithEnergy(ctx, req.QueryText, queryComplexity, selectionOptions)
    } else {
        // Standard complexity-based selection
        workerTier = selectWorkerTier(req.QueryText, queryComplexity.IsComplex)
    }

    // ... rest of cascade execution ...
}
```

------------------------------------------------------------------------

# ## Step 4: Energy-Aware Tier Selection

**File**: `pkg/orchestrator/server.go` (new function)

**New Function**: `selectWorkerTierWithEnergy()`

``` go
func (s *Server) selectWorkerTierWithEnergy(
    ctx context.Context,
    query string,
    complexity *QueryComplexity,
    opts *backend_selector.SelectionOptions,
) string {
    logger := logging.Logger.With(
        zap.String("query", query[:min(50, len(query))]),
        zap.Float64("energy_budget_mw_s", opts.EnergyBudgetMWs),
        zap.String("energy_mode", opts.EnergyMode),
    )

    // Get available backends with their energy profiles
    backends := []backend_selector.Backend{
        s.backends["http-ollama-micro"],    // ~100 mW
        s.backends["http-ollama-small"],   // ~500 mW
        s.backends["http-ollama-big"],     // ~1000 mW
    }

    // Use backend selector to filter by energy
    selected, err := backend_selector.SelectBackend(ctx, backends, opts)
    if err != nil {
        logger.Warn("Energy-aware selection failed, falling back to complexity-based",
            zap.Error(err))
        return selectWorkerTier(query, complexity.IsComplex)
    }

    // Map backend name to tier
    tierMapping := map[string]string{
        "http-ollama-micro":    "micro",
        "http-ollama-small":   "small",
        "http-ollama-big":     "big",
    }

    tier := tierMapping[selected.Name]
    logger.Info("Energy-aware tier selected",
        zap.String("tier", tier),
        zap.String("backend", selected.Name),
        zap.Float64("estimated_energy_mw_s", selected.Metrics.EnergyPerTokenMW),
    )

    return tier
}
```

------------------------------------------------------------------------

# ## Step 5: Cascade Hints with Energy Context

**File**: `pkg/orchestrator/worker_cascade.go`

**Location**: In `executeWorkerCascade()` (\~line 75)

**Enhancement**: Pass energy constraints to cascade for escalation
control

``` go
func (s *Server) executeWorkerCascade(
    ctx context.Context,
    query string,
    initialTier string,
    cascadeHints *CascadeHints,
    energyOpts *SelectionOptions,  // NEW parameter
) (*CascadeResult, error) {
    // ... existing initialization ...

    // NEW: Energy-aware cascade configuration
    if energyOpts != nil && energyOpts.EnergyMode == "strict" {
        // In strict mode: don't escalate beyond initial tier
        // because it would exceed energy budget
        cascadeHints.ConfidenceCeiling = 0.99  // Prevent escalation
        cascadeHints.ConfidenceFloor = 0.0     // Accept any quality

        logging.Logger.Debug("Cascade in strict energy mode",
            zap.String("tier", initialTier),
            zap.Float64("ceiling", cascadeHints.ConfidenceCeiling),
        )
    }

    // ... rest of cascade logic ...
}
```

**Integration in Ask()**:

``` go
// Pass energy options to cascade
result, err := s.executeWorkerCascade(
    ctx,
    req.QueryText,
    workerTier,
    cascadeHints,
    selectionOptions,  // NEW
)
```

------------------------------------------------------------------------

# # Example: Request Flow with Energy

# ## HTTP Request

``` http
POST /v1/chat/completions HTTP/1.1
Host: localhost:8100
X-Energy-Budget: 50000; mode=dynamic; sla-ms=5000
X-Energy-Priority: latency; weight=70
Content-Type: application/json

{
    "messages": [{"role": "user", "content": "What is AI?"}],
    "model": "fluxibri"
}
```

# ## Step-by-Step Execution

**1. HTTP Handler (api_server/main.go)**

    Parse X-Energy-Budget header
      → energyBudgetMWs = 50000
      → energyMode = "dynamic"
      → latencySLAMs = 5000

    Parse X-Energy-Priority header
      → energyPriority = "latency"
      → energyPriorityWeight = 70

**2. Create gRPC Request**

``` go
askReq := &pb.QueryRequest{
    QueryText:        "What is AI?",
    EnergyBudgetMwS:  50000,
    EnergyMode:       "dynamic",
    LatencySlaMs:     5000,
    EnergyPriority:   "latency",
    EnergyPriorityWeight: 70,
}
```

**3. Orchestrator Ask() Method**

    Analyze query complexity
      → Simple (score 0.2)
      → isComplex = false

    Extract energy options from request
      → SelectionOptions with all energy fields populated

    Call selectWorkerTierWithEnergy()
      → Check backend candidate: micro (100 mW) → OK
      → Check backend candidate: small (500 mW) → OK
      → Check latency SLA: micro (4500 ms) → OK
      → Score by latency priority → micro wins (fastest)
      → Return tier = "micro"

**4. Cascade Execution**

    initialTier = "micro"
    energyMode = "dynamic"
      → ConfidenceCeiling = 0.99 (prevent escalation beyond budget)
      → ConfidenceFloor = 0.0 (accept any quality)

    Execute on micro worker (Ollama TinyLLM)
      → Get response
      → Measure confidence = 0.75
      → confidence (0.75) < threshold (0.99)?
        → YES, but energyMode="dynamic"
        → Energy budget allows escalation?
        → Check small tier energy: 50000 - 2000(micro) - 5000(small) = ???
        → If budget OK: escalate to small
        → If budget exceeded: return micro answer (best effort)

**5. Response**

``` json
{
    "answer_text": "...",
    "worker_tier": "micro",
    "escalated": false,
    "generation_time_ms": 4500,
    "total_tokens": 120
}
```

------------------------------------------------------------------------

# # Testing Strategy

# ## Unit Tests to Add

**File**: `pkg/orchestrator/server_test.go`

``` go
// Test 1: Energy-aware tier selection
func TestSelectWorkerTierWithEnergy_StrictMode(t *testing.T) {
    opts := &SelectionOptions{
        EnergyBudgetMWs: 5000,
        EnergyMode:      "strict",
    }
    // Assert: tier respects budget
    // Assert: no escalation happens
}

// Test 2: Dynamic mode fallback
func TestSelectWorkerTierWithEnergy_DynamicMode(t *testing.T) {
    opts := &SelectionOptions{
        EnergyBudgetMWs: 2000,
        EnergyMode:      "dynamic",
    }
    // Assert: tier selected is most efficient
    // Assert: fallback available if budget exceeded
}

// Test 3: HTTP header parsing
func TestParseEnergyHeaders(t *testing.T) {
    // Assert: X-Energy-Budget parsed correctly
    // Assert: X-Energy-Priority parsed correctly
    // Assert: default values applied if headers missing
}

// Test 4: E2E with energy constraints
func TestAsk_WithEnergyBudget(t *testing.T) {
    // Assert: Ask() respects energy budget
    // Assert: SelectionOptions populated from QueryRequest
    // Assert: selectWorkerTierWithEnergy() called when budget > 0
}
```

# ## Integration Tests

**File**: `tests/integration/energy_aware_orchestration_test.go`

``` go
// Test with actual HTTP requests
func TestEnergyAwareOrchestration_HTTPRequest(t *testing.T) {
    // 1. Send request with X-Energy-Budget header
    // 2. Verify tier selection respects budget
    // 3. Verify cascade doesn't exceed budget
}

// Test cascade with energy constraints
func TestEnergyAwareOrchestration_CascadeWithStrictMode(t *testing.T) {
    // 1. Set strict energy mode
    // 2. Trigger cascade (low confidence)
    // 3. Verify escalation blocked (return best attempt)
}
```

------------------------------------------------------------------------

# # Verification Checklist

-   [ ] Proto file updated (QueryRequest fields added)
-   [ ] API Server parsing HTTP Energy Headers
-   [ ] Energy headers passed to QueryRequest
-   [ ] selectWorkerTierWithEnergy() implemented
-   [ ] Cascade respects energy constraints
-   [ ] Unit tests passing
-   [ ] Integration tests passing
-   [ ] Prometheus metrics updated
-   [ ] Documentation updated
-   [ ] Example curl commands added

------------------------------------------------------------------------

# # Next Phase: Advanced Features

# ## Future Enhancements

1.  **ML-Based Energy Prediction**
    - Replace heuristics with trained energy model
    - Use query embeddings + historical data
2.  **Carbon-Aware Scheduling**
    - Route queries to greenest backends
    - Respect grid carbon intensity
3.  **Latent Steering with Energy**
    - Combine steering vectors with energy guidance
    - Prioritize efficient reasoning paths
4.  **Multi-Backend Load Balancing**
    - Distribute queries across multiple backends
    - Maximize throughput within energy envelope

------------------------------------------------------------------------

# # Reference: Current Code State

# ## What Exists ✅

-   energy_estimation.go (400 lines)
-   backend_selector.go extended (809 lines)
-   energy_selection_test.go (600 lines)
-   ORCHESTRATOR_CONTROL_FLOW.md (detailed architecture)

# ## What's Missing ❌

-   HTTP header parsing
-   Proto file extension
-   Orchestrator integration
-   Cascade energy awareness
-   Integration tests

# ## Implementation Time Estimate

-   Step 1 (Proto): 30 min
-   Step 2 (HTTP parsing): 1 hour
-   Step 3-4 (Orchestrator): 2 hours
-   Step 5 (Cascade): 1 hour
-   Testing & validation: 2 hours
-   **Total: \~6.5 hours**
