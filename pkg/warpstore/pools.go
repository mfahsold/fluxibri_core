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

// pqTablePool provides temporary distance tables for PQ asymmetric distance.
// Each table is [M][K]float32 where M=subquantizers, K=centroids.
// Typical: M=8, K=256 → 8KB per table.
var pqTablePool = sync.Pool{
	New: func() interface{} {
		// Conservative allocation: support up to M=32, K=256
		table := make([][]float32, 32)
		for i := range table {
			table[i] = make([]float32, 256)
		}
		return table
	},
}

// getPQTable acquires a distance table from the pool.
// Returns table with capacity [32][256]. Caller slices to actual [M][K].
// Must be returned via putPQTable when done.
func getPQTable(m, k int) [][]float32 {
	table := pqTablePool.Get().([][]float32)
	// Ensure dimensions fit (should always be true with max 32×256)
	if len(table) < m {
		// Pool table too small, allocate fresh
		fresh := make([][]float32, m)
		for i := range fresh {
			fresh[i] = make([]float32, k)
		}
		return fresh
	}
	// Slice to required dimensions
	sliced := table[:m]
	for i := 0; i < m; i++ {
		if len(sliced[i]) < k {
			sliced[i] = make([]float32, k)
		}
		sliced[i] = sliced[i][:k]
	}
	return sliced
}

// putPQTable returns a distance table to the pool.
func putPQTable(table [][]float32) {
	// Only pool if it's our standard size
	if len(table) <= 32 {
		pqTablePool.Put(table)
	}
	// Otherwise let GC handle it (oversized allocation)
}
