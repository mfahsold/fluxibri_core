# # Executive Summary

This document outlines a systematic approach to review and test the
graceful shutdown functionality of the Fluxibri stack. We will verify
that:

1.  All services respond to SIGTERM signals and shut down cleanly
2.  In-flight requests are properly drained and not abruptly terminated
3.  Resources are cleaned up properly (connections, goroutines,
    temporary files)
4.  The system can recover from various failure modes
5.  Service dependencies are maintained during shutdown

# # Current Known State

# ## Services Health (October 28, 2025)

-   ✅ Open WebUI (3000): Healthy
-   ✅ API Server (8100): Running
-   ✅ Orchestrator (9000): Running
-   ✅ LocalAI (8080): Healthy
-   ✅ Ollama (11434): Running
-   ✅ Redis (6379): Healthy
-   ✅ Retriever (9001): Running
-   ✅ Embed Server (8125): Healthy
-   ✅ SearxNG (8888): Running

# ## Known Gaps (from analysis)

-   ⚠️ Latent Reasoner: Missing signal handling (requires `kill -9`)
-   ⚠️ `fluxibri down`: May miss manually started processes
-   ⚠️ Scripts: Basic trap handling, inconsistent per-service cleanup

------------------------------------------------------------------------

# # Testing Strategy

# ## Phase 1: Baseline Assessment (Static Analysis)

**Objective**: Understand current implementation without running code

**Activities**: 1. Review signal handling in each service: -
Orchestrator: `cmd/orchestrator/main.go` (lines 240-265) - Workers:
`cmd/worker_*/main.go` - Latent Reasoner:
`cmd/latentreasoner/latentreasoner.go` - API Server:
`cmd/api_server/main.go` - Retriever: `cmd/retriever/main.go` - Embed
Server: `cmd/embed_server/main.go`

2.  Review shutdown coordination:
    - TUI shutdown logic: `cmd/fluxibri/main.go` (stopProcess
        functions)
    - Docker Compose shutdown: `deploy/compose/docker-compose.yml`
    - Script-based shutdown: `scripts/start_local_stack.sh`
3.  Identify resource cleanup patterns:
    - gRPC connections and listeners
    - Redis connections and context
    - File handles and temporary files
    - Goroutine lifecycle

# ## Phase 2: Stack Startup with Monitoring

**Objective**: Establish baseline monitoring before testing shutdown

**Activities**: 1. Clean start of stack:
`./fluxibri up --quick --non-interactive` 2. Verify all services are
running: `bash    docker compose ps` 3. Setup monitoring dashboards: -
Watch container status - Monitor service logs - Track goroutine counts -
Monitor open file descriptors

4.  Document process tree:

    ``` bash
    pstree -p $(pgrep -f "fluxibri up")
    ```

# ## Phase 3: Normal Graceful Shutdown (SIGTERM)

**Objective**: Verify normal shutdown path works correctly

**Test Case 3.1**: Shutdown without active requests - **Precondition**:
Stack running, no active requests - **Action**: Send SIGTERM to
orchestrator - **Expected**: Service stops within grace period (\~10s) -
**Verification**: - Service responds to SIGTERM immediately - No forced
kills required - All goroutines exit cleanly - Logs show "shutdown
signal received" - Memory cleaned up (no zombies)

**Test Case 3.2**: Shutdown with light load - **Precondition**: Stack
running, processing simple queries - **Action**: Send query to API
Server, wait 1s, then SIGTERM orchestrator - **Expected**: Current
request completes or timeouts gracefully - **Verification**: - In-flight
request either completes or returns error - Orchestrator waits for
workers to finish - No connection errors in subsequent requests

**Test Case 3.3**: Full stack graceful shutdown - **Precondition**:
Stack running, all services healthy - **Action**: `./fluxibri down` (TUI
shutdown) - **Expected**: All services stop in correct order (API →
Orchestrator → Workers → Redis) - **Verification**: - No forced kills
detected - All services stop within 15s total - No orphaned processes -
Exit codes 0 for all services

# ## Phase 4: Forced Shutdown Scenarios

**Objective**: Verify system handles ungraceful shutdowns correctly

**Test Case 4.1**: SIGKILL individual service - **Precondition**: Stack
running, send request every 5s - **Action**:
`kill -9 <orchestrator_pid>` - **Expected**: API Server detects failure,
workers continue, system recovers - **Verification**: - API Server
detects connection loss - New requests route to fallback backend - Other
services continue running - Can restart orchestrator without cleanup

**Test Case 4.2**: Network isolation (Docker network disconnect) -
**Precondition**: Stack running with active requests - **Action**:
Disconnect orchestrator from Docker network - **Expected**: Workers
timeout trying to reach orchestrator - **Verification**: - Orchestrator
logs network errors - Workers timeout gracefully - Stack recovers when
network restored

**Test Case 4.3**: Resource exhaustion (simulate) - **Precondition**:
Stack running, monitor memory - **Action**: Send rapid burst of
requests - **Expected**: System degrades gracefully -
**Verification**: - No panic/crash - Request queue backs up - System
recovers after burst ends

# ## Phase 5: In-Flight Request Handling

**Objective**: Verify requests are properly drained during shutdown

**Test Case 5.1**: Shutdown with active RAG request - **Precondition**:
Stack running, RAG enabled - **Action**: Send complex query (long
processing time), wait 3s, SIGTERM - **Expected**: Request either
completes or returns clean error - **Verification**: - Orchestrator
waits for retriever to finish - Response sent (complete or error) - No
hanging connections - Client receives response (not timeout)

**Test Case 5.2**: Shutdown during worker processing - **Precondition**:
Stack running with long query - **Action**: `kill -TERM <worker_pid>`
while generating tokens - **Expected**: Generation stops, orchestrator
notified, client receives partial response - **Verification**: - Worker
drains in-flight generation - Orchestrator removes worker from
registry - Client doesn't wait indefinitely - Response includes what was
generated

**Test Case 5.3**: Multiple concurrent requests during shutdown -
**Precondition**: 5 requests in flight - **Action**: SIGTERM
orchestrator - **Expected**: All requests handled (complete or error) -
**Verification**: - All 5 clients receive response - No requests in
undefined state - Graceful timeout (not immediate disconnect)

# ## Phase 6: Resource Cleanup Verification

**Objective**: Verify resources are properly released

**Test Case 6.1**: Memory and goroutine cleanup - **Precondition**:
Stack running, baseline metrics recorded - **Action**: Send 100
requests, SIGTERM, wait 5s - **Expected**: Goroutines return to
baseline - **Verification**: \`\`\`bash \# Check goroutine count (via
pprof) curl http://localhost:9000/debug/pprof/goroutine?debug=1 \| grep
goroutine

\# Before: \~150 goroutines \# After: \~50 goroutines \`\`\`

**Test Case 6.2**: Connection cleanup - **Precondition**: Stack running
with connections from multiple clients - **Action**: SIGTERM, verify
connections closed - **Expected**: All connections closed properly -
**Verification**: \`\`\`bash \# Check socket count lsof -p \$(pgrep
orchestrator) \| grep ESTABLISHED \| wc -l

\# Should return to near zero after shutdown \`\`\`

**Test Case 6.3**: Redis connection drain - **Precondition**: Stack
running, active Redis operations - **Action**: SIGTERM orchestrator -
**Expected**: Redis connection closed cleanly - **Verification**:
\`\`\`bash \# Check Redis client connections before/after redis-cli
CLIENT LIST \| wc -l

\# Should decrease after orchestrator shutdown \`\`\`

**Test Case 6.4**: Temporary file cleanup - **Precondition**: Stack
running, generating temporary files - **Action**: Monitor `/tmp/`,
SIGTERM, verify cleanup - **Expected**: Temporary files cleaned up -
**Verification**: \`\`\`bash ls /tmp/fluxibri\_\* 2\>/dev/null \| wc -l

\# Should be empty after shutdown \`\`\`

# ## Phase 7: Dependency Order and Recovery

**Objective**: Verify services can be restarted in any order

**Test Case 7.1**: Partial shutdown and restart - **Precondition**:
Stack running - **Action**: 1. Stop orchestrator only:
`kill -TERM <pid>` 2. Wait 3s 3. Restart orchestrator - **Expected**:
Workers reconnect automatically, API requests resume -
**Verification**: - Workers re-register with new orchestrator - API
Server routes requests successfully - No manual intervention needed

**Test Case 7.2**: Sequential service restart - **Precondition**: Stack
running - **Action**: Stop services in reverse order: API → Orchestrator
→ Workers - **Expected**: Each stops cleanly without affecting others -
**Verification**: - Logs show clean shutdown for each - No cascading
failures - Can restart in any order

------------------------------------------------------------------------

# # Monitoring and Logging Strategy

# ## Log Collection Points

``` bash
# All service logs
docker compose logs -f orchestrator
docker compose logs -f worker_big
docker compose logs -f api_server
docker compose logs -f localai
docker compose logs -f redis
docker compose logs -f retriever

# System-level monitoring
watch -n 1 'docker compose ps'
watch -n 1 'lsof -p $(pgrep orchestrator) | wc -l'
watch -n 1 'ps aux | grep fluxibri | grep -v grep'
```

# ## Metrics to Track

-   **Timing**: Grace period used (target \<10s)
-   **Resources**: Goroutines, file descriptors, memory before/after
-   **Errors**: Connection errors, timeout errors, panic messages
-   **Completeness**: All services stopped, no zombies

# ## Log Patterns to Search For

**Successful Shutdown**:

    ✅ "shutdown signal received" OR "Received signal, shutting down"
    ✅ "Graceful shutdown complete" OR "Server stopped"
    ✅ "gRPC server stopped"

**Problems**:

    ❌ "timeout, forcing stop"
    ❌ "connection refused"
    ❌ "goroutine leak"
    ❌ panic or crash

------------------------------------------------------------------------

# # Test Execution Plan

# ## Prerequisites

``` bash
# Ensure stack is clean
./fluxibri down 2>/dev/null

# Fresh start
./scripts/quickstart.sh
./fluxibri up --quick --non-interactive &

# Wait for health checks
./fluxibri self-check
```

# ## Test Execution Timeline

  Phase       Duration          Key Activities
  ----------- ----------------- ------------------------------------
  Phase 1     30 min            Static code review
  Phase 2     10 min            Start stack, verify baseline
  Phase 3     30 min            Test 3 graceful shutdown scenarios
  Phase 4     30 min            Test 3 forced shutdown scenarios
  Phase 5     40 min            Test 3 in-flight request scenarios
  Phase 6     40 min            Test 4 resource cleanup scenarios
  Phase 7     30 min            Test 2 recovery scenarios
  **Total**   **\~3.5 hours**   Complete validation suite

------------------------------------------------------------------------

# # Success Criteria

# ## Tier 1: Critical (Must Pass)

-   [ ] All services respond to SIGTERM within 10 seconds
-   [ ] No forced kills (`SIGKILL`) required for graceful services
-   [ ] No orphaned processes after shutdown
-   [ ] Exit codes are 0 for clean shutdown, non-zero for errors
-   [ ] Memory returned to baseline within 5 seconds

# ## Tier 2: Important (Should Pass)

-   [ ] In-flight requests handled cleanly (complete or error)
-   [ ] Connection pools drained properly
-   [ ] Goroutines cleaned up (no leaks)
-   [ ] Logs show clean shutdown progression

# ## Tier 3: Nice-to-Have

-   [ ] File descriptors closed (lsof shows none open)
-   [ ] Temporary files cleaned up
-   [ ] Services can recover from partial shutdown

------------------------------------------------------------------------

# # Known Issues to Verify

1.  **Latent Reasoner Missing Signal Handling**
    - Current: Requires `kill -9`
    - Expected: Add `signal.NotifyContext` pattern
    - Test: Verify SIGTERM works after fix
2.  **`fluxibri down` Process Discovery**
    - Current: Only tracks spawned processes
    - Expected: Discover all Fluxibri processes
    - Test: Manually start service, verify `fluxibri down` finds it
3.  **Script Shutdown Consistency**
    - Current: `start_local_stack.sh` uses basic trap
    - Expected: Consistent per-service cleanup
    - Test: Compare shutdown logs with TUI

------------------------------------------------------------------------

# # Reporting Format

For each test case:

# # Test Case X.Y: [Name]
    - **Status**: PASS ✅ / FAIL ❌
    - **Duration**: Xs
    - **Key Observations**: [What happened]
    - **Issues Found**: [If any]
    - **Logs Attached**: [Log snippet]
    - **Recommendations**: [If needed]

------------------------------------------------------------------------

# # References

-   Process Management Analysis:
    `docs/technical/operations/Process_Management_and_Graceful_Shutdown.md`
-   Latent Reasoner Implementation:
    `docs/technical/operations/Latent_Reasoner_Graceful_Shutdown_Implementation.md`
-   Orchestrator Shutdown: `cmd/orchestrator/main.go` lines 240-265
-   Worker Signal Handling: `cmd/worker_*/main.go`
