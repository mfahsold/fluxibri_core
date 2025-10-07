package latent

import (
	"math"
	"testing"
)

func TestSimpleTextEmbeddingLengthAndNorm(t *testing.T) {
	dim := 16
	vec := SimpleTextEmbedding("hello world", dim)
	if len(vec) != dim {
		t.Fatalf("expected vector length %d, got %d", dim, len(vec))
	}
	var norm float64
	for _, v := range vec {
		norm += float64(v * v)
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		t.Fatalf("expected non-zero norm")
	}
	if math.Abs(norm-1) > 1e-5 {
		t.Fatalf("expected normalized vector, norm=%f", norm)
	}
}

func TestSimpleTextEmbeddingHandlesZeroDim(t *testing.T) {
	if vec := SimpleTextEmbedding("text", 0); vec != nil {
		t.Fatalf("expected nil slice for zero dimension, got %v", vec)
	}
}
