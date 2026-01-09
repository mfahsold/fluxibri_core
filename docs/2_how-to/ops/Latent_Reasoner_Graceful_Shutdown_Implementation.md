---
title: "Latent Reasoner Graceful Shutdown - Implementation Guide"
updated: 2026-01-09
---

# Latent Reasoner Graceful Shutdown - Implementation Guide

**Priority**: 🔴 **CRITICAL** - Must fix before production

**Estimated Effort**: 2-4 hours

**Related**:
`docs/2_how-to/ops/Process_Management_and_Graceful_Shutdown.md`

------------------------------------------------------------------------

# # Problem

The latent reasoner service (`cmd/latentreasoner/latentreasoner.go`)
**does not handle SIGTERM/SIGINT**, causing:

1.  **Forced kills required** - Users must use `kill -9` or `pkill -9`
2.  **In-flight RPC aborts** - Active `Reason()` calls interrupted
    mid-processing
3.  **Resource leaks** - Retriever gRPC connection not closed properly
4.  **No graceful degradation** - Panel store not persisted

**Current Code** (lines 490-503):

``` go
server := grpc.NewServer()
// ... register services ...

if err := server.Serve(listener); err != nil {
    logging.Logger.Sugar().Fatalf("Failed to serve: %v", err)
}
// ⚠️  Blocks here forever - no signal handling!
```

------------------------------------------------------------------------

# # Solution

Add signal context and graceful shutdown with timeout.

# ## Implementation

**File**: `cmd/latentreasoner/latentreasoner.go`

**Changes**:

1.  Import `os/signal` and `syscall`:

    ``` go
    import (
        // ... existing imports ...
        "os/signal"
        "syscall"
    )
    ```

2.  Replace `main()` server startup (after line 500):

``` go
func main() {
    // ... existing initialization code ...

    server := grpc.NewServer()

    // Register services
    pb.RegisterLatentPanelOpsServer(server, serverInstance)
    reasonerService, err := newLatentReasonerService(panelStore, retrieverClient)
    if err != nil {
        logging.Logger.Sugar().Warnf("Failed to initialize LatentReasoner service: %v (continuing with LatentPanelOps only)", err)
    } else {
        latentpb.RegisterLatentReasonerServer(server, reasonerService)
        if retrieverClient != nil {
            logging.Logger.Sugar().Info("✅ LatentReasoner service registered: Reason() RPC with RAG-based answers (Warp-Core integration)")
        } else {
            logging.Logger.Sugar().Info("LatentReasoner service registered: Reason() RPC with template-based answers (no retriever)")
        }
    }

    logging.Logger.Sugar().Infof("Latent Reasoner server starting on %s (gRPC)", port)
    logging.Logger.Sugar().Infof("Panel store initialized with max_sessions=%d", maxSessions)
    logging.Logger.Sugar().Info("LatentPanelOps service ready: BuildPanel, Summarize, Project, KNN, Cluster, Export")

    // Register reflection for grpcurl/debugging
    reflection.Register(server)

    // === NEW: Signal handling and graceful shutdown ===

    // Create signal context
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()

    // Start server in goroutine
    errCh := make(chan error, 1)
    go func() {
        if err := server.Serve(listener); err != nil {
            errCh <- err
        }
    }()

    // Wait for signal or server error
    select {
    case <-ctx.Done():
        logging.Logger.Sugar().Info("🛑 Shutdown signal received, stopping gracefully...")

        // Get graceful stop timeout from env (default 10s)
        grace := 10 * time.Second
        if v := os.Getenv("LATENT_REASONER_GRACEFUL_STOP_SEC"); v != "" {
            if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
                grace = time.Duration(sec) * time.Second
            }
        }

        // Graceful stop with timeout
        done := make(chan struct{})
        go func() {
            logging.Logger.Sugar().Infof("Initiating graceful stop (timeout: %v)...", grace)
            server.GracefulStop() // Waits for in-flight RPCs to complete
            close(done)
        }()

        select {
        case <-done:
            logging.Logger.Sugar().Info("✅ Graceful shutdown complete")
        case <-time.After(grace):
            logging.Logger.Sugar().Warnf("⚠️  Graceful shutdown timeout (%v), forcing stop", grace)
            server.Stop() // Force stop
        }

        // Cleanup resources
        if retrieverClient != nil {
            // Close retriever gRPC connection
            if conn, ok := retrieverClient.(interface{ Close() error }); ok {
                if err := conn.Close(); err != nil {
                    logging.Logger.Sugar().Warnf("Retriever connection close error: %v", err)
                } else {
                    logging.Logger.Sugar().Info("Retriever connection closed")
                }
            }
        }

        logging.Logger.Sugar().Info("Latent Reasoner shutdown complete")

    case err := <-errCh:
        logging.Logger.Sugar().Fatalf("Server error: %v", err)
    }
}
```

------------------------------------------------------------------------

# # Configuration

Add to `.env` and `.env.example`:

``` bash
# Latent Reasoner Graceful Shutdown
LATENT_REASONER_GRACEFUL_STOP_SEC=10  # Grace period before force stop (default: 10)
```

------------------------------------------------------------------------

# # Testing

# ## Test 1: Graceful Shutdown with In-Flight RPCs

``` bash
# Terminal 1: Start latent reasoner
./latentreasoner

# Terminal 2: Send long-running RPC
grpcurl -plaintext -d '{
  "session_id":"test1",
  "task_id":"task1",
  "text":"Complex reasoning query that takes time",
  "mode":"ccot",
  "max_steps":100
}' localhost:9105 fluxibri.latent.LatentReasoner/Reason &

# Terminal 3: Send SIGTERM while RPC in progress
sleep 2
kill -TERM $(pgrep -f latentreasoner)

# Expected:
# - Log: "🛑 Shutdown signal received, stopping gracefully..."
# - Log: "Initiating graceful stop (timeout: 10s)..."
# - RPC completes successfully (returns result)
# - Log: "✅ Graceful shutdown complete"
# - Process exits cleanly
```

# ## Test 2: Force Stop Timeout

``` bash
# Terminal 1: Start with short timeout
LATENT_REASONER_GRACEFUL_STOP_SEC=2 ./latentreasoner

# Terminal 2: Send long RPC (20s)
grpcurl -plaintext -d '{...}' localhost:5001 fluxibri.latent.LatentReasoner/Reason &

# Terminal 3: SIGTERM immediately
kill -TERM $(pgrep -f latentreasoner)

# Expected:
# - Log: "🛑 Shutdown signal received..."
# - Wait 2s
# - Log: "⚠️  Graceful shutdown timeout (2s), forcing stop"
# - RPC aborted (connection closed)
# - Process exits within 2s
```

# ## Test 3: Integration with `fluxibri down`

``` bash
# Start full stack
./fluxibri up

# Verify latent reasoner tracked
cat /tmp/fluxibri_state.json | jq '.PIDs.latentreasoner'

# Stop stack
./fluxibri down

# Expected:
# - Latent reasoner logs show graceful shutdown
# - Process exits within grace period (10s default)
# - No stray latentreasoner processes
```

# ## Test 4: Retriever Connection Cleanup

``` bash
# Start retriever + latent reasoner
./retriever &
RETRIEVER_ENDPOINT=localhost:9001 ./latentreasoner &

# Verify connection established
# (check logs for "✅ Retriever client connected")

# Stop latent reasoner
kill -TERM $(pgrep -f latentreasoner)

# Check retriever logs - should show connection closed
tail -f logs/retriever.log | grep -i "disconnect\|close"

# Expected:
# - Latent reasoner log: "Retriever connection closed"
# - No "connection reset" or error logs
```

------------------------------------------------------------------------

# # Validation Checklist

-   [ ] Code compiles successfully
-   [ ] Service starts normally
-   [ ] SIGTERM triggers graceful shutdown (logs show "🛑 Shutdown
    signal received")
-   [ ] In-flight RPCs complete before shutdown
-   [ ] Timeout forces stop after grace period
-   [ ] Retriever connection closed cleanly
-   [ ] `fluxibri down` stops latent reasoner gracefully
-   [ ] No stray processes after shutdown
-   [ ] Logs show clean shutdown sequence

------------------------------------------------------------------------

# # CHANGELOG Entry

Add to `CHANGELOG.md` under `[Unreleased]`:

``` markdown
- **Fix: Latent Reasoner Graceful Shutdown (CRITICAL) 🔴** - Added signal handling (SIGTERM/SIGINT) to latent reasoner service to enable graceful shutdowns instead of forced kills. Implemented `signal.NotifyContext` with configurable grace period (default 10s via `LATENT_REASONER_GRACEFUL_STOP_SEC`), `server.GracefulStop()` to allow in-flight `Reason()` RPCs to complete, timeout with force-stop fallback after grace period, and retriever gRPC connection cleanup on exit. Impact: Users can now stop latent reasoner with `Ctrl+C` or `kill -TERM`, active reasoning requests complete successfully before shutdown (up to grace timeout), no resource leaks, clean integration with `fluxibri down`. Previously service ignored SIGTERM requiring `kill -9`, causing aborted RPCs and connection leaks. (cmd/latentreasoner/latentreasoner.go lines 495-550, .env LATENT_REASONER_GRACEFUL_STOP_SEC) (Refs AGENTS.md)
```

------------------------------------------------------------------------

# # Related Issues

-   **Orchestrator**: Already has graceful shutdown (lines 240-265)
-   **Workers**: Already have graceful shutdown (`signal.NotifyContext`)
-   **Scripts**: Need separate improvement (see
    `Process_Management_and_Graceful_Shutdown.md` Priority 3)

------------------------------------------------------------------------

# # Follow-up Tasks

After implementing latent reasoner fix:

1.  **Add graceful shutdown to Retriever** (`cmd/retriever/main.go`)
2.  **Add graceful shutdown to API Server** (`cmd/api_server/main.go`)
3.  **Implement PID file mechanism** for cross-script process discovery
4.  **Audit tooling/scripts** to ensure they invoke
    `fluxibri up --non-interactive` (legacy `start_local_stack.sh` now
    delegates to this path)
5.  **Create shutdown test suite** in `tests/`

------------------------------------------------------------------------

# # References

-   Full Analysis:
    `docs/2_how-to/ops/Process_Management_and_Graceful_Shutdown.md`
-   Go Signal Handling: https://pkg.go.dev/os/signal
-   gRPC Graceful Stop:
    https://pkg.go.dev/google.golang.org/grpc#Server.GracefulStop
-   Orchestrator Example: `cmd/orchestrator/main.go` lines 97, 240-265
