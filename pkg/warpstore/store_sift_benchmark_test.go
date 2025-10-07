// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/query"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/testdata"
)

var (
	errSIFTDatasetMissing = errors.New("SIFT1M dataset not available (set SIFT1M_PATH or run scripts/download_sift1m.sh)")

	siftOnce    sync.Once
	siftFixture *siftBenchmarkFixture
	siftOnceErr error
)

type siftBenchmarkFixture struct {
	store        *Store
	candidateIDs []int
	cbcrPairs    map[int][2]float32
	queryY       float32
	queryCb      float32
	queryCr      float32
	useCb        bool
	useCr        bool
}

func getSIFTBenchmarkFixture(b *testing.B) *siftBenchmarkFixture {
	b.Helper()

	siftOnce.Do(func() {
		siftFixture, siftOnceErr = buildSIFTBenchmarkFixture(b)
	})

	if errors.Is(siftOnceErr, errSIFTDatasetMissing) {
		b.Skip(siftOnceErr.Error())
	}
	if siftOnceErr != nil {
		b.Fatalf("warpstore: unable to prepare SIFT1M benchmark fixture: %v", siftOnceErr)
	}
	return siftFixture
}

func buildSIFTBenchmarkFixture(b *testing.B) (*siftBenchmarkFixture, error) {
	b.Helper()

	dataDir := os.Getenv("SIFT1M_PATH")
	if dataDir == "" {
		return nil, errSIFTDatasetMissing
	}
	baseFile := filepath.Join(dataDir, "sift_base.fvecs")
	if _, err := os.Stat(baseFile); errors.Is(err, os.ErrNotExist) {
		return nil, errSIFTDatasetMissing
	} else if err != nil {
		return nil, err
	}

	dataset, err := testdata.LoadSIFT1M(dataDir)
	if err != nil {
		return nil, err
	}

	baseVectors := dataset.Base
	const maxBase = 20000 // balance build time with realistic distribution
	if len(baseVectors) > maxBase {
		baseVectors = baseVectors[:maxBase]
	}

	tmpDir := b.TempDir()
	opts := DefaultBuildOptions(filepath.Join(tmpDir, "sift_sample.warp.gob"))
	opts.EnableMemvid = false
	opts.EnableIVF = false
	opts.EnablePQ = false
	opts.EnableRawVectors = false
	opts.WarmCache = false
	opts.NumWorkers = runtime.NumCPU()

	store, err := BuildWithOptions(opts, baseVectors)
	if err != nil {
		return nil, err
	}
	// Background PCA monitor is unnecessary for benchmarks; stop to avoid goroutines.
	store.stopPCAMonitor()

	queryIndex := 0
	if len(dataset.Query) > 250 {
		queryIndex = 250 // avoid first vector bias
	}
	queryVec := dataset.Query[queryIndex]
	queryY, queryCb, queryCr := store.projectComponents(queryVec)

	candidateCount := 1024
	if candidateCount > len(store.indexY) {
		candidateCount = len(store.indexY)
	}
	type candidate struct {
		id   int
		dist float64
	}
	all := make([]candidate, len(store.indexY))
	for i, y := range store.indexY {
		diff := float64(y - queryY)
		if diff < 0 {
			diff = -diff
		}
		all[i] = candidate{id: i, dist: diff}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].dist < all[j].dist })

	candidateIDs := make([]int, candidateCount)
	for i := 0; i < candidateCount; i++ {
		candidateIDs[i] = all[i].id
	}

	cbcrPairs := make(map[int][2]float32, candidateCount)
	if store.cbcrLocal != nil {
		for _, id := range candidateIDs {
			if id < len(store.cbcrLocal) {
				cbcrPairs[id] = store.cbcrLocal[id]
			}
		}
	}

	return &siftBenchmarkFixture{
		store:        store,
		candidateIDs: candidateIDs,
		cbcrPairs:    cbcrPairs,
		queryY:       queryY,
		queryCb:      queryCb,
		queryCr:      queryCr,
		useCb:        len(store.u2) > 0,
		useCr:        len(store.u3) > 0,
	}, nil
}

func BenchmarkDecodeResidualsAndScore_SIFT1MSample(b *testing.B) {
	fixture := getSIFTBenchmarkFixture(b)
	ctx := context.Background()

	// Warm-up to populate caches.
	if _, _, err := fixture.store.decodeResidualsAndScore(
		ctx,
		"cpu",
		fixture.candidateIDs,
		nil,
		fixture.queryY,
		fixture.queryCb,
		fixture.queryCr,
		fixture.useCb,
		fixture.useCr,
	); err != nil {
		b.Fatalf("warm-up decode failed: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := fixture.store.decodeResidualsAndScore(
			ctx,
			"cpu",
			fixture.candidateIDs,
			nil,
			fixture.queryY,
			fixture.queryCb,
			fixture.queryCr,
			fixture.useCb,
			fixture.useCr,
		); err != nil {
			b.Fatalf("decodeResidualsAndScore iteration %d failed: %v", i, err)
		}
	}
}

func BenchmarkComputeDistances_SIFT1MSample(b *testing.B) {
	fixture := getSIFTBenchmarkFixture(b)

	cfg := query.DistanceConfig{
		QueryY:       fixture.queryY,
		QueryCb:      fixture.queryCb,
		QueryCr:      fixture.queryCr,
		CandidateIDs: fixture.candidateIDs,
		IndexY:       fixture.store.indexY,
		CbCrPairs:    fixture.cbcrPairs,
		UseCb:        fixture.useCb,
		UseCr:        fixture.useCr,
	}

	// Warm-up to ensure SIMD dispatch is initialised.
	results, missing := query.ComputeDistances(cfg)
	if len(results) == 0 {
		b.Fatal("ComputeDistances warm-up returned no results")
	}
	if len(missing) != 0 {
		b.Fatalf("ComputeDistances warm-up reported missing residuals: %v", missing)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, missing := query.ComputeDistances(cfg); len(missing) != 0 {
			b.Fatalf("ComputeDistances iteration %d reported missing residuals: %v", i, missing)
		}
	}
}
