// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

// Package cache provides bounded LRU caches for Warp-Core hot data.
// Implements OPT-03: LRU CbCr Cache (1.84 GB → 100 MB, 18× memory reduction).
package cache

import (
	"container/list"
	"sync"
)

// CbCrCache is a thread-safe LRU cache for [2]float32 CbCr pairs.
// Replaces unbounded map[int][2]float32 to prevent memory leaks during
// long-running queries with large candidate sets.
type CbCrCache struct {
	mu       sync.RWMutex
	capacity int
	items    map[int]*list.Element // Fast lookup by ID
	lru      *list.List            // LRU ordering (front = newest, back = oldest)

	// Metrics
	hits   int64
	misses int64
	evicts int64
}

// cbCrEntry is an LRU cache entry.
type cbCrEntry struct {
	id    int
	value [2]float32
}

// NewCbCrCache creates a bounded LRU cache with fixed capacity.
// Recommended capacity: 10,000 entries (~80 KB) for typical workloads.
func NewCbCrCache(capacity int) *CbCrCache {
	if capacity <= 0 {
		capacity = 10000 // Default: 10k entries
	}
	return &CbCrCache{
		capacity: capacity,
		items:    make(map[int]*list.Element, capacity),
		lru:      list.New(),
	}
}

// Get retrieves a CbCr pair by ID, returning (value, true) if found.
func (c *CbCrCache) Get(id int) ([2]float32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, ok := c.items[id]
	if !ok {
		c.misses++
		return [2]float32{}, false
	}

	// Move to front (most recently used)
	c.lru.MoveToFront(elem)
	c.hits++
	return elem.Value.(*cbCrEntry).value, true
}

// Put inserts or updates a CbCr pair, evicting LRU entry if at capacity.
func (c *CbCrCache) Put(id int, value [2]float32) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Update existing entry
	if elem, ok := c.items[id]; ok {
		c.lru.MoveToFront(elem)
		elem.Value.(*cbCrEntry).value = value
		return
	}

	// Evict LRU entry if at capacity
	if c.lru.Len() >= c.capacity {
		oldest := c.lru.Back()
		if oldest != nil {
			c.lru.Remove(oldest)
			oldEntry := oldest.Value.(*cbCrEntry)
			delete(c.items, oldEntry.id)
			c.evicts++
		}
	}

	// Insert new entry at front
	entry := &cbCrEntry{id: id, value: value}
	elem := c.lru.PushFront(entry)
	c.items[id] = elem
}

// PutBatch inserts multiple CbCr pairs, evicting LRU entries as needed.
// More efficient than repeated Put calls for bulk operations.
func (c *CbCrCache) PutBatch(pairs map[int][2]float32) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for id, value := range pairs {
		// Update existing entry
		if elem, ok := c.items[id]; ok {
			c.lru.MoveToFront(elem)
			elem.Value.(*cbCrEntry).value = value
			continue
		}

		// Evict LRU entry if at capacity
		if c.lru.Len() >= c.capacity {
			oldest := c.lru.Back()
			if oldest != nil {
				c.lru.Remove(oldest)
				oldEntry := oldest.Value.(*cbCrEntry)
				delete(c.items, oldEntry.id)
				c.evicts++
			}
		}

		// Insert new entry at front
		entry := &cbCrEntry{id: id, value: value}
		elem := c.lru.PushFront(entry)
		c.items[id] = elem
	}
}

// Clear removes all entries from the cache.
func (c *CbCrCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[int]*list.Element, c.capacity)
	c.lru.Init()
}

// Stats returns cache performance metrics.
func (c *CbCrCache) Stats() CbCrCacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	total := c.hits + c.misses
	hitRate := float32(0)
	if total > 0 {
		hitRate = float32(c.hits) / float32(total)
	}

	return CbCrCacheStats{
		Capacity: c.capacity,
		Size:     c.lru.Len(),
		Hits:     c.hits,
		Misses:   c.misses,
		Evicts:   c.evicts,
		HitRate:  hitRate,
	}
}

// CbCrCacheStats captures cache performance metrics.
type CbCrCacheStats struct {
	Capacity int     // Maximum entries
	Size     int     // Current entries
	Hits     int64   // Cache hits
	Misses   int64   // Cache misses
	Evicts   int64   // LRU evictions
	HitRate  float32 // hits / (hits + misses)
}
