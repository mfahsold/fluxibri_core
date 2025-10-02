// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package simd

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
)

func TestEuclideanDistance(t *testing.T) {
	testCases := []struct {
		name string
		a    []float32
		b    []float32
		want float32
	}{
		{
			name: "identical vectors",
			a:    []float32{1, 2, 3},
			b:    []float32{1, 2, 3},
			want: 0,
		},
		{
			name: "orthogonal vectors",
			a:    []float32{1, 0, 0},
			b:    []float32{0, 1, 0},
			want: 2, // squared distance: (1-0)^2 + (0-1)^2 = 2
		},
		{
			name: "simple distance",
			a:    []float32{1, 2},
			b:    []float32{4, 6},
			want: 25, // (1-4)^2 + (2-6)^2 = 9 + 16 = 25
		},
		{
			name: "high dimensional",
			a:    make([]float32, 256),
			b:    make([]float32, 256),
			want: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := EuclideanDistance(tc.a, tc.b)
			if math.Abs(float64(got-tc.want)) > 1e-5 {
				t.Errorf("EuclideanDistance() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBatchEuclideanDistance(t *testing.T) {
	query := []float32{1, 2, 3}
	corpus := [][]float32{
		{1, 2, 3}, // distance: 0
		{2, 3, 4}, // distance: (1-2)^2 + (2-3)^2 + (3-4)^2 = 3
		{4, 5, 6}, // distance: (1-4)^2 + (2-5)^2 + (3-6)^2 = 27
	}

	distances := BatchEuclideanDistance(query, corpus)

	expected := []float32{0, 3, 27}
	for i, dist := range distances {
		if math.Abs(float64(dist-expected[i])) > 1e-5 {
			t.Errorf("BatchEuclideanDistance()[%d] = %v, want %v", i, dist, expected[i])
		}
	}
}

func TestCosineDistance(t *testing.T) {
	testCases := []struct {
		name string
		a    []float32
		b    []float32
		want float32
	}{
		{
			name: "identical vectors",
			a:    []float32{1, 2, 3},
			b:    []float32{1, 2, 3},
			want: 0, // cosine distance = 1 - cosine_similarity(1) = 0
		},
		{
			name: "orthogonal vectors",
			a:    []float32{1, 0, 0},
			b:    []float32{0, 1, 0},
			want: 1, // cosine distance = 1 - cosine_similarity(0) = 1
		},
		{
			name: "opposite vectors",
			a:    []float32{1, 0, 0},
			b:    []float32{-1, 0, 0},
			want: 2, // cosine distance = 1 - cosine_similarity(-1) = 2
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := CosineDistance(tc.a, tc.b)
			if math.Abs(float64(got-tc.want)) > 1e-5 {
				t.Errorf("CosineDistance() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDotProduct(t *testing.T) {
	testCases := []struct {
		name string
		a    []float32
		b    []float32
		want float32
	}{
		{
			name: "simple dot product",
			a:    []float32{1, 2, 3},
			b:    []float32{4, 5, 6},
			want: 32, // 1*4 + 2*5 + 3*6 = 32
		},
		{
			name: "orthogonal vectors",
			a:    []float32{1, 0, 0},
			b:    []float32{0, 1, 0},
			want: 0,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := DotProduct(tc.a, tc.b)
			if math.Abs(float64(got-tc.want)) > 1e-5 {
				t.Errorf("DotProduct() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDetectedBackend(t *testing.T) {
	backend := DetectedBackend()
	t.Logf("Detected SIMD backend: %s", backend)

	validBackends := map[string]bool{
		"avx512":  true,
		"avx2":    true,
		"neon":    true,
		"generic": true,
	}

	if !validBackends[backend] {
		t.Errorf("Unknown backend: %s", backend)
	}
}

func TestIsSIMD(t *testing.T) {
	isSIMD := IsSIMD()
	backend := DetectedBackend()
	t.Logf("IsSIMD: %v (backend: %s)", isSIMD, backend)

	if backend == "generic" && isSIMD {
		t.Error("Generic backend should return IsSIMD() = false")
	}
	if backend != "generic" && !isSIMD {
		t.Errorf("SIMD backend %s should return IsSIMD() = true", backend)
	}
}

// Benchmark different implementations
func BenchmarkEuclideanDistance(b *testing.B) {
	dims := []int{128, 256, 512, 768, 1536}

	for _, d := range dims {
		a := make([]float32, d)
		vecB := make([]float32, d)
		for i := range a {
			a[i] = rand.Float32()
			vecB[i] = rand.Float32()
		}

		b.Run(fmt.Sprintf("D=%d", d), func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = EuclideanDistance(a, vecB)
			}
		})
	}
}

func BenchmarkEuclideanDistanceGeneric(b *testing.B) {
	dims := []int{128, 256, 512, 768, 1536}

	for _, d := range dims {
		a := make([]float32, d)
		vecB := make([]float32, d)
		for i := range a {
			a[i] = rand.Float32()
			vecB[i] = rand.Float32()
		}

		b.Run(fmt.Sprintf("D=%d", d), func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = euclideanGeneric(a, vecB)
			}
		})
	}
}

func BenchmarkBatchEuclideanDistance(b *testing.B) {
	testCases := []struct {
		dims    int
		numVecs int
	}{
		{128, 100},
		{256, 100},
		{512, 100},
		{768, 1000},
		{1536, 1000},
	}

	for _, tc := range testCases {
		query := make([]float32, tc.dims)
		corpus := make([][]float32, tc.numVecs)
		for i := range corpus {
			corpus[i] = make([]float32, tc.dims)
			for j := range corpus[i] {
				corpus[i][j] = rand.Float32()
			}
		}
		for i := range query {
			query[i] = rand.Float32()
		}

		b.Run(fmt.Sprintf("D=%d_N=%d", tc.dims, tc.numVecs), func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = BatchEuclideanDistance(query, corpus)
			}
		})
	}
}

func BenchmarkCosineDistance(b *testing.B) {
	dims := []int{128, 256, 512, 768, 1536}

	for _, d := range dims {
		a := make([]float32, d)
		vecB := make([]float32, d)
		for i := range a {
			a[i] = rand.Float32()
			vecB[i] = rand.Float32()
		}

		b.Run(fmt.Sprintf("D=%d", d), func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = CosineDistance(a, vecB)
			}
		})
	}
}
