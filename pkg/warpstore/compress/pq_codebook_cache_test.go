// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package compress

import (
	"testing"
)

func TestPQCodebookCacheBasic(t *testing.T) {
	cache := NewPQCodebookCache(2, 4) // Capacity 2, dim 4

	centroid1 := []float32{1.0, 2.0, 3.0, 4.0}
	centroid2 := []float32{5.0, 6.0, 7.0, 8.0}
	centroid3 := []float32{9.0, 10.0, 11.0, 12.0}

	// Insert centroid1
	cache.Put(0, 0, centroid1)

	// Hit on centroid1
	if vec, ok := cache.Get(0, 0); !ok || !slicesEqual(vec, centroid1) {
		t.Errorf("Expected hit on centroid1, got miss or wrong vector")
	}

	// Miss on centroid2 (not cached yet)
	if _, ok := cache.Get(0, 1); ok {
		t.Errorf("Expected miss on centroid2, got hit")
	}

	// Insert centroid2
	cache.Put(0, 1, centroid2)

	// Insert centroid3 (should evict centroid1 due to capacity=2)
	cache.Put(0, 2, centroid3)

	// centroid1 should be evicted (LRU)
	if _, ok := cache.Get(0, 0); ok {
		t.Errorf("Expected miss on evicted centroid1, got hit")
	}

	// centroid2 and centroid3 should be cached
	if _, ok := cache.Get(0, 1); !ok {
		t.Errorf("Expected hit on centroid2, got miss")
	}
	if _, ok := cache.Get(0, 2); !ok {
		t.Errorf("Expected hit on centroid3, got miss")
	}

	// Check stats
	stats := cache.Stats()
	if stats.Evictions != 1 {
		t.Errorf("Expected 1 eviction, got %d", stats.Evictions)
	}
	if stats.Size != 2 {
		t.Errorf("Expected cache size 2, got %d", stats.Size)
	}
}

func TestPQCodebookCacheLRU(t *testing.T) {
	cache := NewPQCodebookCache(2, 2) // Capacity 2

	centroid1 := []float32{1.0, 2.0}
	centroid2 := []float32{3.0, 4.0}
	centroid3 := []float32{5.0, 6.0}

	// Insert centroid1 and centroid2
	cache.Put(0, 0, centroid1)
	cache.Put(0, 1, centroid2)

	// Access centroid1 (makes it more recent than centroid2)
	cache.Get(0, 0)

	// Insert centroid3 (should evict centroid2, not centroid1)
	cache.Put(0, 2, centroid3)

	// centroid1 should still be cached
	if _, ok := cache.Get(0, 0); !ok {
		t.Errorf("Expected hit on recently-used centroid1, got miss")
	}

	// centroid2 should be evicted
	if _, ok := cache.Get(0, 1); ok {
		t.Errorf("Expected miss on evicted centroid2, got hit")
	}

	// centroid3 should be cached
	if _, ok := cache.Get(0, 2); !ok {
		t.Errorf("Expected hit on centroid3, got miss")
	}
}

func TestPQCodebookCacheHitRate(t *testing.T) {
	cache := NewPQCodebookCache(2, 2)

	centroid1 := []float32{1.0, 2.0}
	centroid2 := []float32{3.0, 4.0}

	cache.Put(0, 0, centroid1)
	cache.Put(0, 1, centroid2)

	// 3 hits
	cache.Get(0, 0)
	cache.Get(0, 1)
	cache.Get(0, 0)

	// 2 misses
	cache.Get(0, 2)
	cache.Get(0, 3)

	stats := cache.Stats()
	expectedHitRate := 3.0 / 5.0 // 3 hits out of 5 total accesses
	if stats.HitRate < expectedHitRate-0.01 || stats.HitRate > expectedHitRate+0.01 {
		t.Errorf("Expected hit rate ~%.2f, got %.2f", expectedHitRate, stats.HitRate)
	}
}

func TestPQCodebookCacheReset(t *testing.T) {
	cache := NewPQCodebookCache(2, 2)

	centroid1 := []float32{1.0, 2.0}
	cache.Put(0, 0, centroid1)
	cache.Get(0, 0)

	// Reset
	cache.Reset()

	// Stats should be zero
	stats := cache.Stats()
	if stats.Hits != 0 || stats.Misses != 0 || stats.Size != 0 {
		t.Errorf("Expected zero stats after reset, got %+v", stats)
	}

	// Cache should be empty
	if _, ok := cache.Get(0, 0); ok {
		t.Errorf("Expected miss after reset, got hit")
	}
}

func TestPQCodebookCachePrefetch(t *testing.T) {
	cache := NewPQCodebookCache(3, 2)

	centroids := []struct {
		Subquantizer int
		Code         int
		Vector       []float32
	}{
		{0, 0, []float32{1.0, 2.0}},
		{0, 1, []float32{3.0, 4.0}},
		{1, 0, []float32{5.0, 6.0}},
	}

	// Prefetch all centroids
	cache.Prefetch(centroids)

	// All should be cached
	for _, c := range centroids {
		if _, ok := cache.Get(c.Subquantizer, c.Code); !ok {
			t.Errorf("Expected hit on prefetched centroid (%d, %d), got miss", c.Subquantizer, c.Code)
		}
	}

	stats := cache.Stats()
	if stats.Size != 3 {
		t.Errorf("Expected cache size 3 after prefetch, got %d", stats.Size)
	}
}

func BenchmarkPQCodebookCacheGet(b *testing.B) {
	cache := NewPQCodebookCache(256, 16) // 256 centroids, dim 16

	// Populate cache
	for i := 0; i < 256; i++ {
		vec := make([]float32, 16)
		for j := 0; j < 16; j++ {
			vec[j] = float32(i + j)
		}
		cache.Put(0, i, vec)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.Get(0, i%256) // 100% hit rate
	}
}

func BenchmarkPQCodebookCachePut(b *testing.B) {
	cache := NewPQCodebookCache(256, 16)

	vec := make([]float32, 16)
	for i := 0; i < 16; i++ {
		vec[i] = float32(i)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.Put(0, i%256, vec) // Overwrites existing entries
	}
}

// slicesEqual compares two float32 slices for equality.
func slicesEqual(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
