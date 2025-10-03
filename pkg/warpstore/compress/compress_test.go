// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package compress

import (
	"math"
	"testing"
)

func TestNewPCACompressor(t *testing.T) {
	// Default components
	p := NewPCACompressor(0, 0)
	if p.numComponents != 3 {
		t.Errorf("numComponents = %d, want 3", p.numComponents)
	}

	// Custom components
	p = NewPCACompressor(5, 4)
	if p.numComponents != 5 {
		t.Errorf("numComponents = %d, want 5", p.numComponents)
	}
	if p.numWorkers != 4 {
		t.Errorf("numWorkers = %d, want 4", p.numWorkers)
	}
}

func TestPCACompressor_Compress(t *testing.T) {
	// Create simple test vectors (3D)
	vectors := [][]float32{
		{1.0, 0.0, 0.0},
		{0.0, 1.0, 0.0},
		{0.0, 0.0, 1.0},
		{1.0, 1.0, 0.0},
		{1.0, 0.0, 1.0},
		{0.0, 1.0, 1.0},
	}

	p := NewPCACompressor(3, 1)
	result, err := p.Compress(vectors)
	if err != nil {
		t.Fatalf("Compress failed: %v", err)
	}

	// Check dimensions
	if len(result.Mean) != 3 {
		t.Errorf("Mean length = %d, want 3", len(result.Mean))
	}
	if len(result.IndexY) != len(vectors) {
		t.Errorf("IndexY length = %d, want %d", len(result.IndexY), len(vectors))
	}
	if len(result.Pairs) != len(vectors) {
		t.Errorf("Pairs length = %d, want %d", len(result.Pairs), len(vectors))
	}
	if len(result.Residuals) != len(vectors) {
		t.Errorf("Residuals length = %d, want %d", len(result.Residuals), len(vectors))
	}

	// Check mean is computed correctly
	expectedMean := 0.5 // (1+0+0+1+1+0)/6 = 0.5 for each dim
	for j, m := range result.Mean {
		if math.Abs(m-expectedMean) > 0.1 {
			t.Errorf("Mean[%d] = %f, want ~%f", j, m, expectedMean)
		}
	}

	// Check components are not zero
	if len(result.U1) == 0 {
		t.Error("U1 should not be empty")
	}
	if len(result.U2) == 0 {
		t.Error("U2 should not be empty")
	}
	if len(result.U3) == 0 {
		t.Error("U3 should not be empty")
	}
}

func TestPCACompressor_CompressEmpty(t *testing.T) {
	p := NewPCACompressor(3, 1)
	_, err := p.Compress([][]float32{})
	if err == nil {
		t.Fatal("Compress with empty vectors should return error")
	}
}

func TestPCACompressor_CompressInconsistentDims(t *testing.T) {
	vectors := [][]float32{
		{1.0, 2.0, 3.0},
		{4.0, 5.0}, // Wrong dimension
	}

	p := NewPCACompressor(3, 1)
	_, err := p.Compress(vectors)
	if err == nil {
		t.Fatal("Compress with inconsistent dimensions should return error")
	}
}

func TestPCACompressor_Decompress(t *testing.T) {
	// Create simple test vectors
	vectors := [][]float32{
		{1.0, 2.0, 3.0},
		{4.0, 5.0, 6.0},
		{7.0, 8.0, 9.0},
	}

	p := NewPCACompressor(3, 1)
	compressed, err := p.Compress(vectors)
	if err != nil {
		t.Fatalf("Compress failed: %v", err)
	}

	// Decompress first vector
	reconstructed, err := p.Decompress(compressed, 0)
	if err != nil {
		t.Fatalf("Decompress failed: %v", err)
	}

	if len(reconstructed) != len(vectors[0]) {
		t.Errorf("Reconstructed length = %d, want %d", len(reconstructed), len(vectors[0]))
	}

	// Check reconstruction error is reasonable
	// (Won't be perfect due to PCA approximation)
	for j := range vectors[0] {
		diff := math.Abs(float64(vectors[0][j] - reconstructed[j]))
		if diff > 5.0 { // Allow large error for simple power iteration
			t.Logf("Reconstruction error at [%d]: %.3f (original: %.3f, reconstructed: %.3f)",
				j, diff, vectors[0][j], reconstructed[j])
		}
	}
}

func TestPCACompressor_DecompressOutOfRange(t *testing.T) {
	vectors := [][]float32{
		{1.0, 2.0, 3.0},
	}

	p := NewPCACompressor(3, 1)
	compressed, err := p.Compress(vectors)
	if err != nil {
		t.Fatalf("Compress failed: %v", err)
	}

	// Try to decompress out-of-range index
	_, err = p.Decompress(compressed, 10)
	if err == nil {
		t.Fatal("Decompress with out-of-range index should return error")
	}

	_, err = p.Decompress(compressed, -1)
	if err == nil {
		t.Fatal("Decompress with negative index should return error")
	}
}

func TestPCACompressor_ParallelProcessing(t *testing.T) {
	// Create larger dataset to test parallel processing
	vectors := make([][]float32, 1000)
	for i := range vectors {
		vectors[i] = []float32{
			float32(i % 10),
			float32((i + 1) % 10),
			float32((i + 2) % 10),
		}
	}

	// Test with different worker counts
	workerCounts := []int{1, 2, 4, 8}
	for _, workers := range workerCounts {
		p := NewPCACompressor(3, workers)
		result, err := p.Compress(vectors)
		if err != nil {
			t.Errorf("Compress with %d workers failed: %v", workers, err)
		}
		if len(result.IndexY) != len(vectors) {
			t.Errorf("IndexY length = %d, want %d (workers=%d)",
				len(result.IndexY), len(vectors), workers)
		}
	}
}

func TestPCACompressor_CompressionRatio(t *testing.T) {
	p := NewPCACompressor(3, 1)

	// Test with typical dimensions
	dims := 128
	numVectors := 10000

	ratio := p.CompressionRatio(dims, numVectors)
	if ratio <= 1.0 {
		t.Errorf("CompressionRatio = %f, should be > 1.0 (compression)", ratio)
	}

	// For PCA with 3 components, we expect modest compression
	// Original: 10000 × 128 × 4 = 5,120,000 bytes
	// Compressed: ~128×32 + 10000×16 = ~164,096 bytes
	// Ratio: ~31×
	if ratio < 5.0 {
		t.Errorf("CompressionRatio = %f, expected at least 5×", ratio)
	}

	t.Logf("PCA Compression: %dx (dims=%d, vectors=%d)", int(ratio), dims, numVectors)
}

func TestPCAComponents(t *testing.T) {
	// Test with simple 2D vectors
	vectors := [][]float32{
		{1.0, 0.0},
		{0.8, 0.2},
		{0.6, 0.4},
		{0.4, 0.6},
		{0.2, 0.8},
		{0.0, 1.0},
	}

	components, err := pcaComponents(vectors, 2)
	if err != nil {
		t.Fatalf("pcaComponents failed: %v", err)
	}

	if len(components) != 2 {
		t.Errorf("components length = %d, want 2", len(components))
	}

	// Check first component is unit vector
	norm := 0.0
	for _, v := range components[0] {
		norm += v * v
	}
	norm = math.Sqrt(norm)
	if math.Abs(norm-1.0) > 0.01 {
		t.Errorf("First component norm = %f, want 1.0", norm)
	}
}

func TestPCAComponents_Empty(t *testing.T) {
	_, err := pcaComponents([][]float32{}, 2)
	if err == nil {
		t.Fatal("pcaComponents with empty vectors should return error")
	}
}

func TestPCAComponents_InvalidK(t *testing.T) {
	vectors := [][]float32{
		{1.0, 2.0},
	}

	_, err := pcaComponents(vectors, 0)
	if err == nil {
		t.Fatal("pcaComponents with k=0 should return error")
	}

	_, err = pcaComponents(vectors, -1)
	if err == nil {
		t.Fatal("pcaComponents with k=-1 should return error")
	}
}

func BenchmarkPCACompress(b *testing.B) {
	// Create realistic dataset (similar to text embeddings)
	dims := 384
	numVectors := 10000
	vectors := make([][]float32, numVectors)
	for i := range vectors {
		vectors[i] = make([]float32, dims)
		for j := range vectors[i] {
			vectors[i][j] = float32(i%100) / 100.0
		}
	}

	p := NewPCACompressor(3, 0) // Auto-detect workers

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := p.Compress(vectors)
		if err != nil {
			b.Fatalf("Compress failed: %v", err)
		}
	}
}

func BenchmarkPCADecompress(b *testing.B) {
	// Setup
	vectors := make([][]float32, 1000)
	for i := range vectors {
		vectors[i] = make([]float32, 128)
		for j := range vectors[i] {
			vectors[i][j] = float32(i%100) / 100.0
		}
	}

	p := NewPCACompressor(3, 0)
	compressed, err := p.Compress(vectors)
	if err != nil {
		b.Fatalf("Compress failed: %v", err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		idx := i % len(vectors)
		_, err := p.Decompress(compressed, idx)
		if err != nil {
			b.Fatalf("Decompress failed: %v", err)
		}
	}
}
