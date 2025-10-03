// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gpu

import "strings"

// getCUDABackend returns CUDA backend if available
func getCUDABackend() GPUBackend {
	if backend := detectCUDABackend(); backend != nil {
		if backend.Available() {
			return backend
		}
	}
	return nil
}

// getVulkanBackend returns Vulkan backend if available
func getVulkanBackend() GPUBackend {
	if backend := detectVulkanBackend(); backend != nil {
		if backend.Available() {
			return backend
		}
	}
	return nil
}

func getROCmBackend() GPUBackend {
	if backend := detectROCmBackend(); backend != nil {
		if backend.Available() {
			return backend
		}
	}
	return nil
}

// getSoftwareBackend returns software CPU backend (always available)
func getSoftwareBackend() GPUBackend {
	return &softwareBackend{}
}

// CUDA Backend Implementation
// Software Backend Implementation (always available)
type softwareBackend struct{}

func (b *softwareBackend) Name() string        { return "software" }
func (b *softwareBackend) Vendor() GPUVendor   { return VendorUnknown }
func (b *softwareBackend) Available() bool     { return true }
func (b *softwareBackend) GetDeviceCount() int { return 1 }
func (b *softwareBackend) GetDeviceInfo(index int) (string, int64, error) {
	if index != 0 {
		return "", 0, ErrGPUUnavailable
	}
	return "CPU", 0, nil // CPU doesn't have dedicated memory
}
func (b *softwareBackend) CreateDevice(index int) (GPUDevice, error) {
	if index != 0 {
		return nil, ErrGPUUnavailable
	}
	return NewSoftwareDevice(), nil
}

// SoftwareDevice implements GPUDevice interface using CPU operations
type SoftwareDevice struct{}

func NewSoftwareDevice() *SoftwareDevice {
	return &SoftwareDevice{}
}

func (d *SoftwareDevice) Name() string              { return "CPU" }
func (d *SoftwareDevice) Vendor() GPUVendor         { return VendorUnknown }
func (d *SoftwareDevice) ComputeCapability() string { return "CPU" }
func (d *SoftwareDevice) MemoryTotal() int64        { return 0 } // CPU memory
func (d *SoftwareDevice) MemoryFree() int64         { return 0 }

// Buffer operations - CPU implementations
func (d *SoftwareDevice) AllocateBuffer(size int64) (GPUBuffer, error) {
	return NewSoftwareBuffer(size), nil
}

func (d *SoftwareDevice) CopyToDevice(data []float32) (GPUBuffer, error) {
	buffer := NewSoftwareBuffer(int64(len(data) * 4))
	copy(buffer.data, data)
	return buffer, nil
}

func (d *SoftwareDevice) CopyFromDevice(buffer GPUBuffer) ([]float32, error) {
	if sb, ok := buffer.(*SoftwareBuffer); ok {
		result := make([]float32, len(sb.data))
		copy(result, sb.data)
		return result, nil
	}
	return nil, ErrInvalidBuffer
}

// Video operations - CPU implementations
func (d *SoftwareDevice) CreateDecoder(width, height int, format VideoFormat) (VideoDecoder, error) {
	return NewSoftwareDecoder(width, height, format), nil
}

func (d *SoftwareDevice) DecodeFrame(data []byte) (GPUFrame, error) {
	// Simple CPU-based frame decoding (placeholder)
	return nil, ErrUnsupportedFormat
}

// FFT operations - CPU implementations
func (d *SoftwareDevice) CreateFFT(size int) (FFTPlan, error) {
	return NewSoftwareFFT(size), nil
}

func (d *SoftwareDevice) ExecuteFFT(input, output GPUBuffer, direction FFTDirection) error {
	// Simple CPU-based FFT (placeholder)
	return nil
}

// Synchronization
func (d *SoftwareDevice) Synchronize() error { return nil }
func (d *SoftwareDevice) Destroy()           {}

type deviceInfo struct {
	name    string
	memory  int64
	compute string
}

type genericGPUDevice struct {
	*SoftwareDevice
	name        string
	vendor      GPUVendor
	compute     string
	memoryTotal int64
}

func newGenericGPUDevice(info deviceInfo, vendor GPUVendor) GPUDevice {
	dev := &genericGPUDevice{
		SoftwareDevice: NewSoftwareDevice(),
		name:           info.name,
		vendor:         vendor,
		compute:        info.compute,
		memoryTotal:    info.memory,
	}
	if dev.name == "" {
		dev.name = strings.ToUpper(vendor.String()) + " GPU"
	}
	if dev.compute == "" {
		dev.compute = "GPU"
	}
	if dev.memoryTotal == 0 {
		dev.memoryTotal = 4 * 1024 * 1024 * 1024 // default 4GB
	}
	return dev
}

func (d *genericGPUDevice) Name() string              { return d.name }
func (d *genericGPUDevice) Vendor() GPUVendor         { return d.vendor }
func (d *genericGPUDevice) ComputeCapability() string { return d.compute }
func (d *genericGPUDevice) MemoryTotal() int64        { return d.memoryTotal }
func (d *genericGPUDevice) MemoryFree() int64 {
	if d.memoryTotal <= 0 {
		return 0
	}
	return d.memoryTotal * 90 / 100
}
