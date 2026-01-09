---
title: "Worker Cascade Metrics - Quick Reference"
updated: 2026-01-09
---

# Worker Cascade Metrics - Quick Reference

# # 🎯 Trigger Matrix

  -------------------------------------------------------------------------------------------
  Trigger Type        Condition                       Action        Preserve Context?
  ------------------- ------------------------------- ------------- -------------------------
  **Confidence**      `answer_conf < threshold` AND   Escalate to   ✅ Yes (partial answer)
                      `tier != "big"`                 next tier     

  **Timeout**         Worker exceeds                  Escalate to   ✅ Yes (if any output)
                      `complexity.TimeoutSeconds()`   next tier     

  **Enqueue Fail**    Job enqueue error AND           Escalate to   ❌ No
                      `tier != "big"`                 next tier     

  **Terminal**        Current tier is `"big"`         Return result N/A
                                                      (no           
                                                      escalation)   
  -------------------------------------------------------------------------------------------

# # 📊 Confidence Thresholds

    Query Complexity    Initial Tier    Threshold    Rationale
    ─────────────────────────────────────────────────────────────
    Simple              micro           0.70         Tolerant (cheap tier)
    Medium              small           0.85         Strict (avoid costly big)
    Complex             big             1.00         Never escalate (terminal)

# # ⏱️ Timeout Configuration

    Complexity    Tier      Timeout    Expected Output      Vulkan Perf
    ────────────────────────────────────────────────────────────────────
    Simple        micro     10s        ~23 tokens           @ 2.34 t/s
    Medium        small     30s        ~70 tokens           @ 2.34 t/s
    Complex       big       180s       ~420 tokens          @ 2.34 t/s

# # 🧮 Confidence Calculation

``` go
base_confidence = {
    "micro": 0.6,
    "small": 0.75,
    "big":   0.9
}

// Apply penalties
IF len(answer) < 50:     confidence *= 0.7
IF len(answer) < 100:    confidence *= 0.85

IF uncertainty_detected: confidence *= 0.6
// Markers: "not sure", "don't know", "maybe", "vielleicht", "peut-être"

// Cap
confidence = min(confidence, 0.95)
```

# # 🔍 Complexity Detection

# ## Pattern Priority (evaluated in order)

1.  **Simple Patterns** (micro tier)

        "What is X?"
        "Who is Y?"
        "Define Z"
        "Opening hours"

        CONDITION: < 50 tokens AND context > 0

2.  **Complex Patterns** (big tier) - **Checked BEFORE Medium!**

        "Write a/an X"
        "Explain how/why"
        "Compare X and Y"
        "Step-by-step"
        "Design/Develop/Implement"

3.  **Medium Patterns** (small tier)

        "Summarize X"
        "Describe Y"
        "List the X" (longer than simple list)

# ## Heuristic Fallbacks

    IF question_marks > 2:                      → Complex
    IF sentences > 3:                           → Complex
    IF words > 30:                              → Complex
    IF special_char_density > 0.15:             → Complex (code/formulas)

    IF words < 10 AND context > 0:              → Simple
    IF words < 10 AND context = 0:              → Medium

    IF context > 5 AND words < 15:              → Simple

    DEFAULT:                                    → Medium (most RAG queries)

# # 📡 Redis Events (Pub/Sub)

**Channel Pattern**: `status:<job_id>`

    CASCADE_START       → Initial tier selection
    CASCADE_ATTEMPT     → Worker enqueue (attempt #N)
    CASCADE_CONFIDENCE  → Confidence check result
    CASCADE_ESCALATE    → Tier escalation triggered
    CASCADE_COMPLETE    → Final result

# # 🐛 Debugging Commands

# ## 1. Full Cascade Flow

``` bash
docker logs orchestrator | grep -E "(CASCADE_|worker tier)" | tail -50
```

# ## 2. Confidence Decisions

``` bash
docker logs orchestrator | grep "CASCADE_CONFIDENCE" | jq '{tier, confidence, threshold, decision}'
```

# ## 3. Timeout Issues

``` bash
docker logs orchestrator | grep -iE "(deadline exceeded|context canceled)" -B5 -A5
```

# ## 4. Real-time Events

``` bash
docker exec -it redis redis-cli
> PSUBSCRIBE status:*
```

# ## 5. Cascade Performance Stats

``` bash
docker logs orchestrator | grep "CASCADE_COMPLETE" | \
  jq '{tier: .final_tier, attempts, latency_ms: .total_latency_ms, confidence: .final_confidence}'
```

# # 🚨 Common Issues & Fixes

# ## Issue 1: "context canceled" during cascade

**Symptom**: Small tier timeout → big tier enqueue fails with "context
canceled"

**Root Cause**: Client timeout \< (small_timeout + big_timeout)

**Fix**:

``` bash
# Option A: Increase client timeout
ASK_TIMEOUT=600  # 10 minutes

# Option B: Reduce tier timeouts
JOB_TIMEOUT_SMALL=15
JOB_TIMEOUT_BIG=120
```

# ## Issue 2: Too many escalations (high cost)

**Symptom**: `attempts > 1` in most CASCADE_COMPLETE events

**Root Cause**: Thresholds too strict OR micro/small models too weak

**Fix**:

``` bash
# Tune complexity detection (make queries "simpler")
# OR
# Lower confidence thresholds (accept more micro/small answers)
# Edit: pkg/orchestrator/query_complexity.go
```

# ## Issue 3: Always escalates to big (poor routing)

**Symptom**: `final_tier: "big"` in 90%+ of queries

**Root Cause**: Confidence estimation too pessimistic

**Fix**:

``` go
// Edit: pkg/orchestrator/worker_cascade.go:estimateConfidence()
// Increase base_confidence OR reduce penalties
baseConfidence := map[string]float64{
    "micro": 0.7,  // was 0.6
    "small": 0.85, // was 0.75
    "big":   0.95, // was 0.9
}
```

# # 📈 Performance Metrics

# ## Cost Efficiency Score

    cost_score = (tier_cost_factor * attempts) / total_latency_ms

    Tier Costs (relative):
      micro: 1x
      small: 3x
      big:   10x

    Goal: Minimize cost_score while maintaining quality

# ## Optimal Cascade Profile

    Simple queries:   90% micro,   10% small,  0% big
    Medium queries:   20% micro,   70% small,  10% big
    Complex queries:   0% micro,   10% small,  90% big

------------------------------------------------------------------------

**See Also**: -
[Worker_Cascade_Mechanics.md](./Worker_Cascade_Mechanics.md) - Full
details -
[Worker_Cascade_Architecture.md](./Worker_Cascade_Architecture.md) -
Design rationale
