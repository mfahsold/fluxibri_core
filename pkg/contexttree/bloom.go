// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later
//lint:file-ignore U1000 Experimental bloom filter helpers are wired in by the upcoming Warp indexing path

package contexttree

import (
	"math"
	"strconv"
	"strings"
	"sync"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
)

const (
	defaultBloomBits   = 256
	defaultBloomHashes = 3
)

var (
	onceBucket        sync.Once
	cachedBucketWidth = 0.05
)

type bloomFilter struct {
	bits []uint64
	size uint64
	h    uint64
}

func newBloomFilter(bits uint64, hashes uint64) *bloomFilter {
	if bits == 0 {
		bits = defaultBloomBits
	}
	if hashes == 0 {
		hashes = defaultBloomHashes
	}
	words := (bits + 63) / 64
	return &bloomFilter{
		bits: make([]uint64, words),
		size: bits,
		h:    hashes,
	}
}

func (b *bloomFilter) add(v uint64) {
	if b == nil || b.size == 0 {
		return
	}
	h1 := mix64(v)
	h2 := mix64(v ^ 0x9e3779b97f4a7c15)
	for i := uint64(0); i < b.h; i++ {
		idx := (h1 + i*h2) % b.size
		word := idx / 64
		bit := idx % 64
		b.bits[word] |= 1 << bit
	}
}

func (b *bloomFilter) mayContain(v uint64) bool {
	if b == nil || b.size == 0 {
		return false
	}
	h1 := mix64(v)
	h2 := mix64(v ^ 0x9e3779b97f4a7c15)
	for i := uint64(0); i < b.h; i++ {
		idx := (h1 + i*h2) % b.size
		word := idx / 64
		bit := idx % 64
		if b.bits[word]&(1<<bit) == 0 {
			return false
		}
	}
	return true
}

func mix64(x uint64) uint64 {
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func bucketForY(value float32) uint64 {
	width := getBucketWidth()
	if width <= 0 {
		width = 0.05
	}
	idx := int64(math.Floor(float64(value) / width))
	zigzag := uint64(uint64(idx<<1) ^ uint64((idx >> 63)))
	return zigzag
}

func getBucketWidth() float64 {
	onceBucket.Do(func() {
		if v := stringsTrim(cfgpkg.GetStringWithFallback("WARP_TREE_BUCKET_WIDTH", cfgpkg.GetEnvDirect("WARP_TREE_BUCKET_WIDTH"))); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
				cachedBucketWidth = f
			}
		}
	})
	return cachedBucketWidth
}

func stringsTrim(s string) string { return strings.TrimSpace(s) }
