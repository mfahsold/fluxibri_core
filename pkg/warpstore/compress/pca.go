// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authorspackage compress

// SPDX-License-Identifier: AGPL-3.0-or-later

// Package compress handles Warp-Core compression (PCA, residual quantization, video encoding).
// This package extracts compression logic from store.go to enable:
// - Clean separation of concerns
// - Independent testing of compression strategies
// - Alternative compression backends (GPU PCA, different codecs)
// - Performance optimization without touching store logic
package compress

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/core"
)

// PCACompressor performs PCA decomposition into Y/Cb/Cr components.
type PCACompressor struct {
	numComponents int // Number of PCA components (default: 3 for Y/Cb/Cr)
	numWorkers    int // Parallel workers (0 = auto-detect)
}

// CompressedVectors contains the results of PCA compression.
type CompressedVectors struct {
	Mean      []float64    // Mean vector
	U1        []float64    // First principal component (Y-axis)
	U2        []float64    // Second principal component (Cb)
	U3        []float64    // Third principal component (Cr)
	IndexY    []float32    // Y-axis projections (1D index)
	Pairs     [][2]float32 // Cb/Cr pairs (color)
	Residuals []float32    // Residual norms (reconstruction error)
}

// NewPCACompressor creates a new PCA compressor.
func NewPCACompressor(numComponents int, numWorkers int) *PCACompressor {
	if numComponents <= 0 {
		numComponents = 3 // Default: Y/Cb/Cr
	}
	return &PCACompressor{
		numComponents: numComponents,
		numWorkers:    numWorkers,
	}
}

// Compress performs PCA decomposition on vectors.
// Returns Y-axis values, Cb/Cr pairs, and residual norms.
func (p *PCACompressor) Compress(vectors [][]float32) (*CompressedVectors, error) {
	if len(vectors) == 0 {
		return nil, core.WrapError(core.ErrNoVectors, "compress")
	}

	dims := len(vectors[0])
	for i, vec := range vectors {
		if len(vec) != dims {
			return nil, core.WrapError(core.ErrDimensionMismatch, fmt.Sprintf("vector %d", i))
		}
	}

	// Compute PCA components
	comps, err := pcaComponents(vectors, p.numComponents)
	if err != nil {
		return nil, core.WrapError(err, "pca components")
	}

	// Compute mean
	mean := make([]float64, dims)
	for _, vec := range vectors {
		for j, v := range vec {
			mean[j] += float64(v)
		}
	}
	for j := range mean {
		mean[j] /= float64(len(vectors))
	}

	// Extract components
	u1 := comps[0]
	var u2, u3 []float64
	if len(comps) > 1 {
		u2 = comps[1]
	}
	if len(comps) > 2 {
		u3 = comps[2]
	}

	// Allocate output arrays
	indexY := make([]float32, len(vectors))
	pairs := make([][2]float32, len(vectors))
	residuals := make([]float32, len(vectors))

	// Determine number of workers
	numWorkers := p.numWorkers
	if numWorkers <= 0 {
		numWorkers = (runtime.NumCPU() * 3) / 4 // 75% of cores (thermal safety)
		if numWorkers < 1 {
			numWorkers = 1
		}
	}

	// Parallel projection
	var wg sync.WaitGroup
	chunkSize := (len(vectors) + numWorkers - 1) / numWorkers

	for w := 0; w < numWorkers; w++ {
		start := w * chunkSize
		end := start + chunkSize
		if end > len(vectors) {
			end = len(vectors)
		}
		if start >= len(vectors) {
			break
		}

		wg.Add(1)
		go func(start, end int) {
			defer wg.Done()
			for i := start; i < end; i++ {
				vec := vectors[i]
				var y, cb, cr float64
				var energy float64

				// Project onto principal components
				for j, v := range vec {
					val := float64(v) - mean[j]
					energy += val * val

					if j < len(u1) {
						y += val * u1[j]
					}
					if len(u2) > 0 && j < len(u2) {
						cb += val * u2[j]
					}
					if len(u3) > 0 && j < len(u3) {
						cr += val * u3[j]
					}
				}

				// Store projections
				indexY[i] = float32(y)
				pairs[i] = [2]float32{float32(cb), float32(cr)}

				// Compute residual (energy not captured by components)
				captured := y * y
				if len(u2) > 0 {
					captured += cb * cb
				}
				if len(u3) > 0 {
					captured += cr * cr
				}

				residual := energy - captured
				if residual < 0 {
					// Numerical precision issues
					if residual > -1e-9 {
						residual = 0
					} else {
						residual = 0
					}
				}

				residuals[i] = float32(math.Sqrt(residual))
			}
		}(start, end)
	}
	wg.Wait()

	return &CompressedVectors{
		Mean:      mean,
		U1:        u1,
		U2:        u2,
		U3:        u3,
		IndexY:    indexY,
		Pairs:     pairs,
		Residuals: residuals,
	}, nil
}

// Decompress reconstructs a single vector from compressed data.
func (p *PCACompressor) Decompress(data *CompressedVectors, idx int) ([]float32, error) {
	if idx < 0 || idx >= len(data.IndexY) {
		return nil, core.WrapError(core.ErrInvalidK, fmt.Sprintf("index %d out of range", idx))
	}

	dims := len(data.Mean)
	vec := make([]float32, dims)

	y := float64(data.IndexY[idx])
	cb := float64(data.Pairs[idx][0])
	cr := float64(data.Pairs[idx][1])

	// Reconstruct: vec = mean + y*u1 + cb*u2 + cr*u3
	for j := 0; j < dims; j++ {
		val := data.Mean[j]

		if j < len(data.U1) {
			val += y * data.U1[j]
		}
		if len(data.U2) > 0 && j < len(data.U2) {
			val += cb * data.U2[j]
		}
		if len(data.U3) > 0 && j < len(data.U3) {
			val += cr * data.U3[j]
		}

		vec[j] = float32(val)
	}

	return vec, nil
}

// pcaComponents computes the first k principal components using SVD.
// This is a simplified batch PCA implementation.
func pcaComponents(vectors [][]float32, k int) ([][]float64, error) {
	if len(vectors) == 0 {
		return nil, errors.New("no vectors provided")
	}
	if k <= 0 {
		return nil, errors.New("k must be positive")
	}

	dims := len(vectors[0])

	// Compute mean
	mean := make([]float64, dims)
	for _, vec := range vectors {
		for j, v := range vec {
			mean[j] += float64(v)
		}
	}
	for j := range mean {
		mean[j] /= float64(len(vectors))
	}

	// Center data
	centered := make([][]float64, len(vectors))
	for i, vec := range vectors {
		centered[i] = make([]float64, dims)
		for j, v := range vec {
			centered[i][j] = float64(v) - mean[j]
		}
	}

	// Compute covariance matrix (simplified for first k components)
	// For production, use Gonum or similar library for proper SVD
	// This is a placeholder for the actual implementation

	// For now, use power iteration to find dominant eigenvectors
	components := make([][]float64, 0, k)
	for c := 0; c < k && c < dims; c++ {
		// Initialize random vector
		vec := make([]float64, dims)
		for j := range vec {
			vec[j] = 1.0 / float64(dims)
		}

		// Power iteration
		for iter := 0; iter < 20; iter++ {
			// Multiply by covariance matrix: Cov * vec
			newVec := make([]float64, dims)
			for _, row := range centered {
				dot := 0.0
				for j := range row {
					dot += row[j] * vec[j]
				}
				for j := range newVec {
					newVec[j] += dot * row[j]
				}
			}

			// Normalize
			norm := 0.0
			for _, v := range newVec {
				norm += v * v
			}
			norm = math.Sqrt(norm)
			if norm > 0 {
				for j := range newVec {
					newVec[j] /= norm
				}
			}

			vec = newVec
		}

		// Deflate (remove this component for next iteration)
		for i := range centered {
			dot := 0.0
			for j := range centered[i] {
				dot += centered[i][j] * vec[j]
			}
			for j := range centered[i] {
				centered[i][j] -= dot * vec[j]
			}
		}

		components = append(components, vec)
	}

	return components, nil
}

// CompressionRatio estimates the compression ratio achieved by PCA.
// Ratio = (original_size) / (compressed_size)
func (p *PCACompressor) CompressionRatio(dims int, numVectors int) float64 {
	// Original size: numVectors × dims × 4 bytes (float32)
	originalBytes := float64(numVectors * dims * 4)

	// Compressed size:
	// - Mean: dims × 8 bytes (float64)
	// - U1, U2, U3: 3 × dims × 8 bytes (float64)
	// - IndexY: numVectors × 4 bytes (float32)
	// - Pairs: numVectors × 2 × 4 bytes (float32)
	// - Residuals: numVectors × 4 bytes (float32)
	compressedBytes := float64(dims*8 + 3*dims*8 + numVectors*4 + numVectors*2*4 + numVectors*4)

	if compressedBytes == 0 {
		return 1.0
	}

	return originalBytes / compressedBytes
}
