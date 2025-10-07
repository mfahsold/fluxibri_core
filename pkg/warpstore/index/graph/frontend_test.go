package graph

import "testing"

func TestFrontendLinearSearch(t *testing.T) {
	front, err := NewFrontend(1, Options{Mode: "linear"})
	if err != nil {
		t.Fatalf("NewFrontend linear: %v", err)
	}
	vectors := make([][]float32, 10)
	ids := make([]int, 10)
	for i := range vectors {
		vectors[i] = []float32{float32(i)}
		ids[i] = i
	}
	if err := front.Build(vectors, ids); err != nil {
		t.Fatalf("Build linear: %v", err)
	}
	resultIDs, _, err := front.Search([]float32{4.2}, 3)
	if err != nil {
		t.Fatalf("Search linear: %v", err)
	}
	found := false
	for _, id := range resultIDs {
		if id == 4 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected to retrieve id 4, got %v", resultIDs)
	}
}

func TestFrontendHNSWSearch(t *testing.T) {
	opts := Options{
		Mode:               "hnsw",
		HNSWM:              8,
		HNSWEfConstruction: 64,
		HNSWEfSearch:       16,
		HNSWSeed:           123,
	}
	front, err := NewFrontend(1, opts)
	if err != nil {
		t.Fatalf("NewFrontend hnsw: %v", err)
	}
	vectors := make([][]float32, 100)
	ids := make([]int, 100)
	for i := range vectors {
		vectors[i] = []float32{float32(i)}
		ids[i] = i
	}
	if err := front.Build(vectors, ids); err != nil {
		t.Fatalf("Build hnsw: %v", err)
	}
	query := []float32{49.7}
	resultIDs, _, err := front.Search(query, 3)
	if err != nil {
		t.Fatalf("Search hnsw: %v", err)
	}
	if len(resultIDs) == 0 {
		t.Fatalf("expected at least one result")
	}
	found := false
	for _, id := range resultIDs {
		if id == 49 || id == 50 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected to retrieve id near 49/50, got %v", resultIDs)
	}
}
