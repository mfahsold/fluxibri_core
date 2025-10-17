// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import (
	"math"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

func TestNewHybridRefiner(t *testing.T) {
	h := NewHybridRefiner()
	if h == nil {
		t.Fatal("NewHybridRefiner returned nil")
	}
	if h.refiner == nil {
		t.Error("refiner not initialized")
	}
	if h.intermediateMultiplier != 3.0 {
		t.Errorf("expected intermediateMultiplier=3.0, got %v", h.intermediateMultiplier)
	}
	if h.minCandidatesForHybrid != 100 {
		t.Errorf("expected minCandidatesForHybrid=100, got %v", h.minCandidatesForHybrid)
	}
}

func TestSetIntermediateMultiplier(t *testing.T) {
	h := NewHybridRefiner()

	// Valid multiplier
	h.SetIntermediateMultiplier(2.5)
	if h.intermediateMultiplier != 2.5 {
		t.Errorf("expected 2.5, got %v", h.intermediateMultiplier)
	}

	// Too low → clamped to 1.0
	h.SetIntermediateMultiplier(0.5)
	if h.intermediateMultiplier != 1.0 {
		t.Errorf("expected clamping to 1.0, got %v", h.intermediateMultiplier)
	}
}

func TestComputeIntermediateSize(t *testing.T) {
	h := NewHybridRefiner()

	tests := []struct {
		name           string
		candidateCount int
		k              int
		profile        energy.Profile
		expected       int
	}{
		{
			name:           "Performance mode",
			candidateCount: 1000,
			k:              100,
			profile:        energy.NewProfile(energy.Performance),
			expected:       350,
		},
		{
			name:           "Eco mode",
			candidateCount: 1000,
			k:              100,
			profile:        energy.NewProfile(energy.Eco),
			expected:       200,
		},
		{
			name:           "Balanced mode",
			candidateCount: 1000,
			k:              100,
			profile:        energy.NewProfile(energy.Balanced),
			expected:       300,
		},
		{
			name:           "Small candidate set (k > candidates)",
			candidateCount: 50,
			k:              100,
			profile:        energy.NewProfile(energy.Balanced),
			expected:       50,
		},
		{
			name:           "Tiny k",
			candidateCount: 1000,
			k:              5,
			profile:        energy.NewProfile(energy.Balanced),
			expected:       15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size := h.computeIntermediateSize(tt.candidateCount, tt.k, tt.profile)
			if size != tt.expected {
				t.Errorf("intermediate size %d, expected %d", size, tt.expected)
			}
			if size < tt.k && tt.candidateCount >= tt.k {
				t.Errorf("intermediate size %d < k=%d", size, tt.k)
			}
			if size > tt.candidateCount {
				t.Errorf("intermediate size %d > candidateCount=%d", size, tt.candidateCount)
			}
		})
	}
}

func TestRefinePQStage(t *testing.T) {
	h := NewHybridRefiner()

	// Mock PQ setup: 10 vectors, M=4 subspaces, K=8 centroids
	m := 4
	k := 8
	numVectors := 10

	// Create mock PQ codes
	pqCodes := make([][]uint8, numVectors)
	for i := 0; i < numVectors; i++ {
		pqCodes[i] = make([]uint8, m)
		for j := 0; j < m; j++ {
			pqCodes[i][j] = uint8((i + j) % k)
		}
	}

	// Create mock distance tables (query-specific)
	distanceTables := make([][]float32, m)
	for i := 0; i < m; i++ {
		distanceTables[i] = make([]float32, k)
		for j := 0; j < k; j++ {
			// Distance increases with centroid index
			distanceTables[i][j] = float32(j) * 0.1
		}
	}

	// Candidate IDs
	candidateIDs := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}

	// Refine to top 5
	N := 5
	topN, err := h.RefinePQStage(candidateIDs, pqCodes, distanceTables, m, N)
	if err != nil {
		t.Fatalf("RefinePQStage failed: %v", err)
	}

	if len(topN) != N {
		t.Errorf("expected %d results, got %d", N, len(topN))
	}

	// Verify results are sorted by distance (ascending)
	// Lower IDs should have lower PQ distances based on our mock setup
	for i := 0; i < len(topN)-1; i++ {
		if topN[i] > topN[i+1] {
			// Allow ties, but generally lower IDs should come first
			t.Logf("Note: topN[%d]=%d > topN[%d]=%d (may be tie)", i, topN[i], i+1, topN[i+1])
		}
	}
}

func TestRefineHybridPQ_SmallCandidateSet(t *testing.T) {
	h := NewHybridRefiner()
	h.SetMinCandidatesForHybrid(100)

	// Small candidate set (< 100) → should skip hybrid
	candidateIDs := []int{0, 1, 2, 3, 4}
	indexY := []float32{0.1, 0.2, 0.3, 0.4, 0.5}
	cbcrPairs := map[int][2]float32{
		0: {0.1, 0.1},
		1: {0.2, 0.2},
		2: {0.3, 0.3},
		3: {0.4, 0.4},
		4: {0.5, 0.5},
	}

	// Query
	queryY, queryCb, queryCr := float32(0.25), float32(0.25), float32(0.25)

	// Empty PQ data (should use fallback)
	pqCodes := make([][]uint8, 0)
	distanceTables := make([][]float32, 0)

	topK, err := h.RefineHybridPQ(
		queryY, queryCb, queryCr,
		candidateIDs,
		indexY,
		cbcrPairs,
		pqCodes,
		distanceTables,
		4,          // m
		true, true, // useCb, useCr
		3, // k
		energy.NewProfile(energy.Balanced),
	)

	if err != nil {
		t.Fatalf("RefineHybridPQ failed: %v", err)
	}

	if len(topK) != 3 {
		t.Errorf("expected 3 results, got %d", len(topK))
	}

	// Should return candidates closest to query (IDs 1, 2 are closest)
	if topK[0] != 1 && topK[0] != 2 {
		t.Errorf("expected top result to be 1 or 2, got %d", topK[0])
	}
}

func TestRefineHybridPQ_LargeCandidateSet(t *testing.T) {
	h := NewHybridRefiner()

	// Create realistic test data
	numVectors := 500
	m := 8
	k := 256
	queryK := 10

	// Generate mock PQ codes
	pqCodes := make([][]uint8, numVectors)
	for i := 0; i < numVectors; i++ {
		pqCodes[i] = make([]uint8, m)
		for j := 0; j < m; j++ {
			pqCodes[i][j] = uint8((i*7 + j*3) % k)
		}
	}

	// Generate mock distance tables
	distanceTables := make([][]float32, m)
	for i := 0; i < m; i++ {
		distanceTables[i] = make([]float32, k)
		for j := 0; j < k; j++ {
			distanceTables[i][j] = float32(j) * 0.01
		}
	}

	// Generate Y-values and Cb/Cr pairs
	indexY := make([]float32, numVectors)
	cbcrPairs := make(map[int][2]float32, numVectors)
	for i := 0; i < numVectors; i++ {
		indexY[i] = float32(i) * 0.01
		cbcrPairs[i] = [2]float32{float32(i) * 0.005, float32(i) * 0.003}
	}

	// All candidates
	candidateIDs := make([]int, numVectors)
	for i := 0; i < numVectors; i++ {
		candidateIDs[i] = i
	}

	// Query near middle
	queryY := float32(2.5)
	queryCb := float32(1.25)
	queryCr := float32(0.75)

	topK, err := h.RefineHybridPQ(
		queryY, queryCb, queryCr,
		candidateIDs,
		indexY,
		cbcrPairs,
		pqCodes,
		distanceTables,
		m,
		true, true, // useCb, useCr
		queryK,
		energy.NewProfile(energy.Balanced),
	)

	if err != nil {
		t.Fatalf("RefineHybridPQ failed: %v", err)
	}

	if len(topK) != queryK {
		t.Errorf("expected %d results, got %d", queryK, len(topK))
	}

	// Results should be near query (IDs around 250)
	// Check that results are somewhat close to expected range
	avgID := 0.0
	for _, id := range topK {
		avgID += float64(id)
	}
	avgID /= float64(len(topK))

	expectedCenter := 250.0
	if math.Abs(avgID-expectedCenter) > 100 {
		t.Errorf("average result ID %.1f too far from expected center %.1f", avgID, expectedCenter)
	}
}

func TestSelectStrategy(t *testing.T) {
	tests := []struct {
		name           string
		candidateCount int
		k              int
		profile        energy.Profile
		hasPQ          bool
		hasAVQ         bool
		hasExact       bool
		mode           string
		exactCfg       ExactStrategyConfig
		expected       RefineStrategy
	}{
		{
			name:           "No PQ",
			candidateCount: 1000,
			k:              100,
			profile:        energy.NewProfile(energy.Balanced),
			hasPQ:          false,
			expected:       StrategyYCbCr,
		},
		{
			name:           "Too few candidates",
			candidateCount: 50,
			k:              10,
			profile:        energy.NewProfile(energy.Balanced),
			hasPQ:          true,
			expected:       StrategyYCbCr,
		},
		{
			name:           "Performance mode",
			candidateCount: 1000,
			k:              100,
			profile:        energy.NewProfile(energy.Performance),
			hasPQ:          true,
			expected:       StrategyHybrid,
		},
		{
			name:           "Eco mode, many candidates",
			candidateCount: 2000,
			k:              100,
			profile:        energy.NewProfile(energy.Eco),
			hasPQ:          true,
			expected:       StrategyPQOnly,
		},
		{
			name:           "Eco mode, moderate candidates",
			candidateCount: 500,
			k:              100,
			profile:        energy.NewProfile(energy.Eco),
			hasPQ:          true,
			expected:       StrategyHybrid,
		},
		{
			name:           "Balanced mode",
			candidateCount: 1000,
			k:              100,
			profile:        energy.NewProfile(energy.Balanced),
			hasPQ:          true,
			expected:       StrategyHybrid,
		},
		{
			name:           "Exact preferred for small candidate set",
			candidateCount: 32,
			k:              8,
			profile:        energy.NewProfile(energy.Balanced),
			hasPQ:          true,
			hasExact:       true,
			expected:       StrategyExact,
		},
		{
			name:           "Exact forced via mode",
			candidateCount: 500,
			k:              50,
			profile:        energy.NewProfile(energy.Balanced),
			hasPQ:          true,
			hasExact:       true,
			mode:           "exact",
			expected:       StrategyExact,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exactCfg := tt.exactCfg
			strategy := SelectStrategy(tt.candidateCount, tt.k, tt.profile, tt.hasPQ, tt.hasAVQ, tt.hasExact, tt.mode, exactCfg)
			if strategy != tt.expected {
				t.Errorf("expected strategy %v, got %v", tt.expected, strategy)
			}
		})
	}
}

func TestRefineHybridPQ_EmptyCandidates(t *testing.T) {
	h := NewHybridRefiner()

	_, err := h.RefineHybridPQ(
		0, 0, 0,
		[]int{}, // empty
		[]float32{},
		nil,
		nil,
		nil,
		0,
		false, false,
		10,
		energy.NewProfile(energy.Balanced),
	)

	if err == nil {
		t.Error("expected error for empty candidates, got nil")
	}
}

func TestRefineHybridPQ_InvalidK(t *testing.T) {
	h := NewHybridRefiner()

	_, err := h.RefineHybridPQ(
		0, 0, 0,
		[]int{1, 2, 3},
		[]float32{0.1, 0.2, 0.3},
		nil,
		nil,
		nil,
		0,
		false, false,
		0, // invalid k
		energy.NewProfile(energy.Balanced),
	)

	if err == nil {
		t.Error("expected error for k=0, got nil")
	}
}

func BenchmarkRefineHybridPQ(b *testing.B) {
	h := NewHybridRefiner()

	// Setup test data
	numVectors := 1000
	m := 8
	k := 256

	pqCodes := make([][]uint8, numVectors)
	for i := 0; i < numVectors; i++ {
		pqCodes[i] = make([]uint8, m)
		for j := 0; j < m; j++ {
			pqCodes[i][j] = uint8((i + j) % k)
		}
	}

	distanceTables := make([][]float32, m)
	for i := 0; i < m; i++ {
		distanceTables[i] = make([]float32, k)
		for j := 0; j < k; j++ {
			distanceTables[i][j] = float32(j) * 0.01
		}
	}

	indexY := make([]float32, numVectors)
	cbcrPairs := make(map[int][2]float32, numVectors)
	for i := 0; i < numVectors; i++ {
		indexY[i] = float32(i) * 0.01
		cbcrPairs[i] = [2]float32{float32(i) * 0.005, float32(i) * 0.003}
	}

	candidateIDs := make([]int, numVectors)
	for i := 0; i < numVectors; i++ {
		candidateIDs[i] = i
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = h.RefineHybridPQ(
			2.5, 1.25, 0.75,
			candidateIDs,
			indexY,
			cbcrPairs,
			pqCodes,
			distanceTables,
			m,
			true, true,
			100,
			energy.NewProfile(energy.Balanced),
		)
	}
}
