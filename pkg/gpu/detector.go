// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gpu

import (
	"strconv"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// GPUBackend represents a GPU backend implementation
type GPUBackend interface {
	Name() string
	Vendor() GPUVendor
	Available() bool
	CreateDevice(index int) (GPUDevice, error)
	GetDeviceCount() int
	GetDeviceInfo(index int) (name string, memory int64, err error)
}

// DetectOptimalGPUBackend detects and returns the best available GPU backend
func DetectOptimalGPUBackend() GPUBackend {
	logger := logging.Logger.Sugar()

	// Check for explicit backend preference
	preferred := strings.ToLower(strings.TrimSpace(viper.GetString("GPU_BACKEND")))
	forceOnly := strings.ToLower(strings.TrimSpace(viper.GetString("GPU_BACKEND_ONLY")))

	// If only one backend is forced, try only that one
	if forceOnly != "" && forceOnly != "auto" {
		if backend := getSpecificBackend(forceOnly); backend != nil && backend.Available() {
			logger.Infof("using forced GPU backend: %s", backend.Name())
			return backend
		}
		logger.Warnf("forced GPU backend '%s' unavailable, falling back to auto-detection", forceOnly)
	}

	// Priority order: CUDA → Vulkan → Software
	backends := []GPUBackend{
		getCUDABackend(),
		getROCmBackend(),
		getVulkanBackend(),
		getSoftwareBackend(),
	}

	// If specific backend preferred, move it to front
	if preferred != "" && preferred != "auto" {
		backends = reorderBackends(backends, preferred)
	}

	// Try each backend in order
	for _, backend := range backends {
		if backend.Available() {
			logger.Infof("selected GPU backend: %s (%s)", backend.Name(), backend.Vendor())
			return backend
		}
		logger.Debugf("GPU backend unavailable: %s", backend.Name())
	}

	logger.Warn("no GPU backends available, using software fallback")
	return getSoftwareBackend()
}

// getSpecificBackend returns a specific backend by name
func getSpecificBackend(name string) GPUBackend {
	switch strings.ToLower(name) {
	case "cuda":
		return getCUDABackend()
	case "rocm":
		return getROCmBackend()
	case "vulkan":
		return getVulkanBackend()
	case "software":
		return getSoftwareBackend()
	default:
		return nil
	}
}

// reorderBackends moves preferred backend to front of list
func reorderBackends(backends []GPUBackend, preferred string) []GPUBackend {
	preferred = strings.ToLower(preferred)
	var preferredBackend GPUBackend

	// Find preferred backend
	for _, backend := range backends {
		if strings.ToLower(backend.Name()) == preferred {
			preferredBackend = backend
			break
		}
	}

	if preferredBackend == nil {
		return backends
	}

	// Create new list with preferred backend first
	result := make([]GPUBackend, 0, len(backends))
	result = append(result, preferredBackend)

	for _, backend := range backends {
		if backend != preferredBackend {
			result = append(result, backend)
		}
	}

	return result
}

// GetDeviceByPreference returns a GPU device based on user preferences
func GetDeviceByPreference(backend GPUBackend) (GPUDevice, error) {
	// Get preferred device index
	deviceIndex := 0
	if idx := viper.GetString("GPU_DEVICE"); idx != "" {
		if i, err := strconv.Atoi(idx); err == nil && i >= 0 {
			deviceIndex = i
		}
	}

	// Check if device index is valid
	if deviceIndex >= backend.GetDeviceCount() {
		deviceIndex = 0
	}

	return backend.CreateDevice(deviceIndex)
}

// GetAllDevices returns all available GPU devices across all backends
func GetAllDevices() []GPUDevice {
	var devices []GPUDevice

	backends := []GPUBackend{
		getCUDABackend(),
		getVulkanBackend(),
	}

	for _, backend := range backends {
		if !backend.Available() {
			continue
		}

		count := backend.GetDeviceCount()
		for i := 0; i < count; i++ {
			if device, err := backend.CreateDevice(i); err == nil {
				devices = append(devices, device)
			}
		}
	}

	return devices
}

// PrintGPUInfo prints information about available GPU devices
func PrintGPUInfo() {
	logger := logging.Logger.Sugar()

	devices := GetAllDevices()
	if len(devices) == 0 {
		logger.Info("no GPU devices available")
		return
	}

	logger.Info("available GPU devices:")
	for i, device := range devices {
		logger.Infof("  %d. %s (%s) - Memory: %d MB",
			i,
			device.Name(),
			device.Vendor(),
			device.MemoryTotal()/1024/1024)
	}
}
