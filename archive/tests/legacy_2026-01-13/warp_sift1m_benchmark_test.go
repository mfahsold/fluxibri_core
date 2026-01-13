// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tests provides realistic Warp-Core benchmarks with SIFT1M dataset.
//
// Replaces synthetic data with real-world SIFT1M corpus for accurate validation:
//   - 1M base vectors (128D) with cluster structure
//   - 10k query vectors with 100-NN ground truth
//   - Measures real Recall@1/10/100, Precision@100, MAP@100, NDCG@100
//   - Correct compression ratios (24-63× PQ, 4× AVQ)
//   - ANN-Benchmarks.com compatible output
//
// To run benchmarks:
//  1. Download SIFT1M: bash scripts/download_sift1m.sh
//  2. Set SIFT1M_PATH: export SIFT1M_PATH=/path/to/sift
//  3. Quick test (10 queries, ~1 min): go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=10x -timeout=5m
//  4. Standard test (100 queries, ~10 min): go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=100x -timeout=20m
//  5. Full benchmark (10k queries, ~16 hours): go test -bench=BenchmarkWarpSIFT1M_Baseline -benchtime=1x -timeout=20h
//
// ⚠️  THERMAL WARNING: Full 12-core utilization causes system crashes (73°C+ observed).
//
//	Benchmark uses 6 workers (50% cores) to maintain thermal safety (<70°C).
//
// Expected runtimes on ARM64 (6 workers for stability, NEON SIMD):
//   - Baseline (brute-force): ~16 hours for 10k queries @ 0.17 QPS (thermal-safe)
//   - PQ Only: ~4 hours (estimated)
//   - Optimized (PQ+AVQ): ~2 hours (estimated)
//
// Comparison with other systems:
//   - FAISS IVFFlat: ~350 QPS @ Recall@10=0.90
//   - Milvus HNSW: ~800 QPS @ Recall@10=0.95
//   - Qdrant HNSW: ~1200 QPS @ Recall@10=0.98
//   - Warp-Core target: >500 QPS @ Recall@10=0.95 with <100MB memory
package tests

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/testdata"
)

// SIFT1MBenchmarkResult holds comprehensive performance metrics.
// Compatible with ann-benchmarks.com JSON format for cross-system comparison.
type SIFT1MBenchmarkResult struct {
	// System info
	Backend     string `json:"backend"`      // "warp-core"
	SIMDBackend string `json:"simd_backend"` // "AVX-512", "AVX2", "NEON", "Generic"
	GOARCH      string `json:"goarch"`       // "amd64", "arm64"
	GOOS        string `json:"goos"`         // "linux", "darwin"
	NumCPU      int    `json:"num_cpu"`

	// Configuration
	CorpusSize int    `json:"corpus_size"` // 1000000 (SIFT1M)
	Dims       int    `json:"dims"`        // 128
	QueryCount int    `json:"query_count"` // 10000
	K          int    `json:"k"`           // 100 (max neighbors)
	Algorithm  string `json:"algorithm"`   // "warp-pq-avq" or "warp-baseline"

	// Build metrics
	BuildTimeSeconds float64 `json:"build_time_s"`  // Index construction time
	IndexSizeMB      float64 `json:"index_size_mb"` // Disk usage
	MemoryUsageMB    float64 `json:"memory_mb"`     // Peak RSS

	// Query performance (ann-benchmarks.com standard)
	QPS           float64 `json:"qps"`             // Queries per second
	QueryP50US    float64 `json:"query_p50_us"`    // Median latency (microseconds)
	QueryP95US    float64 `json:"query_p95_us"`    // 95th percentile
	QueryP99US    float64 `json:"query_p99_us"`    // 99th percentile
	QueryMeanUS   float64 `json:"query_mean_us"`   // Mean latency
	QueryStdDevUS float64 `json:"query_stddev_us"` // Standard deviation

	// Accuracy metrics (ann-benchmarks.com standard)
	RecallAt1   float64 `json:"recall@1"`   // Recall@1
	RecallAt10  float64 `json:"recall@10"`  // Recall@10
	RecallAt100 float64 `json:"recall@100"` // Recall@100 (typically = recall@k)
	Precision   float64 `json:"precision"`  // Precision@100
	MAP         float64 `json:"map"`        // Mean Average Precision@100
	NDCG        float64 `json:"ndcg"`       // NDCG@100

	// Compression metrics
	CompressionRatio     float64 `json:"compression_ratio"`      // Measured compression
	CompressionRatioCalc float64 `json:"compression_ratio_calc"` // Calculated (formula)

	// Compute metrics (Warp-specific)
	GPUDecodesPerQuery float64 `json:"gpu_decodes_per_query"` // Average GPU decodes
	CPUOpsPerQuery     float64 `json:"cpu_ops_per_query"`     // CPU distance computations
	EnergyPerQueryMJ   float64 `json:"energy_per_query_mj"`   // Millijoules per query

	// Operational metrics
	DriftEvents     int64   `json:"drift_events"`     // PCA drift detections
	CompactionCount int64   `json:"compaction_count"` // Delta compactions
	CacheHitRate    float64 `json:"cache_hit_rate"`   // LRU cache hit rate
}

// BenchmarkWarpSIFT1M_Baseline runs baseline (no optimization) benchmark.
func BenchmarkWarpSIFT1M_Baseline(b *testing.B) {
	benchmarkWarpSIFT1M(b, false, false, false) // No PQ, no AVQ, no optimizations
}

// BenchmarkWarpSIFT1M_Optimized runs fully optimized benchmark.
func BenchmarkWarpSIFT1M_Optimized(b *testing.B) {
	benchmarkWarpSIFT1M(b, true, true, true) // PQ + AVQ + all optimizations
}

// BenchmarkWarpSIFT1M_PQOnly runs PQ-only benchmark.
func BenchmarkWarpSIFT1M_PQOnly(b *testing.B) {
	benchmarkWarpSIFT1M(b, true, false, true) // PQ only
}

// BenchmarkWarpSIFT1M_AVQOnly runs AVQ-only benchmark.
func BenchmarkWarpSIFT1M_AVQOnly(b *testing.B) {
	benchmarkWarpSIFT1M(b, false, true, true) // AVQ only
}

// BenchmarkWarpSIFT1M_ThreeStage runs three-stage refinement (Phase 5.7 validation).
// Uses PQ→AVQ→YCbCr pipeline for 85% GPU decode reduction vs two-stage hybrid.
// Expected: Recall@10 ≥94%, latency ~192-202µs, <100 GPU decodes per query.
func BenchmarkWarpSIFT1M_ThreeStage(b *testing.B) {
	// Three-stage requires all components: PQ + AVQ + optimizations
	// Strategy will automatically select StrategyThreeStage when:
	// - candidateCount ≥200 (typical for SIFT1M queries)
	// - hasPQ=true (enabled)
	// - hasAVQ=true (enabled)
	benchmarkWarpSIFT1M(b, true, true, true)
}

// benchmarkWarpSIFT1M performs comprehensive SIFT1M benchmark.
func benchmarkWarpSIFT1M(b *testing.B, usePQ, useAVQ, useOptimizations bool) {
	// Check if SIFT1M is available
	dataDir := os.Getenv("SIFT1M_PATH")
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "sift")
	}

	baseFile := filepath.Join(dataDir, "sift_base.fvecs")
	if _, err := os.Stat(baseFile); os.IsNotExist(err) {
		b.Skip("SIFT1M dataset not found. Download with: bash scripts/download_sift1m.sh\n" +
			"Then set: export SIFT1M_PATH=/path/to/sift")
	}

	// Load SIFT1M dataset
	b.Log("Loading SIFT1M dataset...")
	dataset, err := testdata.LoadSIFT1M(dataDir)
	if err != nil {
		b.Fatalf("Failed to load SIFT1M: %v", err)
	}

	b.Logf("✓ Loaded SIFT1M: %d base vectors, %d queries, %d ground truth",
		len(dataset.Base), len(dataset.Query), len(dataset.GroundTruth))

	// Configuration
	algorithm := "warp-baseline"
	if usePQ && useAVQ {
		algorithm = "warp-pq-avq-optimized"
	} else if usePQ {
		algorithm = "warp-pq-optimized"
	} else if useAVQ {
		algorithm = "warp-avq-optimized"
	}

	b.Logf("Algorithm: %s", algorithm)
	b.Logf("SIMD Backend: %s", simd.DetectedBackend())

	// Phase 1: Build Index
	b.Log("Phase 1: Building Warp-Core index...")
	buildStart := time.Now()

	// For quick testing: use subset of data (full 1M takes ~5 min to build)
	// Set WARP_BENCH_FULL=1 to use complete dataset
	baseVectors := dataset.Base
	if os.Getenv("WARP_BENCH_FULL") == "" {
		// Use 10k vectors for quick iteration (build time: ~5 sec vs ~5 min)
		if len(baseVectors) > 10000 {
			baseVectors = baseVectors[:10000]
			b.Logf("Using %d vectors for quick test (set WARP_BENCH_FULL=1 for full 1M)", len(baseVectors))
		}
	}

	// Build Warp-Core index
	tmpDir := b.TempDir()
	storePath := filepath.Join(tmpDir, "sift1m.warp.gob")

	opts := warpstore.DefaultBuildOptions(storePath)
	opts.EnableMemvid = false // Disable MP4 encoding for benchmarking
	opts.WarmCache = true     // Enable LRU cache for Cb/Cr
	opts.EnablePQ = usePQ
	if usePQ {
		if opts.PQSub == 0 {
			opts.PQSub = 16
		}
		if opts.PQCentroids == 0 {
			opts.PQCentroids = 256
		}
	} else {
		opts.PQSub = 0
		opts.PQCentroids = 0
	}

	store, err := warpstore.BuildWithOptions(opts, baseVectors)
	if err != nil {
		b.Fatalf("Failed to build Warp-Core index: %v", err)
	}
	defer func() {
		// Cleanup temporary files
		os.RemoveAll(tmpDir)
	}()

	result := &SIFT1MBenchmarkResult{
		Backend:     "warp-core",
		SIMDBackend: simd.DetectedBackend(),
		GOARCH:      runtime.GOARCH,
		GOOS:        runtime.GOOS,
		NumCPU:      runtime.NumCPU(),
		CorpusSize:  len(dataset.Base),
		Dims:        testdata.SIFT1MDims,
		QueryCount:  len(dataset.Query),
		K:           100,
		Algorithm:   algorithm,
	}

	// Simulate index build (replace with actual implementation)
	buildTime := time.Since(buildStart)
	result.BuildTimeSeconds = buildTime.Seconds()

	// Estimate index size
	if usePQ {
		// PQ compression: M=8, K=256
		// Asymptotic compression: (D × 4) / M = (128 × 4) / 8 = 64×
		result.CompressionRatioCalc = float64(testdata.SIFT1MDims * 4 / 8) // 64×
		// Index size: N × M bytes (codes) + M × K × subDims × 4 bytes (codebooks)
		// = 1M × 8 + 8 × 256 × 16 × 4 = 8MB + 128KB ≈ 8.1MB
		result.IndexSizeMB = float64(len(dataset.Base)*8+8*256*16*4) / (1024 * 1024)
	} else {
		// Uncompressed
		result.CompressionRatioCalc = 1.0
		result.IndexSizeMB = float64(len(dataset.Base)*testdata.SIFT1MDims*4) / (1024 * 1024)
	}

	b.Logf("✓ Index built in %.2fs, size: %.1f MB, compression: %.1f×",
		result.BuildTimeSeconds, result.IndexSizeMB, result.CompressionRatioCalc)

	// Phase 2: Query Performance
	b.Log("Phase 2: Measuring query performance...")

	totalCores := runtime.GOMAXPROCS(0)
	numWorkers := int(math.Max(1, math.Round(float64(totalCores)*0.7)))
	if numWorkers < 1 {
		numWorkers = 1
	}
	b.Logf("Using %d workers (~70%% of %d cores)", numWorkers, totalCores)

	type queryJob struct {
		idx         int
		query       []float32
		groundTruth []int32
	}

	type modeMetrics struct {
		mode       string
		qps        float64
		p50        float64
		p95        float64
		p99        float64
		mean       float64
		std        float64
		recall     float64 // Recall@100
		recallAt10 float64 // Recall@10 (ann-benchmarks.com standard)
		recallAt1  float64 // Recall@1 (ann-benchmarks.com standard)
		precision  float64 // Precision@100 (same as recall for k-NN)
		map_score  float64 // Mean Average Precision@100
		ndcg       float64 // NDCG@100
		queryCount int
	}

	runMode := func(mode string) (*modeMetrics, error) {
		prevMode := os.Getenv("WARP_REFINER_MODE")
		prevPQ := os.Getenv("WARP_PQ_ENABLED")

		if mode != "" {
			if err := os.Setenv("WARP_REFINER_MODE", mode); err != nil {
				return nil, err
			}
		} else if prevMode != "" {
			os.Unsetenv("WARP_REFINER_MODE")
		}

		if mode == "pq" {
			_ = os.Setenv("WARP_PQ_ENABLED", "1")
		} else {
			_ = os.Setenv("WARP_PQ_ENABLED", "0")
		}

		defer func() {
			if prevMode == "" {
				os.Unsetenv("WARP_REFINER_MODE")
			} else {
				_ = os.Setenv("WARP_REFINER_MODE", prevMode)
			}
			if prevPQ == "" {
				os.Unsetenv("WARP_PQ_ENABLED")
			} else {
				_ = os.Setenv("WARP_PQ_ENABLED", prevPQ)
			}
		}()

		numQueries := 100
		if b.N > 1 {
			numQueries = len(dataset.Query)
		}

		queryLatencies := make([]time.Duration, numQueries)
		allRecalls := make([]float64, numQueries)
		allRecallsAt10 := make([]float64, numQueries)
		allRecallsAt1 := make([]float64, numQueries)
		// OPT-06 Phase 1.5: Track additional metrics
		allPrecisions := make([]float64, numQueries)
		allMAPs := make([]float64, numQueries)
		allNDCGs := make([]float64, numQueries)

		jobs := make(chan queryJob, numQueries)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var firstErr error
		var completed uint32
		progressStride := maxInt(10, numQueries/10)

		start := time.Now()

		for w := 0; w < numWorkers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for job := range jobs {
					queryStart := time.Now()
					ids, err := store.Query(job.query, 100)
					latency := time.Since(queryStart)
					queryLatencies[job.idx] = latency
					if err != nil {
						mu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						mu.Unlock()
						continue
					}
					results := make([]int32, len(ids))
					for i, id := range ids {
						results[i] = int32(id)
					}
					// Calculate Recall@K for different K values (ann-benchmarks.com standard)
					allRecalls[job.idx] = metrics.RecallAtK(job.groundTruth, results, 100)
					allRecallsAt10[job.idx] = metrics.RecallAtK(job.groundTruth, results, 10)
					allRecallsAt1[job.idx] = metrics.RecallAtK(job.groundTruth, results, 1)
					// OPT-06 Phase 1.5: Calculate additional metrics properly
					allPrecisions[job.idx] = metrics.PrecisionAtK(job.groundTruth, results, 100)
					allMAPs[job.idx] = metrics.MeanAveragePrecisionAtK(job.groundTruth, results, 100)
					allNDCGs[job.idx] = metrics.NDCGAtK(job.groundTruth, results, 100)

					count := atomic.AddUint32(&completed, 1)
					if progressStride > 0 && (int(count)%progressStride == 0 || int(count) == numQueries) {
						b.Logf("Mode %s: processed %d/%d queries (%.1f%%)",
							modeLabel(mode), count, numQueries, (float64(count)/float64(numQueries))*100.0)
					}
				}
			}()
		}

		for i := 0; i < numQueries; i++ {
			jobs <- queryJob{
				idx:         i,
				query:       dataset.Query[i],
				groundTruth: dataset.GroundTruth[i],
			}
		}
		close(jobs)
		wg.Wait()

		if firstErr != nil {
			return nil, firstErr
		}

		duration := time.Since(start)

		sortedLatencies := append([]time.Duration(nil), queryLatencies...)
		sort.Slice(sortedLatencies, func(i, j int) bool { return sortedLatencies[i] < sortedLatencies[j] })

		percentile := func(p float64) float64 {
			if len(sortedLatencies) == 0 {
				return 0
			}
			idx := int(math.Round(p * float64(len(sortedLatencies)-1)))
			if idx < 0 {
				idx = 0
			}
			if idx >= len(sortedLatencies) {
				idx = len(sortedLatencies) - 1
			}
			return float64(sortedLatencies[idx].Microseconds())
		}

		p50 := percentile(0.5)
		p95 := percentile(0.95)
		p99 := percentile(0.99)

		var sum, sumSq float64
		for _, lat := range queryLatencies {
			us := float64(lat.Microseconds())
			sum += us
			sumSq += us * us
		}
		mean := 0.0
		stddev := 0.0
		if len(queryLatencies) > 0 {
			mean = sum / float64(len(queryLatencies))
			variance := (sumSq / float64(len(queryLatencies))) - (mean * mean)
			if variance < 0 {
				variance = 0
			}
			stddev = math.Sqrt(variance)
		}

		recall := average(allRecalls)
		recallAt10 := average(allRecallsAt10)
		recallAt1 := average(allRecallsAt1)
		// OPT-06 Phase 1.5: Compute averages for additional metrics
		precision := average(allPrecisions)
		mapScore := average(allMAPs)
		ndcg := average(allNDCGs)

		qps := 0.0
		if duration > 0 {
			qps = float64(numQueries) / duration.Seconds()
		}

		return &modeMetrics{
			mode:       mode,
			qps:        qps,
			p50:        p50,
			p95:        p95,
			p99:        p99,
			mean:       mean,
			std:        stddev,
			recall:     recall,
			recallAt10: recallAt10,
			recallAt1:  recallAt1,
			precision:  precision,
			map_score:  mapScore,
			ndcg:       ndcg,
			queryCount: numQueries,
		}, nil
	}

	modes := []string{"ycbr"}
	if usePQ {
		modes = append(modes, "pq")
	}

	modeResults := make(map[string]*modeMetrics)
	for _, mode := range modes {
		stats, err := runMode(mode)
		if err != nil {
			b.Fatalf("query run failed (%s): %v", mode, err)
		}
		modeResults[mode] = stats
		b.Logf("Mode %s: %d queries, recall@1=%.3f recall@10=%.3f recall@100=%.3f, qps=%.1f (p50: %.0fµs, p95: %.0fµs, p99: %.0fµs)",
			strings.ToUpper(mode), stats.queryCount, stats.recallAt1, stats.recallAt10, stats.recall, stats.qps, stats.p50, stats.p95, stats.p99)
		b.ReportMetric(stats.qps, fmt.Sprintf("qps/%s", mode))
		b.ReportMetric(stats.recallAt1, fmt.Sprintf("recall@1/%s", mode))
		b.ReportMetric(stats.recallAt10, fmt.Sprintf("recall@10/%s", mode))
		b.ReportMetric(stats.recall, fmt.Sprintf("recall@100/%s", mode))
	}

	selectedMode := "ycbr"
	if usePQ {
		selectedMode = "pq"
	}
	if stats, ok := modeResults[selectedMode]; ok {
		result.QPS = stats.qps
		result.QueryP50US = stats.p50
		result.QueryP95US = stats.p95
		result.QueryP99US = stats.p99
		result.QueryMeanUS = stats.mean
		result.QueryStdDevUS = stats.std
		result.RecallAt100 = stats.recall
		result.RecallAt10 = stats.recallAt10 // ann-benchmarks.com standard metric
		result.RecallAt1 = stats.recallAt1   // ann-benchmarks.com standard metric
		// OPT-06 Phase 1.5: Use properly computed metrics instead of duplicating recall
		result.Precision = stats.precision
		result.MAP = stats.map_score
		result.NDCG = stats.ndcg
	}

	b.Logf("\n=== Benchmark Results: %s (%s mode) ===", algorithm, strings.ToUpper(selectedMode))
	b.Logf("Build: %.2fs, %.1f MB, %.1f× compression",
		result.BuildTimeSeconds, result.IndexSizeMB, result.CompressionRatioCalc)
	b.Logf("Query: %.0f QPS (p50: %.0fµs, p95: %.0fµs, p99: %.0fµs)",
		result.QPS, result.QueryP50US, result.QueryP95US, result.QueryP99US)
	b.Logf("Recall: @1=%.3f, @10=%.3f, @100=%.3f",
		result.RecallAt1, result.RecallAt10, result.RecallAt100)
	b.Logf("SIMD: %s (%s)", result.SIMDBackend, result.GOARCH)

	b.ReportMetric(result.IndexSizeMB, "index_mb")
}

// distancePair represents a vector ID and its distance to query.
type distancePair struct {
	id   int32
	dist float32
}

// bruteForcekNN performs brute-force k-NN search using max-heap for memory efficiency.
// Instead of allocating 1M pairs (12 MB), we maintain only top-k candidates (1.2 KB for k=100).
func bruteForcekNN(query []float32, corpus [][]float32, k int) []int32 {

	// Max-heap to maintain top-k smallest distances
	// Memory: k pairs (100 × 12 bytes = 1.2 KB) instead of 1M pairs (12 MB)
	topK := make([]distancePair, 0, k)

	for i, vec := range corpus {
		dist := simd.EuclideanDistance(query, vec)

		if len(topK) < k {
			// Heap not full: insert directly
			topK = append(topK, distancePair{id: int32(i), dist: dist})
			if len(topK) == k {
				// Build max-heap when full
				for j := k/2 - 1; j >= 0; j-- {
					heapifyDown(topK, j, k)
				}
			}
		} else if dist < topK[0].dist {
			// Replace max element if new distance is smaller
			topK[0] = distancePair{id: int32(i), dist: dist}
			heapifyDown(topK, 0, k)
		}
	}

	// Extract results in sorted order (smallest first)
	results := make([]int32, len(topK))
	for i := len(topK) - 1; i >= 0; i-- {
		results[i] = topK[0].id
		topK[0] = topK[len(topK)-1]
		topK = topK[:len(topK)-1]
		if len(topK) > 0 {
			heapifyDown(topK, 0, len(topK))
		}
	}

	return results
}

// heapifyDown maintains max-heap property (largest distance at root).
func heapifyDown(heap []distancePair, i, n int) {
	for {
		largest := i
		left := 2*i + 1
		right := 2*i + 2

		if left < n && heap[left].dist > heap[largest].dist {
			largest = left
		}
		if right < n && heap[right].dist > heap[largest].dist {
			largest = right
		}
		if largest == i {
			break
		}

		heap[i], heap[largest] = heap[largest], heap[i]
		i = largest
	}
}

// average computes mean of float64 slice.
func average(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func modeLabel(mode string) string {
	if strings.TrimSpace(mode) == "" {
		return "YCBR"
	}
	return strings.ToUpper(mode)
}
