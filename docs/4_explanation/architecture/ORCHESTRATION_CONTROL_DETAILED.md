---
title: "# The Core Question"
updated: 2026-01-09
---

# # The Core Question

> "Ich habe jetzt noch nicht 100% verstanden wie die Fluxibri
> Orchestration in ll-md distributed inference eingreift und steuert."
>
> *"I don't yet 100% understand how Fluxibri Orchestration interferes
> with and controls ll-md distributed inference."*

# # Answer: Three Control Layers

The orchestrator controls distributed inference through **three nested
control loops**:

    ┌─────────────────────────────────────────────────────┐
    │  Layer 1: Query Complexity Analysis                 │
    │  (Determines what kind of worker is needed)          │
    └────────────────────┬────────────────────────────────┘
                         │
                         ↓ complexity score (0.0-1.0)
    ┌─────────────────────────────────────────────────────┐
    │  Layer 2: Tier Selection                            │
    │  (Chooses which worker tier: micro/small/big)       │
    └────────────────────┬────────────────────────────────┘
                         │
                         ↓ tier (string)
    ┌─────────────────────────────────────────────────────┐
    │  Layer 3: Cascade Execution + Escalation            │
    │  (Executes and escalates on low confidence)         │
    └─────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Layer 1: Query Complexity Analysis

**Location**: `pkg/orchestrator/query_complexity.go` +
`pkg/orchestrator/parallel_orchestrator.go`

# ## How It Works

``` go
// Step 1: Pattern matching on query text
patterns := matchPatterns(query)
// Patterns: FAQ, comparison, causality, decomposable, etc.

// Step 2: Complexity score (0.0-1.0)
score := calculateComplexityScore(patterns, query)

// Step 3: Worker tier assignment
tier := mapScoreToTier(score)
// < 0.3 → micro (TinyLLM 1.1B)
// 0.3-0.6 → small (Mistral 7B)
// ≥ 0.6 → big (Mistral 13B+)

// Step 4: Decomposability check
subQuestions := decomposeIfComplex(query, score)
```

# ## Example: Query → Complexity

**Simple Query**: "What is photosynthesis?" - Pattern: "What is X?"
(definition) - Score: 0.15 (simple) - Tier: micro - Decomposable: NO -
Parallel tasks: 0

**Medium Query**: "How do neural networks learn?" - Pattern: "How X?" +
"learn" keyword - Score: 0.45 (medium) - Tier: small - Decomposable:
NO - Parallel tasks: 0

**Complex Query**: "Explain transformers, compare to RNNs, and discuss
why attention is better" - Patterns: Multiple (explain, compare,
causality) - Score: 0.85 (complex) - Tier: big - Decomposable: YES -
Parallel tasks: 5+ - Main query on big worker - Sub-question 1: "Explain
transformers" → small worker - Sub-question 2: "Explain RNNs" → small
worker - Sub-question 3: "Why attention is better" → big worker -
Warp-Core retrieval (parallel) - Web research (parallel, if enabled)

------------------------------------------------------------------------

# # Layer 2: Tier Selection (The Control Point)

**Location**: `pkg/orchestrator/server.go:selectWorkerTier()`

# ## Current Implementation (Complexity-Based)

``` go
func selectWorkerTier(query string, isComplex bool) string {
    score := 0.0

    // Factor 1: Query length (0-0.3 pts)
    if len(query) > 500 {
        score += 0.3
    } else if len(query) > 200 {
        score += 0.15
    }

    // Factor 2: Word count (0-0.3 pts)
    wordCount := len(strings.Fields(query))
    if wordCount > 30 {
        score += 0.3
    } else if wordCount > 15 {
        score += 0.15
    }

    // Factor 3: Complexity flag (0-0.4 pts)
    if isComplex {
        score += 0.4
    }

    // Tier assignment
    if score < 0.3 {
        return "micro"
    } else if score < 0.6 {
        return "small"
    } else {
        return "big"
    }
}
```

# ## What This Controls

    Selected Tier
        ↓
    ┌─────────────┬─────────────┬──────────────┐
    │   micro     │   small     │     big      │
    ├─────────────┼─────────────┼──────────────┤
    │ Model: TinyLLM 1.1B    │ Mistral 7B      │ Mistral 13B+  │
    │ Backend: Ollama       │ ollama         │ ollama       │
    │ Port: 11434           │ 8080            │ 8080          │
    │ Speed: 4-5s latency   │ 8-10s latency   │ 15-20s latency│
    │ Power: ~100 mW        │ ~500 mW         │ ~1000 mW      │
    │ Quality: ⭐            │ ⭐⭐⭐             │ ⭐⭐⭐⭐⭐       │
    └─────────────┴─────────────┴──────────────┘

# ## **Critical Finding: Energy NOT Currently Integrated**

**Current State**: selectWorkerTier() uses ONLY complexity metrics, NOT
energy budget

``` go
// CURRENT: No energy consideration
func selectWorkerTier(query string, isComplex bool) string {
    score := calculateComplexityScore(query)
    // ❌ X-Energy-Budget IGNORED
    // ❌ Energy SLA IGNORED
    // ❌ Power constraints IGNORED
}

// NEEDED: Energy-aware selection
func selectWorkerTierWithEnergy(
    query string,
    isComplex bool,
    energyBudgetMWs float64,
    energyMode string,
) string {
    // ✅ Check if energy budget allows each tier
    // ✅ Select tier that fits budget AND complexity
    // ✅ Fall back gracefully if budget too tight
}
```

------------------------------------------------------------------------

# # Layer 3: Cascade Execution & Escalation

**Location**:
`pkg/orchestrator/worker_cascade.go:executeWorkerCascade()`

# ## Execution Flow

    Input: tier, confidence_threshold

        ↓ Get worker address from registry
        ├─ micro → http://localhost:11434 (Ollama)
        ├─ small → http://localhost:8080 (ollama)
        └─ big → http://localhost:8080 (ollama)

        ↓ Prepare inference request
        ├─ System prompt base
        ├─ + tier-specific suffix (length guidance)
        ├─ + latent steering vectors (if available)
        └─ + token scaling (micro×0.6, small×1.0, big×1.5)

        ↓ Execute on backend HTTP API
        └─ POST /v1/completions
           Request: {prompt, max_tokens, temperature, ...}
           Response: {text, tokens_used, logprobs, ...}

        ↓ Measure response quality
        ├─ Response length heuristic
        ├─ Token diversity
        ├─ Certainty markers ("clearly", "definitely", etc.)
        ├─ Answer structure (bullets, paragraphs)
        └─ Result: confidence ∈ [0.0-1.0]

        ↓ Compare confidence to threshold
        ├─ Simple queries: threshold = 0.4
        ├─ Medium queries: threshold = 0.6
        └─ Complex queries: threshold = 0.8

        ↓ Decision tree
        confidence ≥ threshold?
        ├─ YES → ✅ Return answer
        └─ NO  → Escalate?
                current_tier == "big"?
                ├─ YES → Return (can't escalate further)
                └─ NO  → Retry with next tier
                         micro → small
                         small → big
                         (repeat until success or big tier reached)

# ## Example: Cascade Execution

**Query**: "What is machine learning?"

**Tier Selection**: micro (simple query)

**Cascade Steps**:

    Attempt 1: Micro Worker (TinyLLM 1.1B)
    ├─ Backend: http://localhost:11434/v1/completions
    ├─ System prompt: "Answer briefly. 1-2 sentences."
    ├─ Response: "Machine learning is a technology where..." (50 tokens)
    ├─ Confidence: 0.65
    ├─ Threshold: 0.4 (simple queries)
    ├─ 0.65 ≥ 0.4? → YES ✅
    └─ Return answer from micro tier

    Metrics recorded:
    ├─ cascade_attempts: 1
    ├─ cascade_escalations_total: 0
    ├─ cascade_final_tier: "micro"
    ├─ generation_time_ms: 4500
    └─ tokens_per_second: 11.1

**Query**: "Explain quantum computing and its implications for
cryptography"

**Tier Selection**: big (complex query)

**Cascade Steps**:

    Attempt 1: Big Worker (Mistral 13B+)
    ├─ Backend: http://localhost:8080/v1/completions
    ├─ System prompt: "Provide detailed explanation with examples..."
    ├─ Response: "Quantum computing leverages..." (450 tokens)
    ├─ Confidence: 0.88
    ├─ Threshold: 0.8 (complex queries)
    ├─ 0.88 ≥ 0.8? → YES ✅
    └─ Return answer from big tier

    Metrics recorded:
    ├─ cascade_attempts: 1
    ├─ cascade_escalations_total: 0
    ├─ cascade_final_tier: "big"
    ├─ generation_time_ms: 18000
    └─ tokens_per_second: 25.0

**Query**: "Compare and contrast machine learning vs deep learning"

**Tier Selection**: small (medium query)

**Cascade Steps**:

    Attempt 1: Small Worker (Mistral 7B)
    ├─ Backend: http://localhost:8080/v1/completions
    ├─ System prompt: "Provide clear explanation with context..."
    ├─ Response: "Machine learning includes..." (200 tokens)
    ├─ Confidence: 0.55
    ├─ Threshold: 0.6 (medium queries)
    ├─ 0.55 < 0.6? → NO
    ├─ Escalate to big tier?
    ├─ Current tier: small (not big) → YES escalate
    │
    Attempt 2: Big Worker (Mistral 13B+)
    ├─ Backend: http://localhost:8080/v1/completions
    ├─ Same query, fresh execution
    ├─ Response: "Machine learning is the broader field..." (350 tokens)
    ├─ Confidence: 0.82
    ├─ Threshold: 0.6
    ├─ 0.82 ≥ 0.6? → YES ✅
    └─ Return answer from big tier

    Metrics recorded:
    ├─ cascade_attempts: 2
    ├─ cascade_escalations_total: 1
    ├─ cascade_escalation_reason: "low_confidence"
    ├─ cascade_final_tier: "big"
    ├─ cascade_escalation_energy_cost: 0 mJ (no energy tracking in v1)
    └─ generation_time_ms: 27500

------------------------------------------------------------------------

# # Energy Integration: Where It Should Happen (MISSING TODAY)

# ## Gap 1: HTTP Headers Not Parsed

**Expected**:

``` http
POST /v1/chat/completions HTTP/1.1
X-Energy-Budget: 50000; mode=dynamic; sla-ms=5000
X-Energy-Priority: latency; weight=70
```

**Actual**: These headers are currently **IGNORED** by the API server

**Solution**: Parse headers in
`cmd/api_server/main.go:parseEnergyHeaders()`

# ## Gap 2: Proto Request Missing Energy Fields

**Expected QueryRequest**:

``` protobuf
message QueryRequest {
    string query_text = 2;
    int64 energy_budget_mw_s = 7;      // NEW
    string energy_mode = 8;             // NEW
    int32 latency_sla_ms = 9;           // NEW
    string energy_priority = 10;        // NEW
}
```

**Actual**: Only has query_text, top_k, max_tokens, mode

**Solution**: Extend proto file + regenerate

# ## Gap 3: selectWorkerTier() Doesn't Receive Energy Context

**Expected Flow**:

``` go
selectWorkerTierWithEnergy(query, complexity, energyBudget, energyMode)
    ↓
Check tier candidates against energy budget
    ├─ micro: 100 mW * 4s = 400 mJ
    ├─ small: 500 mW * 8s = 4000 mJ
    └─ big: 1000 mW * 15s = 15000 mJ
    ↓
Select highest-quality tier that fits budget
```

**Actual**: selectWorkerTier() only looks at query complexity

**Solution**: Implement selectWorkerTierWithEnergy() per integration
plan

# ## Gap 4: Cascade Doesn't Respect Energy Constraints

**Expected**: If escalation would exceed energy budget, don't escalate
(in strict mode)

**Actual**: Cascade escalates based on confidence alone, ignoring power

**Solution**: Pass energy options to executeWorkerCascade()

------------------------------------------------------------------------

# # Current Control Flow: Step by Step

# ## 1. Request Arrives (HTTP)

    POST /v1/chat/completions HTTP/1.1
    → cmd/api_server/main.go:FasthttpLoggingMiddleware
      └─ parseRequest() extracts messages
      └─ ❌ parseEnergyHeaders() NOT CALLED

# ## 2. Request Translated to gRPC

    Create pb.QueryRequest
    ├─ query_text = "What is AI?"
    ├─ top_k = 10
    ├─ max_tokens = 256
    ├─ mode = "auto"
    └─ ❌ energy_budget_mw_s = 0 (not set)
    ├─ ❌ energy_mode = "" (not set)
    └─ ❌ latency_sla_ms = 0 (not set)

# ## 3. Orchestrator Ask() Processes

    pkg/orchestrator/server.go:Ask()
    ├─ Analyze query complexity
    │   └─ score = 0.2 (simple)
    ├─ Select tier
    │   └─ selectWorkerTier(query, isComplex=false)
    │   └─ return "micro"
    ├─ ❌ Energy NOT considered
    └─ Setup cascade with tier="micro"

# ## 4. Cascade Executes

    pkg/orchestrator/worker_cascade.go:executeWorkerCascade()
    ├─ Get worker: http://localhost:11434 (Ollama)
    ├─ System prompt: "Answer briefly..."
    ├─ Execute inference
    ├─ Measure confidence
    ├─ ❌ Energy constraints NOT enforced
    └─ Return result

# ## 5. Response Returned

    pb.QueryResponse
    ├─ answer_text = "AI is..."
    ├─ worker_tier = "micro"
    ├─ generation_time_ms = 4500
    └─ ❌ energy_used_mw_s = MISSING

------------------------------------------------------------------------

# # Comparison: Current vs Energy-Aware

  ------------------------------------------------------------------------
  Aspect             Current              Energy-Aware
  ------------------ -------------------- --------------------------------
  Query Input        Text only            Text + energy budget + priority

  Header Parsing     ❌ No                ✅ Parse X-Energy-\* headers

  Proto Fields       4 fields             8 fields (+ energy)

  Complexity         ✅ Implemented       ✅ Same
  Analysis                                

  Tier Selection     Complexity-only      Complexity + Energy budget

  Candidate          By tier              By tier + energy fit + latency
  Filtering                               SLA

  Scoring            Quality heuristic    Quality + energy efficiency +
                                          latency

  Cascade Control    Confidence-only      Confidence + energy mode
                                          (strict/dynamic)

  Response Metadata  Latency, tokens      \+ energy_used,
                                          backend_efficiency
  ------------------------------------------------------------------------

------------------------------------------------------------------------

# # Concrete Injection Points (Where Energy Would Hook In)

# ## Injection Point 1: HTTP Handler

**File**: `cmd/api_server/main.go:~line 420`

**Before**:

``` go
askReq := &pb.QueryRequest{
    QueryText: prompt,
    TopK:      10,
}
```

**After**:

``` go
energyBudget, energyMode, latencySLA, priority, weight := parseEnergyHeaders(ctx)
askReq := &pb.QueryRequest{
    QueryText:           prompt,
    TopK:                10,
    EnergyBudgetMwS:     int64(energyBudget),
    EnergyMode:          energyMode,
    LatencySlaMs:        latencySLA,
    EnergyPriority:      priority,
    EnergyPriorityWeight: weight,
}
```

# ## Injection Point 2: Tier Selection

**File**: `pkg/orchestrator/server.go:~line 700`

**Before**:

``` go
workerTier := selectWorkerTier(query, isComplex)
```

**After**:

``` go
var workerTier string
if req.EnergyBudgetMwS > 0 {
    selectionOpts := &backend_selector.SelectionOptions{
        EnergyBudgetMWs:      float64(req.EnergyBudgetMwS),
        EnergyMode:           req.EnergyMode,
        LatencySLAMs:         float64(req.LatencySlaMs),
        EnergyPriority:       req.EnergyPriority,
        EnergyPriorityWeight: int(req.EnergyPriorityWeight),
    }
    workerTier = selectWorkerTierWithEnergy(query, isComplex, selectionOpts)
} else {
    workerTier = selectWorkerTier(query, isComplex)
}
```

# ## Injection Point 3: Cascade Hints

**File**: `pkg/orchestrator/worker_cascade.go:~line 75`

**Before**:

``` go
result, err := executeWorkerCascade(ctx, query, workerTier, hints)
```

**After**:

``` go
if selectionOpts.EnergyMode == "strict" {
    hints.ConfidenceCeiling = 0.99  // Don't escalate
}
result, err := executeWorkerCascade(ctx, query, workerTier, hints, selectionOpts)
```

------------------------------------------------------------------------

# # Summary: How Orchestration Controls Inference

  --------------------------------------------------------------------------------------------------
  Layer             What           Where                                      Control
  ----------------- -------------- ------------------------------------------ ----------------------
  **Layer 1**       Classify query parallel_orchestrator.go                   Determine if
                    complexity                                                decomposition needed

  **Layer 2**       Map complexity server.go:selectWorkerTier()               Choose model size
                    to tier                                                   

  **Layer 3**       Execute &      worker_cascade.go:executeWorkerCascade()   Monitor confidence,
                    escalate                                                  escalate if needed

  **Energy**        🚫 NOT         Needs injection points 1-3                 Enforce power
                    IMPLEMENTED                                               constraints
  --------------------------------------------------------------------------------------------------

**The answer to "How does orchestration control ll-md inference?"**:

1.  **Query comes in** → HTTP handler receives text
2.  **Analyzed** → Complexity engine determines what tier is appropriate
3.  **Routed** → selectWorkerTier() returns "micro"/"small"/"big"
4.  **Executed** → Worker cascade sends to appropriate backend
5.  **Monitored** → Confidence measured; escalate if needed
6.  **Returned** → Result sent back with metadata

**This creates a FrugalGPT-style cascade** where simple queries run fast
and cheap, complex queries scale up as needed. **Energy headers would
add an efficiency layer** to prevent expensive escalations when power
budget is tight.
