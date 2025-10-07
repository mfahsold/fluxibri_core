package warpstore

import "testing"

func TestSearchHintsIsZero(t *testing.T) {
	var hints SearchHints
	if !hints.IsZero() {
		t.Fatalf("expected zero hints")
	}
	hints.ProbeScale = 1.1
	if hints.IsZero() {
		t.Fatalf("expected non-zero when probe scale set")
	}
	hints = SearchHints{CandidateMultiplier: 1.2}
	if hints.IsZero() {
		t.Fatalf("expected non-zero when candidate multiplier set")
	}
}
