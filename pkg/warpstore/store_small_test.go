// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"context"
	"math"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestDecodeResidualsAndScoreSmall(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Data")
	cbcr := make([][2]float32, 4)
	cbcr[0] = [2]float32{0.12, 0.78}
	cbcr[1] = [2]float32{0.18, 0.81}
	cbcr[2] = [2]float32{0.29, 0.74}
	cbcr[3] = [2]float32{0.33, 0.91}

	store := &Store{
		indexY:    []float32{1.0, 1.6, 2.2, 3.05},
		cbcrLocal: cbcr,
	}

	ids := []int{3, 1, 0, 2}
	ctx := context.Background()
	yq, cbq, crq := float32(1.8), float32(0.2), float32(0.85)
	logger.Metric("query_y", yq, "float32")
	logger.Metric("query_cb", cbq, "float32")
	logger.Metric("query_cr", crq, "float32")
	logger.Metric("candidate_ids", len(ids), "count")
	logger.SectionEnd("Setup Test Data")

	logger.SectionStart("Decode and Score Candidates")
	pairs, scored, err := store.decodeResidualsAndScore(ctx, "cuda", ids, nil, yq, cbq, crq, true, true)
	testutil.AssertNoError(t, err, "decode and score")
	testutil.AssertEqual(t, len(scored), len(ids), "scored candidates count")
	logger.Metric("decoded_pairs", len(pairs), "count")
	logger.SectionEnd("Decode and Score Candidates")

	logger.SectionStart("Validate Decoded Pairs")
	for id, pair := range store.cbcrLocal {
		got, ok := pairs[id]
		testutil.AssertTrue(t, ok, "pair should be returned for id")
		testutil.AssertEqual(t, pair, got, "pair values match")
	}
	logger.Success("All local pairs correctly decoded")
	logger.SectionEnd("Validate Decoded Pairs")

	logger.SectionStart("Validate Scoring and Sorting")
	expect := map[int]float64{}
	for id, pair := range store.cbcrLocal {
		dy := float64(store.indexY[id] - yq)
		dcb := float64(pair[0] - cbq)
		dcr := float64(pair[1] - crq)
		expect[id] = dy*dy + dcb*dcb + dcr*dcr
	}

	lastDistance := -1.0
	for i, cand := range scored {
		want, ok := expect[cand.id]
		testutil.AssertTrue(t, ok, "expected candidate id")
		diff := math.Abs(cand.distance - want)
		testutil.AssertTrue(t, diff < 1e-6, "distance matches expected")
		if i > 0 {
			testutil.AssertTrue(t, cand.distance >= lastDistance-1e-9, "distances sorted ascending")
		}
		lastDistance = cand.distance
	}
	logger.Success("Candidates correctly scored and sorted by distance")
	logger.SectionEnd("Validate Scoring and Sorting")
}

func TestDecodeResidualsAndScoreMissingResiduals(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Store with Missing Residuals")
	store := &Store{
		indexY:     []float32{1.0, 1.6, 2.2, 3.05},
		memvidUsed: true,
		memvid:     newStubMemvid(),
	}

	ids := []int{0, 1, 2, 3}
	ctx := context.Background()
	yq, cbq, crq := float32(1.9), float32(0.21), float32(0.83)

	encoded := map[int]string{
		0: string(encodeResidual([2]float32{0.12, 0.78})),
		1: string(encodeResidual([2]float32{0.18, 0.81})),
		3: string(encodeResidual([2]float32{0.33, 0.91})),
	}
	fetcher := func(batch []int) ([]string, error) {
		out := make([]string, 0, len(batch))
		for _, id := range batch {
			if seg, ok := encoded[id]; ok {
				out = append(out, seg)
			} else {
				out = append(out, "")
			}
		}
		return out, nil
	}
	logger.Metric("encoded_residuals", len(encoded), "count")
	logger.Metric("missing_residual_id", 2, "id")
	logger.SectionEnd("Setup Store with Missing Residuals")

	logger.SectionStart("Attempt Decode with Missing Residuals")
	pairs, scored, err := store.decodeResidualsAndScore(ctx, "cuda", ids, fetcher, yq, cbq, crq, true, true)
	testutil.AssertNotNil(t, err, "expected error due to missing residual")
	testutil.AssertEqual(t, len(scored), len(ids), "scored candidates count")
	logger.SectionEnd("Attempt Decode with Missing Residuals")

	logger.SectionStart("Validate Error Handling")
	_, ok := pairs[2]
	testutil.AssertFalse(t, ok, "missing residual should not be decoded")
	logger.Success("Missing residuals correctly handled with error")
	logger.SectionEnd("Validate Error Handling")
}

func BenchmarkDecodeResidualsAndScoreSmall(b *testing.B) {
	cbcr := make([][2]float32, 8)
	cbcr[0] = [2]float32{0.12, 0.78}
	cbcr[1] = [2]float32{0.18, 0.81}
	cbcr[2] = [2]float32{0.29, 0.74}
	cbcr[3] = [2]float32{0.33, 0.91}
	cbcr[4] = [2]float32{0.41, 0.88}
	cbcr[5] = [2]float32{0.47, 0.95}
	cbcr[6] = [2]float32{0.52, 0.90}
	cbcr[7] = [2]float32{0.59, 0.93}

	store := &Store{
		indexY:    []float32{1.0, 1.6, 2.2, 3.05, 3.6, 4.1, 4.5, 4.8},
		cbcrLocal: cbcr,
	}

	ids := []int{0, 1, 2, 3, 4, 5, 6, 7}
	ctx := context.Background()
	yq, cbq, crq := float32(1.85), float32(0.22), float32(0.87)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, err := store.decodeResidualsAndScore(ctx, "cuda", ids, nil, yq, cbq, crq, true, true); err != nil {
			b.Fatalf("unexpected error: %v", err)
		}
	}
}
