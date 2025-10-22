//go:build linux || darwin

package monitor

import (
	"bufio"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/multinode"
)

// collectCPUMetrics gets CPU information (Unix/Linux/Mac)
func collectCPUMetrics() (usage float64, count int, model string, freq float64, err error) {
	// CPU count
	count = runtime.NumCPU()

	// CPU model (Linux/Mac)
	if m, err := getCPUModel(); err == nil {
		model = m
	}

	// CPU usage (approximate via /proc/stat for Linux, or return 0)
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
		// On macOS or if /proc not available
		return 0, 0, fmt.Errorf("open meminfo: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var memTotal, memAvailable uint64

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

	used = memTotal - memAvailable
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

// collectNetworkInterfaces collects network interface statistics
func collectNetworkInterfaces() ([]multinode.NetworkInterface, error) {
	// Simplified: return empty for now
	// Full implementation would parse /sys/class/net/
	return []multinode.NetworkInterface{}, nil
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
	// Simplified: reading /proc/stat requires calculating delta over time
	// For now, return 0
	return 0.0, nil
}

// Stub: Windows implementation handled by hardware_windows.go
var (
	_ = collectNetworkInterfaces
)
