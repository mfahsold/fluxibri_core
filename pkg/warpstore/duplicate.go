// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"fmt"
	"math/rand"
	"sync"

	"gonum.org/v1/gonum/mat"
)

const (
	// defaultSimhashBits is the bit-length of the SimHash fingerprint.
	// 64 bits provides a good balance between collision probability and storage.
	defaultSimhashBits = 64
)

// DuplicateDetector uses a Locality-Sensitive Hashing (LSH) algorithm (SimHash)
// to identify duplicate or near-duplicate vectors.
type DuplicateDetector struct {
	bits         int
	hyperplanes  *mat.Dense
	fingerprints map[uint64]struct{}
	mu           sync.RWMutex
}

// NewDuplicateDetector creates and initializes a new detector.
// It generates the random hyperplanes needed for the SimHash algorithm.
func NewDuplicateDetector(dims int) (*DuplicateDetector, error) {
	if dims <= 0 {
		return nil, fmt.Errorf("duplicate detector: invalid dimensions %d (must be > 0)", dims)
	}

	bits := defaultSimhashBits

	// Generate random hyperplanes. Each column is a random vector.
	randData := make([]float64, dims*bits)
	for i := range randData {
		randData[i] = rand.NormFloat64()
	}
	hyperplanes := mat.NewDense(dims, bits, randData)

	return &DuplicateDetector{
		bits:         bits,
		hyperplanes:  hyperplanes,
		fingerprints: make(map[uint64]struct{}),
	}, nil
}

// Fingerprint computes the SimHash fingerprint for a given vector.
func (d *DuplicateDetector) Fingerprint(vector []float32) uint64 {
	if d == nil {
		return 0
	}

	vec64 := make([]float64, len(vector))
	for i, v := range vector {
		vec64[i] = float64(v)
	}
	vecMat := mat.NewVecDense(len(vec64), vec64)

	// Project the vector onto the hyperplanes
	var result mat.Dense
	result.Mul(vecMat.T(), d.hyperplanes)

	var hash uint64
	for i := 0; i < d.bits; i++ {
		if result.At(0, i) > 0 {
			hash |= (1 << i)
		}
	}
	return hash
}

// AddAndCheck adds a vector's fingerprint to the detector's set and returns
// true if the fingerprint was already present (indicating a potential duplicate).
func (d *DuplicateDetector) AddAndCheck(vector []float32) bool {
	if d == nil {
		return false
	}

	hash := d.Fingerprint(vector)

	d.mu.Lock()
	defer d.mu.Unlock()

	_, exists := d.fingerprints[hash]
	if !exists {
		d.fingerprints[hash] = struct{}{}
	}

	return exists
}

// BatchAdd populates the detector with an initial set of fingerprints from a batch of vectors.
// It returns the number of duplicates found in the batch.
func (d *DuplicateDetector) BatchAdd(vectors [][]float32) int {
	if d == nil || len(vectors) == 0 {
		return 0
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	duplicates := 0
	for _, vec := range vectors {
		hash := d.Fingerprint(vec)
		if _, exists := d.fingerprints[hash]; exists {
			duplicates++
		} else {
			d.fingerprints[hash] = struct{}{}
		}
	}
	return duplicates
}
