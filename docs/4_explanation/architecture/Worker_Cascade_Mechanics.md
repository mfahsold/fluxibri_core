---
title: "Worker Cascade Mechanics -- Deep Dive"
updated: 2026-01-09
---

# Worker Cascade Mechanics -- Deep Dive

# # 🎯 Executive Summary

The Worker Cascade uses FrugalGPT-style progressive routing across three
tiers (`micro → small → big`). Every request begins on the cheapest
viable worker, then escalates only when confidence drops below the
complexity threshold or when operational safeguards (timeouts, enqueue
failures) require it. Partial context and intermediate answers are
preserved across tiers, so escalations never discard useful work.

------------------------------------------------------------------------

# # 📊 Escalation Triggers

  ------------------------------------------------------------------------------------------------------------------
  Trigger          Condition                                                Action       Preserve Context
  ---------------- -------------------------------------------------------- ------------ ---------------------------
  **Confidence**   `answer_confidence < complexity.ConfidenceThreshold()`   Escalate to  ✅ Yes
                   and `tier != "big"`                                      the next     
                                                                            tier         

  **Timeout**      Worker runtime exceeds `complexity.TimeoutSeconds()`     Escalate to  ✅ Yes (if output exists)
                                                                            the next     
                                                                            tier         

  **Enqueue        Redis enqueue fails and `tier != "big"`                  Escalate to  ❌ No -- job must be
  failure**                                                                 the next     rebuilt
                                                                            tier         

  **Terminal       Current tier is `"big"`                                  Return       N/A
  tier**                                                                    latest       
                                                                            answer       
  ------------------------------------------------------------------------------------------------------------------

Confidence thresholds and timeouts are derived from empirical latency
studies (2.34 tokens/s Vulkan baseline):

    Complexity    Initial Tier    Threshold    Timeout (s)
    ──────────────────────────────────────────────────────
    Simple        micro           0.70         10
    Medium        small           0.85         30
    Complex       big             1.00         180

------------------------------------------------------------------------

# # 🧮 Confidence Estimation

*Source: `pkg/orchestrator/worker_cascade.go:estimateConfidence()`*

``` go
baseConfidence := map[string]float64{
    "micro": 0.60,
    "small": 0.75,
    "big":   0.90,
}
```

Penalties are applied multiplicatively:

-   **Answer length**
    - `< 50 chars`: `confidence *= 0.70`
    - `< 100 chars`: `confidence *= 0.85`
-   **Uncertainty cues** (any locale): `confidence *= 0.60`
    - Phrases such as "I'm not sure", "I don't know", "maybe", plus
        multilingual variants (`„ich weiß nicht“`, `„peut-être“`, etc.)
-   **Cap**: `confidence = min(confidence, 0.95)`

**Example** -- `small` tier answer (150 chars) containing "I'm not
sure":

    Base            0.75
    Length penalty  1.00
    Uncertainty     0.60
    ───────────────────
    Final           0.45  (< threshold 0.85 → escalate)

------------------------------------------------------------------------

# # 🧠 Query Complexity Detection

*Source:
`pkg/orchestrator/query_complexity.go:evaluateQueryComplexity()`*

Factors combine regex intent detection, token heuristics, retrieved
context volume, and special character density. Priority order:

1.  **Simple patterns** (`micro` tier): "What is X?", "Who is Y?",
    "Define Z" (requires context and \< 50 tokens)
2.  **Complex patterns** (`big` tier): generation-heavy intents ("Write
    a ...", "Explain how ...", "Compare X and Y", "Step-by-step
    instructions")
3.  **Medium patterns** (`small` tier): narrative or summarisation tasks
    ("Summarize ...", "Describe ...", "List ...")

Fallback heuristics:

    question_marks > 2              → Complex
    sentences > 3                   → Complex
    words > 30                      → Complex
    special_char_density > 0.15     → Complex (code / math)
    words < 10 and context > 0      → Simple
    words < 10 and context == 0     → Medium
    context > 5 and words < 15      → Simple
    Default                         → Medium

------------------------------------------------------------------------

# # 📡 Status Telemetry (Redis Pub/Sub)

The orchestrator publishes JSON events per job on `status:<job_id>`:

-   `CASCADE_START` -- initial complexity, tier, threshold, timeout
-   `CASCADE_ATTEMPT` -- enqueue attempt with tier, attempt number,
    timeout, partial context flag
-   `CASCADE_CONFIDENCE` -- observed confidence, threshold, decision
    (accept / escalate)
-   `CASCADE_ESCALATE` -- source tier, destination tier, reason
-   `CASCADE_COMPLETE` -- final tier, attempt count, total latency,
    final confidence

Example payload (`CASCADE_ESCALATE`):

``` json
{
  "event": "CASCADE_ESCALATE",
  "job_id": "abc123",
  "ts": "2025-10-07T01:24:15.456789Z",
  "from_tier": "small",
  "to_tier": "big",
  "reason": "low_confidence: 0.72 < 0.85",
  "confidence": 0.72
}
```

Structured logs mirror these events via `logging.Logger.Sugar().Infow()`
for quick shell grepping.

------------------------------------------------------------------------

# # 🔄 Cascade Flow (Sequence Diagram)

    Client                Orchestrator           Worker (small)         Worker (big)
      |                        |                       |                      |
      | Ask("complex query")   |                       |                      |
      |----------------------->|                       |                      |
      |                        | evaluateQueryComplexity() → medium            |
      |                        | CASCADE_START (small, τ=0.85, timeout=30s)    |
      |                        | CASCADE_ATTEMPT #1                            |
      |                        | enqueue job ------------------------------->   |
      |                        | wait (30s)              |                      |
      |                        | result (confidence=0.72)|                      |
      |                        | CASCADE_CONFIDENCE      |                      |
      |                        | decision: escalate      |                      |
      |                        | CASCADE_ESCALATE        |                      |
      |                        | CASCADE_ATTEMPT #2      |                      |
      |                        | enqueue + context ------------------------------->
      |                        | wait (180s)                                     |
      |                        | result (confidence=0.91)                         |
      |                        | CASCADE_CONFIDENCE (accept)                     |
      |                        | CASCADE_COMPLETE (tier=big, attempts=2)         |
      | response               |                                                 |
      |<-----------------------|                                                 |

------------------------------------------------------------------------

# # 🐛 Debugging Cheatsheet

# Follow cascade events
    docker exec -it redis redis-cli PSUBSCRIBE status:*

# Inspect confidence decisions
    docker logs orchestrator | grep "CASCADE_CONFIDENCE" | \
      jq '{tier, confidence, threshold, decision}'

# Investigate timeouts / cancellations
    docker logs orchestrator | grep -iE "(deadline exceeded|context canceled)" -B5 -A5

Common pitfalls:

1.  **Client deadline \< tier timeouts** -- increase `ASK_TIMEOUT` or
    lower tier timeouts.
2.  **Frequent escalations** -- adjust base confidence / penalties or
    revisit complexity thresholds.
3.  **Always escalates to big** -- tune `estimateConfidence()` (raise
    base scores or relax penalties).

------------------------------------------------------------------------

# # 📈 At-a-Glance KPIs

Track effectiveness with:

-   `CASCADE_COMPLETE` latency and `attempts` histograms
-   Acceptance ratio per tier (`final_tier` distribution)
-   Cost proxy: `(tier_cost_factor * attempts) / total_latency_ms` with
    default cost factors `{micro:1, small:3, big:10}`

When the acceptance ratio on micro/small drops, revisit confidence
penalties or refresh the worker models.

------------------------------------------------------------------------

# # 📚 Related Material

-   `docs/4_explanation/architecture/Worker_Cascade_Architecture.md`
    (overview)
-   `docs/4_explanation/architecture/cascade_metrics_quick_ref.md` (one-page
    cheatsheet)
-   `pkg/orchestrator/worker_cascade.go` and
    `pkg/orchestrator/query_complexity.go`
