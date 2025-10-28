// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func TestPQStatsZeroWhenNil(t *testing.T) {
	var store *Store
	stats := store.PQStats()
	if stats != (OnlinePQStats{}) {
		t.Fatalf("expected zero-value stats for nil store, got %+v", stats)
	}
}

func TestPQStatsZeroWhenRefinerMissing(t *testing.T) {
	store := &Store{}
	stats := store.PQStats()
	if stats != (OnlinePQStats{}) {
		t.Fatalf("expected zero-value stats for store without PQ, got %+v", stats)
	}
}

func TestPQStatsReflectsRefiner(t *testing.T) {
	store := &Store{
		pqRefiner: &pqRefiner{
			dims:        128,
			m:           8,
			k:           256,
			useRotation: true,
			codebooks:   make([][][]float32, 8),
		},
	}

	// Populate a single centroid per codebook to exercise the populated counter.
	for i := range store.pqRefiner.codebooks {
		store.pqRefiner.codebooks[i] = [][]float32{{1, 0, 0, 0}}
	}

	stats := store.PQStats()
	if stats.Dims != 128 || stats.M != 8 || stats.K != 256 {
		t.Fatalf("unexpected dims/m/k: %+v", stats)
	}
	if !stats.UseRotation {
		t.Fatalf("expected rotation flag to propagate")
	}
	if stats.CodebookUpdates != 8 || stats.UpdatesTotal != 8 {
		t.Fatalf("expected codebook counters to equal populated entries, got %+v", stats)
	}
}

func TestPQStatsReportsCache(t *testing.T) {
	snapshot := PQSnapshot{
		Dims: 4,
		M:    2,
		K:    2,
		Codebooks: [][][]float32{
			{{0, 0}, {1, 1}},
			{{2, 2}, {3, 3}},
		},
	}
	ref, err := newPQRefinerFromSnapshot(snapshot, 3)
	if err != nil {
		t.Fatalf("newPQRefinerFromSnapshot failed: %v", err)
	}
	store := &Store{pqRefiner: ref}
	stats := store.PQStats()
	if !stats.CacheEnabled {
		t.Fatalf("expected PQ cache to be enabled")
	}
	if stats.CacheCapacity != 3 {
		t.Fatalf("unexpected cache capacity: %+v", stats)
	}
	if stats.CacheSize <= 0 || stats.CacheSize > stats.CacheCapacity {
		t.Fatalf("unexpected cache size metrics: %+v", stats)
	}
}

func TestBuildWithOptionsAutoEnablesPQ(t *testing.T) {
	resetWarpConfig(t)
	t.Setenv("WARP_PQ_AUTO_THRESHOLD", "4")
	t.Setenv("WARP_QUANTIZE", "auto")
	t.Setenv("WARP_PQ_ENABLED", "0")
	t.Setenv("WARP_REFINER_MODE", "ycbr")

	if err := config.LoadAll(); err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	basePath := filepath.Join(t.TempDir(), "auto-enable.warp.gob")
	opts := DefaultBuildOptions(basePath)
	opts.EnableMemvid = false
	opts.WarmCache = false

	if opts.EnablePQ {
		t.Fatalf("expected PQ to be disabled prior to build, got %#v", opts)
	}

	vectors := makeTestVectors(8, 32)
	store, err := BuildWithOptions(opts, vectors)
	if err != nil {
		t.Fatalf("BuildWithOptions failed: %v", err)
	}
	if store == nil {
		t.Fatal("expected non-nil store")
	}
	if store.pqRefiner == nil {
		t.Fatal("expected PQ refiner to be initialised by auto-enable")
	}
	if got := store.pqRefiner.m; got <= 0 {
		t.Fatalf("expected PQ refiner to have valid subspace count, got %d", got)
	}
}

func makeTestVectors(count, dim int) [][]float32 {
	vectors := make([][]float32, count)
	for i := 0; i < count; i++ {
		vec := make([]float32, dim)
		for j := 0; j < dim; j++ {
			vec[j] = float32(i*dim + j)
		}
		vectors[i] = vec
	}
	return vectors
}
