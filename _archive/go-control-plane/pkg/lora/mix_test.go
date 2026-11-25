// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package lora

import "testing"

// mockStore implements the Searcher interface for tests.
type mockStore struct {
	query   string
	results []string
}

func (m *mockStore) Search(q string, topK int) []string {
	m.query = q
	if len(m.results) > topK {
		return m.results[:topK]
	}
	return m.results
}

func TestMixAdapters(t *testing.T) {
	a1 := Adapter{1, 2, 3}
	a2 := Adapter{4, 5, 6}
	weights := []float32{0.5, 0.5}
	res := MixAdapters([]Adapter{a1, a2}, weights)
	expect := Adapter{2.5, 3.5, 4.5}
	for i := range res {
		if res[i] != expect[i] {
			t.Fatalf("got %v want %v", res, expect)
		}
	}
}

func TestSelectWeights(t *testing.T) {
	store := &mockStore{results: []string{"abc abc"}}
	target := []float32{1, 0}
	cand1 := embed("abc")
	cand2 := embed("abd")
	weights := SelectWeights(target, store, [][]float32{cand1, cand2})
	if len(weights) != 2 {
		t.Fatalf("expected 2 weights, got %d", len(weights))
	}
	if weights[0] <= weights[1] {
		t.Fatalf("expected first weight > second, got %v", weights)
	}
	if store.query == "" {
		t.Fatalf("store.Search not called")
	}
}
