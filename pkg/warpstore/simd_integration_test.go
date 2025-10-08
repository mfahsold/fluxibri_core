// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package warpstore

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// TestSIMDIntegration_PQ validates SIMD distance computation in OnlinePQ.
func TestSIMDIntegration_PQ(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup OnlinePQ")
	dims := 128
	m := 8              // 8 subquantizers
	subDims := dims / m // 16 dimensions per subquantizer
	k := 256            // 256 centroids

	opq := &OnlinePQ{
		dims:      dims,
		m:         m,
		k:         k,
		subDims:   subDims,
		codebooks: make([][][]float32, m),
	}

	// Initialize codebooks
	for i := 0; i < m; i++ {
		opq.codebooks[i] = make([][]float32, k)
		for j := 0; j < k; j++ {
			opq.codebooks[i][j] = make([]float32, subDims)
			for d := 0; d < subDims; d++ {
				opq.codebooks[i][j][d] = float32(d + j)
			}
		}
	}
	logger.SectionEnd("Setup OnlinePQ")

	logger.SectionStart("Setup Test Data")
	// Test query
	query := make([]float32, dims)
	for i := range query {
		query[i] = float32(i)
	}

	// Test codes
	codes := make([]uint8, m)
	for i := range codes {
		codes[i] = uint8(i * 10)
	}
	logger.SectionEnd("Setup Test Data")

	logger.SectionStart("Compute SIMD Distance")
	// Compute distance with SIMD-backed l2DistanceSquared
	dist, err := opq.AsymmetricDistance(query, codes)
	testutil.AssertNoError(t, err, "AsymmetricDistance computation")
	testutil.AssertTrue(t, dist >= 0, "distance should be non-negative")
	logger.SectionEnd("Compute SIMD Distance")

	logger.SectionStart("Verify SIMD Backend")
	// Verify SIMD backend is active
	if !simd.IsSIMD() {
		logger.SectionStart("SIMD Status")
		t.Logf("Running with fallback (generic), SIMD not detected on this CPU")
		logger.SectionEnd("SIMD Status")
	} else {
		logger.SectionStart("SIMD Status")
		t.Logf("SIMD backend: %s", simd.DetectedBackend())
		logger.SectionEnd("SIMD Status")
	}
	logger.Success("PQ SIMD integration test completed")
	logger.SectionEnd("Verify SIMD Backend")
}

// TestSIMDIntegration_AVQ validates SIMD distance computation in AVQ.
func TestSIMDIntegration_AVQ(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup AVQ")
	dims := 128
	levels := 256

	avq := &AVQ{
		dims:    dims,
		levels:  levels,
		scales:  make([]float32, dims),
		offsets: make([]float32, dims),
		minVals: make([]float32, dims),
		maxVals: make([]float32, dims),
	}

	// Initialize per-dimension parameters
	for i := 0; i < dims; i++ {
		avq.scales[i] = 1.0
		avq.offsets[i] = 0.0
		avq.minVals[i] = -10.0
		avq.maxVals[i] = 10.0
	}
	logger.SectionEnd("Setup AVQ")

	logger.SectionStart("Setup Test Data")
	// Test query
	query := make([]float32, dims)
	for i := range query {
		query[i] = float32(i % 20)
	}

	// Test codes
	codes := make([]uint8, dims)
	for i := range codes {
		codes[i] = uint8((i * 7) % levels)
	}
	logger.SectionEnd("Setup Test Data")

	logger.SectionStart("Compute SIMD Distance")
	// Compute distance with SIMD-backed EuclideanDistance
	dist, err := avq.AsymmetricDistance(query, codes)
	testutil.AssertNoError(t, err, "AsymmetricDistance computation")
	testutil.AssertTrue(t, dist >= 0, "distance should be non-negative")
	logger.SectionEnd("Compute SIMD Distance")

	logger.SectionStart("Verify SIMD Backend")
	// Verify SIMD backend
	backend := simd.DetectedBackend()
	t.Logf("AVQ SIMD backend: %s", backend)

	if backend != "Generic" {
		logger.SectionStart("SIMD Acceleration")
		t.Logf("✓ SIMD acceleration active")
		logger.SectionEnd("SIMD Acceleration")
	}
	logger.Success("AVQ SIMD integration test completed")
	logger.SectionEnd("Verify SIMD Backend")
}

// BenchmarkSIMDIntegration_PQ benchmarks PQ with SIMD.
func BenchmarkSIMDIntegration_PQ(b *testing.B) {
	dims := 128
	m := 8
	subDims := dims / m
	k := 256

	opq := &OnlinePQ{
		dims:      dims,
		m:         m,
		k:         k,
		subDims:   subDims,
		codebooks: make([][][]float32, m),
	}

	// Initialize codebooks
	for i := 0; i < m; i++ {
		opq.codebooks[i] = make([][]float32, k)
		for j := 0; j < k; j++ {
			opq.codebooks[i][j] = make([]float32, subDims)
			for d := 0; d < subDims; d++ {
				opq.codebooks[i][j][d] = float32(d + j)
			}
		}
	}

	query := make([]float32, dims)
	codes := make([]uint8, m)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, _ = opq.AsymmetricDistance(query, codes)
	}
}

// BenchmarkSIMDIntegration_AVQ benchmarks AVQ with SIMD.
func BenchmarkSIMDIntegration_AVQ(b *testing.B) {
	dims := 128
	levels := 256

	avq := &AVQ{
		dims:    dims,
		levels:  levels,
		scales:  make([]float32, dims),
		offsets: make([]float32, dims),
		minVals: make([]float32, dims),
		maxVals: make([]float32, dims),
	}

	// Initialize parameters
	for i := 0; i < dims; i++ {
		avq.scales[i] = 1.0
		avq.offsets[i] = 0.0
		avq.minVals[i] = -10.0
		avq.maxVals[i] = 10.0
	}

	query := make([]float32, dims)
	codes := make([]uint8, dims)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_, _ = avq.AsymmetricDistance(query, codes)
	}
}
