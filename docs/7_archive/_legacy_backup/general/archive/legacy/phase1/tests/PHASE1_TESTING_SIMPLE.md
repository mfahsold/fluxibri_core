---
title: "Phase 1 Testing Guide (Simple)"
summary: Quick validation plan for Phase 1 tier selection functionality.
updated: 2025-10-30
---

# Phase 1 Testing Guide - Quick & Simple

**Status**: ✅ Ready to test **Time**: 10-15 minutes **What to Test**:
Tier selection working correctly

------------------------------------------------------------------------

# # Quick Start (Copy & Paste)

# ## Terminal 1: Start Services

``` bash
cd /home/codeai/fluxibri_core/deploy/compose
export $(cat .env.compose | xargs)
docker compose -f docker-compose.yml up -d redis ollama
sleep 5
docker compose ps
```

# ## Terminal 2: Build & Start Orchestrator

``` bash
cd /home/codeai/fluxibri_core
go build -o cmd/orchestrator/orchestrator ./cmd/orchestrator/
export FLUXIBRI_BACKEND=ollama LOG_LEVEL=debug
./cmd/orchestrator/orchestrator
```

# ## Terminal 3: Run Tests

``` bash
cd /home/codeai/fluxibri_core

# Watch orchestrator logs in Terminal 2 for [TIER_SELECTION] markers

# Test 1: Simple (should show tier=micro in logs)
./fluxibri ask "What is 2+2?"

# Test 2: Medium (should show tier=small in logs)
./fluxibri ask "Explain neural networks and how they learn"

# Test 3: Complex (should show tier=big in logs)
./fluxibri ask "Design comprehensive real-time sentiment analysis with multi-modal support edge deployment microservices"

# Check metrics
curl -s http://localhost:9000/metrics | grep fluxibri_tier
```

------------------------------------------------------------------------

# # Expected Results

# ## In Terminal 2 Logs

You should see 3 lines like:

``` bash
[DEBUG] [TIER_SELECTION] Query analyzed (len=11, words=4, complex=false, score=0.0, tier=micro)
[DEBUG] [TIER_SELECTION] Query analyzed (len=78, words=15, complex=false, score=0.15, tier=small)
[DEBUG] [TIER_SELECTION] Query analyzed (len=200+, words=40+, complex=true, score=0.85, tier=big)
```

# ## In Metrics Endpoint

``` bash
curl -s http://localhost:9000/metrics | grep fluxibri_tier
```

Should show:

``` bash
fluxibri_tier_selections_total{tier="micro"} 1
fluxibri_tier_selections_total{tier="small"} 1
fluxibri_tier_selections_total{tier="big"} 1
```

------------------------------------------------------------------------

# # Success Criteria

-   [ ] Logs show \[TIER_SELECTION\] markers for each query
-   [ ] Simple query shows tier=micro
-   [ ] Medium query shows tier=small
-   [ ] Complex query shows tier=big
-   [ ] Metrics counters increment
-   [ ] No errors in orchestrator logs

------------------------------------------------------------------------

# # If Something Breaks

**Orchestrator won't start?**

``` bash
# Check Redis is running
docker compose -f deploy/compose/docker-compose.yml ps redis
# Check ollama is running
docker compose -f deploy/compose/docker-compose.yml ps ollama
# Check ports are free
lsof -i :9000  # Should be empty
```

**No \[TIER_SELECTION\] logs?**

``` bash
# Check function exists in code
grep "selectWorkerTier" pkg/orchestrator/server.go
# Should show 4 matches

# Check it's integrated
grep "selectWorkerTier(query" pkg/orchestrator/parallel_orchestrator.go
# Should show 1 match
```

**Metrics endpoint not responding?**

``` bash
# Check port 9000
curl -s http://localhost:9000/metrics | head
# Should show Prometheus headers

# If not, check logs for error
```

------------------------------------------------------------------------

# # Tier Scoring Reference

  Query                              Chars   Words   Complex   Score   Tier
  ---------------------------------- ------- ------- --------- ------- -------
  "What is 2+2?"                     11      4       false     0.0     micro
  "Explain neural networks"          24      3       false     0.0     micro
  "How does ML work with..."         78      15      false     0.15    small
  "Design comprehensive system..."   200+    40+     true      0.85    big

------------------------------------------------------------------------

**Status**: ✅ Phase 1 implementation complete and ready for testing
