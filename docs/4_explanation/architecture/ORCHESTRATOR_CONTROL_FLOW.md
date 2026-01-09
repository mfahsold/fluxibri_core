---
title: "# Executive Summary"
updated: 2026-01-09
---

# # Executive Summary

The Fluxibri orchestrator **controls distributed inference through a
three-stage pipeline**:

1.  **Query Analysis** → Classify query complexity
    (Simple/Medium/Complex)
2.  **Tier Selection** → Route to appropriate worker tier
    (micro/small/big)
3.  **Cascade Execution** → Execute on worker, escalate on low
    confidence

This creates an **energy-efficient FrugalGPT-style cascade** where
simple queries run fast on small models, and only complex queries reach
powerful models.

------------------------------------------------------------------------

# # Architecture: Request Flow to Inference

# ## Stage 1: Query Ingestion & Analysis

**Entry Point**: `pkg/orchestrator/server.go:Ask()`

    User Request
        ↓
    [Query Classification]
        ↓ evaluateQueryComplexity()
    Complexity ∈ {Simple (0.0-0.3), Medium (0.3-0.7), Complex (0.7-1.0)}
        ↓
    [Parallel Orchestration Check]
        ↓
    Is query decomposable into sub-questions?
        ├─ YES: Multi-task execution (Warp-Core, Web Research, Latent Reasoning)
        └─ NO: Standard cascade execution

**Key Functions**: - `evaluateQueryComplexity()` (query_complexity.go) -
Heuristic scoring (0.0-1.0) - `analyzeQueryComplexity()`
(parallel_orchestrator.go) - Pattern matching for decomposition -
`QueryComplexity.WorkerTier()` - Map complexity → tier (micro/small/big)

**Example Classification** (query_complexity.go):

``` go
// "What is AI?"
→ Pattern: "What is <word>?" (simple FAQ)
→ Complexity = Simple (score 0.0-0.2)
→ WorkerTier = "micro"

// "Explain how transformers work and why they're better than RNNs"
→ Patterns: "Explain" + "How" + "Why" + "compare"
→ Complexity = Complex (score 0.7-1.0)
→ WorkerTier = "big"
→ Decomposable into sub-questions
```

------------------------------------------------------------------------

# ## Stage 2: Tier Selection (selectWorkerTier)

**Location**: `pkg/orchestrator/server.go:selectWorkerTier()`

**Inputs**: - Query text - Complexity flag from stage 1 - Query length,
word count

**Scoring Algorithm**:

    score = 0.0
    score += (queryLength > 500) ? 0.3 : (queryLength > 200 ? 0.15 : 0)
    score += (wordCount > 30) ? 0.3 : (wordCount > 15 ? 0.15 : 0)
    score += (isComplex) ? 0.4 : 0.0

    TIER ASSIGNMENT:
    ├─ score < 0.3   → tier = "micro"   (Ollama/TinyLLM, ~1.1B params, 4-5s latency)
    ├─ 0.3 ≤ score < 0.6 → tier = "small"   (ollama Small, ~7B params, 8-10s latency)
    └─ score ≥ 0.6   → tier = "big"     (ollama Big, ~13B+ params, 15-20s latency)

**Output**: Worker tier string (micro/small/big)

**Energy Impact**: - Micro: \~100 mW average (CPU only) - Small: \~500
mW average (CPU + GPU optimization) - Big: \~1000 mW average (full GPU
acceleration)

------------------------------------------------------------------------

# ## Stage 3: Worker Cascade Execution

**Location**:
`pkg/orchestrator/worker_cascade.go:executeWorkerCascade()`

**Execution Flow**:

    [Tier Selected]
        ↓
    [Get Worker Address from Registry]
        ├─ Virtual workers: HTTP endpoint (ollama, Ollama)
        └─ Real gRPC workers: gRPC address from Redis
        ↓
    [Apply System Prompt Suffix]
        ├─ Complexity-specific suffix: query_complexity.go:QueryComplexity.GetSystemPromptSuffix()
        ├─ Tier-specific scaling: micro=0.6×, small=1.0×, big=1.5× (generation tokens)
        └─ Latent steering injection: If latent advice available
        ↓
    [Execute on Worker Backend]
        ├─ gRPC protocol: pb.CompletionRequest → pb.CompletionResponse
        ├─ HTTP protocol: /v1/completions (ollama, Ollama)
        └─ Timeout: tier-specific (micro=10s, small=15s, big=30s)
        ↓
    [Measure Confidence Score]
        ├─ Heuristics: answer_quality.go:ComputeConfidence()
        ├─ Factors: response_length, token_diversity, certainty_markers
        └─ Result: confidence ∈ [0.0-1.0]
        ↓
    [Check Confidence Threshold]
        ├─ Threshold = complexity.ConfidenceThreshold()
        │   ├─ Simple: 0.4 (quick answer OK)
        │   ├─ Medium: 0.6 (moderate quality needed)
        │   └─ Complex: 0.8 (high quality required)
        ├─ confidence ≥ threshold?
        │   ├─ YES: ✅ Return answer
        │   └─ NO: Escalate to next tier
        ↓
    [Cascade Decision]
        ├─ Current tier is "big"?
        │   ├─ YES: Return (can't escalate further)
        │   └─ NO: Try next tier (micro→small→big)

**Key Data Structures**:

``` go
type CascadeResult struct {
    AnswerText       string       // Generated response
    Confidence       float64      // Quality score [0.0-1.0]
    WorkerTier       string       // "micro", "small", or "big"
    Escalated        bool         // Was escalated to higher tier?
    EscalationReason string       // Why escalated
    Attempts         int          // Cascade attempts (1-3)
    TotalLatency     time.Duration // E2E time
    TotalTokens      int          // Prompt + completion tokens
    TokensPerSecond  float64      // Generation speed
}

type CascadeHints struct {
    InitialTier      string       // Override starting tier
    ConfidenceDelta  float64      // Adjust threshold dynamically
    ConfidenceFloor  float64      // Minimum allowed threshold
    ConfidenceCeiling float64     // Maximum allowed threshold
    LatentConfidence float64      // Steering vector confidence
}
```

------------------------------------------------------------------------

# # Multi-Backend Integration Points

# ## How Orchestrator Controls Backend Selection

    Orchestrator (Port 9000)
        ├─ Backend Selector: backend_selector.go
        │   ├─ Constraint Filtering: Hardware, air-gap, features
        │   ├─ Energy-Aware Filtering: X-Energy-Budget validation
        │   ├─ Latency SLA Enforcement: X-Energy-Budget sla-ms
        │   └─ Scoring & Ranking: Energy priority weighting
        │
        ├─ Tier Selection: selectWorkerTier()
        │   ├─ Maps complexity → (micro, small, big)
        │   ├─ Communicates tier to backend selector
        │   └─ Influences backend.Metrics selection
        │
        └─ Cascade Control: executeWorkerCascade()
            ├─ Executes on selected backend
            ├─ Monitors confidence score
            ├─ Escalates if needed
            └─ Feeds confidence back to energy hints

# ## Backend Registry Integration

**Location**: `pkg/orchestrator/server.go:RegisterBackends()`

**Virtual Workers** (HTTP backends):

    ollama (Port 8080):
        ├─ http-ollama-micro
        ├─ http-ollama-small
        └─ http-ollama-big

    Ollama (Port 11434):
        ├─ http-ollama-micro
        └─ http-ollama-small

**Registration Flow**:

``` go
// Each backend registered as pseudo-worker with tier metadata
Backend{
    Name: "http-ollama-big",
    Type: "http",
    Tier: "big",
    Metrics: PerformanceMetrics{
        AvgTokensPerSec:  50.0,    // Generation throughput
        AvgLatencyMS:     15000.0, // E2E latency
        EnergyPerTokenMW: 20.0,    // Power efficiency
    },
    Features: []string{"structured_output", "voice"},
    Constraints: Constraints{
        AirGap: false,
        Offline: false,
    },
}
```

------------------------------------------------------------------------

# # Distributed Inference Execution Phases

# ## Phase 1: Parallel Orchestration (Complex Queries)

**Condition**: Query complexity ≥ 0.7 AND decomposable

**Execution**:

    Query: "Compare transformers vs RNNs and explain attention mechanisms"
        ↓
    [Complexity Analysis]
        ├─ isComplex = true
        └─ subQuestions = [
            "What are transformers?",
            "What are RNNs?",
            "What is attention?",
            "Compare transformers and RNNs"
          ]
        ↓
    [Parallel Task Creation]
        ├─ Task 1: Warp-Core retrieval (main query)
        ├─ Task 2: Web research (main query)
        ├─ Task 3: Latent reasoning (sub-question 1)
        ├─ Task 4: Latent reasoning (sub-question 2)
        ├─ Task 5: Latent reasoning (sub-question 3)
        ├─ Task 6: Latent reasoning (sub-question 4)
        ├─ Task 7: Warp-Core retrieval (sub-question 1)
        ├─ Task 8: Warp-Core retrieval (sub-question 2)
        └─ Task 9: Warp-Core retrieval (sub-question 3)
        ↓
    [Parallel Execution]
        ├─ Warp-Core (Retriever Service, port 9001): Document retrieval
        ├─ Web Research (SearxNG/Brave API): Internet search
        └─ Latent Reasoning (Latent Service): COT steering vectors
        ↓
    [Result Synthesis]
        └─ Combine all context → final inference

**Location**:
`pkg/orchestrator/parallel_orchestrator.go:executeParallelOrchestration()`

# ## Phase 2: Standard Cascade (Simple/Medium Queries)

**Condition**: Query complexity \< 0.7 OR not decomposable

**Execution**:

    Query: "What is machine learning?"
        ↓
    [Tier Selection]
        ├─ Complexity: Simple (0.2)
        ├─ Selected tier: "micro"
        └─ Worker: http-ollama-micro (TinyLLM 1.1B)
        ↓
    [Inference Execution]
        ├─ System prompt (simple suffix)
        ├─ Generate response
        ├─ Measure confidence
        └─ confidence = 0.75 ≥ threshold 0.4? → YES
        ↓
    [Return Result]
        └─ Answer + metadata

**Location**:
`pkg/orchestrator/worker_cascade.go:executeWorkerCascade()`

# ## Phase 3: Escalation Chain (Low Confidence)

**Condition**: confidence \< threshold

**Execution**:

    Initial: micro tier, confidence = 0.35 < 0.4
        ↓ ESCALATE
    Attempt 1 (small tier)
        ├─ Regenerate with more complex model
        ├─ Measure confidence = 0.65 ≥ 0.6? → YES
        ↓
    Return: small tier answer + escalation metadata

    OR

    Initial: small tier, confidence = 0.55 < 0.6
        ↓ ESCALATE
    Attempt 2 (big tier)
        ├─ Regenerate with most complex model
        ├─ Measure confidence = 0.85 ≥ 0.8? → YES
        ↓
    Return: big tier answer + escalation metadata

    OR

    Initial: big tier (can't escalate)
        └─ Return best answer (even if low confidence)

------------------------------------------------------------------------

# # Control Signals: How Orchestrator Steers Inference

# ## 1. System Prompt Injection

**Purpose**: Control model behavior based on complexity tier

**Implementation**:
`query_complexity.go:QueryComplexity.GetSystemPromptSuffix()`

``` go
// Simple queries: encourage brevity
SIMPLE_SUFFIX = "Answer briefly and directly. Aim for 1-2 sentences."

// Medium queries: balanced
MEDIUM_SUFFIX = "Provide a clear explanation with context. 2-4 paragraphs."

// Complex queries: detailed reasoning
COMPLEX_SUFFIX = """
Provide a detailed, well-reasoned explanation.
1. Break down the topic into key aspects
2. Explain each aspect thoroughly
3. Provide examples
4. Conclude with synthesis
Target: 5-10 paragraphs with multiple examples.
"""
```

**Execution Flow**:

    final_system_prompt = base_system_prompt + tier_specific_suffix + latent_steering_suffix

# ## 2. Tier-Specific Token Scaling

**Purpose**: Control output length based on model capacity

**Implementation**: `worker_cascade.go:executeWorkerCascade()`

``` go
// Adjust max_tokens based on tier
tier_scaled_max_tokens = max_tokens * tier_scaling_factor

// Scaling factors
micro:  max_tokens * 0.6  // Limit output (small model)
small:  max_tokens * 1.0  // Standard output
big:    max_tokens * 1.5  // Allow longer output (larger model)

// Example: Request with max_tokens=256
micro tier  → 256 * 0.6 = 154 tokens
small tier  → 256 * 1.0 = 256 tokens
big tier    → 256 * 1.5 = 384 tokens
```

# ## 3. Latent Steering Vectors

**Purpose**: Guide model reasoning towards specific aspects

**Implementation**: `pkg/llm_service/llama_hooks.go`

    Query: "Explain quantum computing"
        ↓
    [Latent Reasoner Service]
        ├─ Generate steering vectors for:
        │   ├─ "quantum mechanics foundation"
        │   ├─ "quantum gates and circuits"
        │   └─ "quantum algorithms"
        └─ Return: LatentAdvice with embedding weights
        ↓
    [Cascade Execution]
        ├─ Apply steering vectors to model activations
        ├─ Inject layer hooks to modulate representations
        └─ Guide generation toward preferred concepts
        ↓
    [Result]
        └─ More coherent, on-topic response

# ## 4. Energy-Aware Backend Selection

**Purpose**: Respect energy budget while maintaining quality

**Implementation**: `backend_selector.go:SelectBackend()` + Energy
Headers

**Request with Energy Headers**:

``` http
POST /v1/completions HTTP/1.1
X-Energy-Budget: 50000; mode=dynamic; sla-ms=5000
X-Energy-Priority: latency; weight=70
```

**Selection Flow**:

    [Parse Energy Headers]
        ├─ Budget: 50 kW·s
        ├─ Mode: dynamic (allow fallback)
        ├─ SLA: 5000 ms latency
        └─ Priority: latency (minimize response time)
        ↓
    [Filter Candidates by Energy]
        ├─ Estimate energy for each backend
        ├─ Keep backends within 50 kW·s budget
        ├─ If none fit: fallback to most efficient
        └─ Result: [llama-gpu-adreno, llama-cpu]
        ↓
    [Filter Candidates by Latency SLA]
        ├─ Estimate latency for each candidate
        ├─ Keep backends with latency ≤ 5000 ms
        └─ Result: [llama-gpu-adreno]
        ↓
    [Score by Energy Priority]
        ├─ Priority = latency (minimize latency)
        ├─ Score = 1.0 - (latency / max_latency) = 1.0 - (250 / 1000) = 0.75
        └─ Selected: llama-gpu-adreno
        ↓
    [Execute on Backend]
        └─ Inference with energy monitoring

------------------------------------------------------------------------

# # Control Loop: Feedback Integration

# ## Confidence → Cascade Decision

    [Inference Execution]
        ↓
    [Compute Confidence Score]
        ├─ Heuristics:
        │   ├─ Response length (longer = more confident)
        │   ├─ Token diversity (varied vocabulary)
        │   ├─ Certainty markers ("definitely", "clearly", etc.)
        │   └─ Answer structure (bullet points, sections)
        └─ Result: confidence ∈ [0.0-1.0]
        ↓
    [Compare to Threshold]
        ├─ Threshold = complexity.ConfidenceThreshold()
        │   ├─ Simple: 0.4 (quick is good)
        │   ├─ Medium: 0.6 (moderate quality)
        │   └─ Complex: 0.8 (high quality required)
        ├─ confidence ≥ threshold?
        │   ├─ YES → ✅ Return answer
        │   └─ NO → Escalate
        ↓
    [Escalation]
        ├─ Current tier < "big"?
        │   ├─ YES → Retry with next tier
        │   └─ NO → Return best attempt
        ↓
    [Metrics Recording]
        ├─ cascade_escalations_total{tier}
        ├─ cascade_confidence{tier}
        ├─ cascade_attempts
        └─ cascade_final_tier

# ## Energy Monitoring → Query Hints

    [Inference Execution]
        ├─ Measure actual energy: energy_actual_mw_s
        ├─ Measure latency: latency_actual_ms
        └─ Calculate efficiency: tokens_out / energy_actual_mw_s
        ↓
    [Update Metrics]
        ├─ energy_used_mw_s{backend}
        ├─ backend_efficiency_tokens_per_mw{backend}
        └─ cascade_latency{tier}
        ↓
    [Feedback for Next Query]
        ├─ If energy exceeded: next query → dynamic mode fallback
        ├─ If latency exceeded: next query → efficiency priority
        ├─ If confidence low: next query → escalate earlier
        └─ Store in cascade_hints context

------------------------------------------------------------------------

# # Worker Communication Protocols

# ## HTTP Backend Communication (ollama, Ollama)

**Location**: `pkg/workerutil/http_worker.go`

``` http
POST http://localhost:8080/v1/completions HTTP/1.1
Content-Type: application/json

{
    "model": "mistral",
    "prompt": "...",
    "max_tokens": 256,
    "temperature": 0.7,
    "top_p": 0.9,
    "stop": ["\n\n"]
}

HTTP/1.1 200 OK
{
    "id": "cmpl-xxxxx",
    "object": "text_completion",
    "created": 1700000000,
    "model": "mistral",
    "choices": [{
        "text": "...",
        "finish_reason": "length",
        "index": 0,
        "logprobs": null
    }],
    "usage": {
        "prompt_tokens": 50,
        "completion_tokens": 256,
        "total_tokens": 306
    }
}
```

# ## gRPC Worker Communication (Distributed Workers)

**Location**: `proto/fluxibri/orchestrator/orchestrator.proto`

``` protobuf
service Orchestrator {
    rpc CompletionStream(CompletionRequest) returns (stream CompletionResponse);
}

message CompletionRequest {
    string query_text = 1;
    int32 max_tokens = 2;
    float temperature = 3;
    string system_prompt_suffix = 4;
    repeated float latent_steering_vector = 5;
}

message CompletionResponse {
    string chunk = 1;
    int32 tokens_generated = 2;
    float confidence_score = 3;
}
```

------------------------------------------------------------------------

# # Example: Full Request Lifecycle

# ## Request: "Explain quantum computing"

**Step 1: Query Analysis**

    Input: "Explain quantum computing"
    Length: 26 chars, 3 words
    Pattern match: "Explain X" (not decomposable)
    Complexity = Medium (score 0.45)
    isComplex = false

**Step 2: Tier Selection**

    queryLength = 26 < 200 → 0 pts
    wordCount = 3 < 15 → 0 pts
    isComplex = false → 0 pts
    score = 0.0 < 0.3 → tier = "micro"

    BUT complexity = Medium → override → tier = "small"

**Step 3: Worker Selection**

    tier = "small"
    backend = "http-ollama-small" (ollama 7B model)
    timeout = 15 seconds
    max_tokens = 256 * 1.0 = 256

**Step 4: System Prompt Construction**

    base_system_prompt = "You are a helpful AI assistant."
    tier_suffix = "Provide a clear explanation with context. 2-4 paragraphs."
    final_system_prompt = base_system_prompt + tier_suffix

**Step 5: Inference Execution**

    POST http://localhost:8080/v1/completions
    {
        "prompt": "Explain quantum computing",
        "max_tokens": 256,
        "system": "...(combined system prompt)"
    }

    Response:
    "Quantum computing leverages quantum mechanics principles to process
    information fundamentally differently from classical computers...
    [256 tokens total]"

**Step 6: Confidence Assessment**

    response_length = 256 tokens (full response) → +0.2
    token_diversity = high (varied vocabulary) → +0.2
    certainty_markers = "leverages", "fundamentally" → +0.2
    answer_structure = narrative (not ideal) → 0
    confidence = 0.6
    threshold = 0.6 (medium tier)
    confidence ≥ threshold? → YES ✅

**Step 7: Response**

    {
        "answer": "Quantum computing leverages...",
        "confidence": 0.6,
        "worker_tier": "small",
        "escalated": false,
        "latency_ms": 8500,
        "tokens": 306,
        "tokens_per_second": 30.2
    }

------------------------------------------------------------------------

# # Metrics: Monitoring Orchestrator Control

# ## Key Prometheus Metrics

# Tier selection frequency
    orchestrator_requests_total{tier="micro"} 1250
    orchestrator_requests_total{tier="small"} 890
    orchestrator_requests_total{tier="big"} 120

# Cascade escalations
    cascade_escalations_total{from_tier="micro",to_tier="small"} 45
    cascade_escalations_total{from_tier="small",to_tier="big"} 12

# Confidence distribution
    cascade_confidence_bucket{tier="micro",le="0.4"} 200
    cascade_confidence_bucket{tier="small",le="0.6"} 150
    cascade_confidence_bucket{tier="big",le="0.8"} 20

# Latency by tier
    orchestrator_request_duration{tier="micro"} p50=4500ms p95=5800ms p99=6200ms
    orchestrator_request_duration{tier="small"} p50=8200ms p95=9500ms p99=10100ms
    orchestrator_request_duration{tier="big"} p50=16000ms p95=18500ms p99=20000ms

# Energy metrics
    energy_used_mw_s{backend="llama_cpu"} 12500
    energy_used_mw_s{backend="llama_gpu"} 25000
    backend_efficiency_tokens_per_mw{backend="llama_cpu"} 1.2
    backend_efficiency_tokens_per_mw{backend="llama_gpu"} 3.5

# ## Debug Logging

    LOG_LEVEL=debug

    [TIER_SELECTION] Query analyzed
      tier: small
      complexity_score: 0.45
      query_length: 26
      word_count: 3
      is_complex: false

    [CASCADE_INIT] Initial tier selection
      worker_tier: small
      confidence_threshold: 0.6

    [CASCADE_CONFIDENCE] Response quality assessment
      response_length: 256 tokens
      token_diversity: 0.75
      certainty_markers: 2 found
      confidence_score: 0.6
      threshold_met: true

    [CASCADE_COMPLETE] Cascade execution finished
      final_tier: small
      escalations: 0
      total_latency: 8500ms
      tokens_generated: 256

------------------------------------------------------------------------

# # Summary: Control Points

  --------------------------------------------------------------------------------------------------
  Control Point    Location                     Input             Output              Purpose
  ---------------- ---------------------------- ----------------- ------------------- --------------
  Query            query_complexity.go          Query text        Complexity ∈        Determine
  Classification                                                  {Simple, Medium,    reasoning
                                                                  Complex}            depth needed

  Decomposition    parallel_orchestrator.go     Query +           isComplex,          Split
  Check                                         Complexity        subQuestions\[\]    multi-part
                                                                                      queries

  Tier Selection   server.go:selectWorkerTier   Complexity +      tier ∈ {micro,      Route to
                                                Length            small, big}         appropriate
                                                                                      model size

  System Prompt    query_complexity.go          Tier + Complexity suffix string       Control output
  Suffix                                                                              length/style

  Token Scaling    worker_cascade.go            Tier + max_tokens scaled_max_tokens   Adjust per
                                                                                      model capacity

  Latent Steering  llm_service/hooks            Query +           steering_vectors    Guide model
                                                Complexity                            reasoning

  Confidence       answer_quality.go            Response text     confidence          Assess quality
  Measurement                                                     \[0.0-1.0\]         

  Escalation       worker_cascade.go            confidence +      escalate? (bool)    Decide if
  Decision                                      threshold                             higher tier
                                                                                      needed

  Energy Filtering backend_selector.go          X-Energy-Budget   candidates\[\]      Enforce power
                                                                                      constraints

  Backend Ranking  backend_selector.go          Energy Priority   selected_backend    Choose optimal
                                                                                      inference
                                                                                      engine
  --------------------------------------------------------------------------------------------------
