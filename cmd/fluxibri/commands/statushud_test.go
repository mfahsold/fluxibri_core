package commands

import (
	"strings"
	"testing"
)

func TestStatusHUDContextSummaryIncludesFallback(t *testing.T) {
	h := &StatusHUD{
		contextReady:        true,
		contextDocCount:     3,
		retrievedDocCount:   2,
		contextTokens:       128,
		warpMode:            "warp-core",
		warpDetail:          "tau=0.12",
		warpRefinement:      5,
		warpJoules:          2.5,
		warpFallbackUsed:    true,
		warpFallbackChain:   "warp-core→redissearch",
		warpFallbackReasons: "health:probe failed",
	}
	summary := h.contextSummary()
	if summary == "" {
		t.Fatal("expected non-empty summary")
	}
	checks := []string{
		"fallback=",
		"warp-core→redissearch",
		"{health:probe failed}",
	}
	for _, want := range checks {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary %q missing %q", summary, want)
		}
	}
}

func TestBoolFieldParsesVariousInputs(t *testing.T) {
	tests := []struct {
		name  string
		input any
		value bool
		ok    bool
	}{
		{"bool", true, true, true},
		{"string true", "true", true, true},
		{"string false", "false", false, true},
		{"string one", "1", true, true},
		{"string zero", "0", false, true},
		{"number", 0, false, true},
		{"invalid", "maybe", false, false},
	}
	for _, tt := range tests {
		got, ok := boolField(tt.input)
		if ok != tt.ok || got != tt.value {
			t.Fatalf("%s: boolField(%v) = (%v,%v) want (%v,%v)", tt.name, tt.input, got, ok, tt.value, tt.ok)
		}
	}
}
