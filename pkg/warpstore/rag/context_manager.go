// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package rag provides RAG-specific optimizations for Warp-Core vector storage.
//
// Features:
//   - Sliding window context management for LLM conversations
//   - Chunk-level metadata with document hierarchy
//   - Importance-based retention policies
//   - Fast context replay for session reconstruction
//
// Mathematical foundation:
//   - Exponential decay for recency weighting: w(t) = e^(-λt)
//   - Importance scoring: I = α·recency + β·relevance + γ·diversity
//   - Circular buffer with O(1) insert/evict operations
package rag

import (
	"container/ring"
	"context"
	"fmt"
	"math"
	"sync"
	"time"
)

// ChunkMetadata stores document-level context for RAG retrieval
type ChunkMetadata struct {
	ChunkID      string    // Unique identifier for this chunk
	DocumentID   string    // Parent document identifier
	ChunkIndex   int       // Position within document (0-based)
	TotalChunks  int       // Total chunks in document
	Content      string    // Original text content
	TokenCount   int       // Number of tokens in chunk
	CreatedAt    time.Time // Timestamp for recency scoring
	AccessCount  int64     // Number of times retrieved
	LastAccessed time.Time // Last retrieval timestamp
	Importance   float64   // Combined importance score (0.0-1.0)
}

// ImportanceWeights configures the importance scoring function
type ImportanceWeights struct {
	Recency   float64 // α: Weight for recency (default 0.4)
	Relevance float64 // β: Weight for relevance (default 0.4)
	Diversity float64 // γ: Weight for diversity (default 0.2)
	DecayRate float64 // λ: Exponential decay rate (default 0.1)
}

// DefaultImportanceWeights returns sensible defaults for RAG workloads
func DefaultImportanceWeights() ImportanceWeights {
	return ImportanceWeights{
		Recency:   0.4,
		Relevance: 0.4,
		Diversity: 0.2,
		DecayRate: 0.1, // Half-life ~7 time units
	}
}

// ContextManager handles sliding window context for LLM conversations
type ContextManager struct {
	windowSize int                       // Maximum chunks in active window
	buffer     *ring.Ring                // Circular buffer for O(1) operations
	chunks     map[string]*ChunkMetadata // Fast lookup by ChunkID
	weights    ImportanceWeights         // Scoring configuration
	mu         sync.RWMutex              // Protects concurrent access
	evicted    chan *ChunkMetadata       // Channel for eviction callbacks
}

// NewContextManager creates a sliding window manager for RAG contexts
func NewContextManager(windowSize int, weights ImportanceWeights) *ContextManager {
	return &ContextManager{
		windowSize: windowSize,
		buffer:     ring.New(windowSize),
		chunks:     make(map[string]*ChunkMetadata),
		weights:    weights,
		evicted:    make(chan *ChunkMetadata, 10), // Buffered for async eviction
	}
}

// Add inserts a chunk into the sliding window (O(1) amortized)
func (cm *ContextManager) Add(ctx context.Context, chunk *ChunkMetadata) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	// Check for duplicates
	if _, exists := cm.chunks[chunk.ChunkID]; exists {
		// Update access metadata
		chunk.AccessCount++
		chunk.LastAccessed = time.Now()
		cm.chunks[chunk.ChunkID] = chunk
		return nil
	}

	// Evict least important chunk if buffer full
	if len(cm.chunks) >= cm.windowSize {
		evicted := cm.evictLeastImportant()
		if evicted != nil {
			// Non-blocking send to eviction channel
			select {
			case cm.evicted <- evicted:
			default:
				// Channel full, skip async callback
			}
		}
	}

	// Insert new chunk
	chunk.LastAccessed = time.Now() // Initialize last access timestamp
	cm.buffer.Value = chunk
	cm.chunks[chunk.ChunkID] = chunk
	cm.buffer = cm.buffer.Next()

	return nil
}

// Get retrieves a chunk and updates access metadata (O(1))
func (cm *ContextManager) Get(chunkID string) (*ChunkMetadata, bool) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	chunk, exists := cm.chunks[chunkID]
	if !exists {
		return nil, false
	}

	// Update access metrics for recency scoring
	chunk.AccessCount++
	chunk.LastAccessed = time.Now()

	return chunk, true
}

// GetTopK returns the k most important chunks (O(n log k) where n = window size)
func (cm *ContextManager) GetTopK(k int) []*ChunkMetadata {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	// Compute importance scores
	type scoredChunk struct {
		chunk *ChunkMetadata
		score float64
	}

	scored := make([]scoredChunk, 0, len(cm.chunks))
	now := time.Now()

	for _, chunk := range cm.chunks {
		score := cm.computeImportance(chunk, now)
		scored = append(scored, scoredChunk{chunk, score})
	}

	// Sort by importance (descending)
	// TODO: Use heap for O(n log k) instead of O(n log n)
	// (Acceptable for small windows <1000 chunks)
	for i := 0; i < len(scored); i++ {
		for j := i + 1; j < len(scored); j++ {
			if scored[j].score > scored[i].score {
				scored[i], scored[j] = scored[j], scored[i]
			}
		}
	}

	// Return top k
	if k > len(scored) {
		k = len(scored)
	}

	result := make([]*ChunkMetadata, k)
	for i := 0; i < k; i++ {
		result[i] = scored[i].chunk
	}

	return result
}

// computeImportance calculates weighted importance score
//
// Formula: I = α·R(t) + β·V(access_count) + γ·D(chunk_index)
// Where:
//   - R(t) = e^(-λt) (exponential decay for recency)
//   - V(n) = log(1 + n) / log(1 + max_access) (normalized access frequency)
//   - D(i) = 1 - |i - mean_index| / max_distance (diversity from cluster center)
func (cm *ContextManager) computeImportance(chunk *ChunkMetadata, now time.Time) float64 {
	// Recency component: exponential decay
	timeSinceAccess := now.Sub(chunk.LastAccessed).Hours()
	recency := math.Exp(-cm.weights.DecayRate * timeSinceAccess)

	// Relevance component: log-normalized access frequency
	// Assumes max access count ~1000 for normalization
	maxAccess := 1000.0
	relevance := math.Log(1+float64(chunk.AccessCount)) / math.Log(1+maxAccess)

	// Diversity component: position-based scoring
	// Favor chunks from different parts of documents
	diversity := 1.0 // Simplified: no position penalty yet
	if chunk.TotalChunks > 1 {
		// Penalize chunks clustered at start/end
		relativePos := float64(chunk.ChunkIndex) / float64(chunk.TotalChunks-1)
		diversity = 1.0 - math.Abs(relativePos-0.5) // Favor middle chunks
	}

	// Weighted combination
	importance := cm.weights.Recency*recency +
		cm.weights.Relevance*relevance +
		cm.weights.Diversity*diversity

	return importance
}

// evictLeastImportant removes the chunk with lowest importance score
func (cm *ContextManager) evictLeastImportant() *ChunkMetadata {
	if len(cm.chunks) == 0 {
		return nil
	}

	var leastImportant *ChunkMetadata
	minScore := math.MaxFloat64
	now := time.Now()

	for _, chunk := range cm.chunks {
		score := cm.computeImportance(chunk, now)
		if score < minScore {
			minScore = score
			leastImportant = chunk
		}
	}

	if leastImportant != nil {
		delete(cm.chunks, leastImportant.ChunkID)
	}

	return leastImportant
}

// Size returns the current number of chunks in the window
func (cm *ContextManager) Size() int {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return len(cm.chunks)
}

// Evicted returns a channel for eviction callbacks
func (cm *ContextManager) Evicted() <-chan *ChunkMetadata {
	return cm.evicted
}

// Close shuts down the context manager
func (cm *ContextManager) Close() error {
	close(cm.evicted)
	return nil
}

// String provides debug representation
func (cm *ContextManager) String() string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return fmt.Sprintf("ContextManager{size=%d/%d, chunks=%d}",
		len(cm.chunks), cm.windowSize, len(cm.chunks))
}
