---
title: "Warp-Core Quick Wins Implementation Guide"
summary: Archived quick-win checklist; optimizations shipped and tracked in CHANGELOG (OPT-01..03)
updated: 2025-10-06
---

# Warp-Core Quick Wins Implementation Guide

> **Archived 2025-10-06**: OPT-01/02/03 landed (see CHANGELOG and relevant Phase 2 summaries). Retained for historical implementation details only.

This document provides **step-by-step implementation guides** for the three Quick Win optimizations identified in the Modular Optimization Plan. These are **low-effort, high-impact** changes that can be completed in Week 3.

---

## Table of Contents

1. [OPT-01: SIMD Distance Dispatch](#opt-01-simd-distance-dispatch)
2. [OPT-02: Object Pooling for PCA](#opt-02-object-pooling-for-pca)
3. [OPT-03: LRU CbCr Cache](#opt-03-lru-cbcr-cache)
4. [Testing & Validation](#testing--validation)

---

## OPT-01: SIMD Distance Dispatch

**Goal**: Use SIMD instructions (AVX2, AVX-512, NEON) for 4-16× faster distance computation.

**Estimated Effort**: 1 day  
**Expected Gain**: 4.3s → 0.5s (8× speedup)

### Step 1: Create SIMD Dispatcher Module

**File**: `pkg/warpstore/distance/simd/dispatcher.go`

```go
// Package simd provides SIMD-optimized distance computation with runtime dispatch.
package simd

import (
	"golang.org/x/sys/cpu"
)

// distanceFunc is the function signature for distance computation.
type distanceFunc func(a, b []float32) float32

// euclideanDistance is the active implementation (set during init()).
var euclideanDistance distanceFunc

func init() {
	// Runtime CPU feature detection
	switch {
	case cpu.X86.HasAVX512F:
		euclideanDistance = euclideanAVX512
	case cpu.X86.HasAVX2:
		euclideanDistance = euclideanAVX2
	case cpu.ARM64.HasNEON:
		euclideanDistance = euclideanNEON
	default:
		euclideanDistance = euclideanGeneric
	}
}

// EuclideanDistance computes L2 distance using the best available SIMD instructions.
func EuclideanDistance(a, b []float32) float32 {
	if len(a) != len(b) {
		panic("distance: vectors must have same length")
	}
	return euclideanDistance(a, b)
}

// euclideanGeneric is a fallback implementation (no SIMD).
func euclideanGeneric(a, b []float32) float32 {
	var sum float32
	for i := range a {
		diff := a[i] - b[i]
		sum += diff * diff
	}
	return sum // Return squared distance (avoid sqrt)
}
```

### Step 2: Move Existing SIMD Code

**Move**:
- `pkg/memvid/dist_avx2.go` + `.c` → `pkg/warpstore/distance/simd/`
- `pkg/memvid/dist_neon.go` + `.c` → `pkg/warpstore/distance/simd/`
- `pkg/memvid/dist_sse2.go` + `.c` → `pkg/warpstore/distance/simd/` (optional)

**Update CGO directives**:

```go
// pkg/warpstore/distance/simd/avx2.go
//go:build amd64 && !noasm

package simd

/*
#cgo CFLAGS: -mavx2 -O3
#include "avx2.h"
*/
import "C"
import "unsafe"

func euclideanAVX2(a, b []float32) float32 {
	// Call C function with AVX2 intrinsics
	return float32(C.euclidean_avx2(
		(*C.float)(unsafe.Pointer(&a[0])),
		(*C.float)(unsafe.Pointer(&b[0])),
		C.int(len(a)),
	))
}
```

**AVX2 C Implementation** (`pkg/warpstore/distance/simd/avx2.c`):

```c
#include <immintrin.h>

float euclidean_avx2(const float* a, const float* b, int n) {
    __m256 sum_vec = _mm256_setzero_ps();
    
    // Process 8 floats per iteration
    int i = 0;
    for (; i + 7 < n; i += 8) {
        __m256 a_vec = _mm256_loadu_ps(&a[i]);
        __m256 b_vec = _mm256_loadu_ps(&b[i]);
        __m256 diff = _mm256_sub_ps(a_vec, b_vec);
        sum_vec = _mm256_fmadd_ps(diff, diff, sum_vec);
    }
    
    // Horizontal sum
    float result[8];
    _mm256_storeu_ps(result, sum_vec);
    float sum = 0.0f;
    for (int j = 0; j < 8; j++) {
        sum += result[j];
    }
    
    // Handle remaining elements
    for (; i < n; i++) {
        float diff = a[i] - b[i];
        sum += diff * diff;
    }
    
    return sum;
}
```

**AVX2 Header** (`pkg/warpstore/distance/simd/avx2.h`):

```c
#ifndef WARPSTORE_AVX2_H
#define WARPSTORE_AVX2_H

float euclidean_avx2(const float* a, const float* b, int n);

#endif
```

### Step 3: Add AVX-512 Support (Bonus)

**File**: `pkg/warpstore/distance/simd/avx512.go`

```go
//go:build amd64 && !noasm

package simd

/*
#cgo CFLAGS: -mavx512f -O3
#include "avx512.h"
*/
import "C"
import "unsafe"

func euclideanAVX512(a, b []float32) float32 {
	return float32(C.euclidean_avx512(
		(*C.float)(unsafe.Pointer(&a[0])),
		(*C.float)(unsafe.Pointer(&b[0])),
		C.int(len(a)),
	))
}
```

**AVX-512 C Implementation** (`pkg/warpstore/distance/simd/avx512.c`):

```c
#include <immintrin.h>

float euclidean_avx512(const float* a, const float* b, int n) {
    __m512 sum_vec = _mm512_setzero_ps();
    
    // Process 16 floats per iteration (2× AVX2)
    int i = 0;
    for (; i + 15 < n; i += 16) {
        __m512 a_vec = _mm512_loadu_ps(&a[i]);
        __m512 b_vec = _mm512_loadu_ps(&b[i]);
        __m512 diff = _mm512_sub_ps(a_vec, b_vec);
        sum_vec = _mm512_fmadd_ps(diff, diff, sum_vec);
    }
    
    // Horizontal sum
    float sum = _mm512_reduce_add_ps(sum_vec);
    
    // Handle remaining elements
    for (; i < n; i++) {
        float diff = a[i] - b[i];
        sum += diff * diff;
    }
    
    return sum;
}
```

### Step 4: Update All Callers

**Replace**:

```go
// OLD: pkg/memvid/dist_cpu.go
dist := euclideanDistance(query, corpus[i])
```

**With**:

```go
// NEW: pkg/warpstore/distance/simd
import "github.com/fluxibri/fluxibri_core/pkg/warpstore/distance/simd"

dist := simd.EuclideanDistance(query, corpus[i])
```

**Files to Update**:
- `pkg/warpstore/online_pq.go:AsymmetricDistance()`
- `pkg/warpstore/avq.go:AsymmetricDistance()`
- `pkg/memvid/store.go:Search()`
- `pkg/warpstore/store.go:refineCandidates()`

### Step 5: Benchmark

```bash
# Create benchmark
cat > pkg/warpstore/distance/simd/bench_test.go <<'EOF'
package simd

import (
	"math/rand"
	"testing"
)

func BenchmarkEuclideanDistance(b *testing.B) {
	dims := []int{128, 256, 512, 768, 1536}
	
	for _, d := range dims {
		a := make([]float32, d)
		b := make([]float32, d)
		for i := range a {
			a[i] = rand.Float32()
			b[i] = rand.Float32()
		}
		
		b.Run(fmt.Sprintf("D=%d", d), func(b *testing.B) {
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = EuclideanDistance(a, b)
			}
		})
	}
}
EOF

# Run benchmark
go test -bench=BenchmarkEuclideanDistance ./pkg/warpstore/distance/simd/ -benchtime=1s
```

**Expected Output**:

```
BenchmarkEuclideanDistance/D=128-8     5000000    250 ns/op  (8× faster than generic)
BenchmarkEuclideanDistance/D=256-8     3000000    450 ns/op  (8× faster than generic)
BenchmarkEuclideanDistance/D=512-8     2000000    850 ns/op  (8× faster than generic)
BenchmarkEuclideanDistance/D=768-8     1500000   1200 ns/op  (8× faster than generic)
BenchmarkEuclideanDistance/D=1536-8    1000000   2400 ns/op  (8× faster than generic)
```

---

## OPT-02: Object Pooling for PCA

**Goal**: Eliminate allocations in hot path using `sync.Pool`.

**Estimated Effort**: 0.5 days  
**Expected Gain**: 2.1s → 0.7s (3× speedup)

### Step 1: Identify Allocations

**Profile PCA**:

```bash
go test -bench=BenchmarkPCAUpdate -memprofile=mem.prof ./pkg/warpstore/
go tool pprof -alloc_objects mem.prof
```

**Expected Hotspots**:

```
(pprof) top
      Total: 500000 objects
      250000 (50.0%) pkg/warpstore.StreamingPCA.Update:projection
      150000 (30.0%) pkg/warpstore.StreamingPCA.Update:reconstruction
      100000 (20.0%) pkg/warpstore.StreamingPCA.Update:gradient
```

### Step 2: Add sync.Pool

**File**: `pkg/warpstore/pca/pool.go` (NEW)

```go
package pca

import (
	"sync"
)

// bufferPool provides pre-allocated float32 slices for PCA operations.
var bufferPool = sync.Pool{
	New: func() interface{} {
		// Allocate a large buffer (max dimensions)
		return make([]float32, 4096)
	},
}

// getBuffer retrieves a buffer from the pool and slices it to the required size.
func getBuffer(size int) []float32 {
	buf := bufferPool.Get().([]float32)
	if len(buf) < size {
		// Buffer too small, allocate a new one
		return make([]float32, size)
	}
	return buf[:size]
}

// putBuffer returns a buffer to the pool.
func putBuffer(buf []float32) {
	if cap(buf) >= 4096 {
		bufferPool.Put(buf[:cap(buf)])
	}
}
```

### Step 3: Refactor PCA Update

**File**: `pkg/warpstore/pca/streaming_pca.go`

**OLD Code** (allocations):

```go
func (spca *StreamingPCA) Update(x []float32) error {
	// Allocates every call ⚠️
	projection := make([]float32, spca.k)
	reconstruction := make([]float32, len(x))
	gradient := make([]float32, len(x))
	
	// Compute projection
	for i := 0; i < spca.k; i++ {
		projection[i] = dotProduct(x, spca.U[i])
	}
	
	// Compute reconstruction
	for i := 0; i < spca.k; i++ {
		for j := range reconstruction {
			reconstruction[j] += projection[i] * spca.U[i][j]
		}
	}
	
	// Compute gradient
	for i := range gradient {
		gradient[i] = x[i] - reconstruction[i]
	}
	
	// Update eigenvectors
	// ...
}
```

**NEW Code** (zero allocations):

```go
func (spca *StreamingPCA) Update(x []float32) error {
	// Get buffers from pool
	projection := getBuffer(spca.k)
	reconstruction := getBuffer(len(x))
	gradient := getBuffer(len(x))
	
	defer putBuffer(projection)
	defer putBuffer(reconstruction)
	defer putBuffer(gradient)
	
	// Zero-initialize buffers
	for i := range reconstruction[:len(x)] {
		reconstruction[i] = 0
	}
	for i := range gradient[:len(x)] {
		gradient[i] = 0
	}
	
	// Compute projection (no allocations)
	for i := 0; i < spca.k; i++ {
		projection[i] = dotProduct(x, spca.U[i])
	}
	
	// Compute reconstruction (no allocations)
	for i := 0; i < spca.k; i++ {
		for j := range reconstruction[:len(x)] {
			reconstruction[j] += projection[i] * spca.U[i][j]
		}
	}
	
	// Compute gradient (no allocations)
	for i := range gradient[:len(x)] {
		gradient[i] = x[i] - reconstruction[i]
	}
	
	// Update eigenvectors
	// ...
	
	return nil
}
```

### Step 4: Validate Zero Allocations

**Benchmark**:

```bash
cat > pkg/warpstore/pca/pool_test.go <<'EOF'
package pca

import (
	"math/rand"
	"testing"
)

func BenchmarkPCAUpdateWithPool(b *testing.B) {
	spca := NewStreamingPCA(512, 3, 0.01)
	vec := make([]float32, 512)
	for i := range vec {
		vec[i] = rand.Float32()
	}
	
	b.ResetTimer()
	b.ReportAllocs() // Should report 0 allocs/op
	
	for i := 0; i < b.N; i++ {
		_ = spca.Update(vec)
	}
}
EOF

go test -bench=BenchmarkPCAUpdateWithPool -benchmem ./pkg/warpstore/pca/
```

**Expected Output**:

```
BenchmarkPCAUpdateWithPool-8    3000000    450 ns/op    0 B/op    0 allocs/op
```

---

## OPT-03: LRU CbCr Cache

**Goal**: Limit CbCr cache size with LRU eviction policy.

**Estimated Effort**: 1 day  
**Expected Gain**: 1.84 GB → 100 MB (18× memory reduction)

### Step 1: Create LRU Cache Module

**File**: `pkg/warpstore/cache/lru.go`

```go
// Package cache provides caching implementations for Warp-Core.
package cache

import (
	"container/list"
	"sync"
)

// LRUCache implements Least Recently Used cache with a fixed capacity.
type LRUCache struct {
	capacity int
	items    map[int]*list.Element // docID -> list element
	lru      *list.List            // Least recently used list
	mu       sync.RWMutex
	
	// Metrics
	hits   int64
	misses int64
	evictions int64
}

// entry represents a cache entry.
type entry struct {
	key   int
	value [2]float32
}

// NewLRUCache creates a new LRU cache with the given capacity.
func NewLRUCache(capacity int) *LRUCache {
	return &LRUCache{
		capacity: capacity,
		items:    make(map[int]*list.Element),
		lru:      list.New(),
	}
}

// Get retrieves a value from the cache.
func (c *LRUCache) Get(key int) ([2]float32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if elem, ok := c.items[key]; ok {
		// Move to front (most recently used)
		c.lru.MoveToFront(elem)
		c.hits++
		return elem.Value.(*entry).value, true
	}
	
	c.misses++
	return [2]float32{}, false
}

// Put adds or updates a value in the cache.
func (c *LRUCache) Put(key int, value [2]float32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	// Check if already exists
	if elem, ok := c.items[key]; ok {
		// Update value and move to front
		c.lru.MoveToFront(elem)
		elem.Value.(*entry).value = value
		return
	}
	
	// Add new entry
	elem := c.lru.PushFront(&entry{key, value})
	c.items[key] = elem
	
	// Evict if over capacity
	if c.lru.Len() > c.capacity {
		c.evictOldest()
	}
}

// evictOldest removes the least recently used entry.
func (c *LRUCache) evictOldest() {
	elem := c.lru.Back()
	if elem != nil {
		c.lru.Remove(elem)
		delete(c.items, elem.Value.(*entry).key)
		c.evictions++
	}
}

// Size returns the current cache size.
func (c *LRUCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lru.Len()
}

// HitRate returns the cache hit rate.
func (c *LRUCache) HitRate() float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	total := c.hits + c.misses
	if total == 0 {
		return 0
	}
	return float64(c.hits) / float64(total)
}

// Stats returns cache statistics.
func (c *LRUCache) Stats() CacheStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	return CacheStats{
		Hits:      c.hits,
		Misses:    c.misses,
		Evictions: c.evictions,
		Size:      c.lru.Len(),
		HitRate:   c.HitRate(),
	}
}

// CacheStats contains cache statistics.
type CacheStats struct {
	Hits      int64
	Misses    int64
	Evictions int64
	Size      int
	HitRate   float64
}
```

### Step 2: Replace Unbounded Cache in Store

**File**: `pkg/warpstore/store.go`

**OLD Code**:

```go
type Store struct {
	// Unbounded cache ⚠️
	cbcrCache map[int][2]float32
	cacheMu   sync.RWMutex
}

func (s *Store) getCbCr(docID int) [2]float32 {
	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()
	
	if cbcr, ok := s.cbcrCache[docID]; ok {
		return cbcr
	}
	
	// Miss: decode from video
	cbcr := s.decodeCbCrFromVideo(docID)
	
	// Cache result (unbounded growth)
	s.cacheMu.Lock()
	s.cbcrCache[docID] = cbcr
	s.cacheMu.Unlock()
	
	return cbcr
}
```

**NEW Code**:

```go
import "github.com/fluxibri/fluxibri_core/pkg/warpstore/cache"

type Store struct {
	// LRU cache with fixed capacity
	cbcrCache *cache.LRUCache
}

func NewStore(config Config) (*Store, error) {
	cacheSize := config.CbCrCacheSize
	if cacheSize == 0 {
		cacheSize = 10000 // Default
	}
	
	return &Store{
		cbcrCache: cache.NewLRUCache(cacheSize),
		// ...
	}, nil
}

func (s *Store) getCbCr(docID int) [2]float32 {
	// Check cache (thread-safe)
	if cbcr, ok := s.cbcrCache.Get(docID); ok {
		return cbcr
	}
	
	// Miss: decode from video
	cbcr := s.decodeCbCrFromVideo(docID)
	
	// Cache result (automatic LRU eviction)
	s.cbcrCache.Put(docID, cbcr)
	
	return cbcr
}
```

### Step 3: Add Configuration

**File**: `.env`

```bash
# CbCr cache size (default: 10000)
CBCR_CACHE_SIZE=10000
```

**File**: `pkg/config/warp.go`

```go
type WarpConfig struct {
	// ... existing fields
	
	// CbCrCacheSize is the maximum number of CbCr values to cache (LRU).
	// Default: 10000 (100 MB for float32x2 @ 10k entries)
	CbCrCacheSize int `env:"CBCR_CACHE_SIZE" default:"10000"`
}
```

### Step 4: Add Prometheus Metrics

**File**: `pkg/warpstore/metrics.go`

```go
var (
	// ... existing metrics
	
	// CbCr cache metrics
	cbcrCacheHitRate = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "warp_cbcr_cache_hit_rate",
		Help: "CbCr cache hit rate (0-1)",
	})
	
	cbcrCacheSize = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "warp_cbcr_cache_size_entries",
		Help: "Current CbCr cache size (number of entries)",
	})
	
	cbcrCacheEvictions = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "warp_cbcr_cache_evictions_total",
		Help: "Total CbCr cache evictions",
	})
)

func init() {
	prometheus.MustRegister(cbcrCacheHitRate)
	prometheus.MustRegister(cbcrCacheSize)
	prometheus.MustRegister(cbcrCacheEvictions)
}

// UpdateCbCrCacheMetrics updates Prometheus metrics for CbCr cache.
func (s *Store) UpdateCbCrCacheMetrics() {
	stats := s.cbcrCache.Stats()
	cbcrCacheHitRate.Set(stats.HitRate)
	cbcrCacheSize.Set(float64(stats.Size))
	cbcrCacheEvictions.Add(float64(stats.Evictions))
}
```

### Step 5: Benchmark Memory Usage

```bash
cat > pkg/warpstore/cache/bench_test.go <<'EOF'
package cache

import (
	"math/rand"
	"testing"
)

func BenchmarkLRUCache(b *testing.B) {
	cache := NewLRUCache(10000)
	
	b.Run("Put", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			cache.Put(i, [2]float32{rand.Float32(), rand.Float32()})
		}
	})
	
	b.Run("Get_Hit", func(b *testing.B) {
		// Pre-populate
		for i := 0; i < 10000; i++ {
			cache.Put(i, [2]float32{rand.Float32(), rand.Float32()})
		}
		
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, _ = cache.Get(i % 10000)
		}
	})
	
	b.Run("Get_Miss", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = cache.Get(100000 + i)
		}
	})
}

func TestLRUCacheEviction(t *testing.T) {
	cache := NewLRUCache(3)
	
	cache.Put(1, [2]float32{1.0, 1.0})
	cache.Put(2, [2]float32{2.0, 2.0})
	cache.Put(3, [2]float32{3.0, 3.0})
	
	if cache.Size() != 3 {
		t.Errorf("Expected size 3, got %d", cache.Size())
	}
	
	// Add 4th item, should evict oldest (1)
	cache.Put(4, [2]float32{4.0, 4.0})
	
	if cache.Size() != 3 {
		t.Errorf("Expected size 3, got %d", cache.Size())
	}
	
	// Check that 1 was evicted
	if _, ok := cache.Get(1); ok {
		t.Error("Expected key 1 to be evicted")
	}
	
	// Check that 4 exists
	if _, ok := cache.Get(4); !ok {
		t.Error("Expected key 4 to exist")
	}
}
EOF

go test -v ./pkg/warpstore/cache/
```

**Expected**:
- Cache stays at 10k entries (100 MB)
- Hit rate: 60-80% for typical workloads
- Evictions: ~10-20% of gets for 1M corpus

---

## Testing & Validation

### Run Full Benchmark Suite

```bash
# Before optimizations (baseline)
go test -bench=. ./tests/ -benchtime=5s > baseline.txt

# After OPT-01 (SIMD dispatch)
go test -bench=. ./tests/ -benchtime=5s > after_opt01.txt
benchstat baseline.txt after_opt01.txt

# After OPT-02 (object pooling)
go test -bench=. ./tests/ -benchtime=5s > after_opt02.txt
benchstat after_opt01.txt after_opt02.txt

# After OPT-03 (LRU cache)
go test -bench=. ./tests/ -benchtime=5s > after_opt03.txt
benchstat after_opt02.txt after_opt03.txt
```

### Expected Improvements

**After All 3 Quick Wins**:

```
name                      old time/op    new time/op    delta
WarpQuery/baseline        7.56ms ± 2%    1.85ms ± 1%   -75.5%
WarpInsert/full_opt       158μs ± 3%     95μs ± 2%     -39.9%

name                      old alloc/op   new alloc/op   delta
WarpQuery/baseline        9.77MB ± 0%    0.54MB ± 0%   -94.5%
WarpInsert/full_opt       2.31MB ± 0%    0.08MB ± 0%   -96.5%

name                      old allocs/op  new allocs/op  delta
WarpQuery/baseline        12345 ± 0%     45 ± 0%       -99.6%
WarpInsert/full_opt       3456 ± 0%      12 ± 0%       -99.7%
```

### Validate Accuracy (No Regression)

```bash
go test -run=TestWarpEndToEnd ./tests/
```

**Expected**: All tests pass, recall@10 ≥ 95%

---

## Troubleshooting

### SIMD Not Detected

**Problem**: `euclideanGeneric` being used instead of SIMD.

**Solution**:

```bash
# Check CPU features
go test -v -run=TestSIMDDetection ./pkg/warpstore/distance/simd/
```

Add test:

```go
func TestSIMDDetection(t *testing.T) {
	fmt.Println("Detected SIMD backend:", detectBackend())
	
	if cpu.X86.HasAVX512F {
		t.Log("AVX-512 available")
	} else if cpu.X86.HasAVX2 {
		t.Log("AVX2 available")
	} else if cpu.ARM64.HasNEON {
		t.Log("NEON available")
	} else {
		t.Log("No SIMD available (using generic)")
	}
}
```

### Object Pool Not Working

**Problem**: Still seeing allocations in PCA update.

**Solution**:

```bash
# Profile to find remaining allocations
go test -bench=BenchmarkPCAUpdate -memprofile=mem.prof ./pkg/warpstore/pca/
go tool pprof -alloc_objects mem.prof
```

Check for:
- Forgotten `defer putBuffer()`
- Slice append operations (use fixed-size buffers)
- String concatenation (use `strings.Builder`)

### LRU Cache Low Hit Rate

**Problem**: Hit rate <40% (expected 60-80%).

**Solution**:

```bash
# Increase cache size
export CBCR_CACHE_SIZE=50000

# Or profile access patterns
go test -run=TestCbCrCacheHitRate -v ./pkg/warpstore/
```

Add test to log access patterns:

```go
func TestCbCrCacheHitRate(t *testing.T) {
	// Simulate 100k queries on 1M corpus
	cache := NewLRUCache(10000)
	
	hits := 0
	misses := 0
	
	for i := 0; i < 100000; i++ {
		// Zipfian distribution (realistic access pattern)
		docID := zipfSample(1000000, 1.2)
		
		if _, ok := cache.Get(docID); ok {
			hits++
		} else {
			misses++
			cache.Put(docID, [2]float32{0, 0})
		}
	}
	
	hitRate := float64(hits) / float64(hits + misses)
	t.Logf("Hit rate: %.2f%%", hitRate*100)
	
	if hitRate < 0.40 {
		t.Errorf("Hit rate too low: %.2f%% (expected >40%%)", hitRate*100)
	}
}
```

---

## Success Criteria

✅ **OPT-01**: Distance computation 8× faster (verified with benchmark)  
✅ **OPT-02**: PCA updates show 0 allocs/op (verified with `-benchmem`)  
✅ **OPT-03**: CbCr cache memory ≤ 100 MB (verified with Prometheus)  
✅ **Overall**: Query latency <2ms, insert throughput >10k/s  
✅ **No Regression**: All tests pass, recall@10 ≥ 95%

---

**Next Steps**: Proceed to Medium Wins (Week 4-5) for async compaction, PGM-Index, and AVX-512 support.
