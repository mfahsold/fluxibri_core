//go:build !windows

package monitor

import (
	"context"
	"fmt"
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
					m.logger.WithError(err).Debug("Failed to collect metrics")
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

// GetLatestStatus returns the most recent metrics (thread-safe)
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
