package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

type BenchmarkQuery struct {
	Vector   []float32 `json:"vector"`
	Expected []int     `json:"expected"`
	Label    string    `json:"label"`
}

func main() {
	storePath := flag.String("store", "", "path to warpstore metadata (gob)")
	queriesPath := flag.String("queries", "", "path to benchmark queries (json)")
	topK := flag.Int("top_k", 5, "number of results to retrieve")
	refine := flag.Bool("refine", true, "enable GPU/CPU refinement stage")
	flag.Parse()

	if *storePath == "" || *queriesPath == "" {
		log.Fatalf("store and queries paths are required")
	}

	store, err := warpstore.Load(*storePath)
	if err != nil {
		log.Fatalf("load warpstore: %v", err)
	}

	queries, err := loadQueries(*queriesPath)
	if err != nil {
		log.Fatalf("load queries: %v", err)
	}

	latencies := make([]time.Duration, 0, len(queries))
	recalls := make([]float64, 0, len(queries))
	energyTotals := make([]float64, 0, len(queries))
	tokensTotals := make([]float64, 0, len(queries))

	for i, q := range queries {
		if len(q.Vector) == 0 {
			log.Printf("query %d missing vector, skipping", i)
			continue
		}
		start := time.Now()
		ids, err := store.Query(q.Vector, *topK)
		if err != nil {
			log.Printf("query %d: primary search failed: %v", i, err)
			continue
		}
		refineUsed := false
		gpuUsed := false
		candidates := ids
		if *refine {
			out, usedGPU, gpuErr := store.RefineGPU(q.Vector, candidates, *topK)
			if gpuErr != nil {
				outCPU, cpuErr := store.Refine(q.Vector, candidates, *topK)
				if cpuErr == nil && len(outCPU) > 0 {
					ids = outCPU
					refineUsed = true
				} else if cpuErr != nil {
					log.Printf("query %d: refine fallback failed: %v", i, cpuErr)
				}
			} else if len(out) > 0 {
				ids = out
				refineUsed = true
				gpuUsed = usedGPU
			}
		}
		latency := time.Since(start)
		latencies = append(latencies, latency)
		recall := computeRecall(q.Expected, ids)
		recalls = append(recalls, recall)
		energy := estimateEnergy(refineUsed, gpuUsed, len(candidates))
		energyTotals = append(energyTotals, energy)
		tokensTotals = append(tokensTotals, float64(len(ids)))
		log.Printf("[%d/%d] label=%q recall@%d=%.3f latency=%s energy=%.4fJ", i+1, len(queries), q.Label, *topK, recall, latency, energy)
	}

	if len(recalls) == 0 {
		log.Println("no successful queries recorded")
		os.Exit(1)
	}

	avgRecall := mean(recalls)
	avgLatency := meanDuration(latencies)
	p95Latency := percentile(latencies, 0.95)
	totalEnergy := sum(energyTotals)
	totalTokens := sum(tokensTotals)
	tokensPerJoule := 0.0
	if totalEnergy > 0 {
		tokensPerJoule = totalTokens / totalEnergy
	}

	fmt.Println("--- warpbench summary ---")
	fmt.Printf("queries: %d\n", len(recalls))
	fmt.Printf("avg_recall@%d: %.4f\n", *topK, avgRecall)
	fmt.Printf("avg_latency: %s\n", avgLatency)
	fmt.Printf("p95_latency: %s\n", p95Latency)
	fmt.Printf("total_energy_joules: %.6f\n", totalEnergy)
	fmt.Printf("tokens_per_joule: %.3f\n", tokensPerJoule)
}

func loadQueries(path string) ([]BenchmarkQuery, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var queries []BenchmarkQuery
	if err := json.Unmarshal(data, &queries); err != nil {
		return nil, err
	}
	return queries, nil
}

func computeRecall(expected []int, ids []int) float64 {
	if len(expected) == 0 {
		return 1
	}
	expectedSet := make(map[int]struct{}, len(expected))
	for _, id := range expected {
		expectedSet[id] = struct{}{}
	}
	hits := 0
	for _, id := range ids {
		if _, ok := expectedSet[id]; ok {
			hits++
		}
	}
	return float64(hits) / float64(len(expected))
}

func estimateEnergy(refine, gpu bool, candidates int) float64 {
	base := 0.02 + float64(candidates)*0.0001
	if refine {
		base += 0.025 * float64(maxInt(1, candidates))
	}
	if gpu {
		base += 0.06 + float64(candidates)*0.0002
	}
	return base
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return sum(values) / float64(len(values))
}

func meanDuration(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	total := time.Duration(0)
	for _, v := range values {
		total += v
	}
	return total / time.Duration(len(values))
}

func percentile(values []time.Duration, p float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	rank := int(math.Ceil(p*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
}

func sum(values []float64) float64 {
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
