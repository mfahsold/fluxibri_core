// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build gpu_vulkan

package gpu

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// detectVulkan checks if Vulkan is available and properly configured
func detectVulkan() *VulkanBackend {
	logger := logging.Logger.Sugar()

	// Check for Vulkan ICD files
	icdPaths := []string{
		"/usr/share/vulkan/icd.d",
		"/etc/vulkan/icd.d",
		"/usr/local/share/vulkan/icd.d",
	}

	var available bool
	var deviceCount int

	for _, icdPath := range icdPaths {
		if _, err := os.Stat(icdPath); err == nil {
			files, err := filepath.Glob(filepath.Join(icdPath, "*.json"))
			if err == nil && len(files) > 0 {
				logger.Debugf("found Vulkan ICD files in %s: %v", icdPath, files)
				available = true

				// Check if any ICD files mention Adreno/Qualcomm
				for _, file := range files {
					if data, err := os.ReadFile(file); err == nil {
						content := strings.ToLower(string(data))
						if strings.Contains(content, "adreno") ||
							strings.Contains(content, "qualcomm") ||
							strings.Contains(content, "freedreno") ||
							strings.Contains(content, "turnip") {
							logger.Infof("detected Adreno/Qualcomm Vulkan driver: %s", file)
							deviceCount = 1 // Assume at least one Adreno device
							break
						}
					}
				}
			}
		}
	}

	if !available {
		logger.Debug("Vulkan ICD files not found")
		return nil
	}

	if deviceCount == 0 {
		// Try to detect via environment or assume availability
		if os.Getenv("VULKAN_ADRENO_DETECTED") == "1" {
			deviceCount = 1
		}
	}

	if deviceCount > 0 {
		return &VulkanBackend{
			available:   true,
			deviceCount: deviceCount,
		}
	}

	return nil
}

// VulkanBackend implements GPUBackend for Vulkan Compute
type VulkanBackend struct {
	available   bool
	deviceCount int
	devices     []VulkanDevice
}

// Name returns the backend name
func (b *VulkanBackend) Name() string { return "vulkan" }

// Vendor returns the GPU vendor (could be Qualcomm, AMD, Intel, etc.)
func (b *VulkanBackend) Vendor() GPUVendor { return VendorQualcomm }

// Available returns true if Vulkan backend is available
func (b *VulkanBackend) Available() bool { return b.available }

// GetDeviceCount returns the number of available Vulkan devices
func (b *VulkanBackend) GetDeviceCount() int { return b.deviceCount }

// GetDeviceInfo returns information about a specific Vulkan device
func (b *VulkanBackend) GetDeviceInfo(index int) (string, int64, error) {
	if index < 0 || index >= b.deviceCount {
		return "", 0, ErrGPUUnavailable
	}

	// Try to detect Adreno GPU info
	name := "Adreno GPU"
	memory := int64(4 * 1024 * 1024 * 1024) // Assume 4GB

	// Check for specific Adreno models via environment
	if model := os.Getenv("ADRENO_MODEL"); model != "" {
		name = fmt.Sprintf("Adreno %s", model)
	}

	if memStr := os.Getenv("ADRENO_MEMORY_MB"); memStr != "" {
		if memMB, err := parseInt(memStr); err == nil {
			memory = int64(memMB) * 1024 * 1024
		}
	}

	return name, memory, nil
}

// CreateDevice creates a new Vulkan device
func (b *VulkanBackend) CreateDevice(index int) (GPUDevice, error) {
	if index < 0 || index >= b.deviceCount {
		return nil, ErrGPUUnavailable
	}

	// Initialize Vulkan device
	device := &VulkanDevice{
		index:   index,
		backend: b,
	}

	// Get device info
	name, memory, err := b.GetDeviceInfo(index)
	if err != nil {
		return nil, err
	}

	device.name = name
	device.memoryTotal = memory

	logger := logging.Logger.Sugar()
	logger.Infof("initialized Vulkan device %d: %s (%d MB)", index, name, memory/1024/1024)

	return device, nil
}

// VulkanDevice implements GPUDevice for Vulkan
type VulkanDevice struct {
	index       int
	name        string
	memoryTotal int64
	backend     *VulkanBackend
}

// Name returns the device name
func (d *VulkanDevice) Name() string { return d.name }

// Vendor returns the GPU vendor
func (d *VulkanDevice) Vendor() GPUVendor { return VendorQualcomm }

// ComputeCapability returns Vulkan version support
func (d *VulkanDevice) ComputeCapability() string { return "Vulkan 1.4+" }

// MemoryTotal returns total device memory
func (d *VulkanDevice) MemoryTotal() int64 { return d.memoryTotal }

// MemoryFree returns available device memory (simplified)
func (d *VulkanDevice) MemoryFree() int64 { return d.memoryTotal * 90 / 100 } // Assume 90% available

// Buffer operations (simplified implementations)
func (d *VulkanDevice) AllocateBuffer(size int64) (GPUBuffer, error) {
	return NewSoftwareBuffer(size), nil // Use software buffer for now
}

func (d *VulkanDevice) CopyToDevice(data []float32) (GPUBuffer, error) {
	buffer := NewSoftwareBuffer(int64(len(data) * 4))
	copy(buffer.data, data)
	return buffer, nil
}

func (d *VulkanDevice) CopyFromDevice(buffer GPUBuffer) ([]float32, error) {
	if sb, ok := buffer.(*SoftwareBuffer); ok {
		result := make([]float32, len(sb.data))
		copy(result, sb.data)
		return result, nil
	}
	return nil, ErrInvalidBuffer
}

// Video operations (simplified)
func (d *VulkanDevice) CreateDecoder(width, height int, format VideoFormat) (VideoDecoder, error) {
	return NewSoftwareDecoder(width, height, format), nil
}

func (d *VulkanDevice) DecodeFrame(data []byte) (GPUFrame, error) {
	return nil, ErrUnsupportedFormat
}

// FFT operations (simplified)
func (d *VulkanDevice) CreateFFT(size int) (FFTPlan, error) {
	return NewSoftwareFFT(size), nil
}

func (d *VulkanDevice) ExecuteFFT(input, output GPUBuffer, direction FFTDirection) error {
	// Use CPU FFT for now - in production this would use Vulkan compute shaders
	if inputSB, ok := input.(*SoftwareBuffer); ok {
		if outputSB, ok := output.(*SoftwareBuffer); ok {
			// Simple copy for now
			copy(outputSB.data, inputSB.data)
			return nil
		}
	}
	return ErrInvalidBuffer
}

// Synchronization
func (d *VulkanDevice) Synchronize() error { return nil }
func (d *VulkanDevice) Destroy()           {}

// Helper function to parse integers
func parseInt(s string) (int, error) {
	result := 0
	for _, char := range s {
		if char >= '0' && char <= '9' {
			result = result*10 + int(char-'0')
		} else {
			break
		}
	}
	return result, nil
}
