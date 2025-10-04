// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"math"
	"testing"
)

func TestNewAVQRefiner(t *testing.T) {
	t.Run("valid_input", func(t *testing.T) {
		codes := [][]uint8{
			{10, 20, 30},
			{40, 50, 60},
		}
		mean := []float32{0.5, 1.0, 1.5}
		scale := []float32{0.1, 0.2, 0.3}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if refiner == nil {
			t.Fatal("refiner is nil")
		}
		if refiner.Dim() != 3 {
			t.Errorf("expected dim=3, got %d", refiner.Dim())
		}
		if refiner.Count() != 2 {
			t.Errorf("expected count=2, got %d", refiner.Count())
		}
	})

	t.Run("nil_codes", func(t *testing.T) {
		mean := []float32{0.5}
		scale := []float32{0.1}

		_, err := NewAVQRefiner(nil, mean, scale)
		if err == nil {
			t.Fatal("expected error for nil codes")
		}
	})

	t.Run("empty_codes", func(t *testing.T) {
		codes := [][]uint8{}
		mean := []float32{0.5}
		scale := []float32{0.1}

		_, err := NewAVQRefiner(codes, mean, scale)
		if err == nil {
			t.Fatal("expected error for empty codes")
		}
	})

	t.Run("nil_mean_scale", func(t *testing.T) {
		codes := [][]uint8{{10}}

		_, err := NewAVQRefiner(codes, nil, nil)
		if err == nil {
			t.Fatal("expected error for nil mean/scale")
		}
	})

	t.Run("dimension_mismatch", func(t *testing.T) {
		codes := [][]uint8{{10, 20}}
		mean := []float32{0.5}
		scale := []float32{0.1, 0.2}

		_, err := NewAVQRefiner(codes, mean, scale)
		if err == nil {
			t.Fatal("expected error for mean/scale dimension mismatch")
		}
	})

	t.Run("code_dimension_mismatch", func(t *testing.T) {
		codes := [][]uint8{
			{10, 20, 30},
			{40, 50}, // Wrong dimension
		}
		mean := []float32{0.5, 1.0, 1.5}
		scale := []float32{0.1, 0.2, 0.3}

		_, err := NewAVQRefiner(codes, mean, scale)
		if err == nil {
			t.Fatal("expected error for code dimension mismatch")
		}
	})
}

func TestDequantize(t *testing.T) {
	t.Run("basic_dequantization", func(t *testing.T) {
		codes := [][]uint8{
			{100, 150, 200},
		}
		mean := []float32{1.0, 2.0, 3.0}
		scale := []float32{0.1, 0.2, 0.3}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		dequant, err := refiner.Dequantize(0)
		if err != nil {
			t.Fatalf("dequantize error: %v", err)
		}

		// Expected: value[d] = scale[d] × uint8[d] + mean[d]
		// d=0: 0.1 × 100 + 1.0 = 11.0
		// d=1: 0.2 × 150 + 2.0 = 32.0
		// d=2: 0.3 × 200 + 3.0 = 63.0
		expected := []float32{11.0, 32.0, 63.0}

		for d := 0; d < len(expected); d++ {
			if math.Abs(float64(dequant[d]-expected[d])) > 1e-5 {
				t.Errorf("dim %d: expected %.2f, got %.2f", d, expected[d], dequant[d])
			}
		}
	})

	t.Run("out_of_bounds", func(t *testing.T) {
		codes := [][]uint8{{10}}
		mean := []float32{0.5}
		scale := []float32{0.1}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_, err = refiner.Dequantize(1)
		if err == nil {
			t.Fatal("expected error for out-of-bounds ID")
		}
	})
}

func TestAsymmetricDistance(t *testing.T) {
	t.Run("zero_distance", func(t *testing.T) {
		// Query matches dequantized candidate exactly
		codes := [][]uint8{{100, 200}}
		mean := []float32{0.0, 0.0}
		scale := []float32{1.0, 1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{100.0, 200.0}
		dist := refiner.asymmetricDistance(query, 0)

		if math.Abs(float64(dist)) > 1e-5 {
			t.Errorf("expected zero squared distance, got %.6f", dist)
		}
	})

	t.Run("known_distance", func(t *testing.T) {
		// Candidate: codes=[100, 50], mean=[1.0, 2.0], scale=[0.1, 0.2]
		// Dequantized: [11.0, 12.0]
		// Query: [14.0, 16.0]
		// Distance: √((14-11)² + (16-12)²) = √(9 + 16) = √25 = 5.0
		codes := [][]uint8{{100, 50}}
		mean := []float32{1.0, 2.0}
		scale := []float32{0.1, 0.2}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{14.0, 16.0}
		dist := refiner.asymmetricDistance(query, 0)

		expected := float32(25.0)
		if math.Abs(float64(dist-expected)) > 1e-5 {
			t.Errorf("expected squared distance %.2f, got %.6f", expected, dist)
		}
	})
}

func TestRefineAVQ(t *testing.T) {
	t.Run("basic_refinement", func(t *testing.T) {
		// 3 candidates, query closest to candidate 1
		codes := [][]uint8{
			{100, 100}, // Far from query
			{150, 150}, // Close to query
			{200, 200}, // Far from query
		}
		mean := []float32{0.0, 0.0}
		scale := []float32{1.0, 1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{150.0, 150.0}
		candidateIDs := []int{0, 1, 2}

		result, err := refiner.RefineAVQ(query, candidateIDs, 2)
		if err != nil {
			t.Fatalf("refine error: %v", err)
		}

		if len(result) != 2 {
			t.Fatalf("expected 2 results, got %d", len(result))
		}

		// Candidate 1 should be first (closest)
		if result[0] != 1 {
			t.Errorf("expected candidate 1 first, got %d", result[0])
		}
	})

	t.Run("k_exceeds_candidates", func(t *testing.T) {
		codes := [][]uint8{{10}, {20}}
		mean := []float32{0.0}
		scale := []float32{1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{15.0}
		candidateIDs := []int{0, 1}

		result, err := refiner.RefineAVQ(query, candidateIDs, 10)
		if err != nil {
			t.Fatalf("refine error: %v", err)
		}

		// Should return all 2 candidates
		if len(result) != 2 {
			t.Errorf("expected 2 results, got %d", len(result))
		}
	})

	t.Run("empty_candidates", func(t *testing.T) {
		codes := [][]uint8{{10}}
		mean := []float32{0.0}
		scale := []float32{1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{15.0}
		candidateIDs := []int{}

		result, err := refiner.RefineAVQ(query, candidateIDs, 5)
		if err != nil {
			t.Fatal("expected no error for empty candidates")
		}
		if len(result) != 0 {
			t.Errorf("expected empty result, got %d items", len(result))
		}
	})

	t.Run("invalid_k", func(t *testing.T) {
		codes := [][]uint8{{10}}
		mean := []float32{0.0}
		scale := []float32{1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{15.0}
		candidateIDs := []int{0}

		_, err = refiner.RefineAVQ(query, candidateIDs, 0)
		if err == nil {
			t.Fatal("expected error for k=0")
		}
	})

	t.Run("query_dimension_mismatch", func(t *testing.T) {
		codes := [][]uint8{{10, 20}}
		mean := []float32{0.0, 0.0}
		scale := []float32{1.0, 1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{15.0} // Wrong dimension
		candidateIDs := []int{0}

		_, err = refiner.RefineAVQ(query, candidateIDs, 1)
		if err == nil {
			t.Fatal("expected error for query dimension mismatch")
		}
	})

	t.Run("skip_invalid_ids", func(t *testing.T) {
		codes := [][]uint8{{10}, {20}, {30}}
		mean := []float32{0.0}
		scale := []float32{1.0}

		refiner, err := NewAVQRefiner(codes, mean, scale)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		query := []float32{15.0}
		candidateIDs := []int{-1, 1, 999} // Only ID 1 is valid

		result, err := refiner.RefineAVQ(query, candidateIDs, 2)
		if err != nil {
			t.Fatalf("refine error: %v", err)
		}

		if len(result) != 1 {
			t.Errorf("expected 1 valid result, got %d", len(result))
		}
		if result[0] != 1 {
			t.Errorf("expected ID 1, got %d", result[0])
		}
	})
}

func BenchmarkRefineAVQ(b *testing.B) {
	// Realistic scenario: 500 candidates, 256D vectors, k=150
	const (
		numCandidates = 500
		dim           = 256
		k             = 150
	)

	// Generate synthetic AVQ data
	codes := make([][]uint8, numCandidates)
	for i := 0; i < numCandidates; i++ {
		codes[i] = make([]uint8, dim)
		for d := 0; d < dim; d++ {
			codes[i][d] = uint8((i*d + d) % 256)
		}
	}

	mean := make([]float32, dim)
	scale := make([]float32, dim)
	for d := 0; d < dim; d++ {
		mean[d] = float32(d) * 0.1
		scale[d] = 0.01 + float32(d)*0.001
	}

	refiner, err := NewAVQRefiner(codes, mean, scale)
	if err != nil {
		b.Fatalf("setup error: %v", err)
	}

	query := make([]float32, dim)
	for d := 0; d < dim; d++ {
		query[d] = float32(d) * 0.5
	}

	candidateIDs := make([]int, numCandidates)
	for i := 0; i < numCandidates; i++ {
		candidateIDs[i] = i
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := refiner.RefineAVQ(query, candidateIDs, k)
		if err != nil {
			b.Fatalf("refine error: %v", err)
		}
	}
}
