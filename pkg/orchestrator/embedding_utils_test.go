// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package orchestrator

import (
	"math"
	"testing"
)

const epsilon = 1e-6

func TestCosineSimilarity(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float64
		wantErr  bool
	}{
		{
			name:     "identical vectors",
			a:        []float32{1, 2, 3},
			b:        []float32{1, 2, 3},
			expected: 1.0,
			wantErr:  false,
		},
		{
			name:     "orthogonal vectors",
			a:        []float32{1, 0, 0},
			b:        []float32{0, 1, 0},
			expected: 0.0,
			wantErr:  false,
		},
		{
			name:     "opposite vectors",
			a:        []float32{1, 2, 3},
			b:        []float32{-1, -2, -3},
			expected: -1.0,
			wantErr:  false,
		},
		{
			name:     "45 degree angle",
			a:        []float32{1, 0},
			b:        []float32{1, 1},
			expected: 1.0 / math.Sqrt(2),
			wantErr:  false,
		},
		{
			name:     "dimension mismatch",
			a:        []float32{1, 2},
			b:        []float32{1, 2, 3},
			expected: 0,
			wantErr:  true,
		},
		{
			name:     "empty vectors",
			a:        []float32{},
			b:        []float32{},
			expected: 0,
			wantErr:  true,
		},
		{
			name:     "zero vector",
			a:        []float32{0, 0, 0},
			b:        []float32{1, 2, 3},
			expected: 0,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := CosineSimilarity(tt.a, tt.b)
			if (err != nil) != tt.wantErr {
				t.Errorf("CosineSimilarity() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && math.Abs(result-tt.expected) > epsilon {
				t.Errorf("CosineSimilarity() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestDotProduct(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float64
		wantErr  bool
	}{
		{
			name:     "simple dot product",
			a:        []float32{1, 2, 3},
			b:        []float32{4, 5, 6},
			expected: 32.0, // 1*4 + 2*5 + 3*6 = 32
			wantErr:  false,
		},
		{
			name:     "orthogonal vectors",
			a:        []float32{1, 0},
			b:        []float32{0, 1},
			expected: 0.0,
			wantErr:  false,
		},
		{
			name:     "dimension mismatch",
			a:        []float32{1, 2},
			b:        []float32{1, 2, 3},
			expected: 0,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := DotProduct(tt.a, tt.b)
			if (err != nil) != tt.wantErr {
				t.Errorf("DotProduct() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && math.Abs(result-tt.expected) > epsilon {
				t.Errorf("DotProduct() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestNormalizeVector(t *testing.T) {
	tests := []struct {
		name     string
		v        []float32
		expected []float32
	}{
		{
			name:     "simple vector",
			v:        []float32{3, 4},
			expected: []float32{0.6, 0.8}, // norm = 5, so 3/5 = 0.6, 4/5 = 0.8
		},
		{
			name:     "already normalized",
			v:        []float32{1, 0, 0},
			expected: []float32{1, 0, 0},
		},
		{
			name:     "zero vector",
			v:        []float32{0, 0, 0},
			expected: []float32{0, 0, 0}, // returns original
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := NormalizeVector(tt.v)
			if len(result) != len(tt.expected) {
				t.Errorf("NormalizeVector() length = %d, want %d", len(result), len(tt.expected))
				return
			}
			for i := range result {
				if math.Abs(float64(result[i])-float64(tt.expected[i])) > epsilon {
					t.Errorf("NormalizeVector()[%d] = %v, want %v", i, result[i], tt.expected[i])
				}
			}

			// Verify unit length (unless zero vector)
			if tt.v[0] != 0 || len(tt.v) == 1 {
				var norm float64
				for _, val := range result {
					norm += float64(val) * float64(val)
				}
				norm = math.Sqrt(norm)
				if tt.v[0] != 0 && math.Abs(norm-1.0) > epsilon {
					t.Errorf("NormalizeVector() norm = %v, want 1.0", norm)
				}
			}
		})
	}
}

func TestEuclideanDistance(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float64
		wantErr  bool
	}{
		{
			name:     "identical vectors",
			a:        []float32{1, 2, 3},
			b:        []float32{1, 2, 3},
			expected: 0.0,
			wantErr:  false,
		},
		{
			name:     "unit distance",
			a:        []float32{0, 0},
			b:        []float32{1, 0},
			expected: 1.0,
			wantErr:  false,
		},
		{
			name:     "3-4-5 triangle",
			a:        []float32{0, 0},
			b:        []float32{3, 4},
			expected: 5.0,
			wantErr:  false,
		},
		{
			name:     "dimension mismatch",
			a:        []float32{1, 2},
			b:        []float32{1, 2, 3},
			expected: 0,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := EuclideanDistance(tt.a, tt.b)
			if (err != nil) != tt.wantErr {
				t.Errorf("EuclideanDistance() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && math.Abs(result-tt.expected) > epsilon {
				t.Errorf("EuclideanDistance() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestManhattanDistance(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float64
		wantErr  bool
	}{
		{
			name:     "identical vectors",
			a:        []float32{1, 2, 3},
			b:        []float32{1, 2, 3},
			expected: 0.0,
			wantErr:  false,
		},
		{
			name:     "unit distance",
			a:        []float32{0, 0},
			b:        []float32{1, 0},
			expected: 1.0,
			wantErr:  false,
		},
		{
			name:     "L1 norm",
			a:        []float32{0, 0},
			b:        []float32{3, 4},
			expected: 7.0, // |3-0| + |4-0| = 7
			wantErr:  false,
		},
		{
			name:     "dimension mismatch",
			a:        []float32{1, 2},
			b:        []float32{1, 2, 3},
			expected: 0,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ManhattanDistance(tt.a, tt.b)
			if (err != nil) != tt.wantErr {
				t.Errorf("ManhattanDistance() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && math.Abs(result-tt.expected) > epsilon {
				t.Errorf("ManhattanDistance() = %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestBatchCosineSimilarity(t *testing.T) {
	tests := []struct {
		name     string
		query    []float32
		docs     [][]float32
		expected []float64
		wantErr  bool
	}{
		{
			name:  "single doc - identical",
			query: []float32{1, 2, 3},
			docs: [][]float32{
				{1, 2, 3},
			},
			expected: []float64{1.0},
			wantErr:  false,
		},
		{
			name:  "multiple docs",
			query: []float32{1, 0, 0},
			docs: [][]float32{
				{1, 0, 0},  // identical = 1.0
				{0, 1, 0},  // orthogonal = 0.0
				{-1, 0, 0}, // opposite = -1.0
			},
			expected: []float64{1.0, 0.0, -1.0},
			wantErr:  false,
		},
		{
			name:     "no documents",
			query:    []float32{1, 2, 3},
			docs:     [][]float32{},
			expected: nil,
			wantErr:  true,
		},
		{
			name:  "dimension mismatch",
			query: []float32{1, 2},
			docs: [][]float32{
				{1, 2, 3},
			},
			expected: nil,
			wantErr:  true,
		},
		{
			name:  "zero-norm query",
			query: []float32{0, 0, 0},
			docs: [][]float32{
				{1, 2, 3},
			},
			expected: nil,
			wantErr:  true,
		},
		{
			name:  "zero-norm document",
			query: []float32{1, 2, 3},
			docs: [][]float32{
				{0, 0, 0},
			},
			expected: []float64{0.0},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := BatchCosineSimilarity(tt.query, tt.docs)
			if (err != nil) != tt.wantErr {
				t.Errorf("BatchCosineSimilarity() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if tt.wantErr {
				return
			}
			if len(result) != len(tt.expected) {
				t.Errorf("BatchCosineSimilarity() length = %d, want %d", len(result), len(tt.expected))
				return
			}
			for i := range result {
				if math.Abs(result[i]-tt.expected[i]) > epsilon {
					t.Errorf("BatchCosineSimilarity()[%d] = %v, want %v", i, result[i], tt.expected[i])
				}
			}
		})
	}
}

func TestWeightedSum(t *testing.T) {
	tests := []struct {
		name     string
		scores   []float64
		weights  []float64
		expected float64
		wantErr  bool
	}{
		{
			name:     "equal weights",
			scores:   []float64{0.8, 0.6},
			weights:  []float64{0.5, 0.5},
			expected: 0.7, // (0.8*0.5 + 0.6*0.5) = 0.7
			wantErr:  false,
		},
		{
			name:     "text-heavy hybrid ranking",
			scores:   []float64{0.9, 0.5}, // text_sim, latent_sim
			weights:  []float64{0.6, 0.4}, // research-backed ratio
			expected: 0.74,                // (0.9*0.6 + 0.5*0.4) = 0.74
			wantErr:  false,
		},
		{
			name:     "length mismatch",
			scores:   []float64{0.8, 0.6},
			weights:  []float64{0.5},
			expected: 0,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := WeightedSum(tt.scores, tt.weights)
			if (err != nil) != tt.wantErr {
				t.Errorf("WeightedSum() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && math.Abs(result-tt.expected) > epsilon {
				t.Errorf("WeightedSum() = %v, want %v", result, tt.expected)
			}
		})
	}
}

// Benchmark tests for performance-critical operations

func BenchmarkCosineSimilarity(b *testing.B) {
	// Typical embedding dimension (768 for BERT-base, 384 for MiniLM)
	a := make([]float32, 384)
	vecB := make([]float32, 384)
	for i := range a {
		a[i] = float32(i % 10)
		vecB[i] = float32((i + 1) % 10)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = CosineSimilarity(a, vecB)
	}
}

func BenchmarkBatchCosineSimilarity(b *testing.B) {
	query := make([]float32, 384)
	docs := make([][]float32, 100) // 100 documents
	for i := range query {
		query[i] = float32(i % 10)
	}
	for i := range docs {
		docs[i] = make([]float32, 384)
		for j := range docs[i] {
			docs[i][j] = float32((j + i) % 10)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = BatchCosineSimilarity(query, docs)
	}
}

func BenchmarkNormalizeVector(b *testing.B) {
	v := make([]float32, 384)
	for i := range v {
		v[i] = float32(i % 10)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = NormalizeVector(v)
	}
}
