// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/spf13/viper"
	"strings"
)

// TestWarpRecallImprovement tests the recall@100 improvements after parameter tuning.
// This test validates that the following optimizations improve recall from ~0.27 to >0.80:
// 1. WARP_CANDIDATE_INFLATE: 3 → 16
// 2. WARP_CANDIDATE_MULTIPLIER: 5 → 25
// 3. WARP_Y_INDEX_NLIST: √N → 400 (for 10k vectors)
// 4. WARP_Y_INDEX_NPROBE: NLIST/8 → 400
func TestWarpRecallImprovement(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping recall test in short mode")
	}

	if err := config.LoadAll(); err != nil {
		t.Fatalf("config.LoadAll failed: %v", err)
	}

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
			t.Fatalf("environment variable %s must be set for recall benchmark", key)
		}
	}

	// Test configuration
	const (
		numVectors = 10000 // 10k vectors for realistic test
		dims       = 384   // 384D like embedding models
		numQueries = 100   // Average over 100 queries
		k          = 100   // Recall@100
	)

	t.Logf("Generating %d vectors with %d dimensions", numVectors, dims)

	// Generate clustered vectors (not pure random) to have realistic nearest neighbors.
	const clusterNoise = 0.3 // Lower noise for tighter clusters → higher ANN recall headroom
	// Create 100 cluster centers, then generate 100 vectors per cluster with noise
	rand.Seed(42) // Fixed seed for reproducibility
	numClusters := 100
	vectors := make([][]float32, numVectors)
	clusterCenters := make([][]float32, numClusters)

	// Generate cluster centers
	for i := 0; i < numClusters; i++ {
		clusterCenters[i] = make([]float32, dims)
		for j := 0; j < dims; j++ {
			clusterCenters[i][j] = rand.Float32() * 10.0 // Scale for better separation
		}
	}

	// Generate vectors around cluster centers
	vectorsPerCluster := numVectors / numClusters
	const progressStride = 500
	for i := 0; i < numVectors; i++ {
		if i%progressStride == 0 {
			t.Logf("Generating vectors: %d/%d (%.1f%%)", i, numVectors, (float64(i)/float64(numVectors))*100.0)
		}
		clusterIdx := i / vectorsPerCluster
		if clusterIdx >= numClusters {
			clusterIdx = numClusters - 1
		}

		vectors[i] = make([]float32, dims)
		for j := 0; j < dims; j++ {
			// Add moderate Gaussian noise around cluster center
			noise := (rand.Float32() - 0.5) * clusterNoise
			vectors[i][j] = clusterCenters[clusterIdx][j] + noise
		}
	}
	t.Logf("Generating vectors: %d/%d (100.0%%)", numVectors, numVectors)
	t.Logf("Building Warp-Core index...")
	tmpDir := t.TempDir()
	warpPath := filepath.Join(tmpDir, "warp.gob")

	// Build store with optimized parameters (set via env vars in .env.local)
	opts := warpstore.DefaultBuildOptions(warpPath)
	opts.EnableMemvid = false // Disable for simpler test
	store, err := warpstore.BuildWithOptions(opts, vectors)
	if err != nil {
		t.Fatalf("Failed to build store: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	t.Logf("Index built. Running %d queries...", numQueries)

	// Generate test queries from the same cluster centers (with different noise)
	queries := make([][]float32, numQueries)
	for i := 0; i < numQueries; i++ {
		// Pick a random cluster
		clusterIdx := rand.Intn(numClusters)
		queries[i] = make([]float32, dims)
		for j := 0; j < dims; j++ {
			// Add moderate Gaussian noise around cluster center
			noise := (rand.Float32() - 0.5) * clusterNoise
			queries[i][j] = clusterCenters[clusterIdx][j] + noise
		}
	}

	// Track metrics
	var totalRecall float64
	var totalLatency time.Duration
	recallScores := make([]float64, 0, numQueries)

	// For each query
	for queryIdx, query := range queries {
		if queryIdx%10 == 0 {
			t.Logf("Query progress: %d/%d (%.1f%%)", queryIdx, numQueries, (float64(queryIdx)/float64(numQueries))*100.0)
		}
		// Compute ground truth (brute force)
		type distDoc struct {
			idx  int
			dist float64
		}
		groundTruth := make([]distDoc, numVectors)

		for i, vec := range vectors {
			dist := euclideanDistanceRecall(query, vec)
			groundTruth[i] = distDoc{idx: i, dist: dist}
		}

		// Sort by distance (ascending)
		sort.Slice(groundTruth, func(i, j int) bool {
			return groundTruth[i].dist < groundTruth[j].dist
		})

		// Get top k ground truth indices
		truthSet := make(map[int]bool)
		for i := 0; i < k && i < len(groundTruth); i++ {
			truthSet[groundTruth[i].idx] = true
		}

		// Query Warp-Core store
		start := time.Now()
		results, err := store.Query(query, k)
		if err != nil {
			t.Fatalf("Query failed: %v", err)
		}
		latency := time.Since(start)
		totalLatency += latency

		// Calculate recall
		hits := 0
		for _, idx := range results {
			if truthSet[idx] {
				hits++
			}
		}

		recall := float64(hits) / float64(k)
		recallScores = append(recallScores, recall)
		totalRecall += recall

		if queryIdx < 5 || queryIdx%20 == 0 {
			t.Logf("Query %d: Recall@%d = %.4f, Latency = %v, Hits = %d/%d",
				queryIdx, k, recall, latency, hits, k)
		}
	}
	t.Logf("Query progress: %d/%d (100.0%%)", numQueries, numQueries)

	// Calculate statistics
	avgRecall := totalRecall / float64(numQueries)
	avgLatency := totalLatency / time.Duration(numQueries)
	qps := float64(numQueries) / totalLatency.Seconds()

	// Calculate recall distribution
	sort.Float64s(recallScores)
	p50Recall := recallScores[len(recallScores)/2]
	p95Recall := recallScores[95*len(recallScores)/100]
	minRecall := recallScores[0]
	maxRecall := recallScores[len(recallScores)-1]

	// Report results
	t.Logf("\n=== Recall@%d Results ===", k)
	t.Logf("Average Recall: %.4f", avgRecall)
	t.Logf("Recall p50: %.4f", p50Recall)
	t.Logf("Recall p95: %.4f", p95Recall)
	t.Logf("Recall min: %.4f", minRecall)
	t.Logf("Recall max: %.4f", maxRecall)
	t.Logf("\n=== Performance ===")
	t.Logf("Average Latency: %v", avgLatency)
	t.Logf("QPS: %.1f", qps)

	// Validate target
	const targetRecall = 0.80
	if avgRecall < targetRecall {
		t.Errorf("FAIL: Average recall@%d = %.4f is below target %.2f", k, avgRecall, targetRecall)
		t.Logf("This indicates that parameter tuning was insufficient.")
		t.Logf("Consider further increasing:")
		t.Logf("  - WARP_Y_INDEX_NPROBE (search more clusters)")
		t.Logf("  - WARP_CANDIDATE_MULTIPLIER (get more IVF candidates)")
	} else {
		t.Logf("SUCCESS: Recall@%d = %.4f exceeds target %.2f", k, avgRecall, targetRecall)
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
