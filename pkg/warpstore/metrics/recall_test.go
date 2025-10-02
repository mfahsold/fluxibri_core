// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package metrics

import (
	"testing"
)

func TestRecallAtK(t *testing.T) {
	groundTruth := []int32{5, 12, 7, 99, 42, 18, 31, 66, 88, 3}
	results := []int32{5, 7, 42, 12, 100, 18, 31, 200, 88, 3}

	tests := []struct {
		k        int
		expected float64
	}{
		{k: 1, expected: 1.0},   // Found 5 at position 1
		{k: 10, expected: 0.8},  // Found 8/10: 5, 7, 42, 12, 18, 31, 88, 3
		{k: 100, expected: 0.8}, // Same as k=10 (only 10 elements)
	}

	for _, tc := range tests {
		recall := RecallAtK(groundTruth, results, tc.k)
		if recall != tc.expected {
			t.Errorf("RecallAt%d: expected %.2f, got %.2f", tc.k, tc.expected, recall)
		}
	}
}

func TestMeanAveragePrecisionAtK(t *testing.T) {
	groundTruth := []int32{5, 12, 7}
	results := []int32{5, 42, 7, 12} // Positions: 5@1, 7@3, 12@4

	// AP@4 = (P@1 + P@3 + P@4) / 3
	//      = (1/1 + 2/3 + 3/4) / 3
	//      = (1.0 + 0.667 + 0.75) / 3 = 0.806
	map4 := MeanAveragePrecisionAtK(groundTruth, results, 4)
	expected := (1.0 + 2.0/3.0 + 3.0/4.0) / 3.0

	if abs(map4-expected) > 0.001 {
		t.Errorf("MAP@4: expected %.3f, got %.3f", expected, map4)
	}
}

func TestNDCGAtK(t *testing.T) {
	groundTruth := []int32{5, 12, 7}
	results := []int32{5, 42, 7, 12} // Positions: 5@1, 7@3, 12@4

	// DCG = 1/log2(2) + 1/log2(4) + 1/log2(5)
	//     = 1.0 + 0.5 + 0.431 = 1.931
	// IDCG = 1/log2(2) + 1/log2(3) + 1/log2(4)
	//      = 1.0 + 0.631 + 0.5 = 2.131
	// NDCG = 1.931 / 2.131 = 0.906

	ndcg := NDCGAtK(groundTruth, results, 4)

	if ndcg < 0.9 || ndcg > 1.0 {
		t.Errorf("NDCG@4: expected ~0.906, got %.3f", ndcg)
	}
}

func TestBatchRecallAtK(t *testing.T) {
	groundTruths := [][]int32{
		{5, 12, 7},
		{1, 2, 3},
		{10, 20, 30},
	}
	results := [][]int32{
		{5, 12, 7},   // Perfect: 3/3 = 1.0
		{1, 2, 99},   // Good: 2/3 = 0.667
		{99, 98, 97}, // Bad: 0/3 = 0.0
	}

	avgRecall := BatchRecallAtK(groundTruths, results, 3)
	expected := (1.0 + 0.667 + 0.0) / 3.0 // = 0.556

	if abs(avgRecall-expected) > 0.01 {
		t.Errorf("BatchRecallAt3: expected %.3f, got %.3f", expected, avgRecall)
	}
}

func TestSortByDistance(t *testing.T) {
	ids := []int32{5, 12, 7, 99}
	distances := []float32{1.5, 0.3, 2.1, 0.8}

	sortedIDs, sortedDists := SortByDistance(ids, distances)

	expectedIDs := []int32{12, 99, 5, 7}
	expectedDists := []float32{0.3, 0.8, 1.5, 2.1}

	for i := range expectedIDs {
		if sortedIDs[i] != expectedIDs[i] {
			t.Errorf("SortedIDs[%d]: expected %d, got %d", i, expectedIDs[i], sortedIDs[i])
		}
		if abs(float64(sortedDists[i]-expectedDists[i])) > 0.001 {
			t.Errorf("SortedDists[%d]: expected %.1f, got %.1f", i, expectedDists[i], sortedDists[i])
		}
	}
}

func TestComputeMetrics(t *testing.T) {
	groundTruth := []int32{5, 12, 7, 99, 42}
	results := []int32{5, 7, 42, 12, 100}
	distances := []float32{0.1, 0.3, 0.5, 0.7, 0.9}

	m := ComputeMetrics(0, groundTruth, results, distances)

	if m.RecallAt1 != 1.0 {
		t.Errorf("RecallAt1: expected 1.0, got %.2f", m.RecallAt1)
	}
	if m.RecallAt10 < 0.7 || m.RecallAt10 > 0.9 {
		t.Errorf("RecallAt10: expected ~0.8, got %.2f", m.RecallAt10)
	}
	if m.MAP <= 0.0 || m.MAP > 1.0 {
		t.Errorf("MAP: expected (0, 1], got %.2f", m.MAP)
	}
	if m.NDCG <= 0.0 || m.NDCG > 1.0 {
		t.Errorf("NDCG: expected (0, 1], got %.2f", m.NDCG)
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func BenchmarkRecallAtK(b *testing.B) {
	groundTruth := make([]int32, 100)
	results := make([]int32, 100)
	for i := 0; i < 100; i++ {
		groundTruth[i] = int32(i)
		results[i] = int32(i % 50) // 50% overlap
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = RecallAtK(groundTruth, results, 10)
	}
}

func BenchmarkBatchRecallAtK(b *testing.B) {
	groundTruths := make([][]int32, 10000)
	results := make([][]int32, 10000)
	for i := 0; i < 10000; i++ {
		groundTruths[i] = make([]int32, 100)
		results[i] = make([]int32, 100)
		for j := 0; j < 100; j++ {
			groundTruths[i][j] = int32(j)
			results[i][j] = int32(j % 50)
		}
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = BatchRecallAtK(groundTruths, results, 10)
	}
}
