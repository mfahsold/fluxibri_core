package main

import "testing"

func TestDetermineMode(t *testing.T) {
	cfg := config{ecoThresh: 20, perfThresh: 70, ecoPV: 30, perfPV: 200}
	if determineMode(cfg, 10, 10) != "eco" {
		t.Fatalf("expected eco")
	}
	if determineMode(cfg, 250, 80) != "performance" {
		t.Fatalf("expected performance")
	}
	if determineMode(cfg, 100, 50) != "balanced" {
		t.Fatalf("expected balanced")
	}
}
