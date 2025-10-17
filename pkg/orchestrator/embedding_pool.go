// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator_test

import (
	"math"
	"testing"
)

// TestEmbeddingPool_BasicOperations tests the basic pool operations
func TestEmbeddingPool_BasicOperations(t *testing.T) {
	pool := NewEmbeddingPool()

	// Test float64 slice pooling
	slice1 := pool.GetFloat64Slice(10)
	if len(slice1) != 0 {
		t.Errorf("Expected empty slice, got len=%d", len(slice1))
	}
	if cap(slice1) < 10 {
		t.Errorf("Expected cap >= 10, got %d", cap(slice1))
	}

	// Use the slice
	slice1 = append(slice1, 1.0, 2.0, 3.0)

	// Return it
	pool.PutFloat64Slice(slice1)

	// Get it back - should be empty but have capacity
	slice2 := pool.GetFloat64Slice(10)
	if len(slice2) != 0 {
		t.Errorf("Expected returned slice to be empty, got len=%d", len(slice2))
	}
	if cap(slice2) < 10 {
		t.Errorf("Expected cap >= 10 after reuse, got %d", cap(slice2))
	}

	// Test float32 slice pooling
	f32slice := pool.GetFloat32Slice(5)
	if cap(f32slice) < 5 {
		t.Errorf("Expected f32 cap >= 5, got %d", cap(f32slice))
	}
	pool.PutFloat32Slice(f32slice)
}

// TestPooledBatchCosineSimilarity tests the pooled version works identically
func TestPooledBatchCosineSimilarity(t *testing.T) {
	query := []float32{1.0, 0.0, 0.0} // Unit vector along x-axis
	docs := [][]float32{
		{1.0, 0.0, 0.0},  // Identical to query: similarity = 1.0
		{0.0, 1.0, 0.0},  // Perpendicular: similarity = 0.0
		{-1.0, 0.0, 0.0}, // Opposite: similarity = -1.0
	}

	// Test pooled version
	result, err := PooledBatchCosineSimilarity(query, docs)
	if err != nil {
		t.Fatalf("PooledBatchCosineSimilarity failed: %v", err)
	}

	expected := []float64{1.0, 0.0, -1.0}
	if len(result) != len(expected) {
		t.Fatalf("Expected %d results, got %d", len(expected), len(result))
	}

	for i, exp := range expected {
		if abs(result[i]-exp) > 1e-6 {
			t.Errorf("Result[%d]: expected %f, got %f", i, exp, result[i])
		}
	}

	// Test that result slice is pooled correctly
	GlobalEmbeddingPool.PutFloat64Slice(result)

	// Try getting it back to verify pooling worked
	reused := GlobalEmbeddingPool.GetFloat64Slice(len(docs))
	if cap(reused) < len(docs) {
		t.Errorf("Expected reused slice to have capacity for %d elements, got %d", len(docs), cap(reused))
	}
}

// TestPooledNormalizeVector tests vector normalization with pooling
func TestPooledNormalizeVector(t *testing.T) {
	input := []float32{3.0, 4.0, 0.0} // Should normalize to [0.6, 0.8, 0.0]

	normalized, cleanup := PooledNormalizeVector(input)
	defer cleanup()

	if len(normalized) != len(input) {
		t.Fatalf("Expected length %d, got %d", len(input), len(normalized))
	}

	expected := []float32{0.6, 0.8, 0.0}
	for i, exp := range expected {
		if abs(float64(normalized[i])-float64(exp)) > 1e-6 {
			t.Errorf("normalized[%d]: expected %f, got %f", i, exp, normalized[i])
		}
	}

	// Verify norm is 1.0
	var norm float64
	for _, v := range normalized {
		norm += float64(v) * float64(v)
	}
	norm = math.Sqrt(norm)
	if abs(norm-1.0) > 1e-6 {
		t.Errorf("Normalized vector should have norm 1.0, got %f", norm)
	}
}

// BenchmarkBatchCosineSimilarity_OriginalVsPooled compares allocation patterns
func BenchmarkBatchCosineSimilarity_OriginalVsPooled(b *testing.B) {
	// Create test data similar to the existing benchmark
	dims := 384
	numDocs := 100

	query := make([]float32, dims)
	for i := range query {
		query[i] = 1.0 / float32(dims) // Normalize approximately
	}

	docs := make([][]float32, numDocs)
	for i := range docs {
		docs[i] = make([]float32, dims)
		for j := range docs[i] {
			docs[i][j] = float32((i+j)%10) / 10.0 // Semi-random values
		}
	}

	b.Run("Original", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			result, err := BatchCosineSimilarity(query, docs)
			if err != nil {
				b.Fatalf("BatchCosineSimilarity failed: %v", err)
			}
			_ = result // Prevent optimization
		}
	})

	b.Run("Pooled", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			result, err := PooledBatchCosineSimilarity(query, docs)
			if err != nil {
				b.Fatalf("PooledBatchCosineSimilarity failed: %v", err)
			}
			GlobalEmbeddingPool.PutFloat64Slice(result) // Return to pool
		}
	})
}

// BenchmarkNormalizeVector_OriginalVsPooled shows pooling benefits for normalization
func BenchmarkNormalizeVector_OriginalVsPooled(b *testing.B) {
	input := make([]float32, 384)
	for i := range input {
		input[i] = 1.0 / float32(384)
	}

	b.Run("Original", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			result := NormalizeVector(input)
			_ = result // Prevent optimization
		}
	})

	b.Run("Pooled", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			result, cleanup := PooledNormalizeVector(input)
			cleanup()  // Return to pool
			_ = result // Prevent optimization
		}
	})
}

// Helper function for absolute value
func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
