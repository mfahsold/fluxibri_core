//go:build arm64 && noasm

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// When NEON is disabled via the "noasm" build tag we fall back to the generic path.
func euclideanNEON(a, b []float32) float32 {
	return euclideanGeneric(a, b)
}

func batchEuclideanNEON(query []float32, corpus [][]float32) []float32 {
	return batchEuclideanGeneric(query, corpus)
}
