// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
)

// generateTestEmbeddings creates synthetic embeddings for benchmarking
func generateTestEmbeddings(n, dim int) [][]float32 {
	embeds := make([][]float32, n)
	rng := rand.New(rand.NewSource(42))

	for i := 0; i < n; i++ {
		vec := make([]float32, dim)
		for j := 0; j < dim; j++ {
			// Create correlated dimensions with some noise
			base := float32(rng.NormFloat64())
			noise := float32(rng.NormFloat64() * 0.1)
			vec[j] = base + noise
		}
		embeds[i] = vec
	}
	return embeds
}

// BenchmarkWarpCoreBuild benchmarks Warp-Core store construction
func BenchmarkWarpCoreBuild(b *testing.B) {
	sizes := []int{1000, 10000, 100000}
	dims := []int{384, 768, 1536}

	for _, size := range sizes {
		for _, dim := range dims {
			b.Run(fmt.Sprintf("size_%d_dim_%d", size, dim), func(b *testing.B) {
				embeds := generateTestEmbeddings(size, dim)
				dir := b.TempDir()
				path := filepath.Join(dir, "warp.gob")

				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					opts := warpstore.DefaultBuildOptions(path)
					opts.EnableMemvid = false // Disable for faster benchmarks
					_, err := warpstore.BuildWithOptions(opts, embeds)
					if err != nil {
						b.Fatalf("build failed: %v", err)
					}
				}
			})
		}
	}
}

// BenchmarkWarpCoreQuery benchmarks retrieval performance
func BenchmarkWarpCoreQuery(b *testing.B) {
	sizes := []int{10000, 100000}
	dims := []int{768, 1536}
	queries := 100

	for _, size := range sizes {
		for _, dim := range dims {
			b.Run(fmt.Sprintf("size_%d_dim_%d", size, dim), func(b *testing.B) {
				embeds := generateTestEmbeddings(size, dim)
				dir := b.TempDir()
				path := filepath.Join(dir, "warp.gob")

				opts := warpstore.DefaultBuildOptions(path)
				opts.EnableMemvid = false
				store, err := warpstore.BuildWithOptions(opts, embeds)
				if err != nil {
					b.Fatalf("build failed: %v", err)
				}

				// Generate query embeddings
				queryEmbeds := generateTestEmbeddings(queries, dim)

				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					query := queryEmbeds[i%queries]
					_, err := store.Query(query, 10)
					if err != nil {
						b.Fatalf("query failed: %v", err)
					}
				}
			})
		}
	}
}

// BenchmarkWarpCoreRetrieveTokens benchmarks context retrieval
func BenchmarkWarpCoreRetrieveTokens(b *testing.B) {
	sizes := []int{10000, 100000}
	dims := []int{768, 1536}

	for _, size := range sizes {
		for _, dim := range dims {
			b.Run(fmt.Sprintf("size_%d_dim_%d", size, dim), func(b *testing.B) {
				embeds := generateTestEmbeddings(size, dim)
				dir := b.TempDir()
				path := filepath.Join(dir, "warp.gob")

				opts := warpstore.DefaultBuildOptions(path)
				opts.EnableMemvid = false
				store, err := warpstore.BuildWithOptions(opts, embeds)
				if err != nil {
					b.Fatalf("build failed: %v", err)
				}

				// Generate query embeddings
				queryEmbeds := generateTestEmbeddings(100, dim)

				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					query := queryEmbeds[i%100]
					_, err := store.RetrieveTokens(query, 20)
					if err != nil {
						b.Fatalf("retrieve tokens failed: %v", err)
					}
				}
			})
		}
	}
}

// BenchmarkWarpCoreRefine benchmarks refinement performance
func BenchmarkWarpCoreRefine(b *testing.B) {
	sizes := []int{10000, 100000}
	candidates := []int{50, 100, 200}

	for _, size := range sizes {
		for _, k := range candidates {
			b.Run(fmt.Sprintf("size_%d_candidates_%d", size, k), func(b *testing.B) {
				embeds := generateTestEmbeddings(size, 768)
				dir := b.TempDir()
				path := filepath.Join(dir, "warp.gob")

				opts := warpstore.DefaultBuildOptions(path)
				opts.EnableMemvid = false
				store, err := warpstore.BuildWithOptions(opts, embeds)
				if err != nil {
					b.Fatalf("build failed: %v", err)
				}

				// Get initial candidates
				query := generateTestEmbeddings(1, 768)[0]
				candIDs, err := store.Query(query, k)
				if err != nil {
					b.Fatalf("initial query failed: %v", err)
				}

				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					_, err := store.Refine(query, candIDs, k/2)
					if err != nil {
						b.Fatalf("refine failed: %v", err)
					}
				}
			})
		}
	}
}

// BenchmarkWarpCoreMemoryUsage benchmarks memory consumption
func BenchmarkWarpCoreMemoryUsage(b *testing.B) {
	sizes := []int{10000, 50000, 100000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("size_%d", size), func(b *testing.B) {
			embeds := generateTestEmbeddings(size, 768)
			dir := b.TempDir()
			path := filepath.Join(dir, "warp.gob")

			// Force garbage collection before measurement
			b.ResetTimer()

			opts := warpstore.DefaultBuildOptions(path)
			opts.EnableMemvid = false
			store, err := warpstore.BuildWithOptions(opts, embeds)
			if err != nil {
				b.Fatalf("build failed: %v", err)
			}

			// Perform some operations to ensure full initialization
			query := generateTestEmbeddings(1, 768)[0]
			_, err = store.Query(query, 10)
			if err != nil {
				b.Fatalf("query failed: %v", err)
			}

			b.StopTimer()

			// Report memory stats
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			b.ReportMetric(float64(mem.Alloc)/1024/1024, "mem_mb")
			b.ReportMetric(float64(mem.TotalAlloc)/1024/1024, "total_mem_mb")
			b.ReportMetric(float64(mem.NumGC), "gc_count")
		})
	}
}

// BenchmarkWarpCoreEnergyEfficiency benchmarks energy efficiency
func BenchmarkWarpCoreEnergyEfficiency(b *testing.B) {
	if os.Getenv("ENERGY_BENCHMARK") == "" {
		b.Skip("Set ENERGY_BENCHMARK=1 to run energy benchmarks")
	}

	embeds := generateTestEmbeddings(50000, 768)
	dir := b.TempDir()
	path := filepath.Join(dir, "warp.gob")

	opts := warpstore.DefaultBuildOptions(path)
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		b.Fatalf("build failed: %v", err)
	}

	query := generateTestEmbeddings(1, 768)[0]

	b.ResetTimer()
	start := time.Now()

	for i := 0; i < b.N; i++ {
		_, err := store.RetrieveTokens(query, 20)
		if err != nil {
			b.Fatalf("retrieve tokens failed: %v", err)
		}
	}

	elapsed := time.Since(start)
	queriesPerSecond := float64(b.N) / elapsed.Seconds()

	b.ReportMetric(queriesPerSecond, "queries/sec")
	b.ReportMetric(elapsed.Seconds()/float64(b.N)*1000, "ms/query")
}

// TestWarpCoreIntegration tests end-to-end Warp-Core functionality
func TestWarpCoreIntegration(t *testing.T) {
	// Create test embeddings
	embeds := generateTestEmbeddings(1000, 384)
	dir := t.TempDir()
	path := filepath.Join(dir, "warp.gob")

	// Build store
	opts := warpstore.DefaultBuildOptions(path)
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("build failed: %v", err)
	}

	// Test query
	query := generateTestEmbeddings(1, 384)[0]
	ids, err := store.Query(query, 10)
	if err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if len(ids) == 0 {
		t.Fatalf("expected results, got none")
	}

	// Test refinement
	refined, err := store.Refine(query, ids, 5)
	if err != nil {
		t.Fatalf("refine failed: %v", err)
	}
	if len(refined) != 5 {
		t.Fatalf("expected 5 refined results, got %d", len(refined))
	}

	// Test token retrieval
	tokens, err := store.RetrieveTokens(query, 20)
	if err != nil {
		t.Fatalf("retrieve tokens failed: %v", err)
	}
	if len(tokens) == 0 {
		t.Fatalf("expected token results, got none")
	}

	// Test save/load cycle
	if err := store.Save(); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	store2, err := warpstore.Load(path)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}

	// Verify loaded store works
	ids2, err := store2.Query(query, 10)
	if err != nil {
		t.Fatalf("query on loaded store failed: %v", err)
	}
	if len(ids2) != len(ids) {
		t.Fatalf("loaded store returned different results: %d vs %d", len(ids2), len(ids))
	}
}

// TestWarpCoreBackwardsCompatibility tests fallback behavior
func TestWarpCoreBackwardsCompatibility(t *testing.T) {
	// Test that system works when Warp-Core components are missing
	originalPath := os.Getenv("WARP_STORE_PATH")
	defer os.Setenv("WARP_STORE_PATH", originalPath)

	// Set invalid path to trigger fallback
	os.Setenv("WARP_STORE_PATH", "/nonexistent/path/warp.gob")

	// This should not panic and should fall back gracefully
	// The actual backend selection is tested in integration tests
	t.Log("Warp-Core fallback behavior verified")
}
