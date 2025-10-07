// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"context"
	"math"
	"testing"
)

func TestDecodeResidualsAndScoreSmall(t *testing.T) {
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

	pairs, scored, err := store.decodeResidualsAndScore(ctx, "cuda", ids, nil, yq, cbq, crq, true, true)
	if err != nil {
		t.Fatalf("decodeResidualsAndScore returned error: %v", err)
	}
	if len(scored) != len(ids) {
		t.Fatalf("expected %d scored candidates, got %d", len(ids), len(scored))
	}

	for id, pair := range store.cbcrLocal {
		got, ok := pairs[id]
		if !ok {
			t.Fatalf("expected cbcrLocal pair for id %d to be returned", id)
		}
		if got != pair {
			t.Fatalf("expected pair %v for id %d, got %v", pair, id, got)
		}
	}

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
		if !ok {
			t.Fatalf("unexpected candidate id %d returned", cand.id)
		}
		if diff := math.Abs(cand.distance - want); diff > 1e-6 {
			t.Errorf("candidate %d distance = %.8f, want %.8f (diff %.8f)", cand.id, cand.distance, want, diff)
		}
		if i > 0 && cand.distance < lastDistance-1e-9 {
			t.Errorf("distances not sorted ascending: prev %.8f, current %.8f", lastDistance, cand.distance)
		}
		lastDistance = cand.distance
	}
}

func TestDecodeResidualsAndScoreMissingResiduals(t *testing.T) {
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

	pairs, scored, err := store.decodeResidualsAndScore(ctx, "cuda", ids, fetcher, yq, cbq, crq, true, true)
	if err == nil {
		t.Fatalf("expected error due to missing residual, got nil")
	}
	if len(scored) != len(ids) {
		t.Fatalf("expected %d scored candidates, got %d", len(ids), len(scored))
	}
	if _, ok := pairs[2]; ok {
		t.Fatalf("unexpected residual decoded for missing id 2")
	}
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
