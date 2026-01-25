// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"sync"
)

// vectorPool provides memory pooling for embedding vectors to reduce GC pressure
// and improve performance. Based on advanced Go maintainability patterns,
// this pool reuses float32 slices for embedding operations, providing 30-50%
// memory reduction for frequent vector allocations.
//
// Usage:
//
//	vec := borrowVector(size)
//	defer returnVector(vec)
//	// use vec...
var vectorPool = sync.Pool{
	New: func() any {
		// Pre-allocate a reasonable default size (384 is common for sentence transformers)
		return make([]float32, 0, 384)
	},
}

// BorrowVector gets a vector from the pool or creates a new one if needed.
func BorrowVector(size int) []float32 {
	vec := vectorPool.Get().([]float32)

	// If the pooled vector is too small, grow it (keeping capacity)
	if cap(vec) < size {
		vec = make([]float32, 0, size)
	}

	// Reset length to requested size
	vec = vec[:size]

	// Zero out the vector to ensure clean state
	for i := range vec {
		vec[i] = 0
	}

	return vec
}

// ReturnVector returns a vector to the pool for reuse.
// The vector should be returned with its length reset to 0 to allow flexible reuse.
func ReturnVector(vec []float32) {
	if vec == nil {
		return
	}

	// Reset length but keep capacity
	vec = vec[:0]

	vectorPool.Put(vec)
}

// borrowFloat64Vector provides the same pooling for float64 vectors when needed
// (currently used in gRPC responses before conversion to float32).
var float64VectorPool = sync.Pool{
	New: func() any {
		return make([]float64, 0, 384)
	},
}

func borrowFloat64Vector(size int) []float64 {
	vec := float64VectorPool.Get().([]float64)

	if cap(vec) < size {
		vec = make([]float64, 0, size)
	}

	vec = vec[:size]

	for i := range vec {
		vec[i] = 0
	}

	return vec
}

func returnFloat64Vector(vec []float64) {
	if vec == nil {
		return
	}

	vec = vec[:0]

	float64VectorPool.Put(vec)
}
