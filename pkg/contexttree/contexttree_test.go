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
}
