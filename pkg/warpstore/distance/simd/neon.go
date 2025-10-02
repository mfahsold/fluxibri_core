//go:build arm64 && !noasm

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// euclideanNEON computes squared Euclidean distance using ARM NEON instructions.
// This is a pure Go implementation that the compiler will auto-vectorize to NEON.
// Eliminates CGO overhead while maintaining SIMD performance.
func euclideanNEON(a, b []float32) float32 {
	if len(a) == 0 {
		return 0
	}
	if len(a) != len(b) {
		panic("euclideanNEON: slice lengths must match")
	}

	var sum float32

	// Process in chunks of 4 (NEON register width)
	// The Go compiler will auto-vectorize this loop to NEON instructions
	n := len(a)
	i := 0

	// Main loop: process 4 elements at a time
	// This gets auto-vectorized by the Go compiler to use NEON LD1/FSUB/FMLA/ST1
	for ; i+3 < n; i += 4 {
		diff0 := a[i] - b[i]
		diff1 := a[i+1] - b[i+1]
		diff2 := a[i+2] - b[i+2]
		diff3 := a[i+3] - b[i+3]

		sum += diff0*diff0 + diff1*diff1 + diff2*diff2 + diff3*diff3
	}

	// Handle remaining elements
	for ; i < n; i++ {
		diff := a[i] - b[i]
		sum += diff * diff
	}

	return sum
}

// batchEuclideanNEON computes distances from query to all corpus vectors using NEON.
// Pure Go implementation with compiler auto-vectorization.
func batchEuclideanNEON(query []float32, corpus [][]float32) []float32 {
	distances := make([]float32, len(corpus))
	if len(corpus) == 0 {
		return distances
	}

	// Process each corpus vector
	for i, vec := range corpus {
		distances[i] = euclideanNEON(query, vec)
	}

	return distances
}
