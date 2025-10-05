// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

import "testing"

func TestBuildAndRetrieve(t *testing.T) {
	tokens := make([]int, 10)
	y := make([]float32, len(tokens))
	for i := range tokens {
		tokens[i] = i
		y[i] = float32(i)
	}
	hc := BuildTree(tokens, y)
	if hc.Root == nil || len(hc.Leaves) == 0 {
		t.Fatalf("tree not built")
	}
	if hc.Root.Summary == nil || len(hc.Root.Children) == 0 {
		t.Fatalf("expected root summaries")
	}
	out := hc.Retrieve(6)
	if len(out) == 0 || out[0] != 4 {
		t.Fatalf("retrieve returned unexpected tokens: %v", out)
	}
	nearest := hc.NearestTokens(5.5, 3)
	if len(nearest) != 3 || nearest[0] != 4 {
		t.Fatalf("nearest tokens mismatch: %v", nearest)
	}
	cands := hc.Candidates(5.5, 2, 0.25)
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(cands))
	}
	if cands[0].ShouldRefine {
		t.Fatalf("first candidate should not require refinement: %+v", cands[0])
	}
	if !cands[1].ShouldRefine {
		t.Fatalf("second candidate should require refinement: %+v", cands[1])
	}
	if len(cands[0].Path) == 0 || cands[0].Path[0] != 0 {
		t.Fatalf("expected path to include root: %+v", cands[0])
	}
	if cands[0].Path[len(cands[0].Path)-1] != cands[0].LeafID {
		t.Fatalf("path should end with leaf id: %+v", cands[0])
	}
	if cands[0].SummaryCached {
		t.Fatalf("summary cached flag should be false without cache: %+v", cands[0])
	}
}

type stubSummaryCache struct {
	summaries map[int][]float32
	reads     map[int]int
}

func newStubSummaryCache() *stubSummaryCache {
	return &stubSummaryCache{summaries: make(map[int][]float32), reads: make(map[int]int)}
}

func (s *stubSummaryCache) GetSummary(nodeID int) ([]float32, bool) {
	if s == nil {
		return nil, false
	}
	s.reads[nodeID]++
	if sum, ok := s.summaries[nodeID]; ok {
		dup := make([]float32, len(sum))
		copy(dup, sum)
		return dup, true
	}
	return nil, false
}

func (s *stubSummaryCache) SetSummary(nodeID int, summary []float32) error {
	if s == nil {
		return nil
	}
	dup := make([]float32, len(summary))
	copy(dup, summary)
	s.summaries[nodeID] = dup
	return nil
}

func (s *stubSummaryCache) GetLeafTokens(int) ([]int, bool) { return nil, false }
func (s *stubSummaryCache) SetLeafTokens(int, []int) error  { return nil }

func TestCandidatesMarksCacheHits(t *testing.T) {
	tokens := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	y := make([]float32, len(tokens))
	for i := range tokens {
		y[i] = float32(i)
	}
	hc := BuildTree(tokens, y)
	if len(hc.Root.Children) == 0 {
		t.Fatalf("expected children in context tree")
	}
	cache := newStubSummaryCache()
	child := hc.Root.Children[0]
	cache.SetSummary(child.ID, []float32{child.Summary[0]})
	child.Summary = nil
	hc.WithCache(cache)
	cands := hc.Candidates(float32(child.Leaf.Tokens[0]), 1, 0)
	if len(cands) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(cands))
	}
	if !cands[0].SummaryCached {
		t.Fatalf("expected summary cached flag to be true: %+v", cands[0])
	}
	if cache.reads[child.ID] == 0 {
		t.Fatalf("expected cache to be consulted")
	}
}
