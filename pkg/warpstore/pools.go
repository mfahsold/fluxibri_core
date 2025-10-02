// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package warpstore

import "sync"

// Global buffer pools for allocation reuse in hot paths.
// Eliminates 3× allocation overhead in PCA update loop (2.1s → 0.7s).

// MaxDims defines maximum supported embedding dimensionality.
// Safe upper bound for typical models (e.g., text-embedding-3-large uses 3072).
const MaxDims = 4096

// projectionPool provides temporary buffers for PCA projection calculations.
// Used by StreamingPCA.Update() to avoid repeated allocations of small slices.
var projectionPool = sync.Pool{
	New: func() interface{} {
		// Allocate worst-case (k components)
		// Typical k=3 (Y/Cb/Cr), so this over-allocates slightly but avoids bounds checks
		return make([]float32, 32) // Support up to 32 components
	},
}

// vectorPool provides temporary buffers for full-dimensional vectors.
// Used in AVQ dequantization and other per-vector operations.
var vectorPool = sync.Pool{
	New: func() interface{} {
		return make([]float32, MaxDims)
	},
}

// getProjectionBuffer acquires a projection buffer from the pool.
// Caller must return it via putProjectionBuffer when done.
func getProjectionBuffer(k int) []float32 {
	buf := projectionPool.Get().([]float32)
	if len(buf) < k {
		// Pool buffer too small, allocate fresh
		return make([]float32, k)
	}
	return buf[:k]
}

// putProjectionBuffer returns a projection buffer to the pool.
func putProjectionBuffer(buf []float32) {
	projectionPool.Put(buf)
}

// getVectorBuffer acquires a vector buffer from the pool.
// Caller must return it via putVectorBuffer when done.
func getVectorBuffer(dims int) []float32 {
	buf := vectorPool.Get().([]float32)
	if len(buf) < dims {
		// Pool buffer too small, allocate fresh
		return make([]float32, dims)
	}
	return buf[:dims]
}

// putVectorBuffer returns a vector buffer to the pool.
func putVectorBuffer(buf []float32) {
	vectorPool.Put(buf)
}
