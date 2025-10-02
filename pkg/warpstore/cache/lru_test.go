// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package cache

import (
	"testing"
)

func TestCbCrCache_BasicOperations(t *testing.T) {
	cache := NewCbCrCache(3) // Small capacity for easy testing

	// Test Put and Get
	cache.Put(1, [2]float32{1.0, 2.0})
	cache.Put(2, [2]float32{3.0, 4.0})

	val, ok := cache.Get(1)
	if !ok || val != [2]float32{1.0, 2.0} {
		t.Errorf("Expected [1.0, 2.0], got %v (ok=%v)", val, ok)
	}

	// Test miss
	_, ok = cache.Get(999)
	if ok {
		t.Error("Expected cache miss for non-existent key")
	}
}

func TestCbCrCache_LRUEviction(t *testing.T) {
	cache := NewCbCrCache(2) // Capacity 2

	cache.Put(1, [2]float32{1.0, 2.0})
	cache.Put(2, [2]float32{3.0, 4.0})
	cache.Put(3, [2]float32{5.0, 6.0}) // Should evict 1 (LRU)

	// Key 1 should be evicted
	_, ok := cache.Get(1)
	if ok {
		t.Error("Key 1 should have been evicted")
	}

	// Keys 2 and 3 should still exist
	val2, ok2 := cache.Get(2)
	val3, ok3 := cache.Get(3)

	if !ok2 || val2 != [2]float32{3.0, 4.0} {
		t.Errorf("Key 2 missing or wrong value: %v (ok=%v)", val2, ok2)
	}
	if !ok3 || val3 != [2]float32{5.0, 6.0} {
		t.Errorf("Key 3 missing or wrong value: %v (ok=%v)", val3, ok3)
	}
}

func TestCbCrCache_UpdateExisting(t *testing.T) {
	cache := NewCbCrCache(2)

	cache.Put(1, [2]float32{1.0, 2.0})
	cache.Put(1, [2]float32{9.0, 10.0}) // Update

	val, ok := cache.Get(1)
	if !ok || val != [2]float32{9.0, 10.0} {
		t.Errorf("Expected [9.0, 10.0], got %v", val)
	}

	stats := cache.Stats()
	if stats.Size != 1 {
		t.Errorf("Expected size 1, got %d", stats.Size)
	}
}

func TestCbCrCache_Stats(t *testing.T) {
	cache := NewCbCrCache(10)

	cache.Put(1, [2]float32{1.0, 2.0})
	cache.Put(2, [2]float32{3.0, 4.0})

	cache.Get(1)   // Hit
	cache.Get(1)   // Hit
	cache.Get(999) // Miss

	stats := cache.Stats()

	if stats.Hits != 2 {
		t.Errorf("Expected 2 hits, got %d", stats.Hits)
	}
	if stats.Misses != 1 {
		t.Errorf("Expected 1 miss, got %d", stats.Misses)
	}
	if stats.HitRate < 0.66 || stats.HitRate > 0.67 {
		t.Errorf("Expected hit rate ~0.67, got %.2f", stats.HitRate)
	}
}

func TestCbCrCache_PutBatch(t *testing.T) {
	cache := NewCbCrCache(5)

	batch := map[int][2]float32{
		1: {1.0, 2.0},
		2: {3.0, 4.0},
		3: {5.0, 6.0},
	}

	cache.PutBatch(batch)

	for id, expected := range batch {
		val, ok := cache.Get(id)
		if !ok || val != expected {
			t.Errorf("Key %d: expected %v, got %v (ok=%v)", id, expected, val, ok)
		}
	}
}

func TestCbCrCache_Clear(t *testing.T) {
	cache := NewCbCrCache(10)

	cache.Put(1, [2]float32{1.0, 2.0})
	cache.Put(2, [2]float32{3.0, 4.0})

	cache.Clear()

	stats := cache.Stats()
	if stats.Size != 0 {
		t.Errorf("Expected size 0 after clear, got %d", stats.Size)
	}

	_, ok := cache.Get(1)
	if ok {
		t.Error("Cache should be empty after clear")
	}
}

func BenchmarkCbCrCache_Put(b *testing.B) {
	cache := NewCbCrCache(10000)
	val := [2]float32{1.5, 2.5}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		cache.Put(i%10000, val)
	}
}

func BenchmarkCbCrCache_Get(b *testing.B) {
	cache := NewCbCrCache(10000)

	// Populate cache
	for i := 0; i < 10000; i++ {
		cache.Put(i, [2]float32{float32(i), float32(i + 1)})
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		cache.Get(i % 10000)
	}
}

func BenchmarkCbCrCache_PutBatch(b *testing.B) {
	cache := NewCbCrCache(10000)

	batch := make(map[int][2]float32, 100)
	for i := 0; i < 100; i++ {
		batch[i] = [2]float32{float32(i), float32(i + 1)}
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		cache.PutBatch(batch)
	}
}
