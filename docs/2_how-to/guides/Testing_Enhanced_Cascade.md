---
title: "Testing the Enhanced Worker Cascade"
updated: 2026-01-09
---

# Testing the Enhanced Worker Cascade

# # 🎯 What Changed

1.  **Client Timeout**: Increased from 180s → 600s (10 minutes)
2.  **Comprehensive Logging**: Every cascade stage now logs detailed
    metrics
3.  **Real-time Monitoring**: New script for live cascade observation

# # 📋 Quick Start

# ## 1. Rebuild Services (REQUIRED)

``` bash
# Rebuild with new timeout configuration and logging
./scripts/quickstart.sh --force-build --prebuild-all --skip-tests

# Expected: ~5-10 minutes
# - Rebuild Go binaries with new logging
- Recreate Docker images with ASK_TIMEOUT=600
# - All services will use enhanced cascade logging
```

# ## 2. Start Stack

``` bash
# Start with Quick Up (recommended)
./fluxibri up --quick

# OR: Use non-interactive mode for scripts
./fluxibri up --non-interactive

# Expected:
# ✅ All containers healthy
# ✅ Workers heartbeating every 30s
# ✅ Orchestrator ready on port 9000
```

# ## 3. Monitor Cascade (Terminal 1)

``` bash
# Start real-time cascade monitor
./scripts/monitor_cascade.sh

# You'll see color-coded events:
# 🔀 GREEN  = CASCADE INITIATED
# 📤 BLUE   = Enqueuing to tier
# ✅ GREEN  = Tier completed
# ⚠️  YELLOW = Low confidence, escalating
# 🧮 CYAN   = Confidence calculation
# 🏁 GREEN  = CASCADE COMPLETE
```

# ## 4. Test Queries (Terminal 2)

# ### Test 1: Simple Query (Should use micro tier)

``` bash
./fluxibri ask "What is Redis?"

# Expected cascade:
# - Complexity: simple
# - Initial tier: micro
# - Timeout: 10s
# - Likely result: micro tier success (no escalation)
```

# ### Test 2: Medium Query (Should use small tier)

``` bash
./fluxibri ask "Summarize the benefits of using vector databases for RAG applications"

# Expected cascade:
# - Complexity: medium
# - Initial tier: small
# - Timeout: 30s
# - Possible escalation if confidence < 0.85
```

# ### Test 3: Complex Query (Should use big tier)

``` bash
./fluxibri ask "Write a detailed comparison between FAISS and Warp-Core vector indexing approaches, including performance characteristics and use cases"

# Expected cascade:
# - Complexity: complex
# - Initial tier: big
# - Timeout: 180s
# - No escalation (big is terminal tier)
```

# ### Test 4: Trigger Escalation (Low confidence)

``` bash
./fluxibri ask "Maybe explain something, I'm not sure what exactly"

# Expected cascade:
# - Uncertainty markers detected ("maybe", "not sure")
# - Confidence penalty applied (×0.6)
# - Likely escalation: micro → small → big
```

# # 📊 What to Look For

# ## In Monitor Output (Terminal 1)

**Successful Cascade (No Escalation)**:

    🔀 WORKER CASCADE INITIATED {
        "job_id": "abc123",
        "initial_tier": "small",
        "confidence_threshold": 0.85,
        "max_cascade_duration_estimate": 210,
        "query_length": 42
    }

    📤 Enqueuing to worker tier {
        "tier": "small",
        "timeout_sec": 30,
        "elapsed_ms": 5
    }

    🧮 Confidence estimation {
        "tier": "small",
        "base_confidence": 0.75,
        "length_penalty": 1.0,
        "uncertainty_detected": false,
        "final_confidence": 0.75
    }

    ✅ Worker tier completed {
        "tier": "small",
        "confidence": 0.90,
        "confidence_delta": 0.05,  # ABOVE threshold
        "tier_latency_ms": 3200
    }

    🏁 CASCADE_COMPLETE {
        "final_tier": "small",
        "attempts": 1,
        "total_latency_ms": 3215,
        "confidence_surplus": 0.05
    }

**Escalated Cascade (Low Confidence)**:

    🔀 WORKER CASCADE INITIATED {
        "initial_tier": "small",
        "confidence_threshold": 0.85
    }

    📤 Enqueuing to worker tier {"tier": "small"}

    🧮 Confidence estimation {
        "tier": "small",
        "base_confidence": 0.75,
        "uncertainty_detected": true,  # "maybe" in query
        "uncertainty_penalty": 0.6,
        "final_confidence": 0.45
    }

    ⚠️  Low confidence, escalating to next tier {
        "current_tier": "small",
        "next_tier": "big",
        "confidence": 0.45,
        "confidence_gap": 0.40,  # 0.85 - 0.45
        "will_preserve_context": true
    }

    📤 Enqueuing to worker tier {
        "tier": "big",
        "partial_context_length": 87,  # Preserved from small
        "elapsed_ms": 3500
    }

    ✅ Worker tier completed {
        "tier": "big",
        "confidence": 0.92,
        "confidence_delta": 0.07,  # ABOVE threshold
        "answer_preview": "Based on the context, I can explain that...",
        "tier_latency_ms": 8200
    }

    🏁 CASCADE_COMPLETE {
        "final_tier": "big",
        "attempts": 2,
        "escalated": true,
        "total_latency_ms": 11750
    }

# ## In Query Output (Terminal 2)

**Before (Old Behavior)**:

    ERROR: Ask finished in 4m47s (code=Internal)
    Error: rpc error: code = Internal desc = context canceled

**After (Fixed)**:

    Answer: Redis is an in-memory data structure store...
    <end_of_turn>

    [Query completed in 3.5s]

# # 🔍 Debugging Cascade Issues

# ## Check Timeout Configuration

``` bash
# Verify ASK_TIMEOUT is set
grep ASK_TIMEOUT .env

# Expected: ASK_TIMEOUT=600
```

# ## Check Worker Tier Timeouts

``` bash
# Verify tier-specific timeouts
grep JOB_TIMEOUT .env

# Expected:
# JOB_TIMEOUT_MICRO=10
# JOB_TIMEOUT_SMALL=30
# JOB_TIMEOUT_BIG=180
```

# ## View Confidence Calculation Details

``` bash
# Enable DEBUG logging
docker logs orchestrator | grep "Confidence estimation"

# Shows:
# - base_confidence (0.6/0.75/0.9 by tier)
# - length_penalty (0.7/0.85/1.0)
# - uncertainty_detected (true/false)
# - final_confidence (capped at 0.95)
```

# ## Extract Cascade Metrics

``` bash
# Get all cascade completions with metrics
docker logs orchestrator | grep CASCADE_COMPLETE | jq '{
    tier: .final_tier,
    attempts,
    latency_ms: .total_latency_ms,
    confidence: .final_confidence,
    escalated
}'

# Example output:
# {
# "tier": "small",
# "attempts": 1,
# "latency_ms": 3215,
# "confidence": 0.90,
# "escalated": false
# }
```

# # 📈 Performance Expectations

**Optimal Cascade Profile** (after tuning): - Simple queries: 90% micro,
10% small, 0% big - Medium queries: 20% micro, 70% small, 10% big -
Complex queries: 0% micro, 10% small, 90% big

**Latency Targets**: - Micro tier: \<1s (FAQ lookups) - Small tier: 2-5s
(RAG tasks) - Big tier: 8-15s (complex generation)

**Cost Efficiency** (relative): - Micro: 1x cost per query - Small: 3x
cost per query - Big: 10x cost per query

# # 📡 Prometheus Metrics

Exported counters/histograms for the cascade and latent steering paths:

-   `latent_steering_applied_total{tier="micro|small|big|unknown"}` --
    count of sessions where steering advice was successfully applied.
-   `latent_steering_gain{tier=...}` -- observed gain distribution per
    tier (check for spikes \>0.4 as they often correlate with aggressive
    steering).
-   `cascade_attempts_total{tier=...}` -- every tier attempt counted,
    useful for spotting workload mix shifts.
-   `cascade_escalations_total{from_tier=...,to_tier=...,reason="enqueue_failed|worker_error|result_unmarshal_failed|low_confidence"}`
    -- track why escalations fire.
-   `cascade_completions_total{tier=...}` /
    `cascade_failures_total{tier=...}` -- success vs failure tally by
    tier.

Query example:

``` bash
# Escalation breakdown for the last hour
promtool query instant http://localhost:9090 \
  'increase(cascade_escalations_total[1h])'
```

# # ✅ Regression Checklist

1.  **Unit tests**

    ``` bash
    go test ./pkg/orchestrator ./pkg/simpleworker
    ```

    - Verifies cascade metrics wiring and steering hooks compile with
        stubs.

2.  **End-to-end smoke**

    ``` bash
    ./fluxibri ask "Explain Redis in one sentence"
    ./fluxibri ask "Summarize the benefits of vector databases for RAG"
    ./fluxibri ask "Design a distributed caching hierarchy for ML inference"
    ```

    - Watch `monitor_cascade.sh` for tier transitions and ensure
        Prometheus counters advance.

3.  **Metrics spot-check**

    ``` bash
    curl -s localhost:9090/metrics | grep -E 'latent_steering|cascade_'
    ```

    - Confirm the new series exist and increments match the smoke
        queries.

# # 🐛 Common Issues & Fixes

# ## Issue 1: Still getting "context canceled"

**Cause**: Old containers with 180s timeout

**Fix**:

``` bash
# Rebuild with new timeout
./scripts/quickstart.sh --force-build --prebuild-all --skip-tests

# Verify ASK_TIMEOUT in running container
docker exec orchestrator env | grep ASK_TIMEOUT
# Expected: ASK_TIMEOUT=600
```

# ## Issue 2: Cascade always escalates to big

**Cause**: Confidence thresholds too strict OR heuristics too
pessimistic

**Fix**:

``` bash
# Check confidence calculations in logs
docker logs orchestrator | grep "Confidence estimation" | tail -5

# Look for:
# - Low base_confidence (tier-specific)
# - Aggressive length_penalty (<0.85)
# - Frequent uncertainty_detected (true)

# Adjust thresholds in pkg/orchestrator/query_complexity.go if needed
```

# ## Issue 3: No cascade logs appearing

**Cause**: Log level too high (INFO instead of DEBUG for confidence
details)

**Fix**:

``` bash
# Set DEBUG log level
echo "LOG_LEVEL=DEBUG" >> .env

# Restart orchestrator
docker compose restart orchestrator

# Verify
docker logs orchestrator | grep "Confidence estimation"
```

# # 📚 Next Steps

1.  **Monitor Production**: Watch cascade metrics over time to tune
    thresholds
2.  **Optimize Confidence**: Replace heuristics with model-based
    confidence (llama.cpp logprobs)
3.  **Adaptive Thresholds**: Auto-tune based on historical accuracy
4.  **Speculative Execution**: Start big tier in parallel for
    zero-latency escalation

# # 🔗 References

-   [Worker_Cascade_Mechanics.md](../4_explanation/architecture/Worker_Cascade_Mechanics.md) -
    Deep dive
-   [cascade_metrics_quick_ref.md](../4_explanation/architecture/cascade_metrics_quick_ref.md) -
    Cheatsheet
-   [FrugalGPT Paper](https://arxiv.org/abs/2305.05176) - Research
    foundation
-   [AGENTS.md](../../AGENTS.md) - Development guidelines
