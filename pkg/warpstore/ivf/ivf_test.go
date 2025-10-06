package ivf

import (
	"math/rand"
	"testing"
)

func TestIVFBasic(t *testing.T) {
	dims := 128
	nLists := 10
	nProbe := 3
	nVectors := 1000

	// Create test data
	vectors := make([][]float32, nVectors)
	for i := range vectors {
		vectors[i] = make([]float32, dims)
		for d := 0; d < dims; d++ {
			vectors[i][d] = rand.Float32()
		}
	}

	// Create and train IVF
	ivf := NewIVF(dims, nLists, nProbe)
	if err := ivf.Train(vectors, 10); err != nil {
		t.Fatalf("Train failed: %v", err)
	}

	// Add vectors
	for i, vec := range vectors {
		if err := ivf.Add(i, vec); err != nil {
			t.Fatalf("Add failed: %v", err)
		}
	}

	// Search
	query := vectors[0]
	candidates, err := ivf.Search(query, 10, 5, 0)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	// Should return candidates
	if len(candidates) == 0 {
		t.Error("Search returned no candidates")
	}

	// Check stats
	stats := ivf.Stats()
	if stats["totalVectors"].(int) != nVectors {
		t.Errorf("Stats: expected %d vectors, got %d", nVectors, stats["totalVectors"])
	}

	t.Logf("IVF Stats: %+v", stats)
}

func TestIVFEmptyTrainingSet(t *testing.T) {
	ivf := NewIVF(128, 10, 3)
	err := ivf.Train([][]float32{}, 10)
	if err == nil {
		t.Error("Expected error for empty training set")
	}
}

func TestIVFDimensionMismatch(t *testing.T) {
	dims := 128
	ivf := NewIVF(dims, 10, 3)

	// Train with correct dims
	trainVectors := make([][]float32, 100)
	for i := range trainVectors {
		trainVectors[i] = make([]float32, dims)
	}
	if err := ivf.Train(trainVectors, 10); err != nil {
		t.Fatalf("Train failed: %v", err)
	}

	// Try to add vector with wrong dims
	wrongVec := make([]float32, dims+1)
	err := ivf.Add(0, wrongVec)
	if err == nil {
		t.Error("Expected error for dimension mismatch")
	}

	// Try to search with wrong dims
	_, err = ivf.Search(wrongVec, 10, 5, 0)
	if err == nil {
		t.Error("Expected error for dimension mismatch")
	}
}

func BenchmarkIVFTrain(b *testing.B) {
	dims := 128
	nVectors := 10000
	nLists := 100

	// Create training data
	vectors := make([][]float32, nVectors)
	for i := range vectors {
		vectors[i] = make([]float32, dims)
		for d := 0; d < dims; d++ {
			vectors[i][d] = rand.Float32()
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ivf := NewIVF(dims, nLists, 3)
		if err := ivf.Train(vectors, 10); err != nil {
			b.Fatalf("Train failed: %v", err)
		}
	}
}

func BenchmarkIVFSearch(b *testing.B) {
	dims := 128
	nVectors := 10000
	nLists := 100
	nProbe := 10

	// Create and train IVF
	vectors := make([][]float32, nVectors)
	for i := range vectors {
		vectors[i] = make([]float32, dims)
		for d := 0; d < dims; d++ {
			vectors[i][d] = rand.Float32()
		}
	}

	ivf := NewIVF(dims, nLists, nProbe)
	if err := ivf.Train(vectors[:1000], 10); err != nil {
		b.Fatalf("Train failed: %v", err)
	}

	for i, vec := range vectors {
		if err := ivf.Add(i, vec); err != nil {
			b.Fatalf("Add failed: %v", err)
		}
	}

	query := vectors[0]

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := ivf.Search(query, 100, 5, 0)
		if err != nil {
			b.Fatalf("Search failed: %v", err)
		}
	}
}
