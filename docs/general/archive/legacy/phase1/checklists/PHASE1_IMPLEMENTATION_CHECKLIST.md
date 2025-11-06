---
title: "Phase 1 Implementation Checklist"
summary: Checklist for executing the Phase 1 hardware monitor implementation.
updated: 2025-10-30
---

# # Phase 1: Hardware Monitor Implementation Checklist

# ## 📋 Pre-Implementation Setup

-   [ ] Create directory structure:
    `mkdir -p pkg/multinode/monitor cmd/hardware-monitor-cli`
-   [ ] Review PHASE1_HARDWARE_MONITOR_IMPLEMENTATION.md (entire
    document)
-   [ ] Review MULTINODE_ARCHITECTURE_PLAN.md (Hardware Monitor section,
    lines 227-245)
-   [ ] Ensure you have Go 1.23+ installed: `go version`
-   [ ] Review existing orchestrator code: `pkg/orchestrator/server.go`

# ## 🏗️ Step 1: Type Definitions

**File**: `pkg/multinode/types.go`

-   [ ] Copy HardwareStatus struct (all 20 fields)
-   [ ] Copy NetworkInterface struct
-   [ ] Copy ProcessInfo struct
-   [ ] Copy HealthStatus struct
-   [ ] Add documentation comments to all fields
-   [ ] Test compilation: `go build ./pkg/multinode`

# ## 🔧 Step 2: Core Monitor (Platform-Agnostic)

**File**: `pkg/multinode/monitor/monitor.go`

-   [ ] Copy Monitor struct definition
-   [ ] Implement NewMonitor() constructor
-   [ ] Implement Start(ctx) - starts ticker, calls collect()
-   [ ] Implement GetLatestStatus() - thread-safe read via RWMutex
-   [ ] Implement collect() - delegates to platform-specific
    collectXXXMetrics()
-   [ ] Add logrus logging to Start() for startup message
-   [ ] Test compilation: `go build ./pkg/multinode/monitor`

# ## 🐧 Step 3: Unix/Linux Implementation

**File**: `pkg/multinode/monitor/hardware_unix.go`

**Build tag**: `//go:build linux || darwin` (top of file)

-   [ ] Add `package monitor` and imports
-   [ ] Implement collectCPUMetrics()
    - [ ] CPU count via `runtime.NumCPU()`
    - [ ] CPU model from `/proc/cpuinfo`
    - [ ] CPU frequency from `/proc/cpuinfo` or
        `/sys/devices/system/cpu/`
    - [ ] CPU usage placeholder (0.0 for now, real calc in Phase 2)
-   [ ] Implement collectMemoryMetrics()
    - [ ] Parse `/proc/meminfo` for MemTotal
    - [ ] Parse `/proc/meminfo` for MemAvailable
    - [ ] Calculate used = total - available
-   [ ] Implement collectTemperature()
    - [ ] Check `/sys/class/thermal/thermal_zone0/temp`
    - [ ] Fallback to
        `/sys/devices/virtual/thermal/thermal_zone0/temp`
    - [ ] Parse millidegrees and divide by 1000
    - [ ] Return (temp, ok) tuple
-   [ ] Add helper functions (getCPUModel, getCPUFrequency, getCPUUsage)
-   [ ] Test on Linux: `go test ./pkg/multinode/monitor -v`

# ## 🪟 Step 4: Windows Implementation

**File**: `pkg/multinode/monitor/hardware_windows.go`

**Build tag**: `//go:build windows` (top of file)

-   [ ] Add `package monitor` and imports (windows, unsafe, runtime)
-   [ ] Implement collectCPUMetrics()
    - [ ] CPU count via `runtime.NumCPU()`
    - [ ] CPU model from Registry:
        `HARDWARE\DESCRIPTION\System\CentralProcessor\0`
    - [ ] CPU frequency from Registry
-   [ ] Implement collectMemoryMetrics()
    - [ ] Use `windows.GlobalMemoryStatusEx()`
    - [ ] Extract TotalPhys and AvailPhys
-   [ ] Implement collectTemperature() - return (0, false) for now
-   [ ] Add Registry helper functions
-   [ ] Test on Windows (if available):
    `go test ./pkg/multinode/monitor -v`

# ## 🎮 Step 5: GPU Detection

**File**: `pkg/multinode/monitor/gpu.go`

-   [ ] Add `package monitor` and imports (os/exec, strings, etc)
-   [ ] Implement collectGPUMetrics() - tries all GPU types, returns
    first found
-   [ ] Implement tryNVIDIAGPU()
    - [ ] Check for `nvidia-smi` in PATH
    - [ ] Execute:
        `nvidia-smi --query-gpu=memory.total,memory.used,utilization.gpu --format=csv,noheader,nounits`
    - [ ] Parse output and return (gpuType, usage, memory, memoryUsed,
        ok)
-   [ ] Implement tryAMDGPU()
    - [ ] Check for `rocm-smi` in PATH
    - [ ] Execute command and parse output
-   [ ] Implement tryIntelGPU()
    - [ ] Check for `clinfo` in PATH
    - [ ] Check if output contains "Intel"
-   [ ] Implement tryMetalGPU()
    - [ ] Check for `/System/Library/Frameworks/Metal.framework`
        (macOS)
-   [ ] Test each: `GPU_AVAILABLE=1 go test ./pkg/multinode/monitor -v`

# ## ❤️ Step 6: Health Evaluation

**File**: `pkg/multinode/health.go`

-   [ ] Add `package multinode` at top
-   [ ] Implement EvaluateHealth() method on HardwareStatus
    - [ ] Create HealthStatus struct instance
    - [ ] Check CPU (\>90% warning, \>95% critical)
    - [ ] Check Memory (\>90% warning, \>95% critical)
    - [ ] Check Temperature if available (\>85°C warning, \>95°C
        critical)
    - [ ] Check GPU if available (\>95% usage, memory warnings)
    - [ ] Call RecommendTier() to set recommended tier
-   [ ] Implement RecommendTier() method
    - [ ] BIG: 8+ cores, 16GB+ memory, \<50% usage, low temp, optional
        GPU
    - [ ] SMALL: 4-7 cores, 8GB+ memory, \<70% usage
    - [ ] MICRO: 2+ cores, 4GB+ memory, \>20% memory available
    - [ ] Default fallback to "micro"
-   [ ] Implement helper methods: CanAcceptBig(), CanAcceptSmall(),
    CanAcceptMicro()
-   [ ] Test: `go test ./pkg/multinode -v`

# ## 🧪 Step 7: Unit Tests

**File**: `pkg/multinode/monitor/monitor_test.go`

-   [ ] Create test file with build tag (no build tag for tests)
-   [ ] TestMonitorStart()
    - [ ] Create Monitor with test nodeID
    - [ ] Call Start() with timeout context (2s)
    - [ ] Wait 100ms for collection
    - [ ] Assert status not nil
    - [ ] Assert CPUCount \> 0
    - [ ] Assert MemoryTotal \> 0
    - [ ] Assert NodeID matches
-   [ ] TestHardwareMetrics()
    - [ ] Call collectCPUMetrics()
    - [ ] Assert CPUCount \> 0
    - [ ] Log results
-   [ ] TestMemoryMetrics()
    - [ ] Call collectMemoryMetrics()
    - [ ] Assert MemTotal \> 0
    - [ ] Assert MemUsed \<= MemTotal
    - [ ] Log GB values
-   [ ] TestGPUDetection()
    - [ ] Call collectGPUMetrics()
    - [ ] If ok, log GPU info; otherwise skip
-   [ ] Run tests: `go test ./pkg/multinode/monitor -v`
-   [ ] Verify 80%+ coverage: `go test ./pkg/multinode/monitor -cover`

# ## 🎯 Step 8: CLI Tool (Optional but Recommended)

**File**: `cmd/hardware-monitor-cli/main.go`

-   [ ] Create main() function
-   [ ] Read FLUXIBRI_NODE_ID from env or use hostname
-   [ ] Create Monitor with node ID and logrus logger
-   [ ] Call Start(context.Background())
-   [ ] Setup signal handler (SIGINT, SIGTERM)
-   [ ] Setup ticker to print status every 5 seconds
-   [ ] Implement printStatus() function
    - [ ] Clear screen with ANSI codes
    - [ ] Print CPU, Memory, Temp, GPU info formatted
    - [ ] If FORMAT=json env var, also print JSON
-   [ ] Build:
    `go build -o hardware-monitor cmd/hardware-monitor-cli/main.go`
-   [ ] Test: `./hardware-monitor` (should update every 5s)
-   [ ] Kill with Ctrl+C (signal handler should work)

# ## 🔗 Step 9: Orchestrator Integration

**File**: `cmd/orchestrator/main.go`

-   [ ] Add import:
    `"github.com/mfahsold/fluxibri_core/pkg/multinode/monitor"`
-   [ ] Add global variable:
    `var globalHardwareMonitor *monitor.Monitor`
-   [ ] In init() or early in main():
    - [ ] Check `FLUXIBRI_MULTINODE_ENABLED` env var
    - [ ] If "1", create Monitor with FLUXIBRI_NODE_ID or hostname
    - [ ] Call Start(context.Background())
    - [ ] Store in globalHardwareMonitor
    - [ ] Log startup message or error
-   [ ] Do NOT defer cancel() - let it run indefinitely
-   [ ] Test: `./fluxibri up --quick` should log "Hardware monitor
    started"

# ## 📡 Step 10: REST Endpoint

**File**: `cmd/orchestrator-status-api/main.go` or similar

-   [ ] Add route: `GET /api/multinode/hardware`

-   [ ] Implement handler:

    - [ ] Check if globalHardwareMonitor is nil → return 400 error
    - [ ] Get status:
        `status := globalHardwareMonitor.GetLatestStatus()`
    - [ ] Return JSON: `c.JSON(200, status)`

-   [ ] Test via curl:

    ``` bash
    curl http://localhost:9000/api/multinode/hardware | jq
    ```

-   [ ] Verify response includes all fields

# ## ⚙️ Step 11: Configuration

**File**: `.env` and `.env.local`

Add to `.env`:

``` bash
# Multi-node hardware monitoring
FLUXIBRI_MULTINODE_ENABLED=1
FLUXIBRI_NODE_ID=my-laptop-1
FLUXIBRI_HW_MONITOR_INTERVAL=5s
```

-   [ ] Add these variables to .env
-   [ ] Rebuild: `./scripts/quickstart.sh`
-   [ ] Verify in docker-compose.yml environment section

# ## 🚀 Step 12: Full Integration Test

-   [ ] Run quickstart: `./scripts/quickstart.sh`
-   [ ] Start stack: `./fluxibri up --quick`
-   [ ] Wait 5 seconds for first collection
-   [ ] Test endpoint:
    `curl http://localhost:9000/api/multinode/hardware | jq`
-   [ ] Verify response has:
    - [ ] `node_id` field
    - [ ] `timestamp` field
    - [ ] `cpu_count` \> 0
    - [ ] `memory_total` \> 0
    - [ ] All other expected fields
-   [ ] Check orchestrator logs:
    `docker logs compose-orchestrator-1 | grep "Hardware monitor"`
-   [ ] Stop stack: `./fluxibri down`

# ## ✅ Final Validation

-   [ ] All unit tests pass: `go test ./pkg/multinode/... -v`
-   [ ] Test coverage ≥80%: `go test ./pkg/multinode/... -cover`
-   [ ] No compilation errors: `go build ./...`
-   [ ] CLI tool works: `./hardware-monitor` (run 10 seconds)
-   [ ] REST endpoint returns data: curl test
-   [ ] Logs show startup message
-   [ ] No memory leaks: Monitor runs for 2 minutes without issues

# ## 📝 Documentation

-   [ ] Update PHASE1_IMPLEMENTATION_COMPLETE.md with results
-   [ ] Add entry to CHANGELOG.md: "feat(multinode): Hardware status
    monitoring"
-   [ ] Update PRD or backlog status
-   [ ] Commit all changes with message:
    `feat(multinode): Implement Phase 1 hardware monitor`

------------------------------------------------------------------------

# # ⏱️ Time Breakdown

-   **Step 1-2**: 30 minutes (types + monitor core)
-   **Step 3-5**: 60 minutes (platform code + GPU)
-   **Step 6-7**: 45 minutes (health eval + tests)
-   **Step 8-9**: 30 minutes (CLI + orchestrator)
-   **Step 10-11**: 30 minutes (endpoint + config)
-   **Step 12**: 15 minutes (testing)
-   **Total**: \~3.5 hours

------------------------------------------------------------------------

# # 🐛 Troubleshooting

**Monitor won't start**: - Check `/proc/meminfo` exists (Linux) or
Windows registry readable - Verify logrus logger is initialized - Check
context not cancelled

**GPU detection fails**: - Expected on most systems (nvidia-smi not
found) - Should return (false, nil) gracefully - Only critical if using
GPU

**REST endpoint 404**: - Verify orchestrator-status-api is running -
Check port 9000 is listening: `lsof -i :9000` - Verify route registered:
`GET /api/multinode/hardware`

**High CPU usage from monitor**: - Check interval not too short (\<5s) -
Verify ticker stops on context cancel - Memory leak in collect()
function

------------------------------------------------------------------------

**Ready? Start with Step 1 and work through sequentially.** 🚀
