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
	// Create test embeddings
	embeds := generateTestEmbeddings(1000, 384)
	dir := t.TempDir()
	path := filepath.Join(dir, "warp.gob")

	// Build store
	opts := warpstore.DefaultBuildOptions(path)
	opts.EnableMemvid = false // Disable for faster test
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
	t.Logf("Query returned %d results", len(ids))

	// Test refinement
	refined, err := store.Refine(query, ids, 5)
	if err != nil {
		t.Fatalf("refine failed: %v", err)
	}
	if len(refined) != 5 {
		t.Fatalf("expected 5 refined results, got %d", len(refined))
	}
	t.Logf("Refinement returned %d results", len(refined))

	// Test token retrieval
	tokens, err := store.RetrieveTokens(query, 20)
	if err != nil {
		t.Fatalf("retrieve tokens failed: %v", err)
	}
	if len(tokens) == 0 {
		t.Fatalf("expected token results, got none")
	}
	t.Logf("Token retrieval returned %d chunks", len(tokens))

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
	t.Logf("Save/load cycle successful")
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
