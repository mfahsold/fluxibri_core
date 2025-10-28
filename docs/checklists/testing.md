# 🎯 CASCADE TESTING - EXECUTION READY

**Status:** ✅ All services running, build verified, tests prepared
**Date:** October 23, 2025 **Next Action:** Choose testing option and
execute

------------------------------------------------------------------------

# # ✅ Current System Status

# ## Docker Services

    ✅ Redis (port 6379)   - HEALTHY
    ✅ LocalAI (port 8080) - READY

# ## Build

    ✅ Orchestrator binary - COMPILED (orchestrator_bin)
    ✅ Test scripts - READY (test_cascade.py)

# ## Backend

    ✅ Go build - CLEAN (0 errors)
    ✅ Imports - RESOLVED
    ✅ Dependencies - OK

------------------------------------------------------------------------

# # 🚀 TESTING OPTIONS

# ## Option A: Quick Manual Test (RECOMMENDED FOR FIRST RUN)

**Why:** See real-time outputs, easiest to debug if issues arise

**Terminal 1 - Start Orchestrator:**

``` bash
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
cd /home/codeai/fluxibri_core
./orchestrator_bin
```

**Expected output:**

    2025-10-23T14:35:22Z Orchestrator starting
    Listening on :9000
    Backend: localai
    Ready for requests

**Terminal 2 - Run Tests:**

``` bash
cd /home/codeai/fluxibri_core

# Check services are healthy
python3 test_cascade.py --check-services

# Test simple query (micro tier)
python3 test_cascade.py --scenario simple

# Test cascade escalation
python3 test_cascade.py --scenario cascade

# Full test suite
python3 test_cascade.py --scenario all --stress --queries 5
```

**Expected timeline:** \~3 minutes total

------------------------------------------------------------------------

# ## Option B: Automated Background Test (FASTEST)

**Why:** Runs everything automatically, good for CI/CD validation

``` bash
cd /home/codeai/fluxibri_core

# Start orchestrator in background
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
nohup ./orchestrator_bin > orchestrator.log 2>&1 &

# Wait for startup
sleep 3

# Run full test suite
python3 test_cascade.py --scenario all --stress --queries 5

# View orchestrator logs if needed
tail -50 orchestrator.log
```

**Expected timeline:** \~2 minutes total (no manual monitoring)

------------------------------------------------------------------------

# ## Option C: Step-by-Step Verification (BEST FOR DEBUGGING)

**Why:** Granular control, verify each component independently

``` bash
cd /home/codeai/fluxibri_core

# 1. Verify services are healthy
python3 test_cascade.py --check-services

# 2. Start orchestrator
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin &
ORCHESTRATOR_PID=$!

# 3. Wait for startup
sleep 2

# 4. Verify metrics endpoint
curl -s http://localhost:9000/health

# 5. Run individual tests
python3 test_cascade.py --scenario simple
python3 test_cascade.py --scenario medium
python3 test_cascade.py --scenario cascade

# 6. Check metrics
python3 test_cascade.py --metrics

# 7. Cleanup
kill $ORCHESTRATOR_PID
```

**Expected timeline:** \~5 minutes total

------------------------------------------------------------------------

# # 📊 TEST SCENARIOS INCLUDED

# ## Scenario 1: Simple Query (Micro Tier)

-   **Query:** "What is 2+2?"
-   **Expected:** Fast response (\~3-5 sec)
-   **Tier routing:** micro
-   **Success criterion:** Correct answer

# ## Scenario 2: Medium Query (Small Tier)

-   **Query:** "Explain how neural networks learn from training data"
-   **Expected:** Medium response (\~5-8 sec)
-   **Tier routing:** small
-   **Success criterion:** Coherent explanation

# ## Scenario 3: Complex Query (Cascade Escalation)

-   **Query:** "Design a comprehensive real-time sentiment analysis
    system with multi-modal support, edge deployment constraints,
    microservice architecture, monitoring, and failure handling"
-   **Expected:** Longer response (\~10-30 sec)
-   **Tier routing:** big (with cascade escalation from micro→small→big
    if needed)
-   **Success criterion:** Detailed, comprehensive answer

# ## Scenario 4: German Language

-   **Query:** "erstelle mir ein kurzes Gedicht bitte"
-   **Expected:** German poem response
-   **Tier routing:** Based on complexity
-   **Success criterion:** Response in German

# ## Scenario 5: Concurrent Queries (5 simultaneous)

-   **Queries:** 5 different math questions
-   **Expected:** All complete within 15-20 seconds
-   **Success criterion:** All return successfully

# ## Scenario 6: Metrics Recording

-   **Verification:** Prometheus metrics being collected
-   **Expected metrics:**
    - `fluxibri_tier_selections_total`
    - `fluxibri_tier_complexity_score`
    - `fluxibri_cascade_attempts`
-   **Success criterion:** All metrics present and incrementing

------------------------------------------------------------------------

# # 🔍 EXPECTED OUTPUT EXAMPLES

# ## Health Check

``` bash
$ python3 test_cascade.py --check-services
[14:35:15] ℹ️  Checking service status...
[14:35:15] ✅ orchestrator is running
[14:35:15] ✅ localai is running
[14:35:15] ✅ redis is running
[14:35:15] ⚠️  ollama is NOT running (expected)
```

# ## Simple Query Test

``` bash
$ python3 test_cascade.py --scenario simple
[14:35:20] ℹ️  Testing simple query (micro tier)
[14:35:23] ✅ Simple query passed (3.25s)
[14:35:23] ✅ Correct tier routing (micro)
```

# ## Full Test Report

    ════════════════════════════════════════════════════════════════════════════════
    CASCADE TESTING REPORT
    ════════════════════════════════════════════════════════════════════════════════

    Total Tests: 6
    Passed: 6 ✅
    Partial: 0 ⚠️
    Failed: 0 ❌

    DETAILED RESULTS:
    ────────────────────────────────────────────────────────────────────────────────
    simple_query                   pass       (3.25s)
    medium_query                   pass       (7.42s)
    cascade_query                  pass       (14.81s)
    german_query                   pass       (8.56s)
    concurrent_queries             pass       (19.33s)
    metrics_recording              pass       (2.15s)
    ────────────────────────────────────────────────────────────────────────────────

------------------------------------------------------------------------

# # ⚠️ TROUBLESHOOTING

# ## Problem: "Connection refused" on port 9000

**Solution:**

``` bash
# Check if orchestrator is running
ps aux | grep orchestrator_bin

# Check if port is in use
lsof -i :9000

# Kill any existing orchestrator
pkill -f orchestrator_bin

# Restart it
./orchestrator_bin
```

# ## Problem: LocalAI not responding

**Solution:**

``` bash
# Check LocalAI logs
docker logs fluxibri-localai-1 | tail -50

# LocalAI takes 2-3 minutes to start on first run
# Wait and check status
curl http://localhost:8080/v1/models
```

# ## Problem: Tests timeout after 30+ seconds

**Solution:**

``` bash
# Increase timeout and add verbose logging
timeout 120 python3 test_cascade.py --scenario cascade 2>&1 | tee test_output.log

# Check system resources
free -h
docker stats
```

# ## Problem: Port 6379 already allocated

**Solution:**

``` bash
# Clean up old containers
docker compose -p compose -f deploy/compose/docker-compose.yml down
docker container prune -f

# Restart
docker compose -f deploy/compose/docker-compose.yml up -d redis localai
```

------------------------------------------------------------------------

# # 📈 SUCCESS METRICS

  Component       Expected                 Status
  --------------- ------------------------ ---------------
  Build           ✅ 0 errors              Verified
  Redis           ✅ Running + healthy     Verified
  LocalAI         ✅ Ready + listening     Verified
  Orchestrator    ✅ Starts successfully   Ready
  Simple query    ✅ Response \< 5s        Ready to test
  Medium query    ✅ Response 5-10s        Ready to test
  Cascade query   ✅ Response 10-30s       Ready to test
  Metrics         ✅ Recording             Ready to test
  Concurrency     ✅ 5+ queries OK         Ready to test

------------------------------------------------------------------------

# # 🎯 NEXT ACTIONS

# ## Immediate (Now)

1.  Choose testing option (A, B, or C)
2.  Run the tests
3.  Verify all tests pass ✅

# ## After Successful Testing

1.  Review logs for cascade escalation patterns
2.  Check metrics dashboard (if available)
3.  Test with Ollama backend fallback
4.  Run stress tests (20+ concurrent queries)
5.  Integration test with web UI
6.  Performance benchmarking

# ## If Issues Found

1.  Check orchestrator logs for errors
2.  Verify LocalAI health: `curl http://localhost:8080/v1/models`
3.  Check Redis connection: `redis-cli ping`
4.  Review inference client implementations
5.  Validate configuration in `.env`

------------------------------------------------------------------------

# # 📝 RESULTS TEMPLATE

After running tests, record results here:

    TEST EXECUTION - 2025-10-23
    =============================

    Start Time: [HH:MM:SS]
    End Time: [HH:MM:SS]
    Duration: [total time]

    SERVICES:
    - Redis: [RUNNING/FAILED]
    - LocalAI: [RUNNING/FAILED]
    - Orchestrator: [RUNNING/FAILED]

    TEST RESULTS:
        1. Simple Query: [PASS/FAIL] ([X.XXs])
        2. Medium Query: [PASS/FAIL] ([X.XXs])
        3. Cascade Query: [PASS/FAIL] ([X.XXs])
        4. German Query: [PASS/FAIL] ([X.XXs])
        5. Concurrent (5x): [PASS/FAIL] ([X.XXs])
        6. Metrics: [PASS/FAIL] ([X.XXs])

    TOTAL: X/6 PASS

    NOTES:
    - [Any observations about tier routing]
    - [Any cascade escalations observed]
    - [Any performance anomalies]
    - [Any error messages]

    RECOMMENDATION:
    [Ready for production / Needs fixes / Needs performance tuning]

------------------------------------------------------------------------

# # 🚀 Quick Reference Commands

``` bash
# Build
go build -o orchestrator_bin ./cmd/orchestrator

# Start services
docker compose -f deploy/compose/docker-compose.yml up -d redis localai

# Start orchestrator
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin

# Check services
python3 test_cascade.py --check-services

# Run all tests
python3 test_cascade.py --scenario all --stress --queries 5

# Check metrics
python3 test_cascade.py --metrics

# Cleanup
docker compose -f deploy/compose/docker-compose.yml down
pkill -f orchestrator_bin
```

------------------------------------------------------------------------

# # ✅ COMPLETION CHECKLIST

-   [x] Docker services running (Redis, LocalAI)
-   [x] Orchestrator binary built
-   [x] Test framework created (Python + Bash)
-   [x] Documentation prepared
-   [ ] Option A test run (if choosing manual)
-   [ ] Option B test run (if choosing automated)
-   [ ] Option C test run (if choosing step-by-step)
-   [ ] All tests passing
-   [ ] Metrics validated
-   [ ] Ready for next phase

------------------------------------------------------------------------

**Status:** ✅ READY FOR TESTING **Last Updated:** October 23, 2025
14:35 UTC **Next Step:** Execute one of the testing options above
