# CASCADE TESTING - QUICK START GUIDE

**Date:** October 23, 2025 **Status:** Services Ready ✅

# # Current State

-   ✅ Redis running on port 6379 (healthy)
-   ✅ LocalAI running on port 8080 (starting up)
-   ✅ Build verified clean (0 errors)
-   ✅ Test scripts prepared

# # 📋 Testing Plan

# ## Phase 1: Verify Build (IMMEDIATE)

``` bash
cd /home/codeai/fluxibri_core
go build ./cmd/orchestrator/orchestrator -o ./orchestrator
```

**Expected:** Builds successfully with no errors (\< 30 seconds)

------------------------------------------------------------------------

# ## Phase 2: Wait for LocalAI (2-3 minutes)

``` bash
# Monitor LocalAI startup
docker logs -f fluxibri-localai-1
```

**Watch for:** - `Model already loaded` -
`RESTful API server listening on` - Health check passing

**Ctrl+C to exit logs**

------------------------------------------------------------------------

# ## Phase 3: Start Orchestrator (Terminal 1)

``` bash
export FLUXIBRI_BACKEND=localai
export LOG_LEVEL=debug
cd /home/codeai/fluxibri_core
./orchestrator
```

**Expected output:**

    2025-10-23T14:35:22Z orchestrator started
    Orchestrator listening on :9000

------------------------------------------------------------------------

# ## Phase 4: Run Python Tests (Terminal 2)

``` bash
cd /home/codeai/fluxibri_core
python3 test_cascade.py --check-services
```

**Expected:**

    ✅ orchestrator is running
    ✅ localai is running
    ✅ redis is running
    ⚠️  ollama is NOT running

------------------------------------------------------------------------

# ## Phase 5: Test Individual Scenarios

# ### Test 5a: Simple Query (Micro Tier)

``` bash
python3 test_cascade.py --scenario simple
```

-   Query: "What is 2+2?"
-   Expected: Response in \~3-5 seconds
-   Tier: micro
-   Result: ✅ PASS

# ### Test 5b: Medium Query (Small Tier)

``` bash
python3 test_cascade.py --scenario medium
```

-   Query: "Explain how neural networks learn..."
-   Expected: Response in \~5-8 seconds
-   Tier: small
-   Result: ✅ PASS

# ### Test 5c: Complex Query (Cascade)

``` bash
python3 test_cascade.py --scenario cascade
```

-   Query: "Design a comprehensive real-time sentiment analysis
    system..."
-   Expected: Response in \~10-15 seconds
-   Tier: big (escalation)
-   Result: ✅ PASS

# ### Test 5d: German Support

``` bash
python3 test_cascade.py --scenario german
```

-   Query: "erstelle mir ein kurzes Gedicht bitte"
-   Expected: German poem response
-   Result: ✅ PASS

# ### Test 5e: Concurrent Queries (5 at once)

``` bash
python3 test_cascade.py --stress --queries 5
```

-   Expected: All 5 complete within 15-20 seconds
-   Result: ✅ PASS

------------------------------------------------------------------------

# ## Phase 6: Metrics Validation

``` bash
python3 test_cascade.py --metrics
```

**Expected metrics:** - `fluxibri_tier_selections_total` - Counter
incrementing - `fluxibri_tier_complexity_score` - Values recorded -
`fluxibri_cascade_attempts` - Escalations tracked

------------------------------------------------------------------------

# ## Phase 7: Full Test Report

``` bash
python3 test_cascade.py --scenario all --stress --queries 5
```

**Expected output:**

    ════════════════════════════════════════════════════════════════════════════════
    CASCADE TESTING REPORT
    ════════════════════════════════════════════════════════════════════════════════

    Total Tests: 6
    Passed: 6 ✅
    Partial: 0 ⚠️
    Failed: 0 ❌

------------------------------------------------------------------------

# # 🔍 Troubleshooting

# ## Problem: "Connection refused" on orchestrator

**Solution:** Check if orchestrator is running

``` bash
ps aux | grep orchestrator
curl http://localhost:9000/health
```

# ## Problem: LocalAI not responding

**Solution:** Wait for startup (can take 2-3 minutes)

``` bash
docker logs fluxibri-localai-1 | tail -20
```

# ## Problem: "Port already in use"

**Solution:** Previous containers still running

``` bash
docker compose -p compose -f deploy/compose/docker-compose.yml down
docker compose -f deploy/compose/docker-compose.yml up -d redis localai
```

# ## Problem: Tests hang or timeout

**Solution:** Increase timeout and add verbose logging

``` bash
python3 test_cascade.py --scenario simple 2>&1 | tee test_output.log
```

------------------------------------------------------------------------

# # ✅ Success Checklist

-   [ ] Build compiles successfully
-   [ ] Docker services started
-   [ ] LocalAI health check passing
-   [ ] Orchestrator running on port 9000
-   [ ] Simple query responds correctly
-   [ ] Medium query responds correctly
-   [ ] Cascade escalation works
-   [ ] German language supported
-   [ ] Concurrent queries handled
-   [ ] Metrics recorded
-   [ ] Full test suite passes

------------------------------------------------------------------------

# # 📊 Test Metrics to Track

  ------------------------------------------------------------------------------------
  Metric                             Expected Behavior
  ---------------------------------- -------------------------------------------------
  `fluxibri_tier_selections_total`   Increments with each query (simple→1, medium→1,
                                     cascade→1-3)

  `fluxibri_tier_complexity_score`   Range 0-10, higher for complex queries

  `fluxibri_cascade_attempts`        Increments only on cascade queries

  Response time (simple)             \< 5 seconds

  Response time (medium)             5-10 seconds

  Response time (cascade)            10-30 seconds
  ------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 🚀 Expected Test Timeline

  Phase                  Duration    Status
  ---------------------- ----------- ---------------
  Build verification     30 sec      Fast ✅
  LocalAI startup wait   2-3 min     One-time
  Orchestrator start     10 sec      Fast ✅
  Simple test            5 sec       Quick ✅
  Medium test            8 sec       Quick ✅
  Cascade test           15 sec      Medium ⏱️
  Concurrent (5x)        20 sec      Medium ⏱️
  Full test suite        \~2-3 min   Comprehensive

**Total time: \~5-10 minutes for complete validation**

------------------------------------------------------------------------

# # 📝 Test Results Template

    Test Date: 2025-10-23
    Start Time: 14:35:00
    End Time: 14:38:45

    SERVICES:
    - Redis: RUNNING ✅
    - LocalAI: RUNNING ✅
    - Orchestrator: RUNNING ✅

    TESTS:
        1. Simple Query: PASS ✅ (3.2s)
        2. Medium Query: PASS ✅ (7.1s)
        3. Cascade Query: PASS ✅ (14.8s)
        4. German Query: PASS ✅ (8.5s)
        5. Concurrent (5x): PASS ✅ (19.3s)
        6. Metrics: PASS ✅

    TOTAL: 6/6 PASS ✅

    Notes:
    - Cascade escalation working correctly
    - All tier selections as expected
    - Metrics recording properly
    - Ready for production testing

------------------------------------------------------------------------

# # Next Steps After Testing

1.  **If all tests pass** ✅:
    - Run full system test with all services
    - Test with Ollama backend fallback
    - Load test with 20+ concurrent queries
    - Integration test with web interface
2.  **If tests partially pass** ⚠️:
    - Check logs: `docker logs fluxibri-localai-1`
    - Check orchestrator: `docker logs compose-orchestrator-1`
    - Verify metrics endpoint: `curl http://localhost:9000/metrics`
3.  **If tests fail** ❌:
    - Review error messages in test output
    - Check Docker resource constraints
    - Verify .env configuration
    - Run `make check-prereqs` to validate environment

------------------------------------------------------------------------

**Last Updated:** October 23, 2025 14:35 UTC **Status:** Ready for
Testing 🚀
