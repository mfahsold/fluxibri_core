//go:build !arm64

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// Fall back to generic implementations on non-ARM64 platforms.
func euclideanNEON(a, b []float32) float32 {
	return euclideanGeneric(a, b)
}

func batchEuclideanNEON(query []float32, corpus [][]float32) []float32 {
	return batchEuclideanGeneric(query, corpus)
}
