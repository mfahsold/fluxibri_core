// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpstore implements Anisotropic Vector Quantization (AVQ) for
// fast CPU-based distance estimation without GPU decode.
//
// AVQ adapts quantization to the variance structure of each dimension,
// achieving better reconstruction than isotropic quantization while
// maintaining fast asymmetric distance computation.
//
// Research foundation:
//   - Anisotropic Vector Quantization (Guo et al., CVPR 2019)
//     https://arxiv.org/abs/1909.10795
//   - Learned Quantization for Fast ANN Search (ACM MM 2020)
//     https://dl.acm.org/doi/10.1145/3394171.3413552
package warpstore

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
)

// AVQ maintains anisotropic vector quantization with per-dimension scale factors.
// Unlike PQ which treats all dimensions equally, AVQ scales by variance
// before quantization, improving reconstruction quality.
type AVQ struct {
	mu sync.RWMutex

	// Core parameters
	dims    int       // Vector dimensionality D
	levels  int       // Quantization levels per dimension (e.g., 256)
	scales  []float32 // Per-dimension scale factors (1/√variance)
	offsets []float32 // Per-dimension offsets (mean)

	// Quantization state
	minVals   []float32 // Min values per dimension
	maxVals   []float32 // Max values per dimension
	stepSizes []float32 // Quantization step sizes

	// Online update state
	runningMean []float32 // Streaming mean
	runningVar  []float32 // Streaming variance
	n           int64     // Number of samples seen

	// Statistics
	encodes        int64
	decodes        int64
	updates        int64
	lastUpdateTime time.Time
}

// NewAVQ creates an anisotropic vector quantizer.
// Typical: levels=256 (8-bit per dimension)
func NewAVQ(dims, levels int) (*AVQ, error) {
	if dims <= 0 || levels <= 0 {
		return nil, fmt.Errorf("invalid parameters: dims=%d, levels=%d", dims, levels)
	}

	avq := &AVQ{
		dims:        dims,
		levels:      levels,
		scales:      make([]float32, dims),
		offsets:     make([]float32, dims),
		minVals:     make([]float32, dims),
		maxVals:     make([]float32, dims),
		stepSizes:   make([]float32, dims),
		runningMean: make([]float32, dims),
		runningVar:  make([]float32, dims),
	}

	// Initialize with unit scales (will adapt online)
	for i := 0; i < dims; i++ {
		avq.scales[i] = 1.0
		avq.minVals[i] = math.MaxFloat32
		avq.maxVals[i] = -math.MaxFloat32
		avq.runningVar[i] = 1.0 // Avoid division by zero
	}

	return avq, nil
}

// Update adapts scale factors with new vector (online learning).
// Uses Welford's algorithm for streaming mean and variance.
func (avq *AVQ) Update(x []float32) error {
	if len(x) != avq.dims {
		return fmt.Errorf("dimension mismatch: got %d, expected %d", len(x), avq.dims)
	}

	avq.mu.Lock()
	defer avq.mu.Unlock()

	start := time.Now()
	defer func() {
		metrics.WarpAVQUpdateDuration.Observe(time.Since(start).Seconds())
		metrics.WarpAVQUpdatesTotal.Inc()
		avq.updates++
	}()

	avq.n++
	// OPT-01: Use pooled buffers to eliminate allocations (Phase 1.1)
	delta := getVectorBuffer(avq.dims)
	delta2 := getVectorBuffer(avq.dims)
	defer putVectorBuffer(delta)
	defer putVectorBuffer(delta2)

	for i := 0; i < avq.dims; i++ {
		// Welford's online algorithm
		delta[i] = x[i] - avq.runningMean[i]
		avq.runningMean[i] += delta[i] / float32(avq.n)
		delta2[i] = x[i] - avq.runningMean[i]
		avq.runningVar[i] += delta[i] * delta2[i]

		// Update min/max for quantization range
		if x[i] < avq.minVals[i] {
			avq.minVals[i] = x[i]
		}
		if x[i] > avq.maxVals[i] {
			avq.maxVals[i] = x[i]
		}

		// Update offset (mean) and scale (1/√variance)
		avq.offsets[i] = avq.runningMean[i]
		if avq.n > 1 {
			variance := avq.runningVar[i] / float32(avq.n-1)
			if variance > 1e-8 {
				avq.scales[i] = 1.0 / float32(math.Sqrt(float64(variance)))
			}
		}

		// Update quantization step size
		rangeVal := avq.maxVals[i] - avq.minVals[i]
		if rangeVal > 0 {
			avq.stepSizes[i] = rangeVal / float32(avq.levels-1)
		}
	}

	avq.lastUpdateTime = time.Now()

	return nil
}

// Encode quantizes a vector using anisotropic scales.
// Returns: quantized codes (D bytes if levels=256)
// Complexity: O(D)
func (avq *AVQ) Encode(x []float32) ([]uint8, error) {
	if len(x) != avq.dims {
		return nil, fmt.Errorf("dimension mismatch: got %d, expected %d", len(x), avq.dims)
	}

	avq.mu.RLock()
	defer avq.mu.RUnlock()

	start := time.Now()
	defer func() {
		metrics.WarpAVQEncodeDuration.Observe(time.Since(start).Seconds())
		avq.encodes++
	}()

	codes := make([]uint8, avq.dims)

	for i := 0; i < avq.dims; i++ {
		// Center and scale
		centered := (x[i] - avq.offsets[i]) * avq.scales[i]

		// Quantize to [0, levels-1]
		normalized := (centered - avq.minVals[i]) / (avq.maxVals[i] - avq.minVals[i])
		normalized = float32(math.Max(0, math.Min(1, float64(normalized))))

		code := uint8(normalized * float32(avq.levels-1))
		codes[i] = code
	}

	return codes, nil
}

// Decode reconstructs approximate vector from codes.
// Returns: reconstructed D-dimensional vector.
// Complexity: O(D)
func (avq *AVQ) Decode(codes []uint8) ([]float32, error) {
	if len(codes) != avq.dims {
		return nil, fmt.Errorf("code length mismatch: got %d, expected %d", len(codes), avq.dims)
	}

	avq.mu.RLock()
	defer avq.mu.RUnlock()

	start := time.Now()
	defer func() {
		metrics.WarpAVQDecodeDuration.Observe(time.Since(start).Seconds())
		avq.decodes++
	}()

	reconstructed := make([]float32, avq.dims)

	for i := 0; i < avq.dims; i++ {
		// Dequantize from [0, levels-1] to original scale
		normalized := float32(codes[i]) / float32(avq.levels-1)
		centered := avq.minVals[i] + normalized*(avq.maxVals[i]-avq.minVals[i])

		// Unscale and uncenter
		reconstructed[i] = centered/avq.scales[i] + avq.offsets[i]
	}

	return reconstructed, nil
}

// AsymmetricDistance computes squared L2 distance from query to quantized code.
//
// This is the critical query path: dequantize the code, then compute distance
// using anisotropic inverse transform (scales + offsets).
func (avq *AVQ) AsymmetricDistance(query []float32, codes []uint8) (float32, error) {
	if len(query) != avq.dims {
		return 0, fmt.Errorf("query dimension mismatch: got %d, want %d", len(query), avq.dims)
	}
	if len(codes) != avq.dims {
		return 0, fmt.Errorf("code length mismatch: got %d, want %d", len(codes), avq.dims)
	}

	start := time.Now()
	defer func() {
		metrics.WarpAVQDistanceDuration.Observe(time.Since(start).Seconds())
	}()

	// Use pooled buffer for dequantization (OPT-02)
	reconstructed := getVectorBuffer(avq.dims)
	defer putVectorBuffer(reconstructed)

	for i := 0; i < avq.dims; i++ {
		normalized := float32(codes[i]) / float32(avq.levels-1)
		centered := avq.minVals[i] + normalized*(avq.maxVals[i]-avq.minVals[i])
		reconstructed[i] = centered/avq.scales[i] + avq.offsets[i]
	}

	// Use SIMD for distance computation (1.2-8× speedup)
	distSum := simd.EuclideanDistance(query, reconstructed)
	return float32(math.Sqrt(float64(distSum))), nil
}

// EstimateCompressionRatio returns the compression ratio (original/compressed).
// Original: D * 4 bytes (float32), Compressed: D * 1 byte (uint8 for 256 levels)
func (avq *AVQ) EstimateCompressionRatio() float32 {
	return 4.0 // float32 (4 bytes) → uint8 (1 byte)
}

// Stats returns AVQ statistics
func (avq *AVQ) Stats() AVQStats {
	avq.mu.RLock()
	defer avq.mu.RUnlock()

	return AVQStats{
		Dims:           avq.dims,
		Levels:         avq.levels,
		SamplesSeen:    avq.n,
		Encodes:        avq.encodes,
		Decodes:        avq.decodes,
		Updates:        avq.updates,
		LastUpdateTime: avq.lastUpdateTime,
	}
}

// AVQStats holds monitoring data
type AVQStats struct {
	Dims           int
	Levels         int
	SamplesSeen    int64
	Encodes        int64
	Decodes        int64
	Updates        int64
	LastUpdateTime time.Time
}

// Mean returns a copy of the per-dimension mean (offsets).
// Used for AVQRefiner initialization during store integration.
func (avq *AVQ) Mean() []float32 {
	avq.mu.RLock()
	defer avq.mu.RUnlock()

	mean := make([]float32, len(avq.offsets))
	copy(mean, avq.offsets)
	return mean
}

// Scale returns a copy of the per-dimension scale factors (1/√variance).
// Used for AVQRefiner initialization during store integration.
func (avq *AVQ) Scale() []float32 {
	avq.mu.RLock()
	defer avq.mu.RUnlock()

	scale := make([]float32, len(avq.scales))
	copy(scale, avq.scales)
	return scale
}
