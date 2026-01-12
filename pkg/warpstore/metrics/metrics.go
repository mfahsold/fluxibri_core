package metrics

import "math"

// Metrics for warpstore operations

// QueryMetrics holds metrics for a query operation
type QueryMetrics struct {
	QueryTime            float64
	Recall               float64
	Precision            float64
	IndexSize            int64
	MemoryUsage          int64
	DistanceComputations int64
}

// BuildMetrics holds metrics for a build operation
type BuildMetrics struct {
	BuildTime        float64
	IndexSize        int64
	MemoryUsage      int64
	CompressionRatio float64
}

// SearchMetrics holds metrics for a search operation
type SearchMetrics struct {
	SearchTime           float64
	Candidates           int
	Results              int
	DistanceComputations int64
}

// RecallAtK calculates recall@k for a single query
// groundTruth: the relevant item IDs for this query
// results: the search result IDs (in ranked order)
// k: the number of top results to consider
func RecallAtK(groundTruth []int32, results []int32, k int) float64 {
	if len(groundTruth) == 0 {
		return 0.0
	}

	// Create a set of ground truth IDs for fast lookup
	gtSet := make(map[int32]bool)
	for _, id := range groundTruth {
		gtSet[id] = true
	}

	// Count how many relevant items are in top k results
	found := 0
	limit := k
	if len(results) < k {
		limit = len(results)
	}

	for i := 0; i < limit; i++ {
		if gtSet[results[i]] {
			found++
		}
	}

	return float64(found) / float64(len(groundTruth))
}

// PrecisionAtK calculates precision@k for a single query
// groundTruth: the relevant item IDs for this query
// results: the search result IDs (in ranked order)
// k: the number of top results to consider
func PrecisionAtK(groundTruth []int32, results []int32, k int) float64 {
	if len(results) == 0 || k == 0 {
		return 0.0
	}

	// Create a set of ground truth IDs for fast lookup
	gtSet := make(map[int32]bool)
	for _, id := range groundTruth {
		gtSet[id] = true
	}

	// Count how many relevant items are in top k results
	found := 0
	limit := k
	if len(results) < k {
		limit = len(results)
	}

	for i := 0; i < limit; i++ {
		if gtSet[results[i]] {
			found++
		}
	}

	return float64(found) / float64(limit)
}

// MeanAveragePrecisionAtK calculates MAP@k for a single query
// groundTruth: the relevant item IDs for this query
// results: the search result IDs (in ranked order)
// k: the number of top results to consider
func MeanAveragePrecisionAtK(groundTruth []int32, results []int32, k int) float64 {
	if len(groundTruth) == 0 {
		return 0.0
	}

	// Create a set of ground truth IDs for fast lookup
	gtSet := make(map[int32]bool)
	for _, id := range groundTruth {
		gtSet[id] = true
	}

	// Calculate average precision
	numRelevant := 0
	sumPrecision := 0.0

	limit := k
	if len(results) < k {
		limit = len(results)
	}

	for i := 0; i < limit; i++ {
		if gtSet[results[i]] {
			numRelevant++
			precision := float64(numRelevant) / float64(i+1)
			sumPrecision += precision
		}
	}

	if numRelevant == 0 {
		return 0.0
	}

	return sumPrecision / float64(len(groundTruth))
}

// NDCGAtK calculates NDCG@k for a single query
// groundTruth: the relevant item IDs for this query (assumes binary relevance)
// results: the search result IDs (in ranked order)
// k: the number of top results to consider
func NDCGAtK(groundTruth []int32, results []int32, k int) float64 {
	if len(results) == 0 {
		return 0.0
	}

	// Create a set of ground truth IDs for fast lookup
	gtSet := make(map[int32]bool)
	for _, id := range groundTruth {
		gtSet[id] = true
	}

	// Calculate DCG@k
	dcg := 0.0
	limit := k
	if len(results) < k {
		limit = len(results)
	}

	for i := 0; i < limit; i++ {
		rel := 0.0
		if gtSet[results[i]] {
			rel = 1.0 // Binary relevance
		}
		if i == 0 {
			dcg += rel
		} else {
			dcg += rel / log2(float64(i+1))
		}
	}

	// Calculate IDCG@k (ideal DCG)
	idcg := 0.0
	relevantCount := len(groundTruth)
	idcgLimit := k
	if relevantCount < k {
		idcgLimit = relevantCount
	}

	for i := 0; i < idcgLimit; i++ {
		rel := 1.0 // Binary relevance
		if i == 0 {
			idcg += rel
		} else {
			idcg += rel / log2(float64(i+1))
		}
	}

	if idcg == 0.0 {
		return 0.0
	}

	return dcg / idcg
}

// log2 calculates log base 2
func log2(x float64) float64 {
	// Simple approximation for log2
	if x <= 0 {
		return 0
	}
	return math.Log(x) / math.Log(2)
}
