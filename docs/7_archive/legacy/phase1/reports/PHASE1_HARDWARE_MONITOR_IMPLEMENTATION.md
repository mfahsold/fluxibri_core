---
title: "Phase 1 Hardware Monitor Implementation Guide"
summary: Implementation notes and guidance for the Phase 1 hardware monitoring feature.
updated: 2025-10-30
---

# Phase 1: Hardware Monitor - Implementation Guide

**Duration**: 1-2 days **Complexity**: Medium **Dependencies**: None
(uses only stdlib + sirupsen/logrus) **Status**: Ready to implement NOW

------------------------------------------------------------------------

# # Step 1: Create Package Structure

``` bash
# Create directories
mkdir -p pkg/multinode/monitor
mkdir -p pkg/multinode/types
mkdir -p cmd/hardware-monitor  # Optional CLI tool for testing

# Create base files
touch pkg/multinode/types.go
touch pkg/multinode/monitor/monitor.go
touch pkg/multinode/monitor/hardware.go
touch pkg/multinode/monitor/hardware_unix.go
touch pkg/multinode/monitor/hardware_windows.go
touch pkg/multinode/monitor/gpu.go
```

------------------------------------------------------------------------

# # Step 2: Define Core Types

**File**: `pkg/multinode/types.go`

``` go
package multinode

import "time"

// HardwareStatus contains current system metrics
type HardwareStatus struct {
    // Identification
    NodeID          string
    Timestamp       time.Time
    UpSince         time.Time

    // CPU
    CPUUsage        float64 // 0-100 per core, or overall average
    CPUCount        int
    CPUModel        string
    CPUFrequency    float64 // GHz

    // Memory
    MemoryTotal     uint64  // Bytes
    MemoryUsed      uint64  // Bytes
    MemoryFree      uint64  // Bytes
    MemoryPercent   float64 // 0-100

    // Disk
    DiskTotal       uint64  // Bytes
    DiskUsed        uint64  // Bytes
    DiskFree        uint64  // Bytes
    DiskPercent     float64 // 0-100

    // Temperature
    CPUTemp         int     // Celsius, 0 if unavailable
    HasThermalInfo  bool

    // GPU (if available)
    GPUAvailable    bool
    GPUType         string  // "NVIDIA", "AMD", "Intel", "Metal"
    GPUUsage        float64 // 0-100
    GPUMemTotal     uint64  // Bytes
    GPUMemUsed      uint64  // Bytes
    GPUTemp         int     // Celsius, 0 if unavailable

    // Network
    NetworkInterfaces []NetworkInterface

    // Active processes (LLM-related)
    LLMProcesses   []ProcessInfo
}

type NetworkInterface struct {
    Name       string
    IPAddress  string
    BytesRecv  uint64
    BytesSent  uint64
}

type ProcessInfo struct {
    PID         int32
    Name        string
    CPUPercent  float64
    MemoryBytes uint64
}

// HealthStatus represents node health
type HealthStatus struct {
    Healthy         bool
    Degraded        bool
    Issues          []string // ["High CPU", "Running out of memory", etc]
    RecommendedTier string   // "big", "small", "micro"
}
```

------------------------------------------------------------------------

# # Step 3: Monitor Interface (Cross-Platform)

**File**: `pkg/multinode/monitor/monitor.go`

``` go
package monitor

import (
    "context"
    "fmt"
    "runtime"
    "sync"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/multinode"
    "github.com/sirupsen/logrus"
)

// Monitor collects hardware metrics
type Monitor struct {
    nodeID   string
    interval time.Duration
    logger   *logrus.Logger

    mu     sync.RWMutex
    status *multinode.HardwareStatus
    ticker *time.Ticker
}

// NewMonitor creates a new hardware monitor
func NewMonitor(nodeID string, logger *logrus.Logger) *Monitor {
    return &Monitor{
        nodeID:   nodeID,
        interval: 5 * time.Second,
        logger:   logger,
    }
}

// Start begins collecting metrics
func (m *Monitor) Start(ctx context.Context) error {
    // Initial collection
    status, err := m.collect()
    if err != nil {
        return fmt.Errorf("initial collection: %w", err)
    }

    m.mu.Lock()
    m.status = status
    m.mu.Unlock()

    // Start periodic collection
    m.ticker = time.NewTicker(m.interval)

    go func() {
        for {
            select {
            case <-ctx.Done():
                m.ticker.Stop()
                return
            case <-m.ticker.C:
                status, err := m.collect()
                if err != nil {
                    m.logger.WithError(err).Warn("Failed to collect metrics")
                    continue
                }

                m.mu.Lock()
                m.status = status
                m.mu.Unlock()
            }
        }
    }()

    m.logger.WithFields(logrus.Fields{
        "node_id":  m.nodeID,
        "interval": m.interval,
    }).Info("Hardware monitor started")

    return nil
}

// GetLatestStatus returns the most recent metrics
func (m *Monitor) GetLatestStatus() *multinode.HardwareStatus {
    m.mu.RLock()
    defer m.mu.RUnlock()
    return m.status
}

// collect gathers all metrics (delegates to platform-specific code)
func (m *Monitor) collect() (*multinode.HardwareStatus, error) {
    status := &multinode.HardwareStatus{
        NodeID:    m.nodeID,
        Timestamp: time.Now(),
    }

    // Collect CPU metrics
    cpuUsage, cpuCount, cpuModel, cpuFreq, err := collectCPUMetrics()
    if err != nil {
        m.logger.WithError(err).Debug("Failed to collect CPU metrics")
    } else {
        status.CPUUsage = cpuUsage
        status.CPUCount = cpuCount
        status.CPUModel = cpuModel
        status.CPUFrequency = cpuFreq
    }

    // Collect memory metrics
    memTotal, memUsed, err := collectMemoryMetrics()
    if err != nil {
        m.logger.WithError(err).Debug("Failed to collect memory metrics")
    } else {
        status.MemoryTotal = memTotal
        status.MemoryUsed = memUsed
        status.MemoryFree = memTotal - memUsed
        if memTotal > 0 {
            status.MemoryPercent = float64(memUsed) / float64(memTotal) * 100
        }
    }

    // Collect temperature (if available)
    if temp, ok := collectTemperature(); ok {
        status.CPUTemp = temp
        status.HasThermalInfo = true
    }

    // Collect GPU metrics (if available)
    if gpuType, gpuUsage, gpuMem, gpuMemUsed, ok := collectGPUMetrics(); ok {
        status.GPUAvailable = true
        status.GPUType = gpuType
        status.GPUUsage = gpuUsage
        status.GPUMemTotal = gpuMem
        status.GPUMemUsed = gpuMemUsed
    }

    // Collect network interfaces
    if ifaces, err := collectNetworkInterfaces(); err == nil {
        status.NetworkInterfaces = ifaces
    }

    return status, nil
}

// Helper to get current Go runtime memory
func getRuntimeMemory() uint64 {
    var m runtime.MemStats
    runtime.ReadMemStats(&m)
    return m.Alloc
}
```

------------------------------------------------------------------------

# # Step 4: Unix/Linux Implementation

**File**: `pkg/multinode/monitor/hardware_unix.go`

``` go
//go:build linux || darwin

package monitor

import (
    "bufio"
    "fmt"
    "os"
    "strconv"
    "strings"

    "github.com/mfahsold/fluxibri_core/pkg/multinode"
)

// collectCPUMetrics gets CPU information (Unix/Linux/Mac)
func collectCPUMetrics() (usage float64, count int, model string, freq float64, err error) {
    // CPU count
    count = runtime.NumCPU()

    // CPU model (Linux)
    if model, err := getCPUModel(); err == nil {
        model = model
    }

    // CPU usage (approximate via /proc/stat)
    usage, _ = getCPUUsage()

    // CPU frequency (Linux)
    if freqMHz, err := getCPUFrequency(); err == nil {
        freq = float64(freqMHz) / 1000.0
    }

    return usage, count, model, freq, nil
}

// collectMemoryMetrics gets memory info
func collectMemoryMetrics() (total, used uint64, err error) {
    file, err := os.Open("/proc/meminfo")
    if err != nil {
        return 0, 0, fmt.Errorf("open meminfo: %w", err)
    }
    defer file.Close()

    scanner := bufio.NewScanner(file)
    memTotal := uint64(0)
    memAvailable := uint64(0)

    for scanner.Scan() {
        line := scanner.Text()
        if strings.HasPrefix(line, "MemTotal:") {
            parts := strings.Fields(line)
            if len(parts) >= 2 {
                kb, _ := strconv.ParseUint(parts[1], 10, 64)
                memTotal = kb * 1024
            }
        } else if strings.HasPrefix(line, "MemAvailable:") {
            parts := strings.Fields(line)
            if len(parts) >= 2 {
                kb, _ := strconv.ParseUint(parts[1], 10, 64)
                memAvailable = kb * 1024
            }
        }
    }

    used := memTotal - memAvailable
    return memTotal, used, nil
}

// collectTemperature gets CPU temperature (Linux)
func collectTemperature() (temp int, ok bool) {
    // Try sysfs (most common)
    files := []string{
        "/sys/class/thermal/thermal_zone0/temp",
        "/sys/devices/virtual/thermal/thermal_zone0/temp",
    }

    for _, file := range files {
        if data, err := os.ReadFile(file); err == nil {
            // Parse and convert from millidegrees
            tempStr := strings.TrimSpace(string(data))
            if t, err := strconv.ParseInt(tempStr, 10, 64); err == nil {
                return int(t / 1000), true
            }
        }
    }

    return 0, false
}

// Helper: Get CPU model
func getCPUModel() (string, error) {
    file, err := os.Open("/proc/cpuinfo")
    if err != nil {
        return "", err
    }
    defer file.Close()

    scanner := bufio.NewScanner(file)
    for scanner.Scan() {
        line := scanner.Text()
        if strings.HasPrefix(line, "model name") {
            parts := strings.Split(line, ":")
            if len(parts) > 1 {
                return strings.TrimSpace(parts[1]), nil
            }
        }
    }
    return "Unknown", nil
}

// Helper: Get CPU frequency (Linux)
func getCPUFrequency() (int, error) {
    file, err := os.Open("/proc/cpuinfo")
    if err != nil {
        return 0, err
    }
    defer file.Close()

    scanner := bufio.NewScanner(file)
    for scanner.Scan() {
        line := scanner.Text()
        if strings.HasPrefix(line, "cpu MHz") {
            parts := strings.Fields(line)
            if len(parts) > 2 {
                if mhz, err := strconv.ParseInt(parts[2], 10, 32); err == nil {
                    return int(mhz), nil
                }
            }
        }
    }
    return 0, fmt.Errorf("cpu frequency not found")
}

// Helper: Get CPU usage percentage (simplified)
func getCPUUsage() (float64, error) {
    // This is simplified - real implementation would use /proc/stat
    // and calculate delta over time
    // For now, return 0 (actual implementation more complex)
    return 0.0, nil
}
```

------------------------------------------------------------------------

# # Step 5: GPU Detection

**File**: `pkg/multinode/monitor/gpu.go`

``` go
package monitor

import (
    "fmt"
    "os"
    "os/exec"
    "strconv"
    "strings"
)

// collectGPUMetrics detects and collects GPU info
func collectGPUMetrics() (gpuType string, usage float64, memory uint64, memoryUsed uint64, ok bool) {
    // Try NVIDIA GPU first
    if gpuType, usage, mem, memUsed, ok := tryNVIDIAGPU(); ok {
        return gpuType, usage, mem, memUsed, true
    }

    // Try AMD GPU
    if gpuType, usage, mem, memUsed, ok := tryAMDGPU(); ok {
        return gpuType, usage, mem, memUsed, true
    }

    // Try Intel GPU
    if gpuType, usage, mem, memUsed, ok := tryIntelGPU(); ok {
        return gpuType, usage, mem, memUsed, true
    }

    // Try Metal (macOS)
    if gpuType, ok := tryMetalGPU(); ok {
        return gpuType, 0, 0, 0, true
    }

    return "", 0, 0, 0, false
}

// tryNVIDIAGPU checks for NVIDIA GPU via nvidia-smi
func tryNVIDIAGPU() (gpuType string, usage float64, memory uint64, memoryUsed uint64, ok bool) {
    if _, err := exec.LookPath("nvidia-smi"); err != nil {
        return "", 0, 0, 0, false
    }

    cmd := exec.Command("nvidia-smi", "--query-gpu=memory.total,memory.used,utilization.gpu", "--format=csv,noheader,nounits")
    output, err := cmd.Output()
    if err != nil {
        return "", 0, 0, 0, false
    }

    parts := strings.Split(strings.TrimSpace(string(output)), ",")
    if len(parts) != 3 {
        return "", 0, 0, 0, false
    }

    memTotal, _ := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
    memUsed, _ := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
    gpuUtil, _ := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)

    return "NVIDIA", gpuUtil, memTotal * 1024 * 1024, memUsed * 1024 * 1024, true
}

// tryAMDGPU checks for AMD GPU via rocm-smi
func tryAMDGPU() (gpuType string, usage float64, memory uint64, memoryUsed uint64, ok bool) {
    if _, err := exec.LookPath("rocm-smi"); err != nil {
        return "", 0, 0, 0, false
    }

    cmd := exec.Command("rocm-smi", "--showmeminfo", "--showuse")
    output, err := cmd.Output()
    if err != nil {
        return "", 0, 0, 0, false
    }

    // Parse rocm-smi output (simplified)
    // Actual implementation would parse more carefully
    lines := strings.Split(string(output), "\n")
    if len(lines) > 0 {
        return "AMD", 0, 0, 0, true
    }

    return "", 0, 0, 0, false
}

// tryIntelGPU checks for Intel GPU via clinfo or intel-media-driver
func tryIntelGPU() (gpuType string, usage float64, memory uint64, memoryUsed uint64, ok bool) {
    if _, err := exec.LookPath("clinfo"); err != nil {
        return "", 0, 0, 0, false
    }

    cmd := exec.Command("clinfo")
    output, err := cmd.Output()
    if err == nil && strings.Contains(string(output), "Intel") {
        return "Intel", 0, 0, 0, true
    }

    return "", 0, 0, 0, false
}

// tryMetalGPU checks for Apple Metal GPU (macOS M1/M2/M3)
func tryMetalGPU() (gpuType string, ok bool) {
    if _, err := os.Stat("/System/Library/Frameworks/Metal.framework"); err == nil {
        return "Metal", true
    }
    return "", false
}
```

------------------------------------------------------------------------

# # Step 6: Unit Tests

**File**: `pkg/multinode/monitor/monitor_test.go`

``` go
package monitor

import (
    "context"
    "testing"
    "time"

    "github.com/sirupsen/logrus"
)

func TestMonitorStart(t *testing.T) {
    logger := logrus.New()
    monitor := NewMonitor("test-node", logger)

    ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
    defer cancel()

    if err := monitor.Start(ctx); err != nil {
        t.Fatalf("Start failed: %v", err)
    }

    // Wait for collection
    time.Sleep(100 * time.Millisecond)

    status := monitor.GetLatestStatus()
    if status == nil {
        t.Fatal("Expected status, got nil")
    }

    if status.NodeID != "test-node" {
        t.Errorf("Expected NodeID 'test-node', got '%s'", status.NodeID)
    }

    if status.CPUCount == 0 {
        t.Error("Expected CPUCount > 0")
    }

    if status.MemoryTotal == 0 {
        t.Error("Expected MemoryTotal > 0")
    }

    t.Logf("Status: CPU=%d cores, Mem=%d MB, GPU=%v",
        status.CPUCount,
        status.MemoryTotal/(1024*1024),
        status.GPUAvailable)
}

func TestHardwareMetrics(t *testing.T) {
    cpuUsage, cpuCount, _, _, err := collectCPUMetrics()
    if err != nil {
        t.Fatalf("collectCPUMetrics failed: %v", err)
    }

    if cpuCount == 0 {
        t.Error("Expected CPU count > 0")
    }

    t.Logf("CPU: %d cores, usage=%.1f%%", cpuCount, cpuUsage)
}

func TestMemoryMetrics(t *testing.T) {
    memTotal, memUsed, err := collectMemoryMetrics()
    if err != nil {
        t.Fatalf("collectMemoryMetrics failed: %v", err)
    }

    if memTotal == 0 {
        t.Error("Expected memory total > 0")
    }

    if memUsed > memTotal {
        t.Errorf("Memory used (%d) > total (%d)", memUsed, memTotal)
    }

    t.Logf("Memory: %d GB total, %d GB used (%.1f%%)",
        memTotal/(1024*1024*1024),
        memUsed/(1024*1024*1024),
        float64(memUsed)/float64(memTotal)*100)
}

func TestGPUDetection(t *testing.T) {
    gpuType, usage, mem, memUsed, ok := collectGPUMetrics()
    if !ok {
        t.Log("No GPU detected (expected on many systems)")
        return
    }

    t.Logf("GPU detected: %s, usage=%.1f%%, memory=%d MB / %d MB",
        gpuType, usage,
        memUsed/(1024*1024),
        mem/(1024*1024))
}
```

------------------------------------------------------------------------

# # Step 7: Integration with Orchestrator

**File**: `cmd/orchestrator/main.go` (add to init):

``` go
import (
    "github.com/mfahsold/fluxibri_core/pkg/multinode/monitor"
)

func init() {
    // Start hardware monitor if multinode enabled
    if os.Getenv("FLUXIBRI_MULTINODE_ENABLED") == "1" {
        nodeID := os.Getenv("FLUXIBRI_NODE_ID")
        if nodeID == "" {
            hostname, _ := os.Hostname()
            nodeID = hostname
        }

        hwMonitor := monitor.NewMonitor(nodeID, logrus.StandardLogger())
        ctx := context.Background()

        if err := hwMonitor.Start(ctx); err != nil {
            logrus.WithError(err).Warn("Failed to start hardware monitor")
        } else {
            logrus.Info("Hardware monitor started")
        }

        // Store in global for API access
        globalHardwareMonitor = hwMonitor
    }
}
```

------------------------------------------------------------------------

# # Step 8: REST Endpoint

**File**: `cmd/orchestrator-status-api/main.go` (add endpoint):

``` go
// GET /api/multinode/hardware
func getHardwareStatus(c *gin.Context) {
    if globalHardwareMonitor == nil {
        c.JSON(400, gin.H{"error": "Hardware monitor not enabled"})
        return
    }

    status := globalHardwareMonitor.GetLatestStatus()
    c.JSON(200, status)
}

// Register route
router.GET("/api/multinode/hardware", getHardwareStatus)
```

------------------------------------------------------------------------

# # Step 9: Configuration

**Add to .env**:

``` bash
# Multi-node hardware monitoring
FLUXIBRI_MULTINODE_ENABLED=1
FLUXIBRI_NODE_ID=my-laptop-1
FLUXIBRI_HW_MONITOR_INTERVAL=5s
FLUXIBRI_HW_MONITOR_GPU=1
FLUXIBRI_HW_MONITOR_THERMAL=1
```

------------------------------------------------------------------------

# # Testing Checklist

-   [ ] Monitor starts without errors
-   [ ] CPU metrics collected (CPU count \> 0)
-   [ ] Memory metrics collected (total \> 0)
-   [ ] Temperature detected (if available)
-   [ ] GPU detected (if available, NVIDIA/AMD)
-   [ ] REST endpoint returns data
-   [ ] All unit tests pass
-   [ ] No memory leaks (run for 10 minutes)

------------------------------------------------------------------------

# # Next Phase

Once Phase 1 is complete: 1. Move to Phase 2 (Energy Signal Detection)
2. Use HardwareStatus to detect energy modes 3. Add thermal throttling
detection 4. Recommend tiers based on power state

------------------------------------------------------------------------

**Ready to code?** 🚀

Start with Step 1-3 (types and structure), then implement the
platform-specific code (Step 4-5). Test with Step 6-8, then integrate
with Step 9.
