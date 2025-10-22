//go:build windows

package monitor

import (
	"fmt"
	"runtime"
)

// collectCPUMetrics gets CPU information (Windows)
func collectCPUMetrics() (usage float64, count int, model string, freq float64, err error) {
	count = runtime.NumCPU()

	// CPU model and frequency not easily available without WMI
	model = "Unknown"
	freq = 0.0
	usage = 0.0 // Would require Performance Counter API

	return usage, count, model, freq, nil
}

// collectMemoryMetrics gets memory info (Windows)
func collectMemoryMetrics() (total, used uint64, err error) {
	// Use os.Getenv and simple file reading approach
	// Windows memory info available via WMI or Performance Counters
	// For basic implementation, return placeholders
	// A full implementation would use Windows API directly

	// Placeholder: return dummy values for now
	// Real implementation requires golang.org/x/sys/windows with correct structs
	return 0, 0, fmt.Errorf("Windows memory metrics not yet implemented")
}

// collectTemperature gets CPU temperature (Windows)
func collectTemperature() (temp int, ok bool) {
	// Windows thermal info requires WMI or third-party libraries
	// Not implemented without additional dependencies
	return 0, false
}
