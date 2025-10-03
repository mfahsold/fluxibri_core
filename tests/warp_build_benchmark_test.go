// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/testdata"
)

// BenchmarkWarpBuild_Parallelization measures build time with different worker counts.
// Tests Phase 2.1 (Parallel PCA) and Phase 2.2 (Parallel K-Means) improvements.
//
// Run: go test -bench=BenchmarkWarpBuild_Parallelization -benchtime=3x -timeout=30m ./tests/
//
// Expected results (1M vectors, 128D):
//   - Sequential (1 worker): ~10 minutes
//   - 75% cores (9 workers on 12-core): ~3 minutes (3× speedup)
//   - 100% cores (12 workers): ~2.5 minutes (thermal risk)
func BenchmarkWarpBuild_Parallelization(b *testing.B) {
	// Load SIFT1M dataset
	siftPath := os.Getenv("SIFT1M_PATH")
	if siftPath == "" {
		b.Skip("SIFT1M_PATH not set, run: export SIFT1M_PATH=/path/to/sift")
	}

	dataset, err := testdata.LoadSIFT1M(siftPath)
	if err != nil {
		b.Fatalf("Failed to load SIFT1M: %v", err)
	}

	b.Logf("Loaded SIFT1M: %d base vectors (%dD)", len(dataset.Base), len(dataset.Base[0]))

	// Test different worker counts
	workerCounts := []int{
		1,                          // Sequential baseline
		runtime.NumCPU() / 4,       // 25% cores
		runtime.NumCPU() / 2,       // 50% cores
		(runtime.NumCPU() * 3) / 4, // 75% cores (default)
		runtime.NumCPU(),           // 100% cores (thermal risk)
	}

	for _, numWorkers := range workerCounts {
		if numWorkers < 1 {
			numWorkers = 1
		}

		b.Run(sprintf("Workers_%d", numWorkers), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				tmpDir := b.TempDir()
				warpPath := filepath.Join(tmpDir, "warp.gob")

				opts := warpstore.DefaultBuildOptions(warpPath)
				opts.EnableMemvid = false // Disable for faster build
				opts.EnableIVF = true
				opts.EnablePQ = true
				opts.NumWorkers = numWorkers

				b.Logf("Building with %d workers (%d%% of %d cores)...",
					numWorkers, (numWorkers*100)/runtime.NumCPU(), runtime.NumCPU())

				b.ResetTimer()
				store, err := warpstore.BuildWithOptions(opts, dataset.Base)
				b.StopTimer()

				if err != nil {
					b.Fatalf("Build failed: %v", err)
				}

				// Report metrics
				fi, _ := os.Stat(warpPath)
				if fi != nil {
					b.ReportMetric(float64(fi.Size())/(1024*1024), "index_mb")
				}
				b.ReportMetric(float64(numWorkers), "workers")

				// Quick sanity check
				results, err := store.Query(dataset.Query[0], 10)
				if err != nil {
					b.Fatalf("Query failed: %v", err)
				}
				if len(results) == 0 {
					b.Fatal("Query returned no results")
				}
			}
		})
	}
}

// BenchmarkWarpBuild_ComponentTiming measures time spent in each build phase.
// Helps identify bottlenecks for future optimization.
//
// Run: go test -bench=BenchmarkWarpBuild_ComponentTiming -benchtime=1x -timeout=20m ./tests/
func BenchmarkWarpBuild_ComponentTiming(b *testing.B) {
	siftPath := os.Getenv("SIFT1M_PATH")
	if siftPath == "" {
		b.Skip("SIFT1M_PATH not set")
	}

	dataset, err := testdata.LoadSIFT1M(siftPath)
	if err != nil {
		b.Fatalf("Failed to load SIFT1M: %v", err)
	}

	tmpDir := b.TempDir()
	warpPath := filepath.Join(tmpDir, "warp.gob")

	opts := warpstore.DefaultBuildOptions(warpPath)
	opts.EnableMemvid = false
	opts.EnableIVF = true
	opts.EnablePQ = true

	b.ResetTimer()
	_, err = warpstore.BuildWithOptions(opts, dataset.Base)
	b.StopTimer()

	if err != nil {
		b.Fatalf("Build failed: %v", err)
	}

	// TODO: Add instrumentation to BuildWithOptions to report:
	// - PCA computation time
	// - IVF training time
	// - PQ training time
	// - Residual encoding time
	// This will help prioritize Phase 2+ optimizations
}

// BenchmarkWarpBuild_Datasets benchmarks build time across different datasets.
//
// Run: go test -bench=BenchmarkWarpBuild_Datasets -benchtime=1x -timeout=60m ./tests/
func BenchmarkWarpBuild_Datasets(b *testing.B) {
	datasets := []struct {
		name     string
		envVar   string
		dimsHint int
		sizeHint int
	}{
		{"SIFT1M", "SIFT1M_PATH", 128, 1000000},
		{"GloVe100", "GLOVE_PATH", 100, 1183514},
		{"FashionMNIST", "FASHION_MNIST_PATH", 784, 60000},
	}

	for _, ds := range datasets {
		b.Run(ds.name, func(b *testing.B) {
			path := os.Getenv(ds.envVar)
			if path == "" {
				b.Skipf("%s not set", ds.envVar)
			}

			// Load dataset based on type
			var base [][]float32

			switch ds.name {
			case "SIFT1M":
				dataset, err := testdata.LoadSIFT1M(path)
				if err != nil {
					b.Fatalf("Failed to load SIFT1M: %v", err)
				}
				base = dataset.Base

			case "GloVe100":
				dataset, err := testdata.LoadGloVe(path)
				if err != nil {
					b.Fatalf("Failed to load GloVe: %v", err)
				}
				base = dataset.Base

			case "FashionMNIST":
				dataset, err := testdata.LoadFashionMNIST(path)
				if err != nil {
					b.Fatalf("Failed to load Fashion-MNIST: %v", err)
				}
				base = dataset.Base

			default:
				b.Skipf("Unknown dataset: %s", ds.name)
				return
			}

			if len(base) == 0 {
				b.Fatal("No vectors loaded")
			}

			b.Logf("Loaded %s: %d vectors (%dD)", ds.name, len(base), len(base[0]))

			for i := 0; i < b.N; i++ {
				tmpDir := b.TempDir()
				warpPath := filepath.Join(tmpDir, "warp.gob")

				opts := warpstore.DefaultBuildOptions(warpPath)
				opts.EnableMemvid = false
				opts.EnableIVF = len(base) >= 10000
				opts.EnablePQ = true

				b.ResetTimer()
				_, err := warpstore.BuildWithOptions(opts, base)
				b.StopTimer()

				if err != nil {
					b.Fatalf("Build failed: %v", err)
				}

				fi, _ := os.Stat(warpPath)
				if fi != nil {
					b.ReportMetric(float64(fi.Size())/(1024*1024), "index_mb")
				}
			}
		})
	}
}

// sprintf is a helper to avoid importing fmt in tests
func sprintf(format string, a ...interface{}) string {
	// Simple implementation for our use case
	result := format
	for _, arg := range a {
		switch v := arg.(type) {
		case int:
			// Replace first %d with the integer
			// This is a simplified version - real sprintf is more complex
			for i := 0; i < len(result)-1; i++ {
				if result[i] == '%' && result[i+1] == 'd' {
					// Convert int to string manually
					numStr := itoa(v)
					result = result[:i] + numStr + result[i+2:]
					break
				}
			}
		}
	}
	return result
}

// itoa converts int to string (simple implementation)
func itoa(n int) string {
	if n == 0 {
		return "0"
	}

	negative := n < 0
	if negative {
		n = -n
	}

	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}

	if negative {
		digits = append([]byte{'-'}, digits...)
	}

	return string(digits)
}
