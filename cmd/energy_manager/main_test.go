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

func TestToString(t *testing.T) {
	if toString(42) != "42" {
		t.Fatalf("int")
	}
	if toString(int64(7)) != "7" {
		t.Fatalf("int64")
	}
	if toString("a") != "a" {
		t.Fatalf("string")
	}
	if toString(3.5) != "3.5" {
		t.Fatalf("float")
	}
}
