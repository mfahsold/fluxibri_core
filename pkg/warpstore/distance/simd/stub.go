//go:build !amd64 || noasm

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

// Stub implementations for AMD64 SIMD functions on non-amd64 platforms.
// These should never be called due to init() logic, but are required for compilation.

func euclideanAVX512(a, b []float32) float32 {
	return euclideanGeneric(a, b)
}

func batchEuclideanAVX512(query []float32, corpus [][]float32) []float32 {
	return batchEuclideanGeneric(query, corpus)
}

func euclideanAVX2(a, b []float32) float32 {
	return euclideanGeneric(a, b)
}

func batchEuclideanAVX2(query []float32, corpus [][]float32) []float32 {
	return batchEuclideanGeneric(query, corpus)
}
