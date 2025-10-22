package monitor
//go:build windows

package monitor

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// collectCPUMetrics gets CPU information (Windows)
func collectCPUMetrics() (usage float64, count int, model string, freq float64, err error) {
	count = runtime.NumCPU()

	// CPU model and frequency via WMI would be ideal, but requires dependencies
	// Fallback: read from registry
	model, _ = getCPUModelWindows()
	freq, _ = getCPUFrequencyWindows()
	usage, _ = getCPUUsageWindows()

	return usage, count, model, freq, nil
}

// collectMemoryMetrics gets memory info (Windows)
func collectMemoryMetrics() (total, used uint64, err error) {
	var ms windows.MemoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))

	if !windows.GlobalMemoryStatusEx(&ms) {
		return 0, 0, fmt.Errorf("GlobalMemoryStatusEx failed")
	}

	total = ms.TotalPhys
	used = total - ms.AvailPhys

	return total, used, nil
}

// collectTemperature gets CPU temperature (Windows)
func collectTemperature() (temp int, ok bool) {
	// Windows thermal info is complex - typically requires WMI or third-party libraries
	// For now, return unavailable (0, false)
	return 0, false
}

// Helper: Get CPU model (Windows Registry)
func getCPUModelWindows() (string, error) {
	key, err := windows.RegOpenKeyEx(windows.HKEY_LOCAL_MACHINE,
		windows.StringToUTF16Ptr(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`), 0, windows.KEY_READ)
	if err != nil {
		return "", err
	}
	defer windows.RegCloseKey(key)

	buf := make([]uint16, 128)
	bufLen := uint32(len(buf) * 2)
	_, err = windows.RegQueryValueEx(key, windows.StringToUTF16Ptr("ProcessorNameString"), nil, nil, (*byte)(unsafe.Pointer(&buf[0])), &bufLen)
	if err != nil {
		return "", err
	}

	return windows.UTF16ToString(buf), nil
}

// Helper: Get CPU frequency (Windows)
func getCPUFrequencyWindows() (float64, error) {
	key, err := windows.RegOpenKeyEx(windows.HKEY_LOCAL_MACHINE,
		windows.StringToUTF16Ptr(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`), 0, windows.KEY_READ)
	if err != nil {
		return 0, err
	}
	defer windows.RegCloseKey(key)

	buf := make([]byte, 4)
	bufLen := uint32(len(buf))
	_, err = windows.RegQueryValueEx(key, windows.StringToUTF16Ptr("~MHz"), nil, nil, &buf[0], &bufLen)
	if err != nil {
		return 0, err
	}

	mhz := *(*uint32)(unsafe.Pointer(&buf[0]))
	return float64(mhz) / 1000.0, nil
}

// Helper: Get CPU usage (Windows) - simplified
func getCPUUsageWindows() (float64, error) {
	// Real implementation would use Performance Data Helper (PDH) API
	// For now, return 0
	return 0.0, nil
}
