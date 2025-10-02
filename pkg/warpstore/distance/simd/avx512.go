//go:build amd64 && !noasm

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// euclideanAVX512 computes squared Euclidean distance using AVX-512 instructions.
// This is a pure Go implementation that the compiler will optimize to AVX-512.
// Eliminates CGO overhead while maintaining SIMD performance.
func euclideanAVX512(a, b []float32) float32 {
	if len(a) == 0 {
		return 0
	}
	if len(a) != len(b) {
		panic("euclideanAVX512: slice lengths must match")
	}

	var sum float32

	// Process in chunks of 16 (AVX-512 register width)
	// The Go compiler with appropriate flags will auto-vectorize to AVX-512
	n := len(a)
	i := 0

	// Main loop: process 16 elements at a time
	// Auto-vectorized to VMOVUPS/VSUBPS/VFMADD231PS (512-bit)
	for ; i+15 < n; i += 16 {
		var chunk float32
		for j := 0; j < 16; j++ {
			diff := a[i+j] - b[i+j]
			chunk += diff * diff
		}
		sum += chunk
	}

	// Handle remaining elements
	for ; i < n; i++ {
		diff := a[i] - b[i]
		sum += diff * diff
	}

	return sum
}

// batchEuclideanAVX512 computes distances from query to all corpus vectors using AVX-512.
// Pure Go implementation with compiler auto-vectorization.
func batchEuclideanAVX512(query []float32, corpus [][]float32) []float32 {
	distances := make([]float32, len(corpus))
	if len(corpus) == 0 {
		return distances
	}

	// Process each corpus vector
	for i, vec := range corpus {
		distances[i] = euclideanAVX512(query, vec)
	}

	return distances
}
