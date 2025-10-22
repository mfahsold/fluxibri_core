package multinode
package multinode

import (
	"fmt"
)

// EvaluateHealth determines if node is healthy and recommends tier
func (h *HardwareStatus) EvaluateHealth() HealthStatus {
	health := HealthStatus{
		Healthy: true,
		Issues:  []string{},
	}

	// Check CPU
	if h.CPUUsage > 90 {
		health.Issues = append(health.Issues, fmt.Sprintf("High CPU: %.1f%%", h.CPUUsage))
	}
	if h.CPUUsage > 95 {
		health.Healthy = false
	}

	// Check Memory
	if h.MemoryPercent > 90 {
		health.Issues = append(health.Issues, fmt.Sprintf("Low memory: %.1f%% used", h.MemoryPercent))
	}
	if h.MemoryPercent > 95 {
		health.Healthy = false
	}

	// Check Temperature
	if h.HasThermalInfo {
		if h.CPUTemp > 85 {
			health.Issues = append(health.Issues, fmt.Sprintf("High temperature: %d°C", h.CPUTemp))
		}
		if h.CPUTemp > 95 {
			health.Healthy = false
		}
	}

	// Check GPU
	if h.GPUAvailable {
		if h.GPUUsage > 95 {
			health.Issues = append(health.Issues, fmt.Sprintf("High GPU usage: %.1f%%", h.GPUUsage))
		}
		if h.GPUMemPercent() > 90 {
			health.Issues = append(health.Issues, "GPU memory critical")
		}
	}

	// Recommend tier based on available resources
	health.RecommendedTier = h.RecommendTier()

	return health
}

// RecommendTier suggests which worker tier this node should accept
func (h *HardwareStatus) RecommendTier() string {
	// Calculate available capacity
	cpuAvailable := 100.0 - h.CPUUsage
	memAvailable := 100.0 - h.MemoryPercent
	tempOK := !h.HasThermalInfo || h.CPUTemp < 80

	// BIG: 8+ cores, 16GB+ memory, <50% usage, low temp
	if h.CPUCount >= 8 && h.MemoryTotal > 16*1024*1024*1024 &&
		cpuAvailable > 50 && memAvailable > 50 && tempOK {
		if h.GPUAvailable {
			return "big"
		}
		if cpuAvailable > 70 {
			return "big"
		}
	}

	// SMALL: 4-7 cores, 8GB+ memory, <70% usage
	if h.CPUCount >= 4 && h.MemoryTotal > 8*1024*1024*1024 &&
		cpuAvailable > 30 && memAvailable > 30 && tempOK {
		return "small"
	}

	// MICRO: 2+ cores, 4GB+ memory
	if h.CPUCount >= 2 && h.MemoryTotal > 4*1024*1024*1024 &&
		memAvailable > 20 {
		return "micro"
	}

	// Fallback
	return "micro"
}

// GPUMemPercent calculates GPU memory percentage
func (h *HardwareStatus) GPUMemPercent() float64 {
	if h.GPUMemTotal == 0 {
		return 0
	}
	return float64(h.GPUMemUsed) / float64(h.GPUMemTotal) * 100
}

// CanAcceptBig checks if node can run big models
func (h *HardwareStatus) CanAcceptBig() bool {
	health := h.EvaluateHealth()
	return health.Healthy && health.RecommendedTier == "big"
}

// CanAcceptSmall checks if node can run small models
func (h *HardwareStatus) CanAcceptSmall() bool {
	health := h.EvaluateHealth()
	return health.Healthy && (health.RecommendedTier == "small" || health.RecommendedTier == "big")
}

// CanAcceptMicro checks if node can run micro models
func (h *HardwareStatus) CanAcceptMicro() bool {
	health := h.EvaluateHealth()
	return health.Healthy
}
