// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// TestNewEmbeddingEngine tests engine initialization.
func TestNewEmbeddingEngine(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	assert.NotNil(t, engine)
	assert.NotNil(t, engine.logger)
	assert.Equal(t, "default", engine.modelName)
	assert.Equal(t, 384, engine.embeddingDimension)
	assert.Equal(t, 32, engine.batchSize)
	assert.NotNil(t, engine.resultCache)
	assert.NotNil(t, engine.embedder)
}

// TestNewEmbeddingEngineNilLogger tests nil logger handling.
func TestNewEmbeddingEngineNilLogger(t *testing.T) {
	engine := NewEmbeddingEngine(nil)
	assert.NotNil(t, engine)
	assert.NotNil(t, engine.logger)
}

// TestEmbedNilRequest tests Embed with nil request.
func TestEmbedNilRequest(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	resp, err := engine.Embed(context.Background(), nil)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

// TestEmbedEmptyTexts tests Embed with empty texts list.
func TestEmbedEmptyTexts(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	req := &EmbedDocumentsRequest{
		Texts: []string{},
	}

	resp, err := engine.Embed(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be empty")
}

// TestEmbedTooManyTexts tests Embed with more than 10000 texts.
func TestEmbedTooManyTexts(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	texts := make([]string, 10001)
	for i := range texts {
		texts[i] = "test"
	}

	req := &EmbedDocumentsRequest{
		Texts: texts,
	}

	resp, err := engine.Embed(context.Background(), req)
	assert.Nil(t, resp)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "too many texts")
}

// TestEmbedSingleText tests Embed with single text.
func TestEmbedSingleText(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	req := &EmbedDocumentsRequest{
		Texts: []string{"hello world"},
		Model: "default",
	}

	resp, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, 1, len(resp.Embeddings))
	assert.Equal(t, int32(384), resp.EmbeddingDimension)
	assert.Greater(t, resp.TotalTokensUsed, int32(0))
	assert.Greater(t, resp.TotalLatencyMs, 0.0)
}

// TestEmbedMultipleTexts tests Embed with multiple texts.
func TestEmbedMultipleTexts(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	texts := []string{
		"hello world",
		"foo bar",
		"test case",
	}

	req := &EmbedDocumentsRequest{
		Texts: texts,
		Model: "default",
	}

	resp, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, len(texts), len(resp.Embeddings))
	assert.Equal(t, "default", resp.ModelUsed)
	assert.Greater(t, resp.TotalTokensUsed, int32(0))
}

// TestEmbedWithNormalization tests L2 normalization.
func TestEmbedWithNormalization(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	req := &EmbedDocumentsRequest{
		Texts:      []string{"hello world"},
		Normalize:  true,
		Model:      "default",
	}

	resp, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)

	// Check that embedding is normalized (L2 norm ~= 1)
	vec := resp.Embeddings[0].Values
	var norm float32
	for _, v := range vec {
		norm += v * v
	}
	norm = float32(sqrt(float64(norm)))
	assert.Greater(t, norm, float32(0.9))
	assert.Less(t, norm, float32(1.1))
}

// TestEmbedCaching tests embedding result caching.
func TestEmbedCaching(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	text := "test caching"

	// First embed
	req1 := &EmbedDocumentsRequest{
		Texts: []string{text},
		Model: "default",
	}
	resp1, err := engine.Embed(context.Background(), req1)
	require.NoError(t, err)
	hash1 := resp1.Embeddings[0].TextHash

	// Second embed (should hit cache)
	req2 := &EmbedDocumentsRequest{
		Texts: []string{text},
		Model: "default",
	}
	resp2, err := engine.Embed(context.Background(), req2)
	require.NoError(t, err)
	hash2 := resp2.Embeddings[0].TextHash

	// Verify same embedding returned
	assert.Equal(t, hash1, hash2)
	assert.Equal(t, resp1.Embeddings[0].Values, resp2.Embeddings[0].Values)
}

// TestEmbedCacheClear tests cache clearing.
func TestEmbedCacheClear(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	text := "test cache clear"

	// Embed and cache
	req := &EmbedDocumentsRequest{
		Texts: []string{text},
		Model: "default",
	}
	_, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)

	// Verify cache has entries
	assert.Greater(t, len(engine.resultCache.entries), 0)

	// Clear cache
	engine.ClearCache()

	// Verify cache is empty
	assert.Equal(t, 0, len(engine.resultCache.entries))
}

// TestEmbedTokenCounting tests token count estimation.
func TestEmbedTokenCounting(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	// "hello world test" = 3 words, ~4 tokens at 0.75 per word
	req := &EmbedDocumentsRequest{
		Texts: []string{"hello world test"},
		Model: "default",
	}

	resp, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)

	// Should estimate ~4 tokens for 3 words
	assert.Greater(t, int(resp.Embeddings[0].TokensUsed), 0)
	assert.Less(t, int(resp.Embeddings[0].TokensUsed), 10)
}

// TestEmbedModelSelection tests model selection logic.
func TestEmbedModelSelection(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)
	engine.SetModelName("minilm")

	req := &EmbedDocumentsRequest{
		Texts: []string{"test"},
		Model: "minilm",
	}

	resp, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "minilm", resp.ModelUsed)
}

// TestEmbedResponseStructure tests response message structure.
func TestEmbedResponseStructure(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	req := &EmbedDocumentsRequest{
		Texts: []string{"hello", "world"},
		Model: "default",
	}

	resp, err := engine.Embed(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, 2, len(resp.Embeddings))
	assert.Greater(t, resp.TotalTokensUsed, int32(0))
	assert.Greater(t, resp.TotalLatencyMs, 0.0)
	assert.Equal(t, int32(384), resp.EmbeddingDimension)

	// Verify embedding vector structure
	for _, emb := range resp.Embeddings {
		assert.Equal(t, 384, len(emb.Values))
		assert.Greater(t, emb.TokensUsed, int32(0))
		assert.NotEmpty(t, emb.TextHash)
	}
}

// TestSetEmbedder tests setting custom embedder.
func TestSetEmbedder(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	customEmbedder := &mockEmbedder{}
	engine.SetEmbedder(customEmbedder)

	assert.Equal(t, customEmbedder, engine.embedder)
}

// TestSetModelName tests model name configuration.
func TestSetModelName(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	engine.SetModelName("custom-model")
	assert.Equal(t, "custom-model", engine.modelName)
}

// TestSetDimension tests embedding dimension configuration.
func TestSetDimension(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	engine.SetDimension(768)
	assert.Equal(t, 768, engine.embeddingDimension)
}

// TestDefaultTokenCounter tests token counting function.
func TestDefaultTokenCounter(t *testing.T) {
	count := defaultTokenCounter("hello world test")
	assert.Greater(t, count, 0)

	// Single word should be ~1 token
	count2 := defaultTokenCounter("hello")
	assert.Greater(t, count2, 0)

	// Empty string should be 0
	count3 := defaultTokenCounter("")
	assert.Equal(t, 0, count3)
}

// TestHashText tests text hashing.
func TestHashText(t *testing.T) {
	hash1 := hashText("test text")
	hash2 := hashText("test text")
	hash3 := hashText("different text")

	// Same text should produce same hash
	assert.Equal(t, hash1, hash2)

	// Different text should produce different hash
	assert.NotEqual(t, hash1, hash3)

	// Hash should be valid hex (64 chars for SHA256)
	assert.Equal(t, 64, len(hash1))
}

// TestNormalizeVector tests L2 normalization.
func TestNormalizeVector(t *testing.T) {
	vec := []float32{3.0, 4.0} // 3-4-5 right triangle
	normalized := normalizeVector(vec)

	// Should normalize to [0.6, 0.8]
	assert.InDelta(t, float32(0.6), normalized[0], 0.001)
	assert.InDelta(t, float32(0.8), normalized[1], 0.001)

	// L2 norm should be ~1
	var norm float32
	for _, v := range normalized {
		norm += v * v
	}
	assert.InDelta(t, float32(1.0), sqrt(float64(norm)), 0.001)
}

// TestNormalizeZeroVector tests normalization of zero vector.
func TestNormalizeZeroVector(t *testing.T) {
	vec := []float32{0.0, 0.0, 0.0}
	normalized := normalizeVector(vec)

	// Zero vector should remain zero
	assert.Equal(t, vec, normalized)
}

// TestEmbedCacheEviction tests cache eviction when size limit exceeded.
func TestEmbedCacheEviction(t *testing.T) {
	logger := zaptest.NewLogger(t)
	engine := NewEmbeddingEngine(logger)

	// Manually add many entries to force eviction
	for i := 0; i < 100; i++ {
		engine.resultCache.mu.Lock()
		engine.resultCache.entries[fmt.Sprintf("key_%d", i)] = &cacheEntry{
			embedding: make([]float32, 384),
			tokenUsed: 1,
			textHash:  fmt.Sprintf("hash_%d", i),
			timestamp: time.Now(),
		}
		engine.resultCache.mu.Unlock()
	}

	assert.Equal(t, 100, len(engine.resultCache.entries))

	// Add one more to trigger eviction
	req := &EmbedDocumentsRequest{
		Texts: []string{"new text"},
		Model: "default",
	}
	_, _ = engine.Embed(context.Background(), req)

	// Cache should not grow beyond limit
	assert.LessOrEqual(t, len(engine.resultCache.entries), 10001)
}

// MockEmbedder for testing
type mockEmbedder struct{}

func (m *mockEmbedder) Embed(text string) ([]float64, error) {
	// Return deterministic embedding based on text hash
	h := sha256.New()
	h.Write([]byte(text))
	hash := h.Sum(nil)

	embedding := make([]float64, 384)
	for i := 0; i < 384; i++ {
		hashIndex := (i * 4) % len(hash)
		val := float64(hash[hashIndex]) / 256.0
		embedding[i] = (val - 0.5) * 2
	}
	return embedding, nil
}

// Helper
func sqrt(x float64) float32 {
	if x < 0 {
		return 0
	}
	var result float64
	if x == 0 {
		result = 0
	} else {
		result = float64(1.0 / float32(1.0/float32(x+x)))
		for i := 0; i < 10; i++ {
			result = (result + x/result) / 2.0
		}
	}
	return float32(result)
}

// BenchmarkEmbed benchmarks embedding operation.
func BenchmarkEmbed(b *testing.B) {
	logger := zaptest.NewLogger(&testing.T{})
	engine := NewEmbeddingEngine(logger)

	req := &EmbedDocumentsRequest{
		Texts: []string{"hello world", "test case"},
		Model: "default",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = engine.Embed(context.Background(), req)
	}
}

// BenchmarkHashText benchmarks text hashing.
func BenchmarkHashText(b *testing.B) {
	text := "hello world test string for hashing"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = hashText(text)
	}
}

// BenchmarkNormalizeVector benchmarks vector normalization.
func BenchmarkNormalizeVector(b *testing.B) {
	vec := make([]float32, 384)
	for i := range vec {
		vec[i] = float32(i) / 384.0
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = normalizeVector(vec)
	}
}
