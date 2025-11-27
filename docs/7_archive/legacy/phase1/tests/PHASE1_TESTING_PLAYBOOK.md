---
title: "Phase 1 Testing Playbook"
summary: Full end-to-end verification procedure for Phase 1 tier selection.
updated: 2025-10-30
---

# Phase 1 Testing Playbook - Complete System Verification

**Date**: October 22, 2025 **Objective**: Verify Phase 1 Tier Selection
is working end-to-end **Expected Duration**: 15-20 minutes **Status**:
✅ System ready for testing

------------------------------------------------------------------------

# # 📋 Pre-Testing Checklist

-   [ ] Fluxibri core cloned at `/home/codeai/fluxibri_core`
-   [ ] Docker installed and running
-   [ ] 4-5 GB available disk space (for models)
-   [ ] 4 terminal windows open

------------------------------------------------------------------------

# # 🚀 Stage 1: System Startup (5 minutes)

# ## Step 1.1: Verify Prerequisites

# ### Terminal 1 - Prerequisites Check

``` bash
cd /home/codeai/fluxibri_core

# Check git status
git log --oneline | head -3
# Expected: Should show recent commits including 5bfda87f

# Check code is in place
grep -c "selectWorkerTier" pkg/orchestrator/server.go
# Expected: 4 matches
```

**Output Should Show**:

``` bash
✅ Recent commits visible
✅ selectWorkerTier function found
```

# ## Step 1.2: Verify Build

# ### Terminal 1 - Build Check

``` bash
# Clean build
go build -o cmd/orchestrator/orchestrator ./cmd/orchestrator/
echo "Build exit code: $?"
```

**Expected Output**:

``` bash
Build exit code: 0
```

**Troubleshooting**: If build fails, check `go.mod` dependencies:

``` bash
go mod tidy
go build -o cmd/orchestrator/orchestrator ./cmd/orchestrator/
```

# ## Step 1.3: Start Docker Services

# ### Terminal 2 - Start ollama and Redis

``` bash
cd /home/codeai/fluxibri_core/deploy/compose

# Ensure compose env is loaded
export $(cat .env.compose | xargs)

# Start services
docker compose -f docker-compose.yml up -d redis ollama

# Wait for startup
sleep 5

# Verify services
docker compose ps
```

**Expected Output**:

``` bash
fluxibri-redis-1      redis ...   Up
fluxibri-ollama-1    local ...   Up
```

**Verify ollama is Ready**:

``` bash
# Check ollama health
curl -s http://localhost:8080/v1/models | jq '.' | head -20
```

**Expected**: JSON response with available models

------------------------------------------------------------------------

# # 🧪 Stage 2: Tier Selection Verification (8 minutes)

# ## Step 2.1: Start Orchestrator

**Terminal 3 - Start Orchestrator**

``` bash
cd /home/codeai/fluxibri_core

# Set environment
export FLUXIBRI_BACKEND=ollama
export LOG_LEVEL=debug

# Start orchestrator
./cmd/orchestrator/orchestrator
```

**Expected Output** (within 5-10 seconds):

    [INFO] Orchestrator server starting on port 9000
    [INFO] Redis connected: localhost:6379
    [INFO] ollama backend configured: http://localhost:8080
    [DEBUG] Tier selection metrics registered
    [INFO] Orchestrator ready

# ## Step 2.2: Run Test Queries

**Terminal 4 - Execute Test Queries**

Create a test script:

``` bash
# !/bin/bash
# test_tier_selection.sh

# Test 1: Simple Query (expect micro)
echo "=== TEST 1: Simple Query (expect MICRO) ==="
echo "Query: 'What is 2+2?'"
./fluxibri ask "What is 2+2?"
sleep 2

# Test 2: Medium Query (expect small)
echo ""
echo "=== TEST 2: Medium Query (expect SMALL) ==="
echo "Query: 'Explain how neural networks learn and update weights during training'"
./fluxibri ask "Explain how neural networks learn and update weights during training"
sleep 2

# Test 3: Complex Query (expect big)
echo ""
echo "=== TEST 3: Complex Query (expect BIG) ==="
echo "Query: 'Design a comprehensive real-time sentiment analysis system with multi-modal support (text, voice, video), edge deployment constraints including latency requirements of <500ms, power consumption limits, and offline fallback capabilities. Include data preprocessing, model selection strategy, deployment architecture using microservices, monitoring and alerting, performance optimization, and handling of edge cases.'"
./fluxibri ask "Design a comprehensive real-time sentiment analysis system with multi-modal support (text, voice, video), edge deployment constraints including latency requirements of <500ms, power consumption limits, and offline fallback capabilities. Include data preprocessing, model selection strategy, deployment architecture using microservices, monitoring and alerting, performance optimization, and handling of edge cases."

echo ""
echo "=== All tests complete ==="
```

Run it:

``` bash
chmod +x test_tier_selection.sh
./test_tier_selection.sh
```

------------------------------------------------------------------------

# # 📊 Stage 3: Verify Tier Selection Happened

# ## Step 3.1: Check Orchestrator Logs

**Terminal 3 - Monitor Logs** (while Terminal 4 runs queries)

``` bash
# In Terminal 3 where orchestrator is running, you should see:

[DEBUG] [TIER_SELECTION] Query analyzed (len=11, words=4, complex=false, score=0.0, tier=micro)
[DEBUG] [TIER_SELECTION] Query analyzed (len=78, words=15, complex=false, score=0.15, tier=small)
[DEBUG] [TIER_SELECTION] Query analyzed (len=350+, words=60+, complex=true, score=0.85, tier=big)
```

**What This Means**: - ✅ selectWorkerTier() is being called - ✅
Scoring algorithm is working - ✅ Tier assignment is correct - ✅
Logging is functional

# ## Step 3.2: Check Prometheus Metrics

**Terminal 4 - Check Metrics**

``` bash
# After test queries complete, check metrics
curl -s http://localhost:9000/metrics | grep fluxibri_tier

# Expected output:
# fluxibri_tier_selections_total{tier="micro"} 1
# fluxibri_tier_selections_total{tier="small"} 1
# fluxibri_tier_selections_total{tier="big"} 1
# fluxibri_tier_complexity_score_bucket{tier="micro",le="+Inf"} 1
# fluxibri_tier_complexity_score_bucket{tier="small",le="+Inf"} 1
# fluxibri_tier_complexity_score_bucket{tier="big",le="+Inf"} 1
```

**Verify Metrics**: - \[ \] 3 counters present (one per tier) - \[ \]
Each counter incremented by 1 - \[ \] Histogram buckets populated

------------------------------------------------------------------------

# # ✅ Stage 4: Verification & Validation

# ## Test Results Table

  Test   Query                              Expected Tier   Expected Score   ✅ Pass
  ------ ---------------------------------- --------------- ---------------- ---------
  1      "What is 2+2?"                     micro           \< 0.3           \[ \]
  2      "Explain neural networks..."       small           0.3-0.6          \[ \]
  3      "Design comprehensive system..."   big             ≥ 0.6            \[ \]

# ## Scoring Verification

**For each test, verify the score calculation**:

    Test 1: "What is 2+2?" (11 chars, 4 words)
    - Length score: 0 (< 200 chars)
    - Words score: 0 (< 15 words)
    - Complexity: false → 0
    - Total: 0.0 ✅ → MICRO

    Test 2: "Explain how neural networks..." (78 chars, 15 words)
    - Length score: 0.15 (> 50 chars, < 200)
    - Words score: 0.15 (~15 words)
    - Complexity: false → 0
    - Total: 0.3 ✅ → SMALL (boundary case)

    Test 3: "Design comprehensive real-time..." (350+ chars, 60+ words)
    - Length score: 0.3 (> 500 chars)
    - Words score: 0.3 (> 30 words)
    - Complexity: true (analyzed as complex query)
    - Total: 0.85 ✅ → BIG

------------------------------------------------------------------------

# # 🔍 Stage 5: Detailed Verification (Optional, 5 minutes)

# ## Step 5.1: Code Review

Verify the implementation is in place:

``` bash
# Check selectWorkerTier function
grep -A 20 "func (s \*Server) selectWorkerTier" pkg/orchestrator/server.go | head -25
```

Expected to see: - \[ \] Function signature correct - \[ \] Complexity
scoring logic present - \[ \] Tier assignment conditionals (\< 0.3, \<
0.6, ≥ 0.6) - \[ \] Metrics recording (tierSelectionCounter,
tierSelectionHistogram) - \[ \] Logging with full context

# ## Step 5.2: Integration Verification

``` bash
# Check integration point
grep -B 3 -A 3 "selectWorkerTier" pkg/orchestrator/parallel_orchestrator.go
```

Expected to see: - \[ \] Call to selectWorkerTier after
analyzeQueryComplexity - \[ \] Context propagation with
contextKeySelectedTier - \[ \] Tier logged in output

# ## Step 5.3: Metrics Registration Verification

``` bash
# Check metrics are registered
grep -A 10 "tierSelectionCounter\|tierSelectionHistogram" pkg/orchestrator/server.go | head -20
```

Expected to see: - \[ \] CounterVec definition with tier label - \[ \]
HistogramVec definition with tier label and buckets - \[ \]
prometheus.MustRegister() calls in init()

------------------------------------------------------------------------

# # 🎯 Success Criteria Checklist

# ## Tier Selection Logic

-   [ ] Simple queries (\< 0.3 score) route to micro tier
-   [ ] Medium queries (0.3-0.6 score) route to small tier
-   [ ] Complex queries (≥ 0.6 score) route to big tier
-   [ ] Score calculation visible in logs

# ## Metrics

-   [ ] Prometheus endpoint responds at localhost:9000/metrics
-   [ ] fluxibri_tier_selections_total counter visible
-   [ ] fluxibri_tier_complexity_score histogram visible
-   [ ] Counters increment with each query

# ## Logging

-   [ ] \[TIER_SELECTION\] markers present in orchestrator logs
-   [ ] Full context logged (length, words, complexity, score, tier)
-   [ ] No error messages related to tier selection

# ## Integration

-   [ ] Queries processed without errors
-   [ ] Correct backend called for each tier (Ollama for micro)
-   [ ] Responses returned to client
-   [ ] No breaking changes to existing functionality

------------------------------------------------------------------------

# # 🐛 Troubleshooting Guide

# ## Issue: No \[TIER_SELECTION\] logs appearing

**Check 1**: Verify orchestrator is running

``` bash
docker ps | grep orchestrator
# OR check Terminal 3 where you started it
```

**Check 2**: Verify log level

``` bash
export LOG_LEVEL=debug
# Restart orchestrator
```

**Check 3**: Verify function is in code

``` bash
grep "selectWorkerTier" pkg/orchestrator/server.go
# Should show 4 matches
```

# ## Issue: Metrics not updating

**Check 1**: Verify Prometheus endpoint

``` bash
curl -s http://localhost:9000/metrics | head -20
# Should return valid Prometheus format
```

**Check 2**: Verify metrics are registered

``` bash
grep "prometheus.MustRegister" pkg/orchestrator/server.go
# Should show 2 lines (counter and histogram)
```

**Check 3**: Check for errors during metrics recording

``` bash
# In orchestrator logs, look for "error.*metric" or "error.*prometheus"
```

# ## Issue: Wrong tier being selected

**Check 1**: Verify scoring algorithm

``` bash
# Compare actual score with calculation:
# For "What is 2+2?" (11 chars, 4 words):
# Expected score = 0.0 → micro ✅
```

**Check 2**: Verify complexity flag

``` bash
# Look in logs for "complex=true" or "complex=false"
# Verify it matches analyzeQueryComplexity output
```

**Check 3**: Verify tier boundaries

``` bash
# Tier thresholds: < 0.3 (micro), 0.3-0.6 (small), ≥ 0.6 (big)
# Check if score is in correct range
```

------------------------------------------------------------------------

# # 📈 Expected Performance

  Metric                      Expected     Threshold
  --------------------------- ------------ -----------------
  Tier selection latency      \< 1ms       ✅
  Query response time         4-20s        Depends on tier
  Metrics recording latency   \< 0.1ms     ✅
  Memory overhead             Negligible   ✅

------------------------------------------------------------------------

# # 📝 Test Report Template

Use this to document your test results:

# # Phase 1 Tier Selection - Test Report

    **Date**: [Today]
    **Tester**: [Your Name]
    **Duration**: [15-20 minutes]

# ## System Verification
    - [ ] Prerequisites check passed
    - [ ] Build successful (0 errors)
    - [ ] Redis running
    - [ ] ollama running
    - [ ] Orchestrator started

# ## Tier Selection Tests
    - [ ] Test 1: Simple query → micro tier ✅
    - [ ] Test 2: Medium query → small tier ✅
    - [ ] Test 3: Complex query → big tier ✅

# ## Metrics Verification
    - [ ] Prometheus endpoint responding
    - [ ] Tier selection counters visible
    - [ ] Counters incremented correctly (3 total)

# ## Logging Verification
    - [ ] [TIER_SELECTION] markers in logs
    - [ ] Full context logged for each query
    - [ ] No error messages

# ## Overall Status
    - [ ] All tests passed ✅
    - [ ] Phase 1 tier selection working correctly
    - [ ] Ready for Phase 2 implementation

# ## Issues Found
    (List any issues or anomalies)

# ## Notes
    (Any additional observations)

------------------------------------------------------------------------

# # ✨ Next Steps After Verification

1.  ✅ Verify all tests pass
2.  Commit test results/findings to git
3.  Review `PHASE_EXECUTION_ROADMAP.md` for Phase 2 details
4.  Begin Phase 2 implementation: Worker Selection + HTTP Execution

------------------------------------------------------------------------

# # 📞 Support

**Questions?** See these documents: - Implementation details:
`PHASE1_IMPLEMENTATION_COMPLETE.md` - Quick reference:
`PHASE1_QUICK_TEST_REFERENCE.md` - Session summary:
`SESSION_COMPLETION_PHASE1.md`

------------------------------------------------------------------------

**Status**: ✅ System ready for testing **Last Updated**: October 22,
2025 **Playbook Version**: 1.0
