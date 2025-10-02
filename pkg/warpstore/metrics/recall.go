// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

// Package metrics provides ANN benchmark evaluation metrics.
// Implements Recall@K, Precision@K, MAP@K according to ann-benchmarks.com.
package metrics

import (
	"math"
	"sort"
)

// RecallAtK computes Recall@K: fraction of ground truth neighbors found in top-K results.
// groundTruth: true k-NN IDs (typically 100 neighbors)
// results: approximate k-NN IDs returned by system
// k: cutoff (e.g., 1, 10, 100)
//
// Formula: |groundTruth[:k] ∩ results[:k]| / k
//
// Example:
//
//	groundTruth = [5, 12, 7, 99, ...]  (100 true neighbors)
//	results = [5, 7, 42, 12, ...]      (100 approximate neighbors)
//	RecallAt10 = 3/10 = 0.3 (found 5, 7, 12 in top 10)
func RecallAtK(groundTruth, results []int32, k int) float64 {
	if k <= 0 {
		return 0.0
	}
	if k > len(groundTruth) {
		k = len(groundTruth)
	}
	if k > len(results) {
		k = len(results)
	}

	// Convert ground truth to set
	gtSet := make(map[int32]bool, k)
	for i := 0; i < k && i < len(groundTruth); i++ {
		gtSet[groundTruth[i]] = true
	}

	// Count matches in top-K results
	matches := 0
	for i := 0; i < k && i < len(results); i++ {
		if gtSet[results[i]] {
			matches++
		}
	}

	return float64(matches) / float64(k)
}

// PrecisionAtK computes Precision@K: fraction of returned neighbors that are correct.
// Same as Recall@K for k-NN (since |groundTruth| = |results| = k).
func PrecisionAtK(groundTruth, results []int32, k int) float64 {
	return RecallAtK(groundTruth, results, k)
}

// MeanAveragePrecisionAtK computes MAP@K: mean of precision at each relevant position.
// MAP@K = (1/min(k, |relevant|)) * Σ Precision(r) where r are relevant positions
//
// Example:
//
//	groundTruth = [5, 12, 7]
//	results = [5, 42, 7, 12]  (positions: 5@1, 7@3, 12@4)
//	AP@4 = (P@1 + P@3 + P@4) / 3 = (1/1 + 2/3 + 3/4) / 3 = 0.806
func MeanAveragePrecisionAtK(groundTruth, results []int32, k int) float64 {
	if k <= 0 || len(groundTruth) == 0 {
		return 0.0
	}

	// Convert ground truth to set
	gtSet := make(map[int32]bool, len(groundTruth))
	for _, id := range groundTruth {
		gtSet[id] = true
	}

	sumPrecision := 0.0
	relevant := 0

	// Compute precision at each relevant position
	for i := 0; i < k && i < len(results); i++ {
		if gtSet[results[i]] {
			relevant++
			precision := float64(relevant) / float64(i+1)
			sumPrecision += precision
		}
	}

	if relevant == 0 {
		return 0.0
	}

	return sumPrecision / float64(min(k, len(groundTruth)))
}

// NDCGAtK computes Normalized Discounted Cumulative Gain at K.
// Measures ranking quality with position-based discounting.
// NDCG@K = DCG@K / IDCG@K
//
// DCG@K = Σ (rel_i / log2(i+1)) for i in [1, k]
// IDCG@K = DCG of perfect ranking (ground truth order)
func NDCGAtK(groundTruth, results []int32, k int) float64 {
	if k <= 0 || len(groundTruth) == 0 {
		return 0.0
	}

	// Convert ground truth to relevance scores (1 if in ground truth, 0 otherwise)
	gtSet := make(map[int32]bool, len(groundTruth))
	for _, id := range groundTruth {
		gtSet[id] = true
	}

	// Compute DCG for results
	dcg := 0.0
	for i := 0; i < k && i < len(results); i++ {
		if gtSet[results[i]] {
			// Binary relevance: rel = 1 if relevant, 0 otherwise
			dcg += 1.0 / math.Log2(float64(i+2)) // i+2 because log2(1) = 0
		}
	}

	// Compute IDCG (perfect ranking: all ground truth at top)
	idcg := 0.0
	for i := 0; i < k && i < len(groundTruth); i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}

	if idcg == 0.0 {
		return 0.0
	}

	return dcg / idcg
}

// BatchRecallAtK computes average Recall@K across multiple queries.
// groundTruths: [numQueries][k] ground truth IDs
// results: [numQueries][k] approximate IDs
// k: cutoff
func BatchRecallAtK(groundTruths, results [][]int32, k int) float64 {
	if len(groundTruths) == 0 || len(results) == 0 {
		return 0.0
	}
	if len(groundTruths) != len(results) {
		return 0.0
	}

	totalRecall := 0.0
	for i := range groundTruths {
		totalRecall += RecallAtK(groundTruths[i], results[i], k)
	}

	return totalRecall / float64(len(groundTruths))
}

// DistanceMetrics holds per-query distance statistics.
type DistanceMetrics struct {
	QueryID       int
	GroundTruth   []int32   // True k-NN IDs
	Results       []int32   // Approximate k-NN IDs
	Distances     []float32 // Distances to results
	RecallAt1     float64
	RecallAt10    float64
	RecallAt100   float64
	PrecisionAt10 float64
	MAP           float64
	NDCG          float64
}

// ComputeMetrics calculates all ANN metrics for a query.
func ComputeMetrics(queryID int, groundTruth, results []int32, distances []float32) DistanceMetrics {
	return DistanceMetrics{
		QueryID:       queryID,
		GroundTruth:   groundTruth,
		Results:       results,
		Distances:     distances,
		RecallAt1:     RecallAtK(groundTruth, results, 1),
		RecallAt10:    RecallAtK(groundTruth, results, 10),
		RecallAt100:   RecallAtK(groundTruth, results, 100),
		PrecisionAt10: PrecisionAtK(groundTruth, results, 10),
		MAP:           MeanAveragePrecisionAtK(groundTruth, results, 100),
		NDCG:          NDCGAtK(groundTruth, results, 100),
	}
}

// SortByDistance sorts result IDs by distance (ascending).
// Returns sorted IDs and distances.
func SortByDistance(ids []int32, distances []float32) ([]int32, []float32) {
	type pair struct {
		id   int32
		dist float32
	}

	pairs := make([]pair, len(ids))
	for i := range ids {
		pairs[i] = pair{id: ids[i], dist: distances[i]}
	}

	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].dist < pairs[j].dist
	})

	sortedIDs := make([]int32, len(pairs))
	sortedDists := make([]float32, len(pairs))
	for i, p := range pairs {
		sortedIDs[i] = p.id
		sortedDists[i] = p.dist
	}

	return sortedIDs, sortedDists
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
