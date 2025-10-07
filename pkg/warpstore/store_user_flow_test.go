// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/testdata"
)

func TestWarpStoreUserFlow_SIFT1M(t *testing.T) {
	dataDir := os.Getenv("SIFT1M_PATH")
	if dataDir == "" {
		t.Skip("SIFT1M_PATH not set; run scripts/download_sift1m.sh and export SIFT1M_PATH to enable user-flow test")
	}

	ds, err := testdata.LoadSIFT1M(dataDir)
	if err != nil {
		t.Fatalf("failed to load SIFT1M dataset: %v", err)
	}
	if len(ds.Base) == 0 {
		t.Fatalf("SIFT1M dataset empty")
	}

	const targetSubset = 8000
	subset := targetSubset
	if len(ds.Base) < subset {
		subset = len(ds.Base)
	}
	baseVectors := ds.Base[:subset]

	tmpDir := t.TempDir()
	metaPath := filepath.Join(tmpDir, "user_flow.warp.gob")

	opts := DefaultBuildOptions(metaPath)
	opts.EnableMemvid = false
	opts.EnablePQ = true
	opts.PQSub = 16
	opts.PQCentroids = 256
	opts.NumWorkers = runtime.NumCPU()
	opts.DocMetadata = make([]string, subset)
	for i := range opts.DocMetadata {
		opts.DocMetadata[i] = fmt.Sprintf("doc-%06d", i)
	}

	store, err := BuildWithOptions(opts, baseVectors)
	if err != nil {
		t.Fatalf("BuildWithOptions failed: %v", err)
	}

	if err := store.Save(); err != nil {
		t.Fatalf("store.Save failed: %v", err)
	}

	loaded, err := Load(metaPath)
	if err != nil {
		t.Fatalf("Load(%s) failed: %v", metaPath, err)
	}

	queryCount := 10
	if len(ds.Query) < queryCount {
		queryCount = len(ds.Query)
	}
	if queryCount == 0 {
		t.Fatalf("SIFT1M query set empty")
	}

	const k = 10
	for i := 0; i < queryCount; i++ {
		queryVec := ds.Query[i]
		results, err := loaded.Query(queryVec, k)
		if err != nil {
			t.Fatalf("Query(%d) failed: %v", i, err)
		}
		if len(results) != k {
			t.Fatalf("Query(%d) returned %d results, want %d", i, len(results), k)
		}
		refined, err := loaded.Refine(queryVec, results, k)
		if err != nil {
			t.Fatalf("Refine(%d) failed: %v", i, err)
		}
		if len(refined) != k {
			t.Fatalf("Refine(%d) returned %d results, want %d", i, len(refined), k)
		}

		if !sameMembers(results, refined) {
			t.Fatalf("Refine(%d) changed candidate set: have %v, refined %v", i, results, refined)
		}

		meta := loaded.GetMetadata(refined[0])
		if meta == "" {
			t.Fatalf("metadata missing for result %d in query %d", refined[0], i)
		}

		distances := computeYCbCrDistances(loaded, queryVec, refined)
		if len(distances) != len(refined) {
			t.Fatalf("ComputeDistances returned %d results, want %d", len(distances), len(refined))
		}
		distMap := make(map[int]float64, len(distances))
		for _, res := range distances {
			distMap[res.ID] = res.Distance
		}
		prevDist := -1.0
		for idx, id := range refined {
			dist, ok := distMap[id]
			if !ok {
				t.Fatalf("missing distance for candidate %d", id)
			}
			if idx > 0 && dist < prevDist-1e-8 {
				t.Fatalf("distances not sorted ascending at %d: prev %.6f, current %.6f", idx, prevDist, dist)
			}
			prevDist = dist
		}

		tokens, err := loaded.RetrieveTokens(queryVec, k)
		if err != nil {
			t.Fatalf("RetrieveTokens(%d) failed: %v", i, err)
		}
		if len(tokens) < k {
			t.Fatalf("RetrieveTokens(%d) returned %d tokens, want at least %d", i, len(tokens), k)
		}
	}
}

func computeYCbCrDistances(store *Store, queryVec []float32, ids []int) []query.DistanceResult {
	if len(ids) == 0 {
		return nil
	}
	y, cb, cr := store.projectComponents(queryVec)
	pairs := make(map[int][2]float32, len(ids))
	if store.cbcrLocal != nil {
		for _, id := range ids {
			if id >= 0 && id < len(store.cbcrLocal) {
				pairs[id] = store.cbcrLocal[id]
			}
		}
	}
	cfg := query.DistanceConfig{
		QueryY:       y,
		QueryCb:      cb,
		QueryCr:      cr,
		CandidateIDs: ids,
		IndexY:       store.indexY,
		CbCrPairs:    pairs,
		UseCb:        len(store.u2) > 0,
		UseCr:        len(store.u3) > 0,
	}
	distances, _ := query.ComputeDistances(cfg)
	return distances
}

func sameMembers(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[int]int, len(a))
	for _, id := range a {
		counts[id]++
	}
	for _, id := range b {
		if counts[id] == 0 {
			return false
		}
		counts[id]--
	}
	for _, v := range counts {
		if v != 0 {
			return false
		}
	}
	return true
}
