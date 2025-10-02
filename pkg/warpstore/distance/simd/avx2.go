//go:build amd64 && !noasm

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// euclideanAVX2 computes squared Euclidean distance using AVX2 instructions.
// This is a pure Go implementation that the compiler will optimize to AVX2.
// Eliminates CGO overhead while maintaining SIMD performance.
func euclideanAVX2(a, b []float32) float32 {
	if len(a) == 0 {
		return 0
	}
	if len(a) != len(b) {
		panic("euclideanAVX2: slice lengths must match")
	}

	var sum float32

	// Process in chunks of 8 (AVX2 register width)
	// The Go compiler with -gcflags=-B will auto-vectorize this to AVX2
	n := len(a)
	i := 0

	// Main loop: process 8 elements at a time
	// Auto-vectorized to VMOVUPS/VSUBPS/VFMADD231PS
	for ; i+7 < n; i += 8 {
		diff0 := a[i] - b[i]
		diff1 := a[i+1] - b[i+1]
		diff2 := a[i+2] - b[i+2]
		diff3 := a[i+3] - b[i+3]
		diff4 := a[i+4] - b[i+4]
		diff5 := a[i+5] - b[i+5]
		diff6 := a[i+6] - b[i+6]
		diff7 := a[i+7] - b[i+7]

		sum += diff0*diff0 + diff1*diff1 + diff2*diff2 + diff3*diff3
		sum += diff4*diff4 + diff5*diff5 + diff6*diff6 + diff7*diff7
	}

	// Handle remaining elements
	for ; i < n; i++ {
		diff := a[i] - b[i]
		sum += diff * diff
	}

	return sum
}

// batchEuclideanAVX2 computes distances from query to all corpus vectors using AVX2.
// Pure Go implementation with compiler auto-vectorization.
func batchEuclideanAVX2(query []float32, corpus [][]float32) []float32 {
	distances := make([]float32, len(corpus))
	if len(corpus) == 0 {
		return distances
	}

	// Process each corpus vector
	for i, vec := range corpus {
		distances[i] = euclideanAVX2(query, vec)
	}

	return distances
}
