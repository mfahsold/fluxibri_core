// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"math/rand"
	"sync"
	"testing"
)

// TestDuplicateDetector_BasicFingerprinting tests that identical vectors produce same fingerprint.
func TestDuplicateDetector_BasicFingerprinting(t *testing.T) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		t.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	// Create a test vector
	vec := make([]float32, dims)
	for i := range vec {
		vec[i] = rand.Float32()
	}

	// First add should not be duplicate
	isDup := detector.AddAndCheck(vec)
	if isDup {
		t.Error("First add of vector should not be marked as duplicate")
	}

	// Second add of identical vector should be duplicate
	isDup = detector.AddAndCheck(vec)
	if !isDup {
		t.Error("Second add of identical vector should be marked as duplicate")
	}

	// Slightly modified vector should not be duplicate (LSH allows some tolerance)
	vecCopy := make([]float32, dims)
	copy(vecCopy, vec)
	vecCopy[0] += 0.001 // Small perturbation
	isDup = detector.AddAndCheck(vecCopy)
	// Note: This might be false or true depending on LSH collision - we're just testing it doesn't crash
	_ = isDup
}

// TestDuplicateDetector_BatchAdd tests batch duplicate detection.
func TestDuplicateDetector_BatchAdd(t *testing.T) {
	dims := 64
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		t.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	// Create vectors with some exact duplicates
	vectors := make([][]float32, 10)
	for i := range vectors {
		vectors[i] = make([]float32, dims)
		for j := range vectors[i] {
			vectors[i][j] = rand.Float32()
		}
	}

	// Add some exact duplicates
	vectors[5] = vectors[2] // Duplicate of index 2
	vectors[8] = vectors[1] // Duplicate of index 1

	duplicateCount := detector.BatchAdd(vectors)

	// Should detect at least 2 duplicates (exact matches)
	if duplicateCount < 2 {
		t.Errorf("BatchAdd should detect at least 2 duplicates, got %d", duplicateCount)
	}

	// All vectors should now be in the set
	if len(detector.fingerprints) < 8 { // At least 8 unique fingerprints
		t.Errorf("Expected at least 8 unique fingerprints, got %d", len(detector.fingerprints))
	}
}

// TestDuplicateDetector_ConcurrentAccess tests thread safety.
func TestDuplicateDetector_ConcurrentAccess(t *testing.T) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		t.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	numGoroutines := 10
	vectorsPerGoroutine := 100

	var wg sync.WaitGroup
	wg.Add(numGoroutines)

	for g := 0; g < numGoroutines; g++ {
		go func(goroutineID int) {
			defer wg.Done()
			for i := 0; i < vectorsPerGoroutine; i++ {
				vec := make([]float32, dims)
				for j := range vec {
					// Use goroutine ID to create somewhat unique vectors
					vec[j] = float32(goroutineID*1000 + i + j)
				}
				// Should not panic or race
				_ = detector.AddAndCheck(vec)
			}
		}(g)
	}

	wg.Wait()

	// Verify detector has some fingerprints (concurrent adds worked)
	if len(detector.fingerprints) == 0 {
		t.Error("Detector should have fingerprints after concurrent adds")
	}
}

// TestDuplicateDetector_FingerprintConsistency tests that Fingerprint method is deterministic.
func TestDuplicateDetector_FingerprintConsistency(t *testing.T) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		t.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	vec := make([]float32, dims)
	for i := range vec {
		vec[i] = rand.Float32()
	}

	// Compute fingerprint multiple times
	fp1 := detector.Fingerprint(vec)
	fp2 := detector.Fingerprint(vec)
	fp3 := detector.Fingerprint(vec)

	if fp1 != fp2 || fp2 != fp3 {
		t.Errorf("Fingerprint should be deterministic: got %064b, %064b, %064b", fp1, fp2, fp3)
	}
}

// TestDuplicateDetector_DifferentVectors tests that different vectors produce different fingerprints (usually).
func TestDuplicateDetector_DifferentVectors(t *testing.T) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		t.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	numVectors := 100
	fingerprints := make(map[uint64]bool)

	for i := 0; i < numVectors; i++ {
		vec := make([]float32, dims)
		for j := range vec {
			vec[j] = rand.Float32() * float32(i+1)
		}
		fp := detector.Fingerprint(vec)
		fingerprints[fp] = true
	}

	// Due to LSH collisions, we won't get 100 unique fingerprints, but should get >90%
	uniqueCount := len(fingerprints)
	expectedMinUnique := int(float64(numVectors) * 0.9)

	if uniqueCount < expectedMinUnique {
		t.Errorf("Expected at least %d unique fingerprints out of %d vectors, got %d",
			expectedMinUnique, numVectors, uniqueCount)
	}
}

// TestDuplicateDetector_ZeroVector tests handling of zero vectors.
func TestDuplicateDetector_ZeroVector(t *testing.T) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		t.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	zeroVec := make([]float32, dims)

	// Should not panic
	isDup := detector.AddAndCheck(zeroVec)
	if isDup {
		t.Error("First zero vector should not be marked as duplicate")
	}

	// Second zero vector should be duplicate
	isDup = detector.AddAndCheck(zeroVec)
	if !isDup {
		t.Error("Second zero vector should be marked as duplicate")
	}
}

// TestDuplicateDetector_InvalidDimensions tests error handling for wrong dimensions.
func TestDuplicateDetector_InvalidDimensions(t *testing.T) {
	_, err := NewDuplicateDetector(0)
	if err == nil {
		t.Error("NewDuplicateDetector should fail with dims=0")
	}

	_, err = NewDuplicateDetector(-1)
	if err == nil {
		t.Error("NewDuplicateDetector should fail with dims=-1")
	}
}

// BenchmarkDuplicateDetector_AddAndCheck benchmarks AddAndCheck performance.
func BenchmarkDuplicateDetector_AddAndCheck(b *testing.B) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		b.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	// Pre-generate vectors
	vectors := make([][]float32, b.N)
	for i := range vectors {
		vectors[i] = make([]float32, dims)
		for j := range vectors[i] {
			vectors[i][j] = rand.Float32()
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = detector.AddAndCheck(vectors[i])
	}
}

// BenchmarkDuplicateDetector_Fingerprint benchmarks fingerprint computation.
func BenchmarkDuplicateDetector_Fingerprint(b *testing.B) {
	dims := 128
	detector, err := NewDuplicateDetector(dims)
	if err != nil {
		b.Fatalf("NewDuplicateDetector failed: %v", err)
	}

	vec := make([]float32, dims)
	for i := range vec {
		vec[i] = rand.Float32()
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = detector.Fingerprint(vec)
	}
}
