---
title: "Phase 1 Quick Test Reference"
summary: Rapid checklist for verifying Phase 1 functionality.
updated: 2025-10-30
---

# PHASE 1 QUICK TEST REFERENCE

**Last Updated**: October 22, 2025 **Status**: ✅ Ready to test
**Commit**: 5bfda87f

------------------------------------------------------------------------

# # 🚀 30-Second Start Guide

``` bash
# Terminal 1: Verify system is ready
docker compose -f deploy/compose/docker-compose.yml ps
# Should show: ollama (running), redis (running), orchestrator (optional)

# Terminal 2: Start orchestrator with ollama backend
cd /home/codeai/fluxibri_core
FLUXIBRI_BACKEND=ollama go run ./cmd/orchestrator/main.go

# Terminal 3: Test tier selection (in another shell)
./fluxibri ask "What is 2+2?"
./fluxibri ask "Explain how machine learning transformers work in detail"
```

------------------------------------------------------------------------

# # 🧪 Test Queries to Verify Tier Selection

# ## Test 1: Simple Query → Micro Tier

``` bash
./fluxibri ask "What is 2+2?"
```

**Expected Logs**: `[TIER_SELECTION] Query analyzed ... tier=micro`
**Expected Score**: \< 0.3 **Backend**: Ollama (fastest, 4-5s)

# ## Test 2: Medium Query → Small Tier

``` bash
./fluxibri ask "Explain how neural networks learn from data and update weights"
```

**Expected Logs**: `[TIER_SELECTION] ... tier=small` **Expected Score**:
0.3-0.6 **Backend**: ollama Small (8-10s)

# ## Test 3: Complex Query → Big Tier

``` bash
./fluxibri ask "Design a comprehensive real-time sentiment analysis system with multi-modal support, edge deployment constraints, and microservice architecture patterns. Include data preprocessing, model selection, deployment strategy, and monitoring considerations."
```

**Expected Logs**: `[TIER_SELECTION] ... tier=big` **Expected Score**: ≥
0.6 **Backend**: ollama Big (15-20s)

------------------------------------------------------------------------

# # 📊 Verify Metrics

# ## Check Prometheus Metrics (Port 9000)

``` bash
# Open in browser or curl
curl http://localhost:9000/metrics | grep fluxibri_tier

# Expected output:
# fluxibri_tier_selections_total{tier="micro"} 2
# fluxibri_tier_selections_total{tier="small"} 1
# fluxibri_tier_selections_total{tier="big"} 1
# fluxibri_tier_complexity_score_bucket{tier="micro",le="0.1"} 2
```

------------------------------------------------------------------------

# # 🔍 Verify Tier Selection in Logs

# ## Check for \[TIER_SELECTION\] markers

``` bash
# Live logs from orchestrator
docker logs -f fluxibri-orchestrator-1 | grep "TIER_SELECTION"

# Should output:
# [TIER_SELECTION] Query analyzed (len=11, words=4, complex=false, score=0.0, tier=micro)
# [TIER_SELECTION] Query analyzed (len=95, words=15, complex=false, score=0.45, tier=small)
# [TIER_SELECTION] Query analyzed (len=250, words=40, complex=true, score=0.85, tier=big)
```

------------------------------------------------------------------------

# # 🐛 Debugging

# ## If tier selection doesn't appear

1.  Check orchestrator is running: `docker ps | grep orchestrator`
2.  Check ollama is reachable: `curl http://localhost:8080/v1/models`
3.  Check Redis is running: `redis-cli ping` (should return PONG)
4.  Check logs: `docker logs fluxibri-orchestrator-1 | grep -i error`

# ## If metrics aren't updating

1.  Verify Prometheus metrics endpoint:
    `curl http://localhost:9000/metrics | head -20`
2.  Check tiering logic is being called: Search for `selectWorkerTier`
    in logs
3.  Verify metrics registration: Look for prometheus imports in
    `server.go`

# ## If wrong tier is selected

1.  Verify complexity scoring algorithm in `server.go` line 664-717
2.  Check `analyzeQueryComplexity()` returns correct `isComplex` flag
3.  Verify tier boundaries: `< 0.3 (micro)`, `0.3-0.6 (small)`,
    `≥ 0.6 (big)`

------------------------------------------------------------------------

# # 📈 Scoring Algorithm Reference

**Tier Selection Score** (0.0 - 1.0):

-   **Query Length** (0-0.3 points):
    - `> 500 chars`: +0.3
    - `> 200 chars`: +0.15
    - `≤ 200 chars`: +0.0
-   **Word Count** (0-0.3 points):
    - `> 30 words`: +0.3
    - `> 15 words`: +0.15
    - `≤ 15 words`: +0.0
-   **Complexity Flag** (0-0.4 points):
    - `isComplex == true`: +0.4
    - `isComplex == false`: +0.0

**Tier Assignment**:

-   `score < 0.3`: **MICRO** (Ollama, \~4-5s)
-   `0.3 ≤ score < 0.6`: **SMALL** (ollama Small, \~8-10s)
-   `score ≥ 0.6`: **BIG** (ollama Big, \~15-20s)

------------------------------------------------------------------------

# # 📁 Files to Review

-   **Implementation**: `pkg/orchestrator/server.go` (lines 664-717)
-   **Integration**: `pkg/orchestrator/parallel_orchestrator.go` (lines
    169-174)
-   **Metrics**: `pkg/orchestrator/server.go` (lines 2740-2767)
-   **Details**: `PHASE1_IMPLEMENTATION_COMPLETE.md`

------------------------------------------------------------------------

# # ✅ Success Criteria

-   [ ] Orchestrator starts without errors
-   [ ] Simple query routes to micro tier (\< 0.3 score)
-   [ ] Medium query routes to small tier (0.3-0.6 score)
-   [ ] Complex query routes to big tier (≥ 0.6 score)
-   [ ] Prometheus metrics increment for each query
-   [ ] Logs show `[TIER_SELECTION]` markers
-   [ ] No backend connection errors
-   [ ] Response times match tier expectations

------------------------------------------------------------------------

# # 🎯 Next Steps

After verifying Phase 1 works:

1.  Commit any test logs or findings
2.  Proceed to Phase 2: Worker Selection + Execution (3 days)
3.  Review `PHASE_EXECUTION_ROADMAP.md` for Phase 2 details

**Current Status**: ✅ Phase 1 complete, ready for testing
