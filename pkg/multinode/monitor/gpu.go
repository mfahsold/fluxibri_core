package monitor

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// collectGPUMetrics detects and collects GPU info
func collectGPUMetrics() (gpuType string, usage float64, memory uint64, memoryUsed uint64, ok bool) {
	// Try NVIDIA GPU first
	if gpuType, gpuUsage, mem, memUsed, ok := tryNVIDIAGPU(); ok {
		return gpuType, gpuUsage, mem, memUsed, true
	}

	// Try AMD GPU
	if gpuType, gpuUsage, mem, memUsed, ok := tryAMDGPU(); ok {
		return gpuType, gpuUsage, mem, memUsed, true
	}

	// Try Intel GPU
	if gpuType, gpuUsage, mem, memUsed, ok := tryIntelGPU(); ok {
		return gpuType, gpuUsage, mem, memUsed, true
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
