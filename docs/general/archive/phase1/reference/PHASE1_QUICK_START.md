---
title: "Phase 1 Quick Start Guide"
summary: Archived quick start workflow for the Phase 1 hardware monitor implementation.
updated: 2025-10-30
---

> **Relevance assessment (2025-10-23):** Hardware monitor workflow
> remains applicable post ollama/Ollama migration; keep in main docs.

# Phase 1 Quick Start Guide

# # 🚀 In 5 Minutes

# ## 1. Create the Package Directory

``` bash
mkdir -p pkg/multinode/monitor
mkdir -p cmd/hardware-monitor-cli
```

# ## 2. Copy the Type Definitions

**File**: `pkg/multinode/types.go` (from implementation guide, Step 2)

Copy the complete `HardwareStatus`, `NetworkInterface`, and
`ProcessInfo` structs.

# ## 3. Implement the Monitor Core

**File**: `pkg/multinode/monitor/monitor.go` (from implementation guide,
Step 3)

Core struct + Start/GetLatestStatus methods. This is platform-agnostic.

# ## 4. Add Platform-Specific Code

**Linux/Mac**: `pkg/multinode/monitor/hardware_unix.go` (from
implementation guide, Step 4)

**Windows**: `pkg/multinode/monitor/hardware_windows.go` (already
provided above)

# ## 5. Add GPU Detection

**File**: `pkg/multinode/monitor/gpu.go` (from implementation guide,
Step 5)

Supports NVIDIA (nvidia-smi), AMD (rocm-smi), Intel (clinfo), Metal
(macOS).

# ## 6. Add Health Evaluation

**File**: `pkg/multinode/health.go` (from above)

Logic to determine tier recommendations (big/small/micro).

# ## 7. Run Unit Tests

``` bash
cd pkg/multinode/monitor
go test -v
```

Expected output:

    === RUN TestMonitorStart
        CPU: 8 cores, usage=12.5%
        Memory: 16384 MB total, 8192 MB used
    --- PASS: TestMonitorStart (0.12s)

    === RUN TestHardwareMetrics
        CPU: 8 cores, usage=0%
    --- PASS: TestHardwareMetrics (0.05s)

# ## 8. Test the CLI Tool

``` bash
# Build CLI
go build -o hardware-monitor ./cmd/hardware-monitor-cli

# Run
./hardware-monitor

# Output every 5 seconds:
# === Fluxibri Hardware Monitor ===
# Timestamp: 14:32:45
# CPU: 8 cores @ 2.4 GHz
# Usage: 12.5%
# Memory: 8.00 GB / 16.00 GB (50.0%)
# ...
```

# ## 9. Integrate with Orchestrator

Add to `cmd/orchestrator/main.go`:

``` go
import (
    "github.com/mfahsold/fluxibri_core/pkg/multinode/monitor"
)

var globalHardwareMonitor *monitor.Monitor

func init() {
    if os.Getenv("FLUXIBRI_MULTINODE_ENABLED") == "1" {
        nodeID := os.Getenv("FLUXIBRI_NODE_ID")
        if nodeID == "" {
            hostname, _ := os.Hostname()
            nodeID = hostname
        }

        globalHardwareMonitor = monitor.NewMonitor(nodeID, logrus.StandardLogger())
        if err := globalHardwareMonitor.Start(context.Background()); err != nil {
            logrus.WithError(err).Warn("Failed to start hardware monitor")
        }
    }
}
```

# ## 10. Add REST Endpoint

In your status API server (or create one):

``` go
import "github.com/gin-gonic/gin"

func setupMultinodeRoutes(router *gin.Engine) {
    router.GET("/api/multinode/hardware", func(c *gin.Context) {
        if globalHardwareMonitor == nil {
            c.JSON(400, gin.H{"error": "Hardware monitor not enabled"})
            return
        }

        status := globalHardwareMonitor.GetLatestStatus()
        c.JSON(200, status)
    })
}
```

# ## 11. Enable in .env

``` bash
FLUXIBRI_MULTINODE_ENABLED=1
FLUXIBRI_NODE_ID=laptop-1
FLUXIBRI_HW_MONITOR_INTERVAL=5s
```

# ## 12. Test the Full Integration

``` bash
# Build everything
./scripts/quickstart.sh

# Start orchestrator
./fluxibri up --quick

# In another terminal, check the API
curl http://localhost:9000/api/multinode/hardware | jq

# Expected response:
# {
# "node_id": "laptop-1",
# "timestamp": "2025-10-22T14:32:45Z",
# "cpu_count": 8,
# "cpu_usage": 12.5,
# "memory_total": 17179869184,
# "memory_used": 8589934592,
# "memory_percent": 50.0,
# "gpu_available": false
# }
```

------------------------------------------------------------------------

# # ✅ Success Criteria

-   [x] Types defined (`HardwareStatus`, `NetworkInterface`,
    `ProcessInfo`)
-   [x] Monitor core implemented (Unix + Windows)
-   [x] GPU detection working (NVIDIA/AMD/Intel/Metal)
-   [x] Health evaluation logic added
-   [x] Unit tests passing
-   [x] CLI tool working
-   [x] REST endpoint returning data
-   [x] Orchestrator integration complete
-   [x] All tests green

------------------------------------------------------------------------

# # 📊 Testing Locally

``` bash
# 1. Just types and monitor
go test ./pkg/multinode/... -v

# 2. All including GPU detection
GPU_ENABLED=1 go test ./pkg/multinode/... -v

# 3. CLI tool
go run cmd/hardware-monitor-cli/main.go

# 4. REST endpoint
curl -s http://localhost:9000/api/multinode/hardware | jq '.cpu_usage'
```

------------------------------------------------------------------------

# # 🔗 Next: Phase 2 (Energy Signals)

Once Phase 1 passes:

1.  Extend `HardwareStatus` with `PowerMode`
    (turbo/performance/balanced/eco/thermal)
2.  Detect power mode from
    `/sys/devices/system/cpu/cpu0/cpufreq/scaling_driver`
3.  Detect thermal throttling from
    `/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq`
4.  Update tier recommendation based on power mode

------------------------------------------------------------------------

# # 📚 Documentation References

-   **Full Implementation**: `PHASE1_HARDWARE_MONITOR_IMPLEMENTATION.md`
-   **Multi-Node Architecture**: `MULTINODE_ARCHITECTURE_PLAN.md`
-   **ollama Integration**: `ollama_INTEGRATION_DEEP_DIVE.md`
