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
		t.Logf("collectCPUMetrics error (may be expected): %v", err)
	}

	if cpuCount == 0 {
		t.Error("Expected CPU count > 0")
	}

	t.Logf("CPU: %d cores, usage=%.1f%%", cpuCount, cpuUsage)
}

func TestMemoryMetrics(t *testing.T) {
	memTotal, memUsed, err := collectMemoryMetrics()
	if err != nil {
		t.Logf("collectMemoryMetrics error: %v", err)
		// On macOS or if /proc not available, this is expected
		return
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

func TestTemperature(t *testing.T) {
	temp, ok := collectTemperature()
	if !ok {
		t.Log("Temperature not available (expected on non-Linux systems)")
		return
	}

	t.Logf("Temperature: %d°C", temp)
}
