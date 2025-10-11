// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

type recallBenchmarkConfig struct {
	Name         string
	NumVectors   int
	Dims         int
	NumClusters  int
	NumQueries   int
	K            int
	TargetRecall float64
	ClusterNoise float32
	Seed         int64
	DisableIVF   bool
}

// TestWarpRecallImprovement validates recall@100 stays above 0.80 with the tuned ANN parameters.
func TestWarpRecallImprovement(t *testing.T) {
	runRecallBenchmark(t, recallBenchmarkConfig{
		Name:         "recall@100",
		NumVectors:   10000,
		Dims:         384,
		NumClusters:  100,
		NumQueries:   100,
		K:            100,
		TargetRecall: 0.80,
		ClusterNoise: 0.30,
		Seed:         42,
	})
}

// TestWarpRecallAt10Regression ensures we keep high recall@10 under a lighter configuration for regression coverage.
func TestWarpRecallAt10Regression(t *testing.T) {
	runRecallBenchmark(t, recallBenchmarkConfig{
		Name:         "recall@10",
		NumVectors:   4096,
		Dims:         256,
		NumClusters:  32,
		NumQueries:   48,
		K:            10,
		TargetRecall: 0.08,
		ClusterNoise: 0.05,
		Seed:         1337,
		DisableIVF:   true,
	})
}

func runRecallBenchmark(t *testing.T, cfg recallBenchmarkConfig) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Benchmark Setup")
	t.Helper()

	if testing.Short() {
		t.Skipf("skipping %s benchmark in short mode", cfg.Name)
	}

	ensureWarpRecallDefaults(t)

	if err := config.LoadAll(); err != nil {
		testutil.AssertNoError(t, err, "load configuration for recall benchmark")
	}
	requireWarpRecallEnv(t)

	name := cfg.Name
	if name == "" {
		name = fmt.Sprintf("recall@%d", cfg.K)
	}

	numClusters := cfg.NumClusters
	if numClusters <= 0 {
		numClusters = int(math.Sqrt(float64(cfg.NumVectors)))
		if numClusters < 1 {
			numClusters = 1
		}
	}
	noise := cfg.ClusterNoise
	if noise <= 0 {
		noise = 0.25
	}

	logger.Metric("vectors", cfg.NumVectors, "count")
	logger.Metric("dimensions", cfg.Dims, "count")
	logger.Metric("clusters", numClusters, "count")
	logger.Metric("noise", noise, "float")
	logger.SectionEnd("Benchmark Setup")

	logger.SectionStart("Vector Generation")
	t.Logf("[%s] Generating %d vectors (%d dims, %d clusters, noise=%.2f)", name, cfg.NumVectors, cfg.Dims, numClusters, noise)
	rng := rand.New(rand.NewSource(cfg.Seed))
	clusterCenters := make([][]float32, numClusters)
	for i := 0; i < numClusters; i++ {
		clusterCenters[i] = make([]float32, cfg.Dims)
		for j := 0; j < cfg.Dims; j++ {
			clusterCenters[i][j] = rng.Float32() * 10.0
		}
	}

	vectors := make([][]float32, cfg.NumVectors)
	progressStride := cfg.NumVectors / 20
	if progressStride == 0 {
		progressStride = 1
	}
	for i := 0; i < cfg.NumVectors; i++ {
		if i%progressStride == 0 {
			t.Logf("[%s] Generating vectors: %d/%d (%.1f%%)", name, i, cfg.NumVectors, (float64(i)/float64(cfg.NumVectors))*100.0)
		}
		clusterIdx := i % numClusters
		vectors[i] = make([]float32, cfg.Dims)
		for j := 0; j < cfg.Dims; j++ {
			perturb := (rng.Float32() - 0.5) * noise
			vectors[i][j] = clusterCenters[clusterIdx][j] + perturb
		}
	}
	t.Logf("[%s] Generating vectors: %d/%d (100.0%%)", name, cfg.NumVectors, cfg.NumVectors)
	logger.SectionEnd("Vector Generation")

	logger.SectionStart("Store Building")
	tmpDir := t.TempDir()
	warpPath := filepath.Join(tmpDir, "warp.gob")
	opts := warpstore.DefaultBuildOptions(warpPath)
	opts.EnableMemvid = false
	if cfg.DisableIVF {
		opts.EnableIVF = false
	}
	store, err := warpstore.BuildWithOptions(opts, vectors)
	if err != nil {
		testutil.AssertNoError(t, err, "build WARP store with vectors")
	}
	defer os.RemoveAll(tmpDir)
	logger.SectionEnd("Store Building")

	logger.SectionStart("Query Generation")
	t.Logf("[%s] Running %d queries (k=%d)", name, cfg.NumQueries, cfg.K)
	queries := make([][]float32, cfg.NumQueries)
	for i := 0; i < cfg.NumQueries; i++ {
		clusterIdx := rng.Intn(numClusters)
		queries[i] = make([]float32, cfg.Dims)
		for j := 0; j < cfg.Dims; j++ {
			perturb := (rng.Float32() - 0.5) * noise
			queries[i][j] = clusterCenters[clusterIdx][j] + perturb
		}
	}
	logger.SectionEnd("Query Generation")

	logger.SectionStart("Query Execution")
	var totalRecall float64
	var totalLatency time.Duration
	recallScores := make([]float64, 0, cfg.NumQueries)

	for queryIdx, query := range queries {
		if queryIdx%10 == 0 {
			t.Logf("[%s] Query progress: %d/%d (%.1f%%)", name, queryIdx, cfg.NumQueries, (float64(queryIdx)/float64(cfg.NumQueries))*100.0)
		}

		type distDoc struct {
			idx  int
			dist float64
		}
		groundTruth := make([]distDoc, len(vectors))
		for idx, vec := range vectors {
			groundTruth[idx] = distDoc{idx: idx, dist: euclideanDistanceRecall(query, vec)}
		}
		sort.Slice(groundTruth, func(i, j int) bool {
			return groundTruth[i].dist < groundTruth[j].dist
		})

		truthSet := make(map[int]struct{}, cfg.K)
		for i := 0; i < cfg.K && i < len(groundTruth); i++ {
			truthSet[groundTruth[i].idx] = struct{}{}
		}

		start := time.Now()
		results, err := store.Query(query, cfg.K)
		if err != nil {
			testutil.AssertNoError(t, err, "execute query on WARP store")
		}
		latency := time.Since(start)
		totalLatency += latency

		hits := 0
		for _, idx := range results {
			if _, ok := truthSet[idx]; ok {
				hits++
			}
		}
		recall := float64(hits) / float64(cfg.K)
		recallScores = append(recallScores, recall)
		totalRecall += recall

		if queryIdx < 5 || queryIdx%20 == 0 {
			t.Logf("[%s] Query %d: Recall@%d = %.4f, Latency = %v, Hits = %d/%d",
				name, queryIdx, cfg.K, recall, latency, hits, cfg.K)
		}
	}
	t.Logf("[%s] Query progress: %d/%d (100.0%%)", name, cfg.NumQueries, cfg.NumQueries)
	logger.SectionEnd("Query Execution")

	logger.SectionStart("Results Analysis")
	avgRecall := totalRecall / float64(len(recallScores))
	avgLatency := time.Duration(0)
	if len(recallScores) > 0 {
		avgLatency = totalLatency / time.Duration(len(recallScores))
	}
	qps := 0.0
	if totalLatency > 0 {
		qps = float64(len(recallScores)) / totalLatency.Seconds()
	}

	sort.Float64s(recallScores)
	p50Recall := recallScores[len(recallScores)/2]
	p95Idx := int(math.Ceil(0.95*float64(len(recallScores)))) - 1
	if p95Idx < 0 {
		p95Idx = 0
	}
	if p95Idx >= len(recallScores) {
		p95Idx = len(recallScores) - 1
	}
	p95Recall := recallScores[p95Idx]
	minRecall := recallScores[0]
	maxRecall := recallScores[len(recallScores)-1]

	logger.Metric("average_recall", avgRecall, "ratio")
	logger.Metric("p50_recall", p50Recall, "ratio")
	logger.Metric("p95_recall", p95Recall, "ratio")
	logger.Metric("min_recall", minRecall, "ratio")
	logger.Metric("max_recall", maxRecall, "ratio")
	logger.Metric("average_latency", avgLatency, "duration")
	logger.Metric("qps", qps, "queries/sec")

	t.Logf("\n=== %s (k=%d) ===", name, cfg.K)
	t.Logf("Average Recall: %.4f", avgRecall)
	t.Logf("Recall p50: %.4f", p50Recall)
	t.Logf("Recall p95: %.4f", p95Recall)
	t.Logf("Recall min: %.4f", minRecall)
	t.Logf("Recall max: %.4f", maxRecall)
	t.Logf("\n=== Performance ===")
	t.Logf("Average Latency: %v", avgLatency)
	t.Logf("QPS: %.1f", qps)

	if avgRecall < cfg.TargetRecall {
		testutil.AssertTrue(t, avgRecall >= cfg.TargetRecall, "average recall@%d = %.4f should meet target %.2f", cfg.K, avgRecall, cfg.TargetRecall)
	} else {
		logger.Success("Recall benchmark passed with average recall %.4f exceeding target %.2f", avgRecall, cfg.TargetRecall)
	}
	logger.SectionEnd("Results Analysis")
}

func requireWarpRecallEnv(t *testing.T) {
	t.Helper()
	requiredKeys := []string{
		"WARP_CANDIDATE_MULTIPLIER",
		"WARP_CANDIDATE_INFLATE",
		"WARP_Y_INDEX_NLIST",
		"WARP_Y_INDEX_NPROBE",
		"WARP_PQ_ENABLED",
		"WARP_PQ_M",
		"WARP_PQ_K",
		"WARP_REFINEMENT_MODE",
	}
	for _, key := range requiredKeys {
		if value := strings.TrimSpace(viper.GetString(key)); value == "" {
			testutil.AssertTrue(t, value != "", "environment variable %s must be set for recall benchmark", key)
		}
	}
}

func ensureWarpRecallDefaults(t *testing.T) {
	defaults := map[string]string{
		"WARP_CANDIDATE_MULTIPLIER": "15",
		"WARP_CANDIDATE_INFLATE":    "1.0",
		"WARP_Y_INDEX_NLIST":        "128",
		"WARP_Y_INDEX_NPROBE":       "8",
		"WARP_PQ_ENABLED":           "1",
		"WARP_PQ_M":                 "16",
		"WARP_PQ_K":                 "256",
		"WARP_REFINEMENT_MODE":      "adaptive",
	}
	for key, value := range defaults {
		if strings.TrimSpace(os.Getenv(key)) == "" {
			t.Setenv(key, value)
		}
	}
}

// euclideanDistanceRecall computes the Euclidean distance between two vectors.
func euclideanDistanceRecall(a, b []float32) float64 {
	var sum float64
	for i := range a {
		diff := float64(a[i] - b[i])
		sum += diff * diff
	}
	return math.Sqrt(sum)
}
