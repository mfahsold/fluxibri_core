//go:build graphbench

package tests

import (
	"math/rand"
	"testing"

	graph "github.com/mfahsold/fluxibri_core/pkg/warpstore/index/graph"
)

func BenchmarkGraphFrontendLinear(b *testing.B) {
	const (
		dims    = 16
		vectors = 2048
		k       = 20
	)
	data := make([][]float32, vectors)
	ids := make([]int, vectors)
	for i := range data {
		vec := make([]float32, dims)
		for d := 0; d < dims; d++ {
			vec[d] = rand.Float32()
		}
		data[i] = vec
		ids[i] = i
	}
	front, err := graph.NewFrontend(dims, graph.Options{Mode: "linear"})
	if err != nil {
		b.Fatalf("new frontend: %v", err)
	}
	if err := front.Build(data, ids); err != nil {
		b.Fatalf("build: %v", err)
	}
	query := make([]float32, dims)
	for d := 0; d < dims; d++ {
		query[d] = rand.Float32()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := front.Search(query, k); err != nil {
			b.Fatalf("search: %v", err)
		}
	}
}
