// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// Prometheus metrics for retrieval quality tracking
//
// Research Foundation:
// - Self-RAG (arXiv:2310.11511): Adaptive retrieval reduces hallucinations 30%
// - Dense Passage Retrieval (arXiv:2004.04906): Precision@10 >70% target
// - Cross-Encoder Reranking (arXiv:1911.04683): +10-15% quality improvement
var (
	// retrievalDocsReturned tracks the number of documents retrieved per source
	//
	// Labels:
	//   - source: warp_core, web_research, cache, latent
	//   - reranked: true, false (whether reranking was applied)
	//
	// Research: Dense Passage Retrieval (arXiv:2004.04906) - Recall@10 >60% target
	// Use case: Monitor retrieval coverage, detect sparse index issues
	retrievalDocsReturned = metrics.RegisterHistogram(
		"orchestrator", "retrieval_docs_returned",
		"Number of documents returned by retrieval source",
		[]string{"source", "reranked"},
	)

	// retrievalEmptyResults counts queries with zero retrieved documents
	//
	// Labels:
	//   - source: warp_core, web_research, cache
	//
	// Use case: Critical recall failure detector
	// Target: <5% empty result rate (indicates poor recall)
	retrievalEmptyResults = metrics.RegisterCounter(
		"orchestrator", "retrieval_empty_results_total",
		"Queries returning zero documents (recall failure)",
		[]string{"source"},
	)

	// rerankingDuration tracks reranking latency by provider
	//
	// Labels:
	//   - provider: llama-server, overlap, rrf, onnx
	//
	// Buckets: 1ms-512ms (standard LLM latency buckets)
	// Research: Cross-Encoder Reranking adds 50-200ms overhead for quality gain
	rerankingDuration = metrics.RegisterHistogram(
		"orchestrator", "reranking_duration_seconds",
		"Document reranking latency by provider",
		[]string{"provider"},
	)

	// rerankingTop1Changed counts how often reranking changes the top result
	//
	// Labels: none (global counter)
	//
	// Research: Effective reranking should change top-1 result in 20-30% of cases
	// Use case: Validate reranking effectiveness (if always/never changes, investigate)
	rerankingTop1Changed = metrics.RegisterCounter(
		"orchestrator", "reranking_top1_changed_total",
		"Reranking changed the top-ranked document",
		nil,
	)

	// rerankingPositionDelta tracks document position changes after reranking
	//
	// Labels:
	//   - direction: improved (moved up), degraded (moved down), unchanged
	//
	// Use case: Sanity check - reranking should improve more than degrade
	rerankingPositionDelta = metrics.RegisterCounter(
		"orchestrator", "reranking_position_delta_total",
		"Document position changes after reranking",
		[]string{"direction"},
	)

	// retrievalSourceDistribution tracks source diversity per query
	//
	// Labels:
	//   - source: warp_core, web_research, cache, latent
	//
	// Research: Source diversity improves factual accuracy (reduce single-source bias)
	// Use case: Monitor if we're over-relying on one source
	retrievalSourceDistribution = metrics.RegisterGauge(
		"orchestrator", "retrieval_source_distribution",
		"Current distribution of retrieval sources",
		[]string{"source"},
	)

	// retrievalUniqueSources tracks unique sources used per query
	//
	// Buckets: 1, 2, 3, 4 sources (most queries use 1-2 sources)
	// Research: Multi-source retrieval improves robustness
	// Target: Average 1.5-2.0 sources per query (balance diversity vs latency)
	retrievalUniqueSources = metrics.RegisterHistogram(
		"orchestrator", "retrieval_unique_sources_per_query",
		"Number of unique retrieval sources used per query",
		nil,
	)

	// answerCitationsTotal tracks which sources are actually used in answers
	//
	// Labels:
	//   - source: warp_core, web_research, cache
	//
	// Research: Citation tracking validates retrieval quality
	// Target: Citation rate >50% (retrieved docs should be used)
	// Note: Requires LLM response parsing (future enhancement)
	answerCitationsTotal = metrics.RegisterCounter(
		"orchestrator", "answer_citations_total",
		"Documents actually cited/used in answers",
		[]string{"source"},
	)

	// selfragSkipRetrieval counts Self-RAG decisions to skip retrieval
	//
	// Labels:
	//   - query_type: math, code, factual, reasoning, creative
	//
	// Research: Self-RAG (arXiv:2310.11511) - Skip retrieval for context-free queries
	// Benefit: 30-40% faster for math/code queries
	// Target: >90% accuracy (correctly identify context-free queries)
	selfragSkipRetrieval = metrics.RegisterCounter(
		"orchestrator", "selfrag_skip_retrieval_total",
		"Self-RAG decisions to skip retrieval by query type",
		[]string{"query_type"},
	)

	// retrievalRelevanceScore tracks document relevance scores (when available)
	//
	// Labels:
	//   - source: warp_core, web_research
	//
	// Buckets: 0.0-1.0 in 0.1 increments (relevance probability)
	// Research: Dense Passage Retrieval uses cosine similarity scores
	// Target: Mean relevance >0.6 for top-3 results
	retrievalRelevanceScore = metrics.RegisterHistogram(
		"orchestrator", "retrieval_relevance_score",
		"Document relevance scores (0.0-1.0)",
		[]string{"source"},
	)

	// rerankingScoreDelta tracks score improvement from reranking
	//
	// Buckets: -1.0 to +1.0 in 0.1 increments (score change)
	// Research: Cross-encoder reranking typically improves top-1 score by 0.1-0.3
	// Use case: Validate reranking effectiveness quantitatively
	rerankingScoreDelta = metrics.RegisterHistogram(
		"orchestrator", "reranking_score_delta",
		"Relevance score improvement from reranking",
		nil,
	)
)

// RecordRetrievalQuality tracks the number of documents returned by retrieval,
// distinguishing between raw and reranked results. Empty results are flagged
// as potential recall failures.
func RecordRetrievalQuality(source string, count int, reranked bool) {
	rerankStr := "false"
	if reranked {
		rerankStr = "true"
	}
	retrievalDocsReturned.WithLabelValues(source, rerankStr).Observe(float64(count))
	if count == 0 {
		retrievalEmptyResults.WithLabelValues(source).Inc()
	}
}

// RecordReranking records reranking execution metrics.
//
// Parameters:
//   - provider: Reranking provider (llama-server, overlap, rrf, onnx)
//   - duration: Reranking duration
//   - top1Changed: Whether the top-ranked document changed
//
// Example:
//
//	start := time.Now()
//	reranked := rerank(ctx, "llama-server", query, docs)
//	top1Changed := docs[0].Id != reranked[0].Id
//	RecordReranking("llama-server", time.Since(start), top1Changed)
func RecordReranking(provider string, duration time.Duration, top1Changed bool) {
	rerankingDuration.WithLabelValues(provider).Observe(duration.Seconds())

	if top1Changed {
		rerankingTop1Changed.WithLabelValues().Inc()
	}
}

// RecordRerankingPositionChange records document position changes after reranking.
//
// Parameters:
//   - improved: Number of documents that moved up in ranking
//   - degraded: Number of documents that moved down
//   - unchanged: Number of documents with unchanged position
//
// Example:
//
//	// After reranking, compare positions
//	RecordRerankingPositionChange(5, 3, 2) // 5 improved, 3 degraded, 2 unchanged
func RecordRerankingPositionChange(improved, degraded, unchanged int) {
	rerankingPositionDelta.WithLabelValues("improved").Add(float64(improved))
	rerankingPositionDelta.WithLabelValues("degraded").Add(float64(degraded))
	rerankingPositionDelta.WithLabelValues("unchanged").Add(float64(unchanged))
}

// UpdateSourceDistribution updates the source distribution gauge.
//
// Call this periodically (e.g., every 100 queries) to track source diversity.
//
// Parameters:
//   - sources: Map of source name to document count
//
// Example:
//
//	sources := map[string]int{
//	    "warp_core": 42,
//	    "web_research": 18,
//	    "cache": 5,
//	}
//	UpdateSourceDistribution(sources)
func UpdateSourceDistribution(sources map[string]int) {
	for source, count := range sources {
		retrievalSourceDistribution.WithLabelValues(source).Set(float64(count))
	}
}

// RecordUniqueSources records the number of unique sources used in a query.
//
// Parameters:
//   - count: Number of unique sources (1-4)
//
// Example:
//
//	// Query used Warp-Core + web research = 2 sources
//	RecordUniqueSources(2)
func RecordUniqueSources(count int) {
	retrievalUniqueSources.WithLabelValues().Observe(float64(count))
}

// RecordCitation records a document citation in the answer.
//
// This requires LLM response parsing to extract which docs were actually used.
//
// Parameters:
//   - source: Source of the cited document (warp_core, web_research, cache)
//
// Example:
//
//	// After parsing LLM answer, found citation to doc from web_research
//	RecordCitation("web_research")
func RecordCitation(source string) {
	answerCitationsTotal.WithLabelValues(source).Inc()
}

// RecordSelfRAGSkip records a Self-RAG decision to skip retrieval.
//
// Parameters:
//   - queryType: Query classification (math, code, factual, reasoning, creative)
//
// Research: Self-RAG (arXiv:2310.11511) - Skip retrieval for context-free queries
//
// Example:
//
//	if queryType == "math" {
//	    RecordSelfRAGSkip("math")
//	    return // Skip retrieval, go directly to LLM
//	}
func RecordSelfRAGSkip(queryType string) {
	selfragSkipRetrieval.WithLabelValues(queryType).Inc()
}

// RecordRelevanceScore records a document relevance score.
//
// Parameters:
//   - source: Retrieval source (warp_core, web_research)
//   - score: Relevance score (0.0-1.0, e.g., cosine similarity)
//
// Research: Dense Passage Retrieval uses cosine similarity as relevance proxy
//
// Example:
//
//	for _, doc := range docs {
//	    RecordRelevanceScore("warp_core", doc.Score)
//	}
func RecordRelevanceScore(source string, score float64) {
	retrievalRelevanceScore.WithLabelValues(source).Observe(score)
}

// RecordRerankingScoreDelta records the score change from reranking.
//
// Parameters:
//   - scoreDelta: Score improvement (positive) or degradation (negative)
//
// Research: Cross-encoder reranking should improve top-1 score by 0.1-0.3
//
// Example:
//
//	originalScore := docs[0].Score
//	reranked := rerank(ctx, provider, query, docs)
//	newScore := reranked[0].Score
//	RecordRerankingScoreDelta(newScore - originalScore)
func RecordRerankingScoreDelta(scoreDelta float64) {
	rerankingScoreDelta.WithLabelValues().Observe(scoreDelta)
}
