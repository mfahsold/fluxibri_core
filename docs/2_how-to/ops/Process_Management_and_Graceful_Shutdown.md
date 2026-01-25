---
title: "Process Management and Graceful Shutdown Analysis"
updated: 2026-01-09
---

# Process Management and Graceful Shutdown Analysis

# # Executive Summary

**Current State**: ✅ **Robust with minor gaps**

Fluxibri has **solid graceful shutdown mechanisms** in place across most
components, but there are **opportunities for improvement** in the
Latent Reasoner service and script-based process management.

**Key Findings**: - ✅ Orchestrator, Workers: **Production-ready** with
proper signal handling and graceful stops - ⚠️ Latent Reasoner:
**Missing signal handling** - runs until EOF or crash - ⚠️ Scripts
(`start_local_stack.sh`): **Basic trap handling** but no per-service
graceful stops - ⚠️ `fluxibri down`: **Partial tracking** - may miss
manually started processes

------------------------------------------------------------------------

# # 1. Current Implementation Analysis

# ## 1.1 Go Services: Signal Handling

# ### ✅ **Orchestrator** (`cmd/orchestrator/main.go`)

**Status**: **Production-Ready**

``` go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

// ... server runs ...

<-ctx.Done()
logging.Logger.Sugar().Infof("shutdown signal received")

// Graceful shutdown with timeouts
grace := envDuration("ORCHESTRATOR_GRACEFUL_STOP_SEC", 10*time.Second)
force := envDuration("ORCHESTRATOR_FORCE_STOP_SEC", 5*time.Second)
stopGRPCServerWithTimeout(s, grace, force)
```

**Strengths**: - ✅ Uses `signal.NotifyContext` (best practice) - ✅
Configurable graceful timeout (default 10s) - ✅ Force-stop fallback
after grace period (SIGKILL after 5s) - ✅ Cleans up resources:
`nrSvc.Close()`, `srv.Close()`, health watch cancellation - ✅ Logs
shutdown progress

**Configuration**:

``` bash
ORCHESTRATOR_GRACEFUL_STOP_SEC=10  # Grace period before force
ORCHESTRATOR_FORCE_STOP_SEC=5       # Force timeout
```

# ### ✅ **Workers** (`cmd/worker_*/main.go`)

**Status**: **Production-Ready**

All workers use similar pattern:

``` go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
```

**Strengths**: - ✅ Signal handling present in: `worker_big`,
`worker_pico`, `worker_micro`, `worker_voice` - ✅ Context cancellation
propagates to all goroutines - ✅ Job completion handling: Workers drain
in-flight generations without redispatching (see CHANGELOG: "Worker
shutdown now drains in-flight generations without redispatching jobs")

# ### ⚠️ **Latent Reasoner** (`cmd/latentreasoner/latentreasoner.go`)

**Status**: **Missing Graceful Shutdown** 🔴

``` go
func main() {
    // ... initialization ...

    server := grpc.NewServer()
    // Register services

    if err := server.Serve(listener); err != nil {
        logging.Logger.Sugar().Fatalf("Failed to serve: %v", err)
    }
    // ⚠️  No signal handling! Blocks until error or EOF
}
```

**Issues**: - 🔴 **No `signal.NotifyContext`** - service runs until
crash or manual SIGKILL - 🔴 **No graceful gRPC shutdown** - active
requests may be interrupted - 🔴 **No resource cleanup** - retriever
client connection not closed - 🔴 **No timeout handling** - can't
control shutdown duration

**Impact**: - Users must use `kill -9` or `pkill -f` to stop service -
In-flight Reason() RPCs are aborted mid-processing - Retriever gRPC
connection leaks - Panel store not persisted on shutdown

------------------------------------------------------------------------

# ## 1.2 TUI Command: `fluxibri down`

**Status**: **Functional with Gaps**

# ### Current Implementation

``` go
// cmd/fluxibri/main.go
func stopProcess(p *proc) {
    stopProcessWithTimeout(p, shutdownGraceDuration(), shutdownForceDuration())
}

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

**Strengths**: - ✅ Sends SIGTERM first (graceful) - ✅ Retries SIGTERM
before SIGKILL - ✅ Configurable timeouts - ✅ Tracks PIDs in
`devUpState` for later shutdown

**Gaps**: - ⚠️ **Only tracks `fluxibri up` started processes** -
manually started services not tracked - ⚠️ **No PID file mechanism** -
can't discover running services - ⚠️ **No process group handling** -
child processes may survive

------------------------------------------------------------------------

# ## 1.3 Script-Based Management: `start_local_stack.sh`

**Status**: **Deprecated wrapper (delegates to TUI)**

The legacy script used to spawn every binary manually, kill processes
via `pkill`, and tail logs. That path is retired. The helper now prints
a deprecation warning and shells out to the canonical workflow:

``` bash
printf 'WARNING: scripts/start_local_stack.sh is deprecated. Use `./fluxibri up --non-interactive` instead.\n'
exec ./fluxibri up --non-interactive "$@"
```

**Implications**: - ✅ Reuses the battle-tested `fluxibri up`
orchestration (graceful stop logic, log streaming, retries) - ✅
Eliminates the dangerous `pkill` behaviour and ad-hoc sleep loops - ⚠️
Keep documentation and automation pointing at `fluxibri up` or
`./scripts/quickstart.sh` rather than resurrecting direct service
launches

------------------------------------------------------------------------

# # 2. Stray Process Scenarios

# ## Scenario 1: `fluxibri up` interrupted during startup

**What happens**: 1. Orchestrator starts successfully (PID 1234) 2.
Worker fails to bind port (error) 3. User Ctrl+C during error message 4.
**Orchestrator keeps running** because error abort path doesn't call
`stopProcess(orchProc)`

**Root Cause**: Error handling paths in `runDevUp()` don't consistently
clean up already-started processes.

**Evidence** (cmd/fluxibri/main.go lines 2194-2196):

``` go
workerProc, err := startSvc("./cmd/worker_small", ...)
if err != nil {
    stopProcess(orchProc)  // ✅ Good
    stopProcess(retrProc)  // ✅ Good
    logging.Logger.Sugar().Fatal(err)  // ✅ Exits
}
```

But earlier (lines 2137-2138):

``` go
orchProc, err := startSvc("./cmd/orchestrator", ...)
if err != nil {
    stopProcess(retrProc)  // ✅ Stops retriever
    logging.Logger.Sugar().Fatal(err)
    // ⚠️  What if orchestrator started but returned non-nil err later?
}
```

**Fix**: Ensure **all** error paths call cleanup for **all** started
processes.

------------------------------------------------------------------------

# ## Scenario 2: User manually starts services then runs `fluxibri up`

**What happens**: 1. User runs `./orchestrator` manually (PID 5678) 2.
User forgets and runs `fluxibri up` 3. `fluxibri up` tries to bind same
port → fails 4. User runs `fluxibri down` → only kills `fluxibri up`
tracked PIDs 5. **Original orchestrator (PID 5678) keeps running**

**Root Cause**: `devUpState` only tracks processes started by
`fluxibri up`.

**Current Warning** (lines 1846):

``` go
fmt.Println("Aborting. Run 'fluxibri dev-down' to stop the existing stack.")
```

**Issue**: User may not know about manually started processes.

------------------------------------------------------------------------

# ## Scenario 3: `start_local_stack.sh` used then `fluxibri down`

**What happens**: 1. Developer runs `./scripts/start_local_stack.sh` 2.
All services start with PIDs: 1001, 1002, 1003, 1004, 1005, 1006 3.
Developer runs `fluxibri down` (expects to stop everything) 4. **No
services stopped** - state file doesn't exist

**Root Cause**: Script and TUI use different tracking mechanisms.

------------------------------------------------------------------------

# ## Scenario 4: Latent Reasoner hangs on shutdown

**What happens**: 1. User runs `fluxibri down` 2. TUI sends SIGTERM to
latent reasoner 3. **Service ignores signal** (no handler) 4. After 10s
grace + 5s force, TUI sends SIGKILL 5. Latent reasoner is killed
brutally - in-flight Reason() RPCs aborted

**Root Cause**: Latent reasoner doesn't handle signals.

------------------------------------------------------------------------

# # 3. Recommendations

# ## Priority 1: Fix Latent Reasoner Signal Handling 🔴

**Implementation**:

``` go
func main() {
    // ... initialization ...

    // Add signal context
    ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
    defer stop()

    server := grpc.NewServer()
    // Register services

    // Start server in goroutine
    errCh := make(chan error, 1)
    go func() {
        if err := server.Serve(listener); err != nil {
            errCh <- err
        }
    }()

    // Wait for signal or error
    select {
    case <-ctx.Done():
        logging.Logger.Sugar().Info("Shutdown signal received, stopping gracefully...")

        // Graceful shutdown with timeout
        grace := 10 * time.Second
        if v := os.Getenv("LATENT_REASONER_GRACEFUL_STOP_SEC"); v != "" {
            if d, err := time.ParseDuration(v + "s"); err == nil {
                grace = d
            }
        }

        done := make(chan struct{})
        go func() {
            server.GracefulStop()
            close(done)
        }()

        select {
        case <-done:
            logging.Logger.Sugar().Info("Graceful shutdown complete")
        case <-time.After(grace):
            logging.Logger.Sugar().Warn("Graceful shutdown timeout, forcing stop")
            server.Stop()
        }

        // Cleanup resources
        if retrieverClient != nil {
            if conn, ok := retrieverClient.(interface{ Close() error }); ok {
                conn.Close()
            }
        }

    case err := <-errCh:
        logging.Logger.Sugar().Fatalf("Server error: %v", err)
    }
}
```

**Benefits**: - ✅ Handles SIGTERM gracefully - ✅ Allows in-flight RPCs
to complete - ✅ Configurable timeout - ✅ Cleans up retriever
connection

------------------------------------------------------------------------

# ## Priority 2: Improve `fluxibri down` Process Discovery ⚠️

**Option A: PID Files** (Recommended)

``` go
// Write PID files when starting services
func writePIDFile(service string, pid int) error {
    dir := filepath.Join(os.TempDir(), "fluxibri_pids")
    os.MkdirAll(dir, 0755)
    path := filepath.Join(dir, service+".pid")
    return os.WriteFile(path, []byte(strconv.Itoa(pid)), 0644)
}

// Discover running services from PID files
func discoverRunningServices() map[string]int {
    dir := filepath.Join(os.TempDir(), "fluxibri_pids")
    entries, _ := os.ReadDir(dir)
    pids := make(map[string]int)
    for _, e := range entries {
        if !strings.HasSuffix(e.Name(), ".pid") {
            continue
        }
        content, _ := os.ReadFile(filepath.Join(dir, e.Name()))
        pid, _ := strconv.Atoi(string(content))
        if processAlive(&exec.Cmd{Process: &os.Process{Pid: pid}}) {
            service := strings.TrimSuffix(e.Name(), ".pid")
            pids[service] = pid
        } else {
            // Clean up stale PID file
            os.Remove(filepath.Join(dir, e.Name()))
        }
    }
    return pids
}
```

**Benefits**: - ✅ Works across script and TUI - ✅ Discovers manually
started processes - ✅ Cleans up stale PIDs - ✅ Standard Unix pattern

**Option B: Process Group IDs**

Use `setsid()` to create process groups and kill entire group:

``` go
cmd.SysProcAttr = &syscall.SysProcAttr{
    Setpgid: true,
}
// Later: kill entire process group
syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
```

**Benefits**: - ✅ Kills child processes automatically - ✅ Handles
forked processes

**Drawbacks**: - ⚠️ More complex - ⚠️ May kill unintended processes if
PGID shared

------------------------------------------------------------------------

# ## Priority 3: Enhance `start_local_stack.sh` ⚠️

**Improvements**:

``` bash
# !/usr/bin/env bash
set -euo pipefail

# PID tracking array
declare -a PIDS=()
declare -a SERVICES=()

# Function to start service and track PID
start_service() {
    local name="$1"
    local cmd="$2"

    echo "  ▶ Starting $name..."
    eval "$cmd > logs/${name}.log 2>&1 &"
    local pid=$!
    PIDS+=("$pid")
    SERVICES+=("$name")

# Write PID file
    echo "$pid" > "/tmp/fluxibri_pids/${name}.pid"

    sleep 1

    if ! kill -0 "$pid" 2>/dev/null; then
        echo "  ✗ $name failed to start (check logs/${name}.log)"
        return 1
    fi
    echo "  ✓ $name started (PID $pid)"
}

# Graceful shutdown function
graceful_shutdown() {
    echo ""
    echo "🛑 Stopping all services gracefully..."

    for i in "${!PIDS[@]}"; do
        local pid="${PIDS[$i]}"
        local service="${SERVICES[$i]}"

        if kill -0 "$pid" 2>/dev/null; then
            echo "  → Stopping $service (PID $pid)..."
            kill -TERM "$pid" 2>/dev/null || true
        fi
    done

# Wait up to 10s for graceful shutdown
    echo "  ⏳ Waiting for graceful shutdown (10s)..."
    for i in {1..10}; do
        all_stopped=true
        for pid in "${PIDS[@]}"; do
            if kill -0 "$pid" 2>/dev/null; then
                all_stopped=false
                break
            fi
        done
        if $all_stopped; then
            echo "  ✓ All services stopped gracefully"
            cleanup_pid_files
            exit 0
        fi
        sleep 1
    done

# Force kill remaining processes
    echo "  ⚠️  Some services didn't stop, forcing..."
    for i in "${!PIDS[@]}"; do
        local pid="${PIDS[$i]}"
        local service="${SERVICES[$i]}"
        if kill -0 "$pid" 2>/dev/null; then
            echo "    → Force killing $service (PID $pid)"
            kill -KILL "$pid" 2>/dev/null || true
        fi
    done

    cleanup_pid_files
    exit 0
}

cleanup_pid_files() {
    for service in "${SERVICES[@]}"; do
        rm -f "/tmp/fluxibri_pids/${service}.pid"
    done
}

# Setup trap
trap graceful_shutdown INT TERM EXIT

# Create PID directory
mkdir -p /tmp/fluxibri_pids

# Kill existing services more safely
echo "🔄 Stopping existing services..."
for service in retriever orchestrator worker_pico worker_small api_server latentreasoner; do
    if [ -f "/tmp/fluxibri_pids/${service}.pid" ]; then
        pid=$(cat "/tmp/fluxibri_pids/${service}.pid")
        if kill -0 "$pid" 2>/dev/null; then
            echo "  → Found running $service (PID $pid), stopping..."
            kill -TERM "$pid" 2>/dev/null || true
            sleep 0.5
        fi
        rm -f "/tmp/fluxibri_pids/${service}.pid"
    fi
done
sleep 2

# Start services with tracking
start_service "retriever" "RETRIEVER_GRPC_PORT=$RETRIEVER_PORT ./retriever"
start_service "latentreasoner" "LATENT_REASONER_PORT=$LATENT_REASONER_PORT ./latentreasoner"
# ... more services ...

echo ""
echo "✅ All services started"
echo ""
echo "📋 Tailing logs (Ctrl+C to stop all services gracefully):"
tail -f logs/*.log
```

**Benefits**: - ✅ Graceful shutdown with 10s timeout - ✅ Per-service
status tracking - ✅ PID file integration - ✅ Better error messages -
✅ Cleanup on exit

------------------------------------------------------------------------

# ## Priority 4: Add Health Check Wait Logic ⚠️

**Problem**: Current `sleep 1` or `sleep 2` is arbitrary.

**Solution**: Wait for actual service readiness:

``` bash
wait_for_service() {
    local name="$1"
    local port="$2"
    local timeout="${3:-30}"

    echo "  ⏳ Waiting for $name on port $port..."

    for i in $(seq 1 $timeout); do
        if nc -z localhost "$port" 2>/dev/null; then
            echo "  ✓ $name ready"
            return 0
        fi
        sleep 1
    done

    echo "  ✗ $name not ready after ${timeout}s"
    return 1
}

# Usage:
start_service "retriever" "..."
wait_for_service "retriever" "$RETRIEVER_PORT" 30
```

------------------------------------------------------------------------

# # 4. Testing Recommendations

# ## Test Cases

1.  **Graceful Shutdown Test**:

    ``` bash
# Start services
    ./fluxibri up

# Send SIGTERM
    kill -TERM $(cat /tmp/fluxibri_pids/orchestrator.pid)

# Verify logs show "shutdown signal received"
# Verify process exits within 10s
# Verify no "failed to close" errors
    ```

2.  **Force Kill Test**:

    ``` bash
# Start services
    ./fluxibri up

# Simulate hanging by attaching debugger
    gdb -p $(cat /tmp/fluxibri_pids/orchestrator.pid)
# (gdb) signal SIGSTOP

# Send SIGTERM from another terminal
    kill -TERM $(cat /tmp/fluxibri_pids/orchestrator.pid)

# Verify force kill after grace+force timeout (15s)
    ```

3.  **Stray Process Detection**:

    ``` bash
# Manually start orchestrator
    ./orchestrator &

# Run fluxibri down
    ./fluxibri down

# Verify warning about untracked processes
# Verify manual process still running (correct)
    ```

4.  **Error Path Cleanup**:

    ``` bash
# Block port 9001
    nc -l 9001 &

# Try to start (should fail)
    ./fluxibri up

# Verify no stray processes
    ps aux | grep -E "orchestrator|retriever|worker"
    ```

------------------------------------------------------------------------

# # 5. Configuration Reference

# ## Shutdown Timeouts

``` bash
# Orchestrator
ORCHESTRATOR_GRACEFUL_STOP_SEC=10  # Grace period
ORCHESTRATOR_FORCE_STOP_SEC=5       # Force timeout

# Latent Reasoner (proposed)
LATENT_REASONER_GRACEFUL_STOP_SEC=10

# Workers (use same pattern)
WORKER_GRACEFUL_STOP_SEC=10
WORKER_FORCE_STOP_SEC=5

# TUI defaults
FLUXIBRI_SHUTDOWN_GRACE_SEC=10
FLUXIBRI_SHUTDOWN_FORCE_SEC=5
```

# ## PID Files

``` bash
# Default location
/tmp/fluxibri_pids/*.pid

# Override with
FLUXIBRI_PID_DIR=/var/run/fluxibri
```

------------------------------------------------------------------------

# # 6. Implementation Checklist

# ## Phase 1: Critical Fixes (Week 1)

-   [ ] Add signal handling to `cmd/latentreasoner/latentreasoner.go`
-   [ ] Add graceful stop timeout configuration
-   [ ] Add retriever client cleanup
-   [ ] Test latent reasoner shutdown with in-flight RPCs
-   [ ] Update CHANGELOG.md with fix

# ## Phase 2: Process Management (Week 2)

-   [ ] Implement PID file mechanism in `cmd/fluxibri/main.go`
-   [ ] Add `discoverRunningServices()` function
-   [ ] Update `fluxibri down` to discover and stop all Fluxibri
    processes
-   [ ] Add warnings for manually started processes
-   [ ] Test cross-script shutdown

# ## Phase 3: Script Improvements (Week 3)

-   [ ] Refactor `scripts/start_local_stack.sh` with graceful shutdown
-   [ ] Add health check wait logic
-   [ ] Add per-service status tracking
-   [ ] Integrate PID files
-   [ ] Test Ctrl+C graceful stop

# ## Phase 4: Testing & Documentation (Week 4)

-   [ ] Create test suite for shutdown scenarios
-   [ ] Add smoke tests for process cleanup
-   [ ] Document shutdown behavior in `docs/2_how-to/ops/`
-   [ ] Update AGENTS.md with shutdown best practices
-   [ ] Create runbook for debugging stray processes

------------------------------------------------------------------------

# ## Configuration visibility

-   Use `fluxibri env-info --json` when collecting diagnostics. The
    command masks sensitive values; avoid copying raw environment dumps
    into tickets.
-   Long-running processes should prefer `config.Bind` + struct
    validation to expose configuration state safely. If additional
    redaction is required, add masking logic before dumping structs to
    logs.
-   Future secrets integrations will follow the precedence documented in
    `Config_Migration_Strategy.md`. When that lands, ensure any new
    shutdown or debugging runbooks keep secrets out of TTY output.

------------------------------------------------------------------------

# # 7. Related Documentation

-   **Orchestrator Shutdown**: `cmd/orchestrator/main.go` lines 240-265
-   **Worker Shutdown**: `pkg/simpleworker/simpleworker.go` (CHANGELOG:
    "Worker shutdown now drains in-flight generations")
-   **TUI Stop Logic**: `cmd/fluxibri/main.go` lines 1326-1355,
    3571-3595
-   **Script Shutdown**: `scripts/start_local_stack.sh` lines 202
-   **Signal Handling Examples**: `cmd/worker_*/main.go`,
    `cmd/orchestrator/main.go`

------------------------------------------------------------------------

# # 8. Conclusion

**Overall Assessment**: **B+ (Good with Improvement Needed)**

**Strengths**: - ✅ Orchestrator and workers have **production-quality**
graceful shutdown - ✅ TUI has **sophisticated** process tracking and
timeout handling - ✅ Configuration flexibility for timeouts

**Gaps**: - 🔴 Latent reasoner **missing critical signal handling** - ⚠️
Cross-script process discovery **limited** - ⚠️ Error path cleanup
**inconsistent**

**Recommendation**: Implement **Phase 1 (Critical Fixes)** immediately
before production deployment. Phases 2-4 can follow as operational
improvements.

**Estimated Effort**: - Phase 1: **2-4 hours** (critical) - Phase 2: **1
day** (high priority) - Phase 3: **1 day** (medium priority) - Phase 4:
**1 day** (nice-to-have)

**Total**: \~3-4 days for complete solution.
