package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseWorkers(t *testing.T) {
	data := `worker_small:
  ip: 1.1.1.1
worker_big:
  ip: 1.1.1.2
orchestrator:
  ip: 1.1.1.3
`
	dir := t.TempDir()
	path := filepath.Join(dir, "nodes.yaml")
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatalf("write yaml: %v", err)
	}
	workers, err := parseWorkers(path)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	expected := map[string]bool{"worker_small": true, "worker_big": true}
	if len(workers) != len(expected) {
		t.Fatalf("expected %d workers, got %d", len(expected), len(workers))
	}
	for _, w := range workers {
		if !expected[w] {
			t.Fatalf("unexpected worker %s", w)
		}
		delete(expected, w)
	}
	if len(expected) != 0 {
		t.Fatalf("missing workers %v", expected)
	}
}
