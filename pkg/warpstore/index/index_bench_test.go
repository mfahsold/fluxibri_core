package index

import (
	"fmt"
	"math/rand"
	"testing"
)

func makeLearnedIndexDataset(size int) ([]float32, []int) {
	values := make([]float32, size)
	ids := make([]int, size)
	for i := range values {
		values[i] = float32(rand.NormFloat64()*50 + float64(i)/2.0)
		ids[i] = i
	}
	return values, ids
}

func makeQuantisedIndexDataset(size int) ([]float32, []int) {
	values := make([]float32, size)
	ids := make([]int, size)
	step := 1.0 / float64(size)
	for i := range values {
		values[i] = float32(float64(i)*step + rand.NormFloat64()*0.01)
		ids[i] = i
	}
	return values, ids
}

func BenchmarkLearnedYIndexAdaptive(b *testing.B) {
	const (
		dataSize = 200000
		k        = 32
	)
	yValues, ids := makeLearnedIndexDataset(dataSize)
	idx := buildLearnedYIndex(yValues, ids, defaultLearnedMaxError, defaultLearnedSearchWindow, "", true)
	targets := make([]float32, 2048)
	for i := range targets {
		targets[i] = float32(rand.NormFloat64()*100 + 200)
	}

	windows := []int{512, 1024, 2048, 4096, 8192}
	for _, window := range windows {
		b.Run(fmt.Sprintf("window_%d", window), func(b *testing.B) {
			var totalCandidates int
			for i := 0; i < b.N; i++ {
				target := targets[i%len(targets)]
				res := idx.searchWithWindow(target, k, window)
				totalCandidates += len(res)
			}
			b.ReportMetric(float64(totalCandidates)/float64(b.N), "avg_results")
		})
	}
}

func BenchmarkQuantisedYIndexAdaptive(b *testing.B) {
	const (
		dataSize = 200000
		k        = 32
		nlist    = 256
		nprobe   = 32
	)
	yValues, ids := makeQuantisedIndexDataset(dataSize)
	idx := buildQuantisedYIndex(yValues, ids, &Config{
		Mode:                  "quantised",
		NList:                 nlist,
		NProbe:                nprobe,
		HeavyClusterThreshold: 0.05,
		HeavyClusterTop:       3,
	})
	if idx == nil {
		b.Fatal("failed to build quantised index")
	}
	targets := make([]float32, 2048)
	for i := range targets {
		targets[i] = float32(rand.Float64())
	}

	probes := []int{8, 16, 32, 48, 64}
	for _, probe := range probes {
		b.Run(fmt.Sprintf("probe_%d", probe), func(b *testing.B) {
			opts := SearchOptions{NProbe: probe}
			var total int
			for i := 0; i < b.N; i++ {
				target := targets[i%len(targets)]
				res := idx.SearchWithOptions(target, k, opts)
				total += len(res)
			}
			b.ReportMetric(float64(total)/float64(b.N), "avg_results")
		})
	}
}
