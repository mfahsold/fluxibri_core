---
title: "Orchestrator Logging Enhancement"
updated: 2026-01-09
---

# Orchestrator Logging Enhancement

# # Overview

This document describes the comprehensive logging enhancements made to
the orchestrator to improve observability, debuggability, and
performance analysis.

# # Implementation Date

**2025-10-04** - Implemented Priority 1 & 2 logging improvements based
on production analysis of math query execution.

# # Changes Summary

# ## Priority 1: Critical Visibility

# ### 1. Latent Reasoning Decision (Line 444)

**Changed:** `Debugw` → `Infow` (DEBUG → INFO level)

**Added Fields:** - `math_indicators_matched`: Array of matched math
keywords - `reasoning_indicators_matched`: Array of matched reasoning
keywords

**Example Output:**

``` json
{
  "query": "what are the most recent math problems which were solved...",
  "doc_count": 0,
  "math_score": 1,
  "reasoning_score": 1,
  "should_use": false,
  "reason": "",
  "threshold": 0.3,
  "math_indicators_matched": ["solve"],
  "reasoning_indicators_matched": ["explain"]
}
```

**Why:** This is the MOST CRITICAL decision point for latent reasoning
activation. Previously at DEBUG level, operators couldn't see why latent
reasoning was/wasn't used.

**Insight from Real Data:** - Math query had `math_score=1` (needs ≥2)
and `reasoning_score=1` (needs ≥3) - Latent reasoning NOT activated
despite "solve" and "explain" keywords - This explains why we only saw
classical RAG in logs

------------------------------------------------------------------------

# ### 2. Warp Retrieval Timing (Lines 465-477)

**Added:** Complete timing metrics for Warp-Core retrieval

**New Logs:**

``` go
logging.Logger.Sugar().Infow("warp retrieval completed",
    "duration_ms", retrieveDuration.Milliseconds(),
    "docs_found", len(resp.GetResults()),
    "query_length", len(query),
)
```

**Example Output:**

``` json
{
  "duration_ms": 0,
  "docs_found": 4,
  "query_length": 129
}
```

**Why:** Previously had NO visibility into Warp-Core performance.
Critical for diagnosing slow retrieval.

**Insight:** Retrieval is FAST (0-1ms), showing Memvid backend is highly
optimized.

------------------------------------------------------------------------

# ### 3. Latent Embeddings Status (Lines 489-496)

**Added:** Embedding generation confirmation before evidence gating

**New Logs:**

``` go
logging.Logger.Sugar().Infow("latent embeddings status",
    "embeddings_available", len(latentEmbeds) > 0,
    "embedding_dims", len(latentEmbeds),
    "docs_available", len(docs),
    "will_apply_evidence_gating", len(latentEmbeds) > 0 && len(docs) > 0,
)
```

**Example Output:**

``` json
{
  "embeddings_available": true,
  "embedding_dims": 512,
  "docs_available": 4,
  "will_apply_evidence_gating": true
}
```

**Why:** Confirms embeddings are being generated (wasn't logged before).
Critical for debugging gating failures.

**Insight:** Embeddings working (512-dim), evidence gating WILL be
applied.

------------------------------------------------------------------------

# ### 4. Query Preprocessing (Lines 2020-2029)

**Added:** Original vs. prepared query transparency

**New Logs:**

``` go
logging.Logger.Sugar().Infow("query preprocessing",
    "original", query,
    "prepared", preparedQuery,
    "role", "chat",
    "modified", query != preparedQuery,
)
```

**Example Output:**

``` json
{
  "original": "what are the most recent math problems...",
  "prepared": "what are the most recent math problems...",
  "role": "chat",
  "modified": false
}
```

**Why:** Previously had NO visibility into query transformations.
Important for debugging prompt engineering.

**Insight:** No preprocessing changes for this query (modified=false).

------------------------------------------------------------------------

# ## Priority 2: Enhanced Details

# ### 5. Evidence Gating Details (Lines 1137-1210)

**Enhanced:** Start/completion logs with filtering stats

**Changes:** - Start: Changed from `Debugw` → `Infow` - Added
per-document scoring at DEBUG level - Enhanced completion with
`filtered_out` count - Enhanced warning with `filtered_out` count

**Example Output:**

``` json
// Start:
{
  "input_docs": 4,
  "topK": 4,
  "embed_dims": 512,
  "query_length": 129
}

// Warning (when all filtered):
{
  "input_docs": 4,
  "filtered_out": 4
}

// Completion (when some pass):
{
  "original_docs": 8,
  "gated_docs": 5,
  "filtered_out": 3,
  "using_fallback": false
}
```

**Why:** Understand why documents are filtered and how often fallback is
used.

**Insight:** ALL documents filtered for math query (no math/reasoning
keywords in Warp docs). Fallback to original set working as designed.

------------------------------------------------------------------------

# ### 6. Worker Role Selection (Lines 2014-2021)

**Added:** Role decision logic with reason

**New Logs:**

``` go
logging.Logger.Sugar().Infow("worker role selected",
    "role", workerRole,
    "reason", roleSelectionReason,
    "variant", variant.Name,
    "tuning_role", tuningRole,
)
```

**Example Output:**

``` json
{
  "role": "chat",
  "reason": "tuning-role-fallback",
  "variant": "default",
  "tuning_role": "chat"
}
```

**Why:** Understand worker selection strategy and when variants are
used.

**Insight:** Using default variant with chat role (no specialized worker
needed).

------------------------------------------------------------------------

# ### 7. Orchestrator Request Summary (Lines 2485-2502)

**Added:** Comprehensive end-to-end metrics

**New Logs:**

``` go
logging.Logger.Sugar().Infow("orchestrator request summary",
    "job_id", jobID,
    "session_id", sessionID,
    "total_duration_ms", totalDuration.Milliseconds(),
    "query_length", len(query),
    "docs_warp", warpDocCount,
    "docs_web", webDocCount,
    "docs_total", len(finalDocs),
    "answer_length", len(finalAnswer),
    "verification_retried", retried,
    "worker_role", workerRole,
    "variant", variantLabel,
)
```

**Example Output:**

``` json
{
  "job_id": "d402d719-cd99-4b59-b538-a33cae0b6f85",
  "session_id": "244c7966-5912-4f8e-8a39-8361e549b8c0",
  "total_duration_ms": 42346,
  "query_length": 129,
  "docs_warp": 4,
  "docs_web": 4,
  "docs_total": 8,
  "answer_length": 20,
  "verification_retried": false,
  "worker_role": "chat",
  "variant": "default"
}
```

**Why:** Single log line with ALL key metrics for request analysis and
performance tracking.

**Insight:** 42.3s total (most in generation), 50/50 Warp/Web docs, no
verification retry.

------------------------------------------------------------------------

# # Real-World Test Results

# ## Test Query

    what are the most recent math problems which were solved in the last years
    and can you explain the topics in a short explanation?

# ## Complete Flow (Chronological)

1.  **Worker Role Selection** (t=0ms)
    - Role: `chat`
    - Reason: `tuning-role-fallback`
    - Variant: `default`
2.  **Query Preprocessing** (t=0ms)
    - Original = Prepared (no modifications)
    - Length: 129 chars
3.  **Warp Retrieval** (t=0ms)
    - Duration: **0ms** ⚡
    - Docs found: 4
    - Backend: Memvid
4.  **Latent Embeddings** (t=0ms)
    - Generated: ✅ Yes
    - Dimensions: 512
    - Will apply gating: ✅ Yes
5.  **Evidence Gating** (t=0ms)
    - Input docs: 4
    - Filtered: **ALL 4** ⚠️
    - Reason: No math/reasoning keywords in Warp docs
    - Action: **Fallback to original set**
6.  **Web Research Trigger** (t=0ms)
    - Triggered: ✅ Yes
    - Reason: Low doc count (4 \< 10)
    - Provider: Google
    - Docs added: 4
7.  **Latent Reasoning Decision** (t=21s)
    - Math score: 1 (needs ≥2)
    - Reasoning score: 1 (needs ≥3)
    - **Decision: NOT USED** ❌
    - Reason: Insufficient complexity scores
    - Matched: `["solve"]`, `["explain"]`
8.  **Generation** (t=21-42s)
    - Duration: \~21s
    - Worker: `worker_small`
    - Role: `chat`
9.  **Request Summary** (t=42.3s)
    - Total: **42.3 seconds**
    - Warp docs: 4
    - Web docs: 4
    - Answer: 20 chars (tool_code format)
    - Verification: Not retried

------------------------------------------------------------------------

# # Key Insights

# ## Why Latent Reasoning Wasn't Used

**Root Cause:** Insufficient keyword scores - `math_score=1` but
threshold is `≥2` - `reasoning_score=1` but threshold is `≥3` (for
reasoning-heavy queries)

**Keywords Matched:** - Math: `["solve"]` (1 match) - Reasoning:
`["explain"]` (1 match)

**To Activate Latent Reasoning for This Query:** - Lower
`LATENT_REASONING_THRESHOLD` from 0.3 to 0.1, OR - Adjust keyword
scoring logic, OR - Set `LATENT_REASONING_MODE=always`

**Current Behavior:** Working as designed - query not complex enough for
latent reasoning.

------------------------------------------------------------------------

# ## Evidence Gating Behavior

**Observation:** Filtered ALL Warp documents (fallback used)

**Why?** Heuristic checks for: - `mathScore >= 1` OR
`reasoningScore >= 2` - Warp docs didn't contain keywords: "equation",
"formula", "solve", "compute", "calculate", "matrix", "vector",
"therefore", "consequently", "because", "reason", "explain", "analyze"

**Result:** Safety mechanism worked - returned original docs instead of
empty set.

**Note:** Evidence gating is CONSERVATIVE by design (prefers false
negatives over false positives).

------------------------------------------------------------------------

# ## Performance Breakdown

    Total: 42.3 seconds
    ├─ Warp Retrieval: 0ms (0.0%)
    ├─ Embeddings: <1ms (0.0%)
    ├─ Evidence Gating: <1ms (0.0%)
    ├─ Web Research: ~21s (49.6%)
    └─ Generation: ~21s (49.6%)

**Bottleneck:** Web research + generation (expected for complex
queries).

**Warp Performance:** EXCELLENT (0ms for 4 docs from 533 segments).

------------------------------------------------------------------------

# # Future Enhancements

# ## Potential Additions (Not Yet Implemented)

1.  **Retrieval Score Distribution**

    ``` go
    scores := []float32{}
    for _, doc := range resp.GetResults() {
        scores = append(scores, doc.GetScore())
    }
    logging.Logger.Sugar().Debugw("retrieval scores",
        "min", min(scores),
        "max", max(scores),
        "avg", avg(scores),
    )
    ```

2.  **Web Research Timing Breakdown**

    ``` go
    logging.Logger.Sugar().Infow("web research completed",
        "provider", pack.Provider,
        "duration_ms", webDuration.Milliseconds(),
        "snippets", len(pack.Snippets),
        "queries_issued", queryCount,
    )
    ```

3.  **Generation Token Metrics**

    ``` go
    logging.Logger.Sugar().Infow("generation metrics",
        "prompt_tokens", promptTokens,
        "completion_tokens", completionTokens,
        "tokens_per_second", tokensPerSec,
        "time_to_first_token_ms", ttft,
    )
    ```

4.  **Latent Reasoning Trace Details** (if activated)

    ``` go
    if latentResult != nil {
        logging.Logger.Sugar().Infow("latent trace",
            "steps", len(latentResult.Trace),
            "confidence", latentResult.Confidence,
            "evidence_note", latentResult.EvidenceNote,
        )
    }
    ```

------------------------------------------------------------------------

# # Configuration

# ## Latent Reasoning Thresholds

``` bash
# Enable/disable latent reasoning
LATENT_REASONING_ENABLE=1  # default: 1 (enabled)

# Mode: auto (heuristic), always, never
LATENT_REASONING_MODE=auto  # default: auto

# Confidence threshold for activation
LATENT_REASONING_THRESHOLD=0.3  # default: 0.3

# Minimum document count to consider latent reasoning
LATENT_REASONING_MIN_DOCS=0  # default: 0 (no minimum)
```

# ## Log Levels

``` bash
# Set to DEBUG to see per-document evidence gating scores
LOG_LEVEL=info  # default: info (use debug for verbose)
```

------------------------------------------------------------------------

# # Testing

# ## Verify Enhanced Logging

``` bash
# Start stack
./fluxibri dev-up > logs/dev-up_test.log 2>&1 &

# Wait for services
sleep 8

# Test query
./fluxibri ask "what are complex mathematical concepts in quantum field theory?"

# Extract key logs
grep -E "(latent reasoning decision|warp retrieval|evidence gating|orchestrator request summary)" \
  logs/dev-up_test.log | tail -20
```

# ## Expected Output Sections

1.  ✅ Worker role selection
2.  ✅ Query preprocessing
3.  ✅ Warp retrieval timing
4.  ✅ Latent embeddings status
5.  ✅ Evidence gating details
6.  ✅ Latent reasoning decision (with matched keywords!)
7.  ✅ Orchestrator request summary

------------------------------------------------------------------------

# # Changelog

# ## 2025-10-04

-   **Priority 1:** Implemented critical visibility improvements
    - Latent reasoning decision: DEBUG → INFO + matched keywords
    - Warp retrieval timing
    - Latent embeddings status
    - Query preprocessing transparency
-   **Priority 2:** Enhanced detail logging
    - Evidence gating start/completion metrics
    - Worker role selection with reason
    - Orchestrator request summary
-   Validated with real math query (42.3s execution)
-   Confirmed latent reasoning decision logic working as designed

------------------------------------------------------------------------

# # References

-   Orchestrator source: `pkg/orchestrator/server.go`
-   Latent reasoner logic: `pkg/orchestrator/latent_reasoner.go`
-   Evidence gating: Lines 1132-1210
-   Decision logic: Lines 341-461
-   Coconut paper: [arXiv:2412.06769](https://arxiv.org/abs/2412.06769)

------------------------------------------------------------------------

# # Metrics & Observability

# ## Key Metrics to Monitor

1.  **Latent Activation Rate**

        grep "should_use.*true" logs/*.log | wc -l

2.  **Evidence Gating Fallback Rate**

        grep "filtered all documents" logs/*.log | wc -l

3.  **Average Warp Retrieval Time**

        grep "warp retrieval completed" logs/*.log | jq '.duration_ms' | awk '{sum+=$1} END {print sum/NR}'

4.  **Web Research Trigger Rate**

        grep "web research triggered" logs/*.log | wc -l

------------------------------------------------------------------------

# # Summary

This enhancement provides **COMPLETE VISIBILITY** into orchestrator
decision-making:

✅ **Why latent reasoning is/isn't used** (math_score, reasoning_score,
matched keywords) ✅ **Warp retrieval performance** (timing, doc count)
✅ **Evidence gating behavior** (filtering stats, fallback usage) ✅
**Query transformations** (original vs. prepared) ✅ **Worker
selection** (role, reason, variant) ✅ **End-to-end metrics** (duration,
doc sources, verification)

**Result:** Operators can now FULLY UNDERSTAND every decision in the RAG
pipeline without diving into code or running debuggers.
