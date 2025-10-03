// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import "testing"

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
