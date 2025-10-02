//go:build !arm64 || noasm

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// Stub implementations for ARM NEON functions on non-arm64 platforms.
// These should never be called due to init() logic, but are required for compilation.

func euclideanNEON(a, b []float32) float32 {
	return euclideanGeneric(a, b)
}

func batchEuclideanNEON(query []float32, corpus [][]float32) []float32 {
	return batchEuclideanGeneric(query, corpus)
}
