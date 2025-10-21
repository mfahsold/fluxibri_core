// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"go.uber.org/zap"
)

// EmbeddingEngine implements Tool 5: EmbedDocuments
// It provides vectorization services for arbitrary text inputs.
// Supports multiple embedding models and efficient batch processing.
type EmbeddingEngine struct {
	logger             *zap.Logger
	embedder           embedding.Embedder
	modelName          string
	embeddingDimension int
	tokenCounterFunc   TokenCounterFunc
	batchSize          int
	resultCache        *embeddingCache
	mu                 sync.RWMutex
}

// TokenCounterFunc is a function type for estimating token counts.
// Default implementation uses a simple heuristic (words / 0.75).
type TokenCounterFunc func(text string) int

// embeddingCache stores embedding results with expiration.
type embeddingCache struct {
	mu      sync.RWMutex
	entries map[string]*cacheEntry
	maxAge  time.Duration
}

type cacheEntry struct {
	embedding []float32
	tokenUsed int
	textHash  string
	timestamp time.Time
}

// NewEmbeddingEngine creates a new embedding engine with a default embedder.
// If no embedder is available in the environment, it creates a stub that
// returns deterministic embeddings for testing purposes.
func NewEmbeddingEngine(logger *zap.Logger) *EmbeddingEngine {
	if logger == nil {
		logger = zap.NewNop()
	}

	engine := &EmbeddingEngine{
		logger:             logger,
		modelName:          "default",
		embeddingDimension: 384, // Default for common models like MiniLM
		batchSize:          32,
		tokenCounterFunc:   defaultTokenCounter,
		resultCache: &embeddingCache{
			entries: make(map[string]*cacheEntry),
			maxAge:  15 * time.Minute,
		},
	}

	// Try to initialize embedder from environment
	// For Phase 2, we use a stub; Phase 3 will add actual embedding service integration
	engine.embedder = newStubEmbedder()

	engine.logger.Info("EmbeddingEngine initialized",
		zap.String("model", engine.modelName),
		zap.Int("dimension", engine.embeddingDimension),
		zap.Int("batch_size", engine.batchSize),
	)

	return engine
}

// Embed implements the EmbedDocuments RPC.
// Vectorizes one or more texts and returns their embeddings with metadata.
func (e *EmbeddingEngine) Embed(ctx context.Context, req *EmbedDocumentsRequest) (*EmbedDocumentsResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("embed request cannot be nil")
	}

	if len(req.Texts) == 0 {
		return nil, fmt.Errorf("texts list cannot be empty")
	}

	if len(req.Texts) > 10000 {
		return nil, fmt.Errorf("too many texts (max 10000, got %d)", len(req.Texts))
	}

	startTime := time.Now()

	// Use specified model or default
	model := req.Model
	if model == "" || model == "default" {
		model = e.modelName
	}

	// Process embeddings
	response := &EmbedDocumentsResponse{
		Embeddings:         make([]*EmbeddingVector, 0, len(req.Texts)),
		ModelUsed:          model,
		EmbeddingDimension: int32(e.embeddingDimension),
	}

	totalTokens := 0
	hasher := sha256.New()

	for _, text := range req.Texts {
		// Check cache first
		textHash := hashText(text)
		cached, found := e.getCachedEmbedding(textHash)
		if found {
			response.Embeddings = append(response.Embeddings, &EmbeddingVector{
				Values:     cached.embedding,
				TokensUsed: int32(cached.tokenUsed),
				TextHash:   cached.textHash,
			})
			totalTokens += cached.tokenUsed
			continue
		}

		// Compute new embedding
		embedding, err := e.computeEmbedding(text, model)
		if err != nil {
			e.logger.Warn("Failed to compute embedding for text",
				zap.String("model", model),
				zap.Error(err),
			)
			// Graceful degradation: use zero vector on error
			embedding = make([]float32, e.embeddingDimension)
		}

		// Compute token count
		tokenCount := e.tokenCounterFunc(text)
		totalTokens += tokenCount

		// Normalize if requested
		if req.Normalize {
			embedding = normalizeVector(embedding)
		}

		// Create embedding vector
		vec := &EmbeddingVector{
			Values:     embedding,
			TokensUsed: int32(tokenCount),
			TextHash:   textHash,
		}
		response.Embeddings = append(response.Embeddings, vec)

		// Cache for future requests
		e.cacheEmbedding(textHash, embedding, tokenCount, textHash)
	}

	response.TotalTokensUsed = int32(totalTokens)
	response.TotalLatencyMs = time.Since(startTime).Seconds() * 1000

	e.logger.Info("Embedding batch completed",
		zap.Int("count", len(req.Texts)),
		zap.String("model", model),
		zap.Int32("total_tokens", response.TotalTokensUsed),
		zap.Float64("latency_ms", response.TotalLatencyMs),
	)

	return response, nil
}

// computeEmbedding computes the embedding for a single text.
func (e *EmbeddingEngine) computeEmbedding(text string, model string) ([]float32, error) {
	// Call the embedder
	embedding, err := e.embedder.Embed(text)
	if err != nil {
		return nil, fmt.Errorf("embedder failed: %w", err)
	}

	// Convert float64 to float32
	result := make([]float32, len(embedding))
	for i, v := range embedding {
		result[i] = float32(v)
	}

	return result, nil
}

// getCachedEmbedding retrieves a cached embedding if available and fresh.
func (e *EmbeddingEngine) getCachedEmbedding(textHash string) (*cacheEntry, bool) {
	e.resultCache.mu.RLock()
	defer e.resultCache.mu.RUnlock()

	entry, found := e.resultCache.entries[textHash]
	if !found {
		return nil, false
	}

	// Check if cache entry is expired
	if time.Since(entry.timestamp) > e.resultCache.maxAge {
		return nil, false
	}

	return entry, true
}

// cacheEmbedding stores an embedding in the cache.
func (e *EmbeddingEngine) cacheEmbedding(cacheKey string, embedding []float32, tokenCount int, textHash string) {
	e.resultCache.mu.Lock()
	defer e.resultCache.mu.Unlock()

	// Limit cache size to prevent unbounded growth
	if len(e.resultCache.entries) > 10000 {
		// Simple eviction: clear oldest entry
		var oldestKey string
		var oldestTime time.Time
		for k, entry := range e.resultCache.entries {
			if oldestTime.IsZero() || entry.timestamp.Before(oldestTime) {
				oldestKey = k
				oldestTime = entry.timestamp
			}
		}
		if oldestKey != "" {
			delete(e.resultCache.entries, oldestKey)
		}
	}

	e.resultCache.entries[cacheKey] = &cacheEntry{
		embedding: embedding,
		tokenUsed: tokenCount,
		textHash:  textHash,
		timestamp: time.Now(),
	}
}

// SetEmbedder allows setting a custom embedder for testing.
func (e *EmbeddingEngine) SetEmbedder(embedder embedding.Embedder) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.embedder = embedder
	e.logger.Debug("Custom embedder set")
}

// SetModelName updates the model name for future embeddings.
func (e *EmbeddingEngine) SetModelName(model string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.modelName = model
	e.logger.Debug("Model name updated", zap.String("model", model))
}

// SetDimension updates the embedding dimension.
func (e *EmbeddingEngine) SetDimension(dim int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.embeddingDimension = dim
	e.logger.Debug("Embedding dimension updated", zap.Int("dimension", dim))
}

// ClearCache removes all cached embeddings.
func (e *EmbeddingEngine) ClearCache() {
	e.resultCache.mu.Lock()
	defer e.resultCache.mu.Unlock()
	e.resultCache.entries = make(map[string]*cacheEntry)
	e.logger.Debug("Embedding cache cleared")
}

// Helper functions

// defaultTokenCounter estimates token count using a simple heuristic.
// Assumes ~0.75 tokens per word for English text.
func defaultTokenCounter(text string) int {
	// Split by whitespace and count words
	wordCount := len(strings.Fields(text))
	// Estimate tokens at ~0.75 per word
	return int(float64(wordCount) / 0.75)
}

// hashText computes SHA256 hash of text for caching.
func hashText(text string) string {
	h := sha256.New()
	h.Write([]byte(text))
	return fmt.Sprintf("%x", h.Sum(nil))
}

// normalizeVector performs L2 normalization.
func normalizeVector(vec []float32) []float32 {
	if len(vec) == 0 {
		return vec
	}

	// Compute L2 norm
	var norm float32
	for _, v := range vec {
		norm += v * v
	}
	norm = float32(math.Sqrt(float64(norm)))

	if norm == 0 {
		return vec
	}

	// Normalize
	result := make([]float32, len(vec))
	for i, v := range vec {
		result[i] = v / norm
	}
	return result
}

// stubEmbedder is a test embedder that returns deterministic embeddings.
type stubEmbedder struct {
	dimension int
}

func newStubEmbedder() embedding.Embedder {
	return &stubEmbedder{dimension: 384}
}

func (s *stubEmbedder) Embed(text string) ([]float64, error) {
	// Create a deterministic embedding based on text hash
	h := sha256.New()
	h.Write([]byte(text))
	hash := h.Sum(nil)

	// Generate embedding from hash
	embedding := make([]float64, s.dimension)
	for i := 0; i < s.dimension; i++ {
		// Use hash bytes to seed pseudo-random values
		hashIndex := (i * 4) % len(hash)
		// Create a value in range [0, 1)
		val := float64(hash[hashIndex]^hash[(hashIndex+1)%len(hash)]) / 256.0
		embedding[i] = (val - 0.5) * 2 // Shift to [-1, 1]
	}

	return embedding, nil
}
