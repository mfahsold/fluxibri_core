// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gpu

import (
	"math"
	"unsafe"
)

// SoftwareBuffer implements GPUBuffer using regular CPU memory
type SoftwareBuffer struct {
	data []float32
	size int64
}

// NewSoftwareBuffer creates a new software buffer
func NewSoftwareBuffer(size int64) *SoftwareBuffer {
	return &SoftwareBuffer{
		data: make([]float32, size/4), // float32 is 4 bytes
		size: size,
	}
}

func (b *SoftwareBuffer) Size() int64 {
	return b.size
}

func (b *SoftwareBuffer) DevicePointer() unsafe.Pointer {
	return unsafe.Pointer(&b.data[0])
}

func (b *SoftwareBuffer) CopyTo(other GPUBuffer, size int64) error {
	if otherSB, ok := other.(*SoftwareBuffer); ok {
		copy(otherSB.data, b.data)
		return nil
	}
	return ErrInvalidBuffer
}

func (b *SoftwareBuffer) CopyToHost(dst []float32) error {
	copy(dst, b.data)
	return nil
}

func (b *SoftwareBuffer) CopyFromHost(src []float32) error {
	copy(b.data, src)
	return nil
}

func (b *SoftwareBuffer) Release() {
	b.data = nil
}

// SoftwareDecoder implements VideoDecoder using CPU operations
type SoftwareDecoder struct {
	width  int
	height int
	format VideoFormat
}

// NewSoftwareDecoder creates a new software decoder
func NewSoftwareDecoder(width, height int, format VideoFormat) *SoftwareDecoder {
	return &SoftwareDecoder{
		width:  width,
		height: height,
		format: format,
	}
}

func (d *SoftwareDecoder) Decode(data []byte) (GPUFrame, error) {
	// Placeholder CPU-based decoding
	return nil, ErrUnsupportedFormat
}

func (d *SoftwareDecoder) Flush() error {
	return nil
}

func (d *SoftwareDecoder) Destroy() {
	// Nothing to destroy for software decoder
}

// SoftwareFrame implements GPUFrame using CPU memory
type SoftwareFrame struct {
	width  int
	height int
	format VideoFormat
	data   *SoftwareBuffer
}

// NewSoftwareFrame creates a new software frame
func NewSoftwareFrame(width, height int, format VideoFormat, data *SoftwareBuffer) *SoftwareFrame {
	return &SoftwareFrame{
		width:  width,
		height: height,
		format: format,
		data:   data,
	}
}

func (f *SoftwareFrame) Width() int          { return f.width }
func (f *SoftwareFrame) Height() int         { return f.height }
func (f *SoftwareFrame) Format() VideoFormat { return f.format }
func (f *SoftwareFrame) Data() GPUBuffer     { return f.data }
func (f *SoftwareFrame) Release()            { f.data.Release() }

// SoftwareFFT implements FFTPlan using CPU operations
type SoftwareFFT struct {
	size int
}

// NewSoftwareFFT creates a new software FFT plan
func NewSoftwareFFT(size int) *SoftwareFFT {
	return &SoftwareFFT{size: size}
}

func (f *SoftwareFFT) Size() int {
	return f.size
}

func (f *SoftwareFFT) Execute(input, output GPUBuffer, direction FFTDirection) error {
	// Simple CPU-based FFT implementation (placeholder)
	// In a real implementation, this would use a proper FFT library
	if inputSB, ok := input.(*SoftwareBuffer); ok {
		if outputSB, ok := output.(*SoftwareBuffer); ok {
			// Copy data (placeholder for actual FFT)
			copy(outputSB.data, inputSB.data)
			return nil
		}
	}
	return ErrInvalidBuffer
}

func (f *SoftwareFFT) Destroy() {
	// Nothing to destroy for software FFT
}

// Simple CPU-based FFT implementation (for demonstration)
// In production, this would use a proper FFT library like fftw
func cpuFFT(data []float32, direction FFTDirection) []float32 {
	n := len(data)
	if n == 0 {
		return data
	}

	// Bit-reversal permutation
	result := make([]float32, n)
	j := 0
	for i := 0; i < n; i++ {
		if j > i {
			result[i], result[j] = data[j], data[i]
		}
		m := n >> 1
		for j >= m {
			j -= m
			m >>= 1
		}
		j += m
	}

	// Cooley-Tukey FFT
	blockSize := 2
	for blockSize <= n {
		angle := float32(-2.0 * math.Pi / float64(blockSize))
		if direction == FFTInverse {
			angle = -angle
		}

		wlenR := float32(math.Cos(float64(angle)))
		wlenI := float32(math.Sin(float64(angle)))

		for blockStart := 0; blockStart < n; blockStart += blockSize {
			wR := float32(1.0)
			wI := float32(0.0)

			for blockOffset := 0; blockOffset < blockSize/2; blockOffset++ {
				left := result[blockStart+blockOffset]
				right := result[blockStart+blockOffset+blockSize/2]

				rightR := right * wR
				rightI := right * wI

				result[blockStart+blockOffset] = left + rightR
				result[blockStart+blockOffset+blockSize/2] = left - rightR

				// Update twiddle factor
				newWR := wR*wlenR - wI*wlenI
				newWI := wR*wlenI + wI*wlenR
				wR, wI = newWR, newWI
			}
		}
		blockSize *= 2
	}

	return result
}
