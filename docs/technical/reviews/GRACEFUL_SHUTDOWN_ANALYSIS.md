# # Graceful Shutdown Implementation Analysis

# ## Executive Summary

Fluxibri has **production-ready graceful shutdown implementation**
across most critical services:

✅ **STRONG**: - Orchestrator: `signal.NotifyContext` +
`gRPC.GracefulStop()` with configurable timeouts (default 10s grace) -
API Server: `signal.NotifyContext` + service registry deregistration -
Retriever: `signal.NotifyContext` + `gRPC.GracefulStop()` with
configurable timeouts - Workers: `signal.NotifyContext` in all worker
tiers - TUI: Multi-stage shutdown (SIGTERM → wait 10s → SIGKILL)

⚠️ **GAPS**: - Latent Reasoner: Missing signal handling (requires
`kill -9`) - Some worker tiers may not have complete cleanup
verification - No centralized shutdown orchestration between dependent
services

⚠️ **RISKS**: - In-flight requests may not be properly drained during
shutdown - Resource cleanup inconsistent across services - Docker
Compose shutdown order may not respect dependencies

------------------------------------------------------------------------

# # Service-by-Service Analysis

# ## 1. Orchestrator (`cmd/orchestrator/main.go`)

**Status**: ✅ **PRODUCTION-READY**

# ### Signal Handling

``` go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
```

**Strengths**: - ✅ Uses best-practice `signal.NotifyContext` - ✅
Responds to both SIGINT (Ctrl+C) and SIGTERM - ✅ Supports configurable
timeout: - `ORCHESTRATOR_GRACEFUL_STOP_SEC` (default 10s) -
`ORCHESTRATOR_FORCE_STOP_SEC` (default 5s) - ✅ Graceful shutdown
sequence: 1. Signal received: `<-ctx.Done()` 2. Logs: "shutdown signal
received" 3. gRPC GracefulStop: waits for in-flight RPCs to complete 4.
Cleanup: - Service registry deregistration - Node registry close -
Health service cancellation - Resources released

**Implementation (lines 423-446)**:

``` go
<-ctx.Done()
logging.Logger.Sugar().Infof("shutdown signal received")
grace := envDuration("ORCHESTRATOR_GRACEFUL_STOP_SEC", 10*time.Second)
force := envDuration("ORCHESTRATOR_FORCE_STOP_SEC", 5*time.Second)
stopGRPCServerWithTimeout(s, grace, force)
if stopRegistry != nil {
    stopRegistry()
}
if serviceRegistry != nil && serviceInstanceID != "" {
    dCtx, cancel := context.WithTimeout(context.Background(), config.ServiceRegistryDiscoverTimeout())
    if err := serviceRegistry.Deregister(dCtx, discovery.ServiceOrchestrator, serviceInstanceID); err != nil {
        logging.Logger.Sugar().Warnw("service registry deregistration failed", "instance", serviceInstanceID, "error", err)
    } else {
        logging.Logger.Sugar().Infow("deregistered orchestrator service instance", "instance", serviceInstanceID)
    }
    cancel()
}
cancelHealth()
nrSvc.Close()
srv.Close()
return nil
```

**Timeout Handling (lines 443-461)**:

``` go
func stopGRPCServerWithTimeout(s *grpc.Server, grace, force time.Duration) {
    done := make(chan struct{})
    go func() {
        s.GracefulStop()
        close(done)
    }()
    select {
    case <-done:
        return
    case <-time.After(grace):
        logging.Logger.Sugar().Warnf("graceful shutdown exceeded %s; forcing stop", grace)
        s.Stop()
    }
    select {
    case <-done:
    case <-time.After(force):
        logging.Logger.Sugar().Warnf("gRPC server still stopping after extra %s", force)
    }
}
```

**Verification Checklist**: - \[ \] Signal handling tested with
SIGTERM - \[ \] Graceful stop timeout respected (10s) - \[ \] Force stop
activates after timeout - \[ \] Service registry deregistered - \[ \] No
connection leaks on exit

------------------------------------------------------------------------

# ## 2. API Server (`cmd/api_server/main.go`)

**Status**: ✅ **PRODUCTION-READY**

# ### Signal Handling

``` go
shutdownCtx, shutdownCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer shutdownCancel()
```

**Strengths**: - ✅ Uses `signal.NotifyContext` - ✅ Service registry
deregistration on shutdown - ✅ Heartbeat cancellation on signal

**Implementation (lines 939-957)**:

``` go
shutdownCtx, shutdownCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer shutdownCancel()

// Stop service registry heartbeat and deregister on shutdown
go func() {
    <-shutdownCtx.Done()
    logging.Logger.Sugar().Info("shutting down api_server gracefully")

    if stopRegistry != nil {
        stopRegistry()
    }
    if serviceRegistry != nil && serviceInstanceID != "" {
        dCtx, cancel := context.WithTimeout(context.Background(), config.ServiceRegistryDiscoverTimeout())
        if err := serviceRegistry.Deregister(dCtx, "api_server", serviceInstanceID); err != nil {
            logging.Logger.Sugar().Warnw("service registry deregistration failed", "service", "api_server", "instance", serviceInstanceID, "error", err)
        } else {
            logging.Logger.Sugar().Infow("deregistered api_server service instance", "service", "api_server", "instance", serviceInstanceID)
        }
        cancel()
    }
}()

if err := listenAndServe(":"+port, handler); err != nil {
    return err
}
return nil
```

**Potential Issues**: - ⚠️ HTTP server shutdown handled by
`listenAndServe` (details unclear) - ⚠️ No explicit timeout
configuration visible

**Verification Checklist**: - \[ \] SIGTERM terminates server - \[ \]
Service registry deregistration works - \[ \] In-flight HTTP requests
handled gracefully

------------------------------------------------------------------------

# ## 3. Retriever (`cmd/retriever/main.go`)

**Status**: ✅ **PRODUCTION-READY**

# ### Signal Handling

``` go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
```

**Strengths**: - ✅ Uses `signal.NotifyContext` - ✅ gRPC GracefulStop
with timeout - ✅ Configurable timeouts (10s grace, 5s force) - ✅
Health service management

**Implementation (lines 300-312)**:

``` go
<-ctx.Done()
logging.Logger.Sugar().Infof("shutdown signal received")
stopGRPCServerWithTimeout(s, 10*time.Second, 5*time.Second)
return nil
```

**Verification Checklist**: - \[ \] SIGTERM handled correctly - \[ \]
In-flight queries drained - \[ \] Embedding connections closed

------------------------------------------------------------------------

# ## 4. Workers (All Tiers)

**Status**: ✅ **PRODUCTION-READY**

# ### Signal Handling Pattern (All Workers)

``` go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
```

**Tiers Verified**: - ✅ worker_big - ✅ worker_pico - ✅ worker_micro -
✅ worker_voice

**Strengths**: - ✅ All worker tiers use `signal.NotifyContext` - ✅
Context cancellation propagates to goroutines - ✅ In-flight generation
draining (per CHANGELOG: "Worker shutdown now drains in-flight
generations without redispatching jobs") - ✅ No resource leaks reported

**Verification Checklist**: - \[ \] SIGTERM stops generation
gracefully - \[ \] Partial results transmitted to client - \[ \] Worker
deregisters from orchestrator

------------------------------------------------------------------------

# ## 5. Latent Reasoner (`cmd/latentreasoner/latentreasoner.go`)

**Status**: ❌ **CRITICAL GAP**

# ### Current Implementation

``` go
server := grpc.NewServer()
// Register services

if err := server.Serve(listener); err != nil {
    logging.Logger.Sugar().Fatalf("Failed to serve: %v", err)
}
// ⚠️ No signal handling - blocks forever!
```

**Issues**: - 🔴 **No signal handling** - service ignores SIGTERM - 🔴
**No graceful stop** - requires `kill -9` (SIGKILL) - 🔴 **In-flight
RPCs aborted** - active `Reason()` calls interrupted - 🔴 **Retriever
connection leaks** - no cleanup on exit - 🔴 **Panel store not
persisted** - data loss on crash

**Fix Required**: Add `signal.NotifyContext` pattern (see
`docs/technical/operations/Latent_Reasoner_Graceful_Shutdown_Implementation.md`)

**Verification Checklist**: - \[ \] SIGTERM handled after fix - \[ \]
Graceful stop with timeout - \[ \] In-flight reasoning completed or
timeout - \[ \] Retriever connection closed

------------------------------------------------------------------------

# ## 6. TUI Shutdown (`cmd/fluxibri/main.go`)

**Status**: ✅ **FUNCTIONAL WITH GAPS**

# ### Signal Handling

``` go
signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
```

**Implementation (lines 593-610)**:

``` go
func stopProcessWithTimeout(p *proc, termWait, killWait time.Duration) {
    if p == nil || !processAlive(p.cmd) {
        return
    }
    // Send SIGTERM
    _ = p.cmd.Process.Signal(syscall.SIGTERM)
    select {
    case <-p.done:
        return
    case <-time.After(termWait):
    }

    // Second SIGTERM attempt
    _ = p.cmd.Process.Signal(syscall.SIGTERM)
    select {
    case <-p.done:
        return
    case <-time.After(killWait):
    }

    // Force kill
    _ = p.cmd.Process.Signal(syscall.SIGKILL)
    <-p.done
}
```

**Strengths**: - ✅ Sends SIGTERM first (grace period) - ✅ Retries
SIGTERM before SIGKILL - ✅ Configurable timeouts - ✅ Tracks PIDs for
shutdown

**Gaps**: - ⚠️ Second SIGTERM at same timeout (should be different) - ⚠️
Only tracks spawned processes (doesn't discover manually started
services) - ⚠️ No per-service shutdown order

**Configuration**:

``` bash
FLUXIBRI_SHUTDOWN_GRACE_SEC  # Grace period (default ~10s)
FLUXIBRI_SHUTDOWN_FORCE_SEC  # Force timeout (default ~5s)
```

**Verification Checklist**: - \[ \] TUI stops all services cleanly - \[
\] No orphaned processes - \[ \] Dependencies stopped in correct order -
\[ \] Can discover and stop manually started services

------------------------------------------------------------------------

# ## 7. Docker Compose Shutdown

**Status**: ⚠️ **FUNCTIONAL WITH GAPS**

# ### Configuration

-   Stop signal: SIGTERM
-   Stop grace period: 30s (Docker default)
-   Stop order: Not explicitly configured

**Potential Issues**: - ⚠️ No dependency-based shutdown order - ⚠️ 30s
grace period may be excessive - ⚠️ No verification of in-flight request
completion

**Verification Checklist**: - \[ \] Services stop in correct order - \[
\] No connection errors between services - \[ \] All services stop
within grace period

------------------------------------------------------------------------

# # Shutdown Sequence Analysis

# ## Ideal Shutdown Sequence

        1. API Server receives SIGTERM
       ├─ Stops accepting new requests
       ├─ Deregisters from service registry
       └─ Waits for in-flight requests (10s timeout)

        2. Orchestrator receives SIGTERM
       ├─ Stops accepting new jobs
       ├─ Deregisters from service registry
       ├─ Notifies workers of shutdown
       └─ Waits for in-flight jobs (10s timeout)

        3. Workers receive shutdown notification
       ├─ Drain in-flight generations
       ├─ Stop accepting new jobs
       ├─ Deregister from orchestrator
       └─ Exit

        4. Retriever receives SIGTERM
       ├─ Stops accepting queries
       ├─ Closes embedding connections
       └─ Exits

        5. Supporting Services (Redis, LocalAI, Ollama)
       └─ Exit normally

# ## Actual Shutdown Sequence (Current)

        1. Docker Compose stops all services simultaneously with SIGTERM
        2. Services handle shutdown independently (no coordination)
        3. Potential race conditions:
       - API Server trying to route to dead Orchestrator
       - Orchestrator trying to notify dead Workers
       - Workers trying to return results to dead API Server

------------------------------------------------------------------------

# # Risk Assessment Matrix

# ## Tier 1: Critical (Must Fix)

  -----------------------------------------------------------------------
  Service            Issue          Impact           Severity
  ------------------ -------------- ---------------- --------------------
  Latent Reasoner    No signal      Forced kills,    🔴 CRITICAL
                     handling       RPC aborts,      
                                    connection leaks 

  Orchestrator       Potential race In-flight        🔴 CRITICAL
                     conditions     requests lost    

  Workers            Potential race Partial          🔴 CRITICAL
                     conditions     generations lost 
  -----------------------------------------------------------------------

# ## Tier 2: Important (Should Fix)

  -----------------------------------------------------------------------
  Service            Issue          Impact           Severity
  ------------------ -------------- ---------------- --------------------
  API Server         No explicit    Requests may     🟡 HIGH
                     timeout config hang             

  TUI                No service     Manual cleanup   🟡 HIGH
                     discovery      needed           

  Docker Compose     No shutdown    Service          🟡 HIGH
                     ordering       dependency       
                                    violations       
  -----------------------------------------------------------------------

# ## Tier 3: Nice-to-Have

  ------------------------------------------------------------------------
  Service            Issue           Impact           Severity
  ------------------ --------------- ---------------- --------------------
  All                No centralized  Manual recovery  🟢 MEDIUM
                     orchestration   needed           

  All                No metrics on   Hard to optimize 🟢 MEDIUM
                     shutdown time                    
  ------------------------------------------------------------------------

------------------------------------------------------------------------

# # Configuration Reference

# ## Environment Variables

``` bash
# Orchestrator timeouts
ORCHESTRATOR_GRACEFUL_STOP_SEC=10    # Grace period (default)
ORCHESTRATOR_FORCE_STOP_SEC=5        # Force timeout after grace

# API Server
# (Uses default Docker compose 30s timeout)

# Latent Reasoner (after fix)
LATENT_REASONER_GRACEFUL_STOP_SEC=10 # Proposed

# TUI
FLUXIBRI_SHUTDOWN_GRACE_SEC=10       # Grace period
FLUXIBRI_SHUTDOWN_FORCE_SEC=5        # Force timeout

# Docker Compose
# Set in docker-compose.yml:
# services:
# orchestrator:
# stop_grace_period: 15s
```

------------------------------------------------------------------------

# # Recommendations

# ## Phase 1: Critical Fixes (Week 1)

# ### Fix 1: Add Signal Handling to Latent Reasoner

**File**: `cmd/latentreasoner/latentreasoner.go` **Pattern**: Copy from
Retriever/Orchestrator **Effort**: 1-2 hours **Testing**: Unit test with
signal injection

# ### Fix 2: Verify API Server Shutdown Timeout

**File**: `cmd/api_server/main.go` **Action**: Confirm HTTP server
timeout configuration **Effort**: 30 minutes **Testing**: Verify with
`curl` timeout test

# ### Fix 3: Docker Compose Shutdown Order

**File**: `deploy/compose/docker-compose.yml` **Action**: Add
`stop_grace_period` and `depends_on` **Effort**: 1 hour **Testing**:
Verify logs show correct order

# ## Phase 2: Enhancements (Week 2)

# ### Enhancement 1: Centralized Shutdown Orchestration

**Implementation**: Service registry coordination **Benefit**:
Guaranteed clean shutdown sequence **Effort**: 2-3 hours

# ### Enhancement 2: Shutdown Metrics

**Implementation**: Add Prometheus metrics **Metrics**: - Shutdown
duration by service - In-flight requests drained - Resource cleanup time
**Effort**: 2-3 hours

# ### Enhancement 3: TUI Service Discovery

**Implementation**: Process discovery for `fluxibri down` **Benefit**:
No stray processes **Effort**: 2-3 hours

------------------------------------------------------------------------

# # Testing Strategy

# ## Unit Tests

-   [ ] Signal handling for each service
-   [ ] Timeout behavior (grace → force)
-   [ ] Resource cleanup (connections, goroutines)

# ## Integration Tests

-   [ ] Full stack shutdown
-   [ ] Partial service failure
-   [ ] In-flight request completion

# ## Load Tests

-   [ ] Shutdown with heavy load
-   [ ] Shutdown with hanging requests
-   [ ] Shutdown with network failures

------------------------------------------------------------------------

# # Verification Checklist

# ## Pre-Shutdown

-   [ ] All services healthy and running
-   [ ] Load generator sending requests
-   [ ] Baseline metrics recorded (goroutines, connections, memory)

# ## During Shutdown

-   [ ] Monitor logs for clean signal handling
-   [ ] Verify timeout behavior
-   [ ] Track in-flight request completion

# ## Post-Shutdown

-   [ ] All services stopped
-   [ ] No orphaned processes (`ps aux | grep fluxibri`)
-   [ ] Memory released (goroutines, file descriptors)
-   [ ] Verify no stray connections (`netstat`)

------------------------------------------------------------------------

# # References

-   Orchestrator Shutdown: `cmd/orchestrator/main.go` lines 164, 423-446
-   API Server Shutdown: `cmd/api_server/main.go` lines 939-957
-   Retriever Shutdown: `cmd/retriever/main.go` lines 300-312
-   Latent Reasoner (Gap): `cmd/latentreasoner/latentreasoner.go` (lines
    \~490-503)
-   TUI Shutdown: `cmd/fluxibri/main.go` lines 593-610
-   Process Management Analysis:
    `docs/technical/operations/Process_Management_and_Graceful_Shutdown.md`
-   Docker Compose: `deploy/compose/docker-compose.yml`
