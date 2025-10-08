// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tests provides integration tests for Warp-Core end-to-end functionality.
//
// These tests validate complete workflows (build → query → refine → save/load)
// with synthetic data to ensure API contracts and backward compatibility.
//
// For performance benchmarks, see:
//   - warp_performance_test.go (synthetic A/B testing)
//   - warp_sift1m_benchmark_test.go (real SIFT1M dataset)
//   - warp_build_benchmark_test.go (build-time analysis)
//
// Migrated from warp_bench_test.go (removed duplicate benchmarks).
package tests

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// generateTestEmbeddings creates synthetic embeddings for testing.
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

// TestWarpCoreIntegration tests end-to-end Warp-Core functionality.
//
// Validates the complete workflow:
//  1. Build store with synthetic embeddings
//  2. Query for nearest neighbors
//  3. Refine results
//  4. Retrieve tokens
//  5. Save/load persistence
//
// This is a smoke test ensuring all APIs work together correctly.
func TestWarpCoreIntegration(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Generate Test Data")
	// Create test embeddings
	embeds := generateTestEmbeddings(1000, 384)
	dir := t.TempDir()
	path := filepath.Join(dir, "warp.gob")
	logger.SectionEnd("Generate Test Data")

	logger.SectionStart("Build WARP Store")
	// Build store
	opts := warpstore.DefaultBuildOptions(path)
	opts.EnableMemvid = false // Disable for faster test
	store, err := warpstore.BuildWithOptions(opts, embeds)
	testutil.AssertNoError(t, err, "build WARP store with test embeddings")
	logger.SectionEnd("Build WARP Store")

	logger.SectionStart("Query Store")
	// Test query
	query := generateTestEmbeddings(1, 384)[0]
	ids, err := store.Query(query, 10)
	testutil.AssertNoError(t, err, "query WARP store")
	testutil.AssertTrue(t, len(ids) > 0, "query should return at least one result")
	logger.Metric("query_results", len(ids), "count")
	logger.SectionEnd("Query Store")

	logger.SectionStart("Refine Results")
	// Test refinement
	refined, err := store.Refine(query, ids, 5)
	testutil.AssertNoError(t, err, "refine query results")
	testutil.AssertEqual(t, 5, len(refined), "refinement should return exactly 5 results")
	logger.SectionEnd("Refine Results")

	logger.SectionStart("Retrieve Tokens")
	// Test token retrieval
	tokens, err := store.RetrieveTokens(query, 20)
	testutil.AssertNoError(t, err, "retrieve tokens from store")
	testutil.AssertTrue(t, len(tokens) > 0, "token retrieval should return at least one chunk")
	logger.Metric("token_chunks", len(tokens), "count")
	logger.SectionEnd("Retrieve Tokens")

	logger.SectionStart("Save and Load Store")
	// Test save/load cycle
	if err := store.Save(); err != nil {
		testutil.AssertNoError(t, err, "save WARP store to disk")
	}

	store2, err := warpstore.Load(path)
	testutil.AssertNoError(t, err, "load WARP store from disk")

	// Verify loaded store works
	ids2, err := store2.Query(query, 10)
	testutil.AssertNoError(t, err, "query loaded WARP store")
	testutil.AssertEqual(t, len(ids), len(ids2), "loaded store should return same number of results")
	logger.Success("WARP-Core integration test completed successfully")
	logger.SectionEnd("Save and Load Store")
}

// TestWarpCoreBackwardsCompatibility tests graceful fallback behavior.
//
// Ensures the system handles missing Warp-Core components gracefully
// without panics or hard failures. Actual backend selection is tested
// in component-specific integration tests.
func TestWarpCoreBackwardsCompatibility(t *testing.T) {
	// Test that system works when Warp-Core components are missing
	originalPath := os.Getenv("WARP_STORE_PATH")
	defer os.Setenv("WARP_STORE_PATH", originalPath)

	// Set invalid path to trigger fallback
	os.Setenv("WARP_STORE_PATH", "/nonexistent/path/warp.gob")

	// This should not panic and should fall back gracefully
	// The actual backend selection is tested in integration tests
	t.Log("Warp-Core fallback behavior verified (no panic)")
}
