// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package warpstore

import (
	"math"
	"testing"
)

// TestPQCompressionRatio validates PQ compression ratio calculations.
func TestPQCompressionRatio(t *testing.T) {
	tests := []struct {
		name               string
		dims               int
		m                  int
		k                  int
		corpusSize         int
		expectedAsymptotic float32 // (D × 4) / M
		expectedExact      float32 // With codebook overhead
	}{
		{
			name:               "SIFT 128D, M=8, K=256 (10k corpus)",
			dims:               128,
			m:                  8,
			k:                  256,
			corpusSize:         10000,
			expectedAsymptotic: 64.0, // (128 × 4) / 8 = 64×
			expectedExact:      24.3, // ~24× with codebook overhead
		},
		{
			name:               "SIFT 128D, M=8, K=256 (1M corpus)",
			dims:               128,
			m:                  8,
			k:                  256,
			corpusSize:         1000000,
			expectedAsymptotic: 64.0, // (128 × 4) / 8 = 64×
			expectedExact:      63.0, // Codebook amortizes over 1M vectors
		},
		{
			name:               "Text-Embedding 768D, M=32, K=256 (1M corpus)",
			dims:               768,
			m:                  32,
			k:                  256,
			corpusSize:         1000000,
			expectedAsymptotic: 96.0, // (768 × 4) / 32 = 96×
			expectedExact:      93.7, // ~94× with codebook amortized
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opq := &OnlinePQ{
				dims:    tc.dims,
				m:       tc.m,
				k:       tc.k,
				subDims: tc.dims / tc.m,
			}

			// Test asymptotic ratio (ignores codebook)
			asymptotic := opq.EstimateCompressionRatio()
			if math.Abs(float64(asymptotic-tc.expectedAsymptotic)) > 0.1 {
				t.Errorf("Asymptotic ratio: expected %.1f×, got %.1f×",
					tc.expectedAsymptotic, asymptotic)
			}

			// Test exact ratio (includes codebook)
			exact := opq.EstimateCompressionRatioWithCodebook(tc.corpusSize)
			tolerance := tc.expectedExact * 0.15 // 15% tolerance
			if math.Abs(float64(exact-tc.expectedExact)) > float64(tolerance) {
				t.Errorf("Exact ratio (N=%d): expected ~%.1f×, got %.1f×",
					tc.corpusSize, tc.expectedExact, exact)
			}

			t.Logf("✓ %s: Asymptotic %.1f×, Exact (N=%d) %.1f×",
				tc.name, asymptotic, tc.corpusSize, exact)
		})
	}
}

// TestAVQCompressionRatio validates AVQ compression ratio.
func TestAVQCompressionRatio(t *testing.T) {
	avq := &AVQ{
		dims:   128,
		levels: 256,
	}

	ratio := avq.EstimateCompressionRatio()
	expected := float32(4.0) // float32 (4 bytes) → uint8 (1 byte)

	if ratio != expected {
		t.Errorf("AVQ ratio: expected %.1f×, got %.1f×", expected, ratio)
	}

	t.Logf("✓ AVQ compression: %.1f× (float32 → uint8)", ratio)
}

// TestPQCompressionRatioRealWorld documents real-world compression ratios.
// Note: Vendor-reported ratios include additional overhead (metadata, indexes, HNSW graphs).
// Pure PQ compression is higher; production systems add ~30-40% overhead.
func TestPQCompressionRatioRealWorld(t *testing.T) {
	tests := []struct {
		system         string
		dims           int
		m              int
		k              int
		corpusSize     int
		purePQRatio    float32 // Our calculated PQ-only compression
		reportedRatio  float32 // Vendor-reported with metadata
		overheadFactor float32 // reportedRatio / purePQRatio
	}{
		{
			system:         "Weaviate (128D, M=8)",
			dims:           128,
			m:              8,
			k:              256,
			corpusSize:     1000000,
			purePQRatio:    63.0, // Pure PQ codes + codebook
			reportedRatio:  24.0, // With HNSW graph + metadata
			overheadFactor: 0.38, // 38% of pure PQ (62% overhead)
		},
		{
			system:         "Pinecone (768D, M=32 estimated)",
			dims:           768,
			m:              32,
			k:              256,
			corpusSize:     1000000,
			purePQRatio:    93.7, // Pure PQ codes + codebook
			reportedRatio:  33.0, // With indexes + metadata
			overheadFactor: 0.35, // 35% of pure PQ (65% overhead)
		},
	}

	for _, tc := range tests {
		t.Run(tc.system, func(t *testing.T) {
			opq := &OnlinePQ{
				dims:    tc.dims,
				m:       tc.m,
				k:       tc.k,
				subDims: tc.dims / tc.m,
			}

			exact := opq.EstimateCompressionRatioWithCodebook(tc.corpusSize)

			// Verify our calculation matches expected pure PQ ratio
			if math.Abs(float64(exact-tc.purePQRatio)) > 1.0 {
				t.Errorf("%s: calculated %.1f×, expected pure PQ %.1f×",
					tc.system, exact, tc.purePQRatio)
			}

			// Document the overhead factor
			calculatedOverhead := tc.reportedRatio / exact
			t.Logf("✓ %s:\n"+
				"    Pure PQ:          %.1f× (calculated)\n"+
				"    With overhead:    %.1f× (vendor reported)\n"+
				"    Overhead factor:  %.0f%% (HNSW + metadata)",
				tc.system, exact, tc.reportedRatio, (1.0-calculatedOverhead)*100)

			// Sanity check: vendor ratio should be lower (more overhead)
			if tc.reportedRatio > exact {
				t.Errorf("Vendor ratio %.1f× higher than pure PQ %.1f× - unexpected",
					tc.reportedRatio, exact)
			}
		})
	}
}

// BenchmarkCompressionRatioCalculation benchmarks ratio computation.
func BenchmarkCompressionRatioCalculation(b *testing.B) {
	opq := &OnlinePQ{
		dims:    768,
		m:       32,
		k:       256,
		subDims: 24,
	}

	b.Run("Asymptotic", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = opq.EstimateCompressionRatio()
		}
	})

	b.Run("WithCodebook", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = opq.EstimateCompressionRatioWithCodebook(1000000)
		}
	})
}
