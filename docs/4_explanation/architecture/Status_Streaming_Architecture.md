---
title: "Status Streaming & User Feedback Architecture"
updated: 2026-01-09
---

# Status Streaming & User Feedback Architecture

# # 🔍 **Current State Analysis**

# ## **What EXISTS (Infrastructure)**

# ### 1. **Redis PubSub Status System** ✅

-   **Channel**: `status:<job_id>`
-   **Publisher**: `orchestrator/server.go` → `publishStatus()` (line
    1971)
-   **Subscriber**: `cmd/fluxibri/main.go` → `startAskHUD()` (line 2200)
-   **HUD Renderer**: `cmd/fluxibri/status_hud.go` → `statusHUD` struct

# ### 2. **Existing Status Events** ✅

Current events published by orchestrator: - `QUEUED` - Job entered
worker queue - `CLAIMED` - Worker picked up job - `PROGRESS` - Token
generation progress (tokens, rate_tps, elapsed_ms) - `CONTEXT` - RAG
context prepared (doc_count, tokens, chars, warp details) -
`WEB_RESEARCH` - Web search initiated - `LATENT_REASONING` - Latent
space processing - `ADAPTIVE_ROUTING` - Model routing decisions -
`LATENT_STEERING` - Activation steering applied - `ESCALATED` - Worker
tier escalation - `CASCADE_COMPLETE` - Cascade routing finished -
`RESULT_READY` - Answer generated - `COMPLETED` / `FAILED` - Terminal
states

# ### 3. **HUD Display Components** ✅

`status_hud.go` tracks: - **Workers**: name, queue, tokens, rate (tps),
elapsed time, state - **Context**: doc count, tokens, warp mode, joules,
refinement, fallback chain - **Display**: Compact one-line updates
(interactive TTY) or multi-line (non-interactive)

# ## **What's MISSING (User Pain Points)**

# ### 1. **❌ No Cascade Status Events**

-   Worker cascade (`worker_cascade.go`) logs internally but **does NOT
    publish**:
    - Tier selection (micro → small → big)
    - Confidence scores (0.7 / 0.85 thresholds)
    - Escalation decisions
    - Partial context preservation
-   **Result**: User sees `QUEUED` then timeout - no visibility into
    cascade logic

# ### 2. **❌ No Warp-Core Retrieval Status**

-   Warp-Core search (`pkg/retriever/`) operates silently:
    - MP4 frame decoding (GPU)
    - Vector search (FAISS/Milvus)
    - Residual reconstruction
    - Fallback to Redis/text
-   **Result**: User doesn't know if Warp-Core succeeded/failed

# ### 3. **❌ No Latent Reasoning Visibility**

-   Latent reasoner (`cmd/latentreasoner/`) has NO status integration:
    - Perceiver model inference
    - ONNX runtime (CPU/CUDA/TensorRT)
    - Steering vector application
    - Chain-of-thought simulation
-   **Result**: "Thinking" phase is completely opaque

# ### 4. **❌ No Worker Progress from Cascade**

-   `worker_cascade.go` enqueues jobs but doesn't track:
    - Which attempt is active (attempt 1/2/3)
    - Current tier processing (micro warming, small generating)
    - Timeout countdown (10s micro → 30s small → 180s big)
-   **Result**: User sees generic "worker_big=42 tok@1.9 tps" without
    tier context

# ### 5. **❌ No Stage Pipeline Visualization**

Current flow is:

    Query → [???] → [???] → [???] → Answer (timeout)

Should be:

    Query → Complexity(medium) → Cascade(small→big) → Warp-Core(MP4) → Latent(CoT) → Generate → Answer
             ↑ visible        ↑ visible              ↑ visible        ↑ visible     ↑ tokens/tps

------------------------------------------------------------------------

# # 🎯 **Solution Architecture**

# ## **Phase 1: Worker Cascade Status Integration** (HIGH PRIORITY)

# ### **File**: `pkg/orchestrator/worker_cascade.go`

Add status events:

``` go
// At cascade start (line ~38)
s.publishStatus(ctx, jobID, "CASCADE_START", map[string]any{
    "complexity": complexity.String(),
    "initial_tier": currentTier,
    "threshold": confidenceThreshold,
    "timeout_sec": complexity.TimeoutSeconds(),
})

// Before each tier attempt (line ~85)
s.publishStatus(ctx, jobID, "CASCADE_ATTEMPT", map[string]any{
    "tier": currentTier,
    "attempt": attempts,
    "has_partial_context": partialContext != "",
    "timeout_sec": complexity.TimeoutSeconds(),
})

// After confidence evaluation (line ~120)
s.publishStatus(ctx, jobID, "CASCADE_CONFIDENCE", map[string]any{
    "tier": currentTier,
    "confidence": confidence,
    "threshold": confidenceThreshold,
    "decision": escalate ? "escalate" : "accept",
})

// On escalation (line ~135)
s.publishStatus(ctx, jobID, "CASCADE_ESCALATE", map[string]any{
    "from_tier": currentTier,
    "to_tier": nextTier,
    "reason": escalationReason,
    "confidence": confidence,
})

// At completion (line ~150)
s.publishStatus(ctx, jobID, "CASCADE_COMPLETE", map[string]any{
    "final_tier": currentTier,
    "attempts": attempts,
    "escalated": escalated,
    "total_latency_ms": time.Since(startTime).Milliseconds(),
})
```

# ### **File**: `cmd/fluxibri/status_hud.go`

Add cascade tracking:

``` go
type statusHUD struct {
    // ... existing fields ...

    // Cascade tracking
    cascadeComplexity string
    cascadeCurrentTier string
    cascadeAttempts int
    cascadeConfidence float64
    cascadeEscalated bool
}

// In handleEvent() switch
case "CASCADE_START":
    h.cascadeComplexity = stringField(ev.Fields["complexity"])
    h.cascadeCurrentTier = stringField(ev.Fields["initial_tier"])
    fmt.Fprintf(h.writer, "🎯 Complexity: %s → tier: %s\n", h.cascadeComplexity, h.cascadeCurrentTier)
    return true

case "CASCADE_ATTEMPT":
    h.cascadeCurrentTier = stringField(ev.Fields["tier"])
    h.cascadeAttempts, _ = intField(ev.Fields["attempt"])
    timeout, _ := intField(ev.Fields["timeout_sec"])
    hasPartial := stringField(ev.Fields["has_partial_context"]) == "true"
    msg := fmt.Sprintf("🔄 Tier %s (attempt %d, %ds timeout)", h.cascadeCurrentTier, h.cascadeAttempts, timeout)
    if hasPartial {
        msg += " [continuing from partial]"
    }
    fmt.Fprintln(h.writer, msg)
    h.printLine()
    return true

case "CASCADE_CONFIDENCE":
    h.cascadeConfidence, _ = floatField(ev.Fields["confidence"])
    threshold, _ := floatField(ev.Fields["threshold"])
    decision := stringField(ev.Fields["decision"])
    icon := "✓"
    if decision == "escalate" {
        icon = "↗"
    }
    fmt.Fprintf(h.writer, "%s Confidence: %.2f (threshold: %.2f) → %s\n",
        icon, h.cascadeConfidence, threshold, decision)
    return true

case "CASCADE_ESCALATE":
    fromTier := stringField(ev.Fields["from_tier"])
    toTier := stringField(ev.Fields["to_tier"])
    reason := stringField(ev.Fields["reason"])
    h.cascadeEscalated = true
    fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s\n", fromTier, toTier, reason)
    return true
```

------------------------------------------------------------------------

# ## **Phase 2: Warp-Core Retrieval Status** (HIGH PRIORITY)

# ### **File**: `pkg/retriever/retriever.go` (or equivalent)

Add Warp-Core events:

``` go
// At search start
s.publishStatus(ctx, jobID, "WARP_SEARCH_START", map[string]any{
    "mode": "mp4",
    "embedding_dim": 384,
    "top_k": topK,
})

// After MP4 decode
s.publishStatus(ctx, jobID, "WARP_MP4_DECODE", map[string]any{
    "frames_decoded": frameCount,
    "gpu_time_ms": decodeTime.Milliseconds(),
    "vectors_extracted": vectorCount,
})

// After vector search
s.publishStatus(ctx, jobID, "WARP_VECTOR_SEARCH", map[string]any{
    "backend": "faiss", // or "milvus"
    "query_time_ms": searchTime.Milliseconds(),
    "candidates": candidateCount,
})

// On fallback
s.publishStatus(ctx, jobID, "WARP_FALLBACK", map[string]any{
    "reason": "mp4_decode_failed",
    "fallback_to": "redis",
})

// At completion
s.publishStatus(ctx, jobID, "WARP_SEARCH_COMPLETE", map[string]any{
    "docs_retrieved": docCount,
    "total_time_ms": totalTime.Milliseconds(),
    "joules": energyUsed,
})
```

# ### **HUD Display**:

    🔍 Warp: mp4 → GPU decode (42 frames) → FAISS search → 15 docs (0.23j, 145ms)

------------------------------------------------------------------------

# ## **Phase 3: Latent Reasoning Status** (MEDIUM PRIORITY)

# ### **File**: `cmd/latentreasoner/latentreasoner.go`

Integrate gRPC status stream:

``` go
// In ProcessQuery() method
stream, err := s.orchestratorClient.StreamStatus(ctx, &pb.StatusRequest{JobID: jobID})
if err == nil {
    go func() {
        for {
            status, err := stream.Recv()
            if err != nil {
                break
            }
            // Publish latent-specific events
            s.publishLatentStatus(ctx, jobID, status)
        }
    }()
}

// Publish events
s.publishStatus(ctx, jobID, "LATENT_PERCEIVER_START", map[string]any{
    "model": "perceiver_io",
    "runtime": "onnx_cuda",
    "hidden_size": 4096,
})

s.publishStatus(ctx, jobID, "LATENT_COT_THINKING", map[string]any{
    "reasoning_type": "chain_of_thought",
    "steering_gain": 0.1,
    "layers": "16-31",
})

s.publishStatus(ctx, jobID, "LATENT_STEERING_APPLY", map[string]any{
    "vector_file": "cot_steering_vector.bin",
    "gain": 0.1,
    "affected_tokens": affectedCount,
})

s.publishStatus(ctx, jobID, "LATENT_COMPLETE", map[string]any{
    "inference_time_ms": inferenceTime.Milliseconds(),
    "output_tokens": outputTokens,
})
```

# ### **HUD Display**:

    🧠 Latent: Perceiver(CUDA) → CoT steering(gain=0.1, layers 16-31) → 387 tokens (1.2s)

------------------------------------------------------------------------

# ## **Phase 4: Pipeline Stage Orchestration** (MEDIUM PRIORITY)

# ### **New Event Schema** (stages instead of discrete events)

``` go
type PipelineStage string

const (
    StageComplexityAnalysis PipelineStage = "COMPLEXITY_ANALYSIS"
    StageCascadeRouting     PipelineStage = "CASCADE_ROUTING"
    StageWarpRetrieval      PipelineStage = "WARP_RETRIEVAL"
    StageLatentReasoning    PipelineStage = "LATENT_REASONING"
    StageGeneration         PipelineStage = "GENERATION"
    StageComplete           PipelineStage = "COMPLETE"
)

// Publish stage transitions
s.publishStatus(ctx, jobID, "PIPELINE_STAGE", map[string]any{
    "stage": StageComplexityAnalysis,
    "status": "active",
})

s.publishStatus(ctx, jobID, "PIPELINE_STAGE", map[string]any{
    "stage": StageComplexityAnalysis,
    "status": "complete",
    "complexity": "medium",
    "duration_ms": 23,
})
```

# ### **HUD Display** (multi-stage progress bar):

    [✓ Complexity] → [▶ Cascade: small] → [ Warp ] → [ Latent ] → [ Generate ]
                       ↳ 42 tok @ 1.9 tps (22s elapsed)

------------------------------------------------------------------------

# ## **Phase 5: Enhanced Worker Progress** (LOW PRIORITY)

# ### **Track Timeout Countdown**

``` go
// In worker status
s.publishStatus(ctx, jobID, "WORKER_TIMEOUT_WARNING", map[string]any{
    "tier": "small",
    "elapsed_sec": 25,
    "timeout_sec": 30,
    "remaining_sec": 5,
})
```

# ### **HUD Display**:

    ⏱️ small: 25s / 30s (5s remaining) @ 1.8 tps

------------------------------------------------------------------------

# # 📊 **Architecture Flow Diagram**

    ┌─────────────────────────────────────────────────────────────────────┐
    │                         ORCHESTRATOR (server.go)                    │
    │                                                                     │
    │  Ask() → evaluateQueryComplexity() → executeWorkerCascade()       │
    │              │                              │                       │
    │              ├─> publishStatus("COMPLEXITY_ANALYSIS")              │
    │              └─> publishStatus("CASCADE_START")                    │
    │                                              │                       │
    │                                              ├─> publishStatus("CASCADE_ATTEMPT", tier=micro) │
    │                                              ├─> enqueueJob("jobs.micro") │
    │                                              ├─> [worker_micro processes] │
    │                                              ├─> estimateConfidence() │
    │                                              ├─> publishStatus("CASCADE_CONFIDENCE", 0.65) │
    │                                              ├─> if confidence < 0.7: │
    │                                              │    └─> publishStatus("CASCADE_ESCALATE", micro→small) │
    │                                              │    └─> tier = "small" (retry loop) │
    │                                              └─> publishStatus("CASCADE_COMPLETE") │
    └─────────────────────────────────────────────────────────────────────┘
                                       ↓ Redis PubSub
    ┌─────────────────────────────────────────────────────────────────────┐
    │                         CLI (cmd/fluxibri/main.go)                  │
    │                                                                     │
    │  startAskHUD() → Redis Subscribe("status:<job_id>")                │
    │                    ↓                                                │
    │               statusHUD.handleEvent()                               │
    │                    ↓                                                │
    │               statusHUD.render()                                    │
    │                    ↓                                                │
    │  Output: [job:abc] complexity:medium tier:small 42tok@1.9tps 22s   │
    └─────────────────────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # 🚀 **Implementation Roadmap**

# ## **Sprint 1: Cascade Visibility** (IMMEDIATE)

**Files**: `worker_cascade.go`, `status_hud.go` - \[ \] Add
`CASCADE_START`, `CASCADE_ATTEMPT`, `CASCADE_CONFIDENCE`,
`CASCADE_ESCALATE` events - \[ \] Update HUD to display tier, attempts,
confidence scores - \[ \] Test with simple/medium/complex queries -
**Impact**: User sees "tier: micro → small (confidence 0.65 \< 0.70)"

# ## **Sprint 2: Warp-Core Integration** (WEEK 1)

**Files**: `pkg/retriever/*.go`, `status_hud.go` - \[ \] Add
`WARP_SEARCH_START`, `WARP_MP4_DECODE`, `WARP_VECTOR_SEARCH`,
`WARP_FALLBACK` events - \[ \] Track GPU decode time, vector search
latency, joules - \[ \] Display fallback chain (mp4 → faiss → redis) -
**Impact**: User sees "Warp: MP4(GPU 145ms) → FAISS → 15 docs (0.23j)"

# ## **Sprint 3: Latent Reasoning** (WEEK 2)

**Files**: `cmd/latentreasoner/latentreasoner.go`, `status_hud.go` - \[
\] Add `LATENT_PERCEIVER_START`, `LATENT_COT_THINKING`,
`LATENT_STEERING_APPLY` events - \[ \] Track ONNX runtime, steering
vector, affected tokens - \[ \] Display reasoning type (CoT, Coconut,
Q\*) - **Impact**: User sees "Latent: Perceiver(CUDA) → CoT steering →
387 tok (1.2s)"

# ## **Sprint 4: Pipeline Stages** (WEEK 3)

**Files**: `pkg/orchestrator/server.go`, `status_hud.go` - \[ \]
Implement `PIPELINE_STAGE` event schema - \[ \] Create multi-stage
progress bar - \[ \] Track stage durations and transitions - **Impact**:
User sees visual pipeline:
`[✓ Complexity] → [▶ Cascade] → [Warp] → [Latent] → [Generate]`

# ## **Sprint 5: Timeout Warnings** (WEEK 4)

**Files**: `pkg/orchestrator/*.go`, `status_hud.go` - \[ \] Add
`WORKER_TIMEOUT_WARNING` events - \[ \] Display countdown (25s / 30s
remaining) - \[ \] Highlight tier when approaching timeout - **Impact**:
User sees "⏱️ small: 25s / 30s (5s remaining) @ 1.8 tps"

------------------------------------------------------------------------

# # 📋 **Testing Strategy**

# ## **Test Cases**

1.  **Simple Query → Micro Worker (No Escalation)**

    ``` bash
    ./fluxibri ask "What is Redis?"
# Expected HUD:
# 🎯 Complexity: simple → tier: micro
# 🔄 Tier micro (attempt 1, 10s timeout)
# ✓ Confidence: 0.89 (threshold: 0.70) → accept
# worker_micro=45 tok@2.1 tps [jobs.micro] ✓
    ```

2.  **Medium Query → Small Worker (No Escalation)**

    ``` bash
    ./fluxibri ask "Summarize TransLog features"
# Expected HUD:
# 🎯 Complexity: medium → tier: small
# 🔄 Tier small (attempt 1, 30s timeout)
# ✓ Confidence: 0.91 (threshold: 0.85) → accept
# worker_small=127 tok@1.9 tps [jobs.small] ✓
    ```

3.  **Complex Query → Big Worker (Direct Route)**

    ``` bash
    ./fluxibri ask "Write detailed API guide for Fluxibri microservices"
# Expected HUD:
# 🎯 Complexity: complex → tier: big
# 🔄 Tier big (attempt 1, 180s timeout)
# ✓ Confidence: 1.00 (terminal tier) → accept
# worker_big=342 tok@2.0 tps [jobs.big] ✓
    ```

4.  **Escalation: Simple → Medium → Complex**

    ``` bash
    ./fluxibri ask "Explain quantum computing for experts"  # Tricky: looks simple, needs depth
# Expected HUD:
# 🎯 Complexity: simple → tier: micro
# 🔄 Tier micro (attempt 1, 10s timeout)
# ✓ Confidence: 0.52 (threshold: 0.70) → escalate
# ↗️ Escalate micro → small: low_confidence
# 🔄 Tier small (attempt 2, 30s timeout) [continuing from partial]
# ✓ Confidence: 0.78 (threshold: 0.85) → escalate
# ↗️ Escalate small → big: low_confidence
# 🔄 Tier big (attempt 3, 180s timeout) [continuing from partial]
# worker_big=287 tok@1.9 tps [jobs.big] ✓
    ```

5.  **Warp-Core with Fallback**

    ``` bash
    ./fluxibri ask "Öffnungszeiten TransLog?"
# Expected HUD:
# 🔍 Warp: mp4 → GPU decode (42 frames) → FAISS search → 15 docs (0.23j, 145ms)
# context:15 docs (warp=mp4) ≈850 tok
    ```

6.  **Latent Reasoning Active**

    ``` bash
    LATENT_REASONER_ENABLED=1 ./fluxibri ask "Optimize this algorithm"
# Expected HUD:
# 🧠 Latent: Perceiver(CUDA) → CoT steering(gain=0.1, layers 16-31) → 387 tokens (1.2s)
    ```

------------------------------------------------------------------------

# # 🔧 **Implementation Checklist**

# ## **Code Changes**

-   [ ] `pkg/orchestrator/worker_cascade.go`: Add 5 cascade events
-   [ ] `pkg/orchestrator/query_complexity.go`: Publish complexity
    evaluation
-   [ ] `pkg/retriever/retriever.go`: Add 5 Warp-Core events
-   [ ] `cmd/latentreasoner/latentreasoner.go`: Add 4 latent events
-   [ ] `cmd/fluxibri/status_hud.go`: Handle 14 new event types
-   [ ] `cmd/fluxibri/status_hud.go`: Add cascade/warp/latent fields to
    `statusHUD` struct
-   [ ] `cmd/fluxibri/status_hud.go`: Extend `render()` with
    cascade/warp/latent display

# ## **Documentation Updates**

-   [x] Create `Status_Streaming_Architecture.md` (this file)
-   [ ] Update `AGENTS.md`: Add status system troubleshooting section
-   [ ] Update `docs/2_how-to/guides/Debugging_Guide.md`: Add HUD
    interpretation
-   [ ] Create `docs/user/CLI_Status_Reference.md`: Event catalog with
    examples

# ## **Testing**

-   [ ] Unit tests for cascade event publishing
-   [ ] Integration tests for HUD rendering
-   [ ] E2E tests for all 6 test cases above
-   [ ] Performance test: status overhead \< 5ms per event

------------------------------------------------------------------------

# # 📚 **References**

# ## **Existing Code**

-   **Status HUD**: `cmd/fluxibri/status_hud.go` (lines 1-659)
-   **HUD Startup**: `cmd/fluxibri/main.go` (lines 2180-2300)
-   **Publish Function**: `pkg/orchestrator/server.go` (line 1971)
-   **Worker Cascade**: `pkg/orchestrator/worker_cascade.go` (lines
    1-277)

# ## **Research Papers**

-   FrugalGPT (arXiv:2305.05176): Confidence-based cascade routing
-   Meta Coconut: Continuous Chain-of-Thought in latent space
-   Warp-Core: GPU-accelerated MP4 vector retrieval

# ## **Related Issues**

-   Timeout debugging session (2025-10-06): User reported no cascade
    visibility
-   Worker cascade implementation (Tasks 1-16): Built system, missing
    telemetry
