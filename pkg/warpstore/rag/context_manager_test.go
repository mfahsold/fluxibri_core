// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package rag
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package rag

import (
	"context"
	"testing"
	"time"
)

func TestContextManagerBasic(t *testing.T) {
	cm := NewContextManager(5, DefaultImportanceWeights())
	defer cm.Close()

	ctx := context.Background()

	// Add chunks
	for i := 0; i < 3; i++ {
		chunk := &ChunkMetadata{
			ChunkID:     string(rune('A' + i)),
			DocumentID:  "doc1",
			ChunkIndex:  i,
			TotalChunks: 3,
			Content:     "Test content " + string(rune('A'+i)),
			TokenCount:  50,
			CreatedAt:   time.Now(),
		}
		if err := cm.Add(ctx, chunk); err != nil {
			t.Fatalf("Add failed: %v", err)
		}
	}

	if size := cm.Size(); size != 3 {
		t.Errorf("Size = %d, want 3", size)
	}

	// Retrieve chunk
	chunk, found := cm.Get("A")
	if !found {
		t.Error("Get(A) not found")
	}
	if chunk.ChunkID != "A" {
		t.Errorf("Got wrong chunk: %s", chunk.ChunkID)
	}
}

func TestContextManagerEviction(t *testing.T) {
	cm := NewContextManager(3, DefaultImportanceWeights())
	defer cm.Close()

	ctx := context.Background()

	// Add 5 chunks (should evict 2)
	for i := 0; i < 5; i++ {
		chunk := &ChunkMetadata{
			ChunkID:     string(rune('A' + i)),
			DocumentID:  "doc1",
			ChunkIndex:  i,
			TotalChunks: 5,
			Content:     "Test content " + string(rune('A'+i)),
			CreatedAt:   time.Now().Add(-time.Duration(i) * time.Hour),
		}
		if err := cm.Add(ctx, chunk); err != nil {
			t.Fatalf("Add failed: %v", err)
		}
	}

	if size := cm.Size(); size != 3 {
		t.Errorf("Size = %d, want 3", size)
	}

	// Most recent chunks should be retained
	_, found := cm.Get("D")
	if !found {
		t.Error("Recent chunk D not found (should be retained)")
	}
}

func TestContextManagerTopK(t *testing.T) {
	cm := NewContextManager(10, DefaultImportanceWeights())
	defer cm.Close()

	ctx := context.Background()

	// Add chunks with varying access patterns
	for i := 0; i < 5; i++ {
		chunk := &ChunkMetadata{
			ChunkID:      string(rune('A' + i)),
			DocumentID:   "doc1",
			ChunkIndex:   i,
			TotalChunks:  5,
			Content:      "Test content " + string(rune('A'+i)),
			CreatedAt:    time.Now().Add(-time.Duration(i) * time.Hour),
			AccessCount:  int64(5 - i), // Older chunks accessed more
			LastAccessed: time.Now().Add(-time.Duration(i) * time.Minute),
		}
		if err := cm.Add(ctx, chunk); err != nil {
			t.Fatalf("Add failed: %v", err)
		}
	}

	// Get top 3 most important chunks
	topK := cm.GetTopK(3)
	if len(topK) != 3 {
		t.Fatalf("GetTopK(3) = %d chunks, want 3", len(topK))
	}

	// First chunk should be most important (balance recency + access count)
	// A: old but high access | E: recent but low access
	// Expected: A or B should be in top 3
	found := false
	for _, chunk := range topK {
		if chunk.ChunkID == "A" || chunk.ChunkID == "B" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Top-k should include highly accessed chunks (A or B)")
	}
}

func TestImportanceScoring(t *testing.T) {
	cm := NewContextManager(10, DefaultImportanceWeights())
	defer cm.Close()

	now := time.Now()

	// Recent chunk with low access
	recent := &ChunkMetadata{
		ChunkID:      "recent",
		LastAccessed: now.Add(-1 * time.Hour),
		AccessCount:  5,
		ChunkIndex:   1,
		TotalChunks:  3,
	}

	// Old chunk with high access
	old := &ChunkMetadata{
		ChunkID:      "old",
		LastAccessed: now.Add(-24 * time.Hour),
		AccessCount:  50,
		ChunkIndex:   1,
		TotalChunks:  3,
	}

	scoreRecent := cm.computeImportance(recent, now)
	scoreOld := cm.computeImportance(old, now)

	// Recent chunk should score higher due to exponential decay
	if scoreRecent <= scoreOld {
		t.Errorf("Recent chunk score (%f) should > old chunk score (%f)", scoreRecent, scoreOld)
	}

	t.Logf("Recent score: %f, Old score: %f", scoreRecent, scoreOld)
}

func BenchmarkContextManagerAdd(b *testing.B) {
	cm := NewContextManager(1000, DefaultImportanceWeights())
	defer cm.Close()

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := &ChunkMetadata{
			ChunkID:    string(rune(i % 256)),
			DocumentID: "bench",
			CreatedAt:  time.Now(),
		}
		cm.Add(ctx, chunk)
	}
}

func BenchmarkContextManagerGetTopK(b *testing.B) {
	cm := NewContextManager(1000, DefaultImportanceWeights())
	defer cm.Close()

	ctx := context.Background()

	// Populate with chunks
	for i := 0; i < 1000; i++ {
		chunk := &ChunkMetadata{
			ChunkID:      string(rune(i)),
			DocumentID:   "bench",
			CreatedAt:    time.Now(),
			AccessCount:  int64(i),
			LastAccessed: time.Now(),
		}
		cm.Add(ctx, chunk)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = cm.GetTopK(100)
	}
}
