package warpstore

import "testing"

func TestFusedQuantisedScore(t *testing.T) {
	store := &Store{
		indexY: []float32{0, 1, 2},
		cbcrQuant: []byte{
			128, 128, // id 0
			255, 0, // id 1
			0, 255, // id 2
		},
		residualMeta: residualVideoMeta{
			CbScale:     2.0,
			CrScale:     3.0,
			FrameWidth:  4,
			FrameHeight: 4,
			Count:       3,
		},
	}

	ids := []int{0, 1, 2}
	yq := float32(0.5)
	cbq := float32(0.25)
	crq := float32(-0.5)

	pairs, scored, err := store.fusedQuantisedScore(ids, yq, cbq, crq, true, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scored) == 0 {
		t.Fatalf("expected scored results")
	}
	if len(pairs) != len(scored) {
		t.Fatalf("pairs/scored mismatch: %d vs %d", len(pairs), len(scored))
	}
	for _, cand := range scored {
		if cand.id < 0 || cand.id >= len(ids) {
			t.Fatalf("candidate id %d out of range", cand.id)
		}
		if _, ok := pairs[cand.id]; !ok {
			t.Fatalf("missing pair for id %d", cand.id)
		}
		if cand.distance < 0 {
			t.Fatalf("distance must be non-negative, got %v", cand.distance)
		}
	}
}

func TestFusedQuantisedScoreWithLocalPairs(t *testing.T) {
	store := &Store{
		indexY: []float32{0, 0.5, 1.0},
		cbcrLocal: [][2]float32{
			{0.1, -0.2},
			{0.2, 0.3},
			{-0.4, 0.5},
		},
		residualMeta: residualVideoMeta{Count: 0},
	}

	ids := []int{0, 1, 2}
	pairs, scored, err := store.fusedQuantisedScore(ids, 0.25, 0.0, 0.0, true, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scored) != len(ids) {
		t.Fatalf("expected %d scored candidates, got %d", len(ids), len(scored))
	}
	for _, cand := range scored {
		if _, ok := pairs[cand.id]; !ok {
			t.Fatalf("missing residual pair for id %d", cand.id)
		}
	}
}
