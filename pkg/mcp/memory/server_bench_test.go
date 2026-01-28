package memory

import (
	"math/rand"
	"strconv"
	"testing"
)

func BenchmarkCosineSimilarity(b *testing.B) {
	sizes := []int{768, 1536, 4096}

	for _, size := range sizes {
		v1 := make([]float32, size)
		v2 := make([]float32, size)
		for i := 0; i < size; i++ {
			v1[i] = rand.Float32()
			v2[i] = rand.Float32()
		}

		b.Run(strconv.Itoa(size), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				cosineSimilarity(v1, v2)
			}
		})
	}
}

func TestCosineSimilarity_EdgeCases(t *testing.T) {
	v1 := []float32{0, 0, 0}
	v2 := []float32{1, 2, 3}
	if score := cosineSimilarity(v1, v2); score != 0 {
		t.Errorf("expected 0 for zero vector, got %f", score)
	}

	v3 := []float32{1, 2, 3}
	if score := cosineSimilarity(v2, v3); score < 0.999 {
		t.Errorf("expected ~1 for identical vectors, got %f", score)
	}

	v4 := []float32{1, 0}
	v5 := []float32{0, 1}
	if score := cosineSimilarity(v4, v5); score != 0 {
		t.Errorf("expected 0 for orthogonal vectors, got %f", score)
	}
}
