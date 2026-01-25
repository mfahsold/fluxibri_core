// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gpu

import (
	"errors"
	"unsafe"
)

// GPUVendor represents different GPU vendors
type GPUVendor int

const (
	VendorUnknown GPUVendor = iota
	VendorNVIDIA
	VendorAMD
	VendorIntel
	VendorQualcomm
	VendorApple
)

// String returns string representation of GPU vendor
func (v GPUVendor) String() string {
	switch v {
	case VendorNVIDIA:
		return "nvidia"
	case VendorAMD:
		return "amd"
	case VendorIntel:
		return "intel"
	case VendorQualcomm:
		return "qualcomm"
	case VendorApple:
		return "apple"
	default:
		return "unknown"
	}
}

// VideoFormat represents different video formats
type VideoFormat int

const (
	FormatNV12 VideoFormat = iota
	FormatYUV420P
	FormatRGBA
	FormatRGB24
)

// FFTDirection represents FFT operation direction
type FFTDirection int

const (
	FFTForward FFTDirection = iota
	FFTInverse
)

// GPUDevice represents a generic GPU device interface
type GPUDevice interface {
	// Device information
	Name() string
	Vendor() GPUVendor
	ComputeCapability() string
	MemoryTotal() int64
	MemoryFree() int64

	// Buffer operations
	AllocateBuffer(size int64) (GPUBuffer, error)
	CopyToDevice(data []float32) (GPUBuffer, error)
	CopyFromDevice(buffer GPUBuffer) ([]float32, error)

	// Video decode operations
	CreateDecoder(width, height int, format VideoFormat) (VideoDecoder, error)
	DecodeFrame(data []byte) (GPUFrame, error)

	// FFT operations
	CreateFFT(size int) (FFTPlan, error)
	ExecuteFFT(input, output GPUBuffer, direction FFTDirection) error

	// Synchronization
	Synchronize() error
	Destroy()
}

// GPUBuffer represents a GPU memory buffer
type GPUBuffer interface {
	Size() int64
	DevicePointer() unsafe.Pointer
	CopyTo(other GPUBuffer, size int64) error
	CopyToHost(dst []float32) error
	CopyFromHost(src []float32) error
	Release()
}

// VideoDecoder represents a video decoder interface
type VideoDecoder interface {
	Decode(data []byte) (GPUFrame, error)
	Flush() error
	Destroy()
}

// GPUFrame represents a decoded video frame
type GPUFrame interface {
	Width() int
	Height() int
	Format() VideoFormat
	Data() GPUBuffer
	Release()
}

// FFTPlan represents an FFT plan for GPU operations
type FFTPlan interface {
	Size() int
	Execute(input, output GPUBuffer, direction FFTDirection) error
	Destroy()
}

// Common errors
var (
	ErrGPUUnavailable     = errors.New("GPU unavailable")
	ErrCUDAUnavailable    = errors.New("CUDA unavailable")
	ErrVulkanUnavailable  = errors.New("Vulkan unavailable")
	ErrInsufficientMemory = errors.New("insufficient GPU memory")
	ErrUnsupportedFormat  = errors.New("unsupported video format")
	ErrInvalidBuffer      = errors.New("invalid GPU buffer")
)

// GPUCapabilities represents the capabilities of a GPU device
type GPUCapabilities struct {
	MaxTextureSize      int
	MaxWorkGroupSize    int
	MaxComputeUnits     int
	SupportsFloat64     bool
	SupportsVideoDecode bool
	SupportsVideoEncode bool
	MaxMemory           int64
}

// GetCapabilities returns the capabilities of the GPU device
func GetCapabilities(device GPUDevice) GPUCapabilities {
	// Default implementation - backends should override
	return GPUCapabilities{
		MaxTextureSize:      8192,
		MaxWorkGroupSize:    256,
		MaxComputeUnits:     1,
		SupportsFloat64:     false,
		SupportsVideoDecode: false,
		SupportsVideoEncode: false,
		MaxMemory:           device.MemoryTotal(),
	}
}
