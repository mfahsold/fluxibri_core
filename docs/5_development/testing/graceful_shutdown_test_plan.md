# # Graceful Shutdown Test Plan

**Document Purpose**: Structured testing framework for validating
graceful shutdown functionality across all Fluxibri services.

**Total Test Scenarios**: 40+ (15 primary test cases + 25+ verification
steps)

**Test Categories**: - **Static Analysis**: Code review and pattern
validation - **Runtime Testing**: Live shutdown scenario testing -
**Resource Validation**: Cleanup and leak detection - **Recovery
Testing**: Service restart and dependency validation

------------------------------------------------------------------------

# # Test Environment Setup

# ## Prerequisites

``` bash
# Clean environment
./fluxibri down 2>/dev/null

# Fresh deployment
./scripts/quickstart.sh
./fluxibri up --quick --non-interactive &

# Verify health
./fluxibri self-check
```

# ## Monitoring Setup

``` bash
# Service monitoring
docker compose ps

# Log monitoring
docker compose logs -f orchestrator api_server retriever

# Resource monitoring
watch -n 1 'ps aux | grep fluxibri'
watch -n 1 'lsof -p $(pgrep orchestrator) | wc -l'
```

------------------------------------------------------------------------

# # Test Case Categories

# ## Category 1: Static Analysis Tests (Phase 1)

# ### 1.1 Signal Handling Pattern Review

-   **Objective**: Verify signal.NotifyContext usage across all services
-   **Services**: Orchestrator, API Server, Retriever, Workers, Latent
    Reasoner
-   **Verification**:
    - ✅
        `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`
        pattern
    - ✅ Proper context cancellation propagation
    - ✅ Graceful shutdown logging
-   **Files**: `cmd/*/main.go`, `cmd/latentreasoner/latentreasoner.go`

# ### 1.2 Resource Cleanup Pattern Review

-   **Objective**: Verify cleanup patterns for connections and
    goroutines
-   **Verification**:
    - ✅ gRPC connection cleanup (`conn.Close()`)
    - ✅ Redis connection cleanup (`redis.Close()`)
    - ✅ Goroutine lifecycle management
    - ✅ File handle cleanup
-   **Files**: `pkg/orchestrator/server.go`, `pkg/retriever/service.go`

# ### 1.3 Shutdown Coordination Review

-   **Objective**: Verify shutdown order and dependency handling
-   **Verification**:
    - ✅ Docker Compose dependency order
    - ✅ TUI shutdown sequence (`cmd/fluxibri/main.go`)
    - ✅ Script-based shutdown coordination
-   **Files**: `deploy/compose/docker-compose.yml`,
    `cmd/fluxibri/main.go`

# ## Category 2: Normal Graceful Shutdown Tests (Phase 3)

# ### 2.1 Shutdown Without Active Requests

-   **Test ID**: GS-3.1
-   **Precondition**: Stack running, no active requests
-   **Action**: `kill -TERM <orchestrator_pid>`
-   **Expected Result**: Service stops within 10s grace period
-   **Verification**:
    - Service responds to SIGTERM immediately
    - No forced kills required
    - All goroutines exit cleanly
    - Logs show "shutdown signal received"
    - Memory cleaned up (no zombies)

# ### 2.2 Shutdown With Light Load

-   **Test ID**: GS-3.2
-   **Precondition**: Stack running, simple queries in progress
-   **Action**: Send API request, wait 1s, then SIGTERM orchestrator
-   **Expected Result**: Current request completes or timeouts
    gracefully
-   **Verification**:
    - In-flight request either completes or returns error
    - Orchestrator waits for workers to finish
    - No connection errors in subsequent requests

# ### 2.3 Full Stack Graceful Shutdown

-   **Test ID**: GS-3.3
-   **Precondition**: Stack running, all services healthy
-   **Action**: `./fluxibri down`
-   **Expected Result**: All services stop in correct order
-   **Verification**:
    - No forced kills detected
    - All services stop within 15s total
    - No orphaned processes
    - Exit codes 0 for all services

# ## Category 3: Forced Shutdown Tests (Phase 4)

# ### 3.1 SIGKILL Individual Service

-   **Test ID**: GS-4.1
-   **Precondition**: Stack running, requests every 5s
-   **Action**: `kill -9 <orchestrator_pid>`
-   **Expected Result**: System recovers gracefully
-   **Verification**:
    - API Server detects connection loss
    - New requests route to fallback backend
    - Other services continue running
    - Can restart orchestrator without cleanup

# ### 3.2 Network Isolation Test

-   **Test ID**: GS-4.2
-   **Precondition**: Stack running with active requests
-   **Action**: Disconnect orchestrator from Docker network
-   **Expected Result**: Workers timeout gracefully
-   **Verification**:
    - Orchestrator logs network errors
    - Workers timeout gracefully
    - Stack recovers when network restored

# ### 3.3 Resource Exhaustion Test

-   **Test ID**: GS-4.3
-   **Precondition**: Stack running, monitor memory
-   **Action**: Send rapid burst of requests
-   **Expected Result**: System degrades gracefully
-   **Verification**:
    - No panic/crash
    - Request queue backs up
    - System recovers after burst ends

# ## Category 4: In-Flight Request Tests (Phase 5)

# ### 4.1 Shutdown With Active RAG Request

-   **Test ID**: GS-5.1
-   **Precondition**: Stack running, RAG enabled
-   **Action**: Send complex query, wait 3s, SIGTERM
-   **Expected Result**: Request completes or returns clean error
-   **Verification**:
    - Orchestrator waits for retriever to finish
    - Response sent (complete or error)
    - No hanging connections
    - Client receives response (not timeout)

# ### 4.2 Shutdown During Worker Processing

-   **Test ID**: GS-5.2
-   **Precondition**: Stack running with long query
-   **Action**: `kill -TERM <worker_pid>` while generating tokens
-   **Expected Result**: Generation stops gracefully
-   **Verification**:
    - Worker drains in-flight generation
    - Orchestrator removes worker from registry
    - Client receives partial response
    - Response includes generated content

# ### 4.3 Multiple Concurrent Requests

-   **Test ID**: GS-5.3
-   **Precondition**: 5 requests in flight
-   **Action**: SIGTERM orchestrator
-   **Expected Result**: All requests handled properly
-   **Verification**:
    - All 5 clients receive response
    - No requests in undefined state
    - Graceful timeout (not immediate disconnect)

# ## Category 5: Resource Cleanup Tests (Phase 6)

# ### 5.1 Memory and Goroutine Cleanup

-   **Test ID**: GS-6.1

-   **Precondition**: Stack running, baseline metrics recorded

-   **Action**: Send 100 requests, SIGTERM, wait 5s

-   **Expected Result**: Resources return to baseline

-   **Verification**:

    ``` bash
# Check goroutine count
    curl http://localhost:9000/debug/pprof/goroutine?debug=1 | grep goroutine
# Before: ~150 goroutines
# After: ~50 goroutines
    ```

# ### 5.2 Connection Cleanup

-   **Test ID**: GS-6.2

-   **Precondition**: Stack running with multiple clients

-   **Action**: SIGTERM, verify connections closed

-   **Expected Result**: All connections closed properly

-   **Verification**:

    ``` bash
    lsof -p $(pgrep orchestrator) | grep ESTABLISHED | wc -l
# Should return to near zero after shutdown
    ```

# ### 5.3 Redis Connection Drain

-   **Test ID**: GS-6.3

-   **Precondition**: Stack running, active Redis operations

-   **Action**: SIGTERM orchestrator

-   **Expected Result**: Redis connection closed cleanly

-   **Verification**:

    ``` bash
    redis-cli CLIENT LIST | wc -l
# Should decrease after orchestrator shutdown
    ```

# ### 5.4 Temporary File Cleanup

-   **Test ID**: GS-6.4

-   **Precondition**: Stack running, generating temp files

-   **Action**: Monitor `/tmp/`, SIGTERM, verify cleanup

-   **Expected Result**: Temporary files cleaned up

-   **Verification**:

    ``` bash
    ls /tmp/fluxibri_* 2>/dev/null | wc -l
# Should be empty after shutdown
    ```

# ## Category 6: Recovery Tests (Phase 7)

# ### 6.1 Partial Shutdown and Restart

-   **Test ID**: GS-7.1
-   **Precondition**: Stack running
-   **Action**:
        1.  Stop orchestrator only: `kill -TERM <pid>`
        2.  Wait 3s
        3.  Restart orchestrator
-   **Expected Result**: Workers reconnect automatically
-   **Verification**:
    - Workers re-register with new orchestrator
    - API Server routes requests successfully
    - No manual intervention needed

# ### 6.2 Sequential Service Restart

-   **Test ID**: GS-7.2
-   **Precondition**: Stack running
-   **Action**: Stop services in reverse order: API → Orchestrator →
    Workers
-   **Expected Result**: Each stops cleanly without affecting others
-   **Verification**:
    - Logs show clean shutdown for each
    - No cascading failures
    - Can restart in any order

------------------------------------------------------------------------

# # Test Execution Matrix

  Test ID   Category          Duration   Priority   Automation
  --------- ----------------- ---------- ---------- ------------
  GS-1.1    Static Analysis   15 min     HIGH       Manual
  GS-1.2    Static Analysis   15 min     HIGH       Manual
  GS-1.3    Static Analysis   10 min     MEDIUM     Manual
  GS-3.1    Normal Shutdown   10 min     CRITICAL   Semi-Auto
  GS-3.2    Normal Shutdown   15 min     CRITICAL   Semi-Auto
  GS-3.3    Normal Shutdown   10 min     CRITICAL   Auto
  GS-4.1    Forced Shutdown   15 min     HIGH       Manual
  GS-4.2    Forced Shutdown   20 min     HIGH       Manual
  GS-4.3    Forced Shutdown   15 min     MEDIUM     Semi-Auto
  GS-5.1    In-Flight         20 min     CRITICAL   Semi-Auto
  GS-5.2    In-Flight         25 min     CRITICAL   Manual
  GS-5.3    In-Flight         20 min     HIGH       Semi-Auto
  GS-6.1    Resource          15 min     HIGH       Semi-Auto
  GS-6.2    Resource          10 min     HIGH       Semi-Auto
  GS-6.3    Resource          10 min     HIGH       Semi-Auto
  GS-6.4    Resource          10 min     MEDIUM     Semi-Auto
  GS-7.1    Recovery          15 min     HIGH       Manual
  GS-7.2    Recovery          20 min     MEDIUM     Manual

**Total Estimated Time**: \~4.5 hours **Automated Tests**: 40% **Manual
Tests**: 60%

------------------------------------------------------------------------

# # Success Criteria by Tier

# ## Tier 1: Critical (Must Pass)

-   [ ] All services respond to SIGTERM within 10 seconds
-   [ ] No forced kills (`SIGKILL`) required for graceful services
-   [ ] No orphaned processes after shutdown
-   [ ] Exit codes are 0 for clean shutdown, non-zero for errors
-   [ ] Memory returned to baseline within 5 seconds
-   [ ] In-flight requests handled cleanly (complete or error)

# ## Tier 2: Important (Should Pass)

-   [ ] Connection pools drained properly
-   [ ] Goroutines cleaned up (no leaks)
-   [ ] Logs show clean shutdown progression
-   [ ] Services can recover from partial shutdown

# ## Tier 3: Nice-to-Have

-   [ ] File descriptors closed (lsof shows none open)
-   [ ] Temporary files cleaned up
-   [ ] Advanced recovery scenarios work

------------------------------------------------------------------------

# # Test Automation Support

# ## Automated Test Script

-   **File**: `test_graceful_shutdown.sh`
-   **Coverage**: 40% of test scenarios
-   **Features**:
    - Baseline metrics recording
    - Graceful shutdown detection
    - Resource monitoring
    - Log collection and analysis

# ## Manual Test Helpers

``` bash
# Resource monitoring helpers
./scripts/monitor_resources.sh

# Log analysis helpers
./scripts/analyze_shutdown_logs.sh

# Process tree visualization
./scripts/visualize_process_tree.sh
```

------------------------------------------------------------------------

# # Cross-References

# ## Related Documentation

-   **Review Summary**:
    `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_REVIEW_SUMMARY.md`
-   **Technical Analysis**:
    `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_ANALYSIS.md`
-   **Test Results**:
    `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_TEST_RESULTS.md`
-   **Test Approach**:
    `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_TEST_APPROACH.md`

# ## Code References

-   **Orchestrator Shutdown**: `cmd/orchestrator/main.go` lines 164,
    382-446
-   **API Server Shutdown**: `cmd/api_server/main.go` lines 939-957
-   **Retriever Shutdown**: `cmd/retriever/main.go` lines 300-312
-   **Worker Patterns**: `cmd/worker_*/main.go`

# ## Configuration References

-   **Docker Compose**: `deploy/compose/docker-compose.yml`
-   **Environment**: `.env`, `.env.example`
-   **TUI Shutdown**: `cmd/fluxibri/main.go` (stopProcess functions)

------------------------------------------------------------------------

# # Test Reporting Template

For each test case:

# # Test Case [ID]: [Name]

    **Status**: PASS ✅ / FAIL ❌ / PENDING ⏳
    **Duration**: Xs
    **Executed**: [Date/Time]
    **Tester**: [Name]

# ## Test Steps
        1. [Step 1]
        2. [Step 2]
        3. [Step 3]

# ## Expected Results
    - [Expected outcome 1]
    - [Expected outcome 2]

# ## Actual Results
    - [What actually happened]

# ## Verification Commands
    ```bash
    [Commands used to verify]

# ## Logs

    [Paste relevant log snippets]

# ## Issues Found

-   \[Issue 1\]
-   \[Issue 2\]

# ## Recommendations

-   \[Fix 1\]
-   \[Fix 2\]

# ## Screenshots/Evidence

-   \[Links to evidence files\]

```{=html}
<!-- -->
```

    ---

# # Risk Assessment

# ## High Risk Areas
        1. **Latent Reasoner**: No signal handling (CRITICAL)
        2. **In-flight requests**: Complex RAG queries during shutdown
        3. **Resource leaks**: Goroutines and connections not cleaned up

# ## Medium Risk Areas
        1. **Service dependency order**: Incorrect shutdown sequence
        2. **Docker Compose coordination**: Services stopping out of order
        3. **Network failures**: Services unable to communicate during shutdown

# ## Low Risk Areas
        1. **Log cleanup**: Non-critical log files
        2. **Cache cleanup**: Redis keys not explicitly removed
        3. **Metrics cleanup**: Prometheus metrics not flushed

    ---

# # Future Enhancements

# ## Test Infrastructure
    - [ ] Automated test runner with parallel execution
    - [ ] Load testing integration (simulate 100+ concurrent requests)
    - [ ] Chaos testing framework (random failures during shutdown)
    - [ ] Performance benchmarking (shutdown time under load)

# ## Monitoring Enhancements
    - [ ] Grafana dashboard for shutdown metrics
    - [ ] Prometheus alerts for shutdown anomalies
    - [ ] Distributed tracing for shutdown flow
    - [ ] Resource usage profiling during shutdown

# ## Documentation
    - [ ] Video walkthrough of test execution
    - [ ] Interactive test execution guide
    - [ ] Troubleshooting guide for common issues
    - [ ] Best practices for graceful shutdown implementation

    ---

# # Document Status

    **Created**: October 28, 2025
    **Based on**: `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_TEST_APPROACH.md`
    **Test Cases**: 15 primary + 25+ verification steps = 40+ total
    **Validation**: Cross-referenced with existing review documentation
    **Next Review**: After Latent Reasoner fix implementation

    ---

# # Quick Start Guide

# ## Run All Tests
    ```bash
# 1. Setup environment
    ./scripts/quickstart.sh
    ./fluxibri up --quick --non-interactive

# 2. Run automated tests
    chmod +x test_graceful_shutdown.sh
    ./test_graceful_shutdown.sh

# 3. Run manual test phases
# Follow Phase 1-7 in this document

# ## Debug Failing Tests

``` bash
# Check service status
docker compose ps

# Check logs
docker compose logs orchestrator | grep -i shutdown

# Check resources
ps aux | grep fluxibri
lsof -p $(pgrep orchestrator) | wc -l
```

# ## Report Issues

-   Document in
    `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_TEST_RESULTS.md`
-   Include logs, timing data, and reproduction steps
-   Reference test case IDs from this plan

------------------------------------------------------------------------

**Total Test Scenarios**: 40+ **Estimated Execution Time**: 4.5 hours
**Automation Coverage**: 40% **Critical Path**: 15 test cases must pass
for production readiness
