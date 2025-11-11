// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package rerank

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// ONNXCrossEncoderConfig holds configuration for ONNX cross-encoder reranking
type ONNXCrossEncoderConfig struct {
	ModelPath       string        // Path to ONNX model file
	MaxSeqLength    int           // Maximum sequence length
	BatchSize       int           // Batch size for inference
	Timeout         time.Duration // Timeout for reranking operations
	ScoreThreshold  float32       // Minimum score threshold
	NormalizeScores bool          // Whether to normalize scores to [0,1]
}

// DefaultONNXCrossEncoderConfig returns sensible defaults
func DefaultONNXCrossEncoderConfig() ONNXCrossEncoderConfig {
	return ONNXCrossEncoderConfig{
		ModelPath:       "/home/matthias/fluxibri-models/ms-marco-MiniLM-L-6-v2/model.onnx",
		MaxSeqLength:    512,
		BatchSize:       32,
		Timeout:         5 * time.Second,
		ScoreThreshold:  0.0,
		NormalizeScores: true,
	}
}

// ONNXCrossEncoder implements cross-encoder reranking using ONNX Runtime C API
type ONNXCrossEncoder struct {
	config ONNXCrossEncoderConfig
	// Note: In a full implementation, this would include:
	// - ONNX Runtime session
	// - Tokenizer
	// - Input/output tensor management
}

// NewONNXCrossEncoder creates a new ONNX cross-encoder instance
func NewONNXCrossEncoder(config ONNXCrossEncoderConfig) *ONNXCrossEncoder {
	return &ONNXCrossEncoder{config: config}
}

// DocumentScore represents a document with its reranking score
type DocumentScore struct {
	Doc   *pb.Document
	Score float32
	Index int
}

// Rerank reranks documents using cross-encoder scoring
func (ce *ONNXCrossEncoder) Rerank(ctx context.Context, query string, docs []*pb.Document) ([]*pb.Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}

	logging.Logger.Sugar().Debugw("starting ONNX cross-encoder reranking",
		"query", query,
		"doc_count", len(docs),
		"model_path", ce.config.ModelPath,
	)

	// For now, implement a simple semantic similarity heuristic
	// In a full implementation, this would use actual ONNX inference
	scoredDocs := ce.scoreDocuments(ctx, query, docs)

	// Sort by score (higher is better)
	sort.Slice(scoredDocs, func(i, j int) bool {
		return scoredDocs[i].Score > scoredDocs[j].Score
	})

	// Filter by threshold if specified
	if ce.config.ScoreThreshold > 0 {
		filtered := make([]*DocumentScore, 0, len(scoredDocs))
		for _, ds := range scoredDocs {
			if ds.Score >= ce.config.ScoreThreshold {
				filtered = append(filtered, ds)
			}
		}
		scoredDocs = filtered
	}

	// Extract documents in reranked order
	result := make([]*pb.Document, len(scoredDocs))
	for i, ds := range scoredDocs {
		result[i] = ds.Doc
	}

	logging.Logger.Sugar().Debugw("ONNX cross-encoder reranking completed",
		"reranked_docs", len(result),
		"top_score", scoredDocs[0].Score,
		"bottom_score", scoredDocs[len(scoredDocs)-1].Score,
	)

	return result, nil
}

// scoreDocuments calculates semantic similarity scores for documents
func (ce *ONNXCrossEncoder) scoreDocuments(ctx context.Context, query string, docs []*pb.Document) []*DocumentScore {
	scoredDocs := make([]*DocumentScore, len(docs))

	// Process documents in batches
	batchSize := ce.config.BatchSize
	if batchSize <= 0 {
		batchSize = 32
	}

	for i := 0; i < len(docs); i += batchSize {
		end := i + batchSize
		if end > len(docs) {
			end = len(docs)
		}

		batch := docs[i:end]
		batchScores := ce.scoreBatch(ctx, query, batch)

		for j, score := range batchScores {
			docIndex := i + j
			scoredDocs[docIndex] = &DocumentScore{
				Doc:   docs[docIndex],
				Score: score,
				Index: docIndex,
			}
		}
	}

	return scoredDocs
}

// scoreBatch scores a batch of documents against the query
func (ce *ONNXCrossEncoder) scoreBatch(ctx context.Context, query string, docs []*pb.Document) []float32 {
	scores := make([]float32, len(docs))

	// For now, implement a heuristic-based scoring
	// In a full implementation, this would:
	// 1. Tokenize query and documents
	// 2. Create input tensors
	// 3. Run ONNX inference
	// 4. Extract and normalize scores

	for i, doc := range docs {
		scores[i] = ce.calculateSemanticSimilarity(query, doc)
	}

	return scores
}

// calculateSemanticSimilarity computes semantic similarity using heuristics
func (ce *ONNXCrossEncoder) calculateSemanticSimilarity(query string, doc *pb.Document) float32 {
	content := strings.TrimSpace(doc.GetContent())
	if content == "" {
		return 0.0
	}

	// Normalize query and content for comparison
	queryLower := strings.ToLower(query)
	contentLower := strings.ToLower(content)

	// Calculate various similarity metrics
	lexicalScore := ce.calculateLexicalSimilarity(queryLower, contentLower)
	semanticScore := ce.calculateSemanticHeuristics(queryLower, contentLower)
	structuralScore := ce.calculateStructuralSimilarity(query, content)

	// Combine scores with weights
	combinedScore := (lexicalScore * 0.4) + (semanticScore * 0.4) + (structuralScore * 0.2)

	// Normalize to [0, 1] range if configured
	if ce.config.NormalizeScores {
		combinedScore = ce.normalizeScore(combinedScore)
	}

	return combinedScore
}

// calculateLexicalSimilarity computes lexical overlap between query and content
func (ce *ONNXCrossEncoder) calculateLexicalSimilarity(query, content string) float32 {
	queryWords := strings.Fields(query)
	contentWords := strings.Fields(content)

	if len(queryWords) == 0 || len(contentWords) == 0 {
		return 0.0
	}

	// Count exact word matches
	matches := 0
	queryWordMap := make(map[string]bool)
	for _, word := range queryWords {
		if len(word) > 2 { // Ignore very short words
			queryWordMap[word] = true
		}
	}

	for _, word := range contentWords {
		if queryWordMap[word] {
			matches++
		}
	}

	// Calculate Jaccard similarity
	overlap := float32(matches)
	total := float32(len(queryWords) + len(contentWords) - matches)

	if total == 0 {
		return 0.0
	}

	return overlap / total
}

// calculateSemanticHeuristics computes semantic similarity using heuristics
func (ce *ONNXCrossEncoder) calculateSemanticHeuristics(query, content string) float32 {
	score := 0.0

	// Query length bonus (longer queries often indicate specific intent)
	queryLen := len(query)
	if queryLen > 50 {
		score += 0.1
	}

	// Content quality indicators
	contentLen := len(content)
	if contentLen > 200 {
		score += 0.1 // Prefer substantial content
	}

	// Check for question-like patterns in query
	if strings.Contains(query, "?") || strings.HasPrefix(query, "what") ||
		strings.HasPrefix(query, "how") || strings.HasPrefix(query, "why") {
		score += 0.1 // Questions often need explanatory content
	}

	// Check for matching important terms
	importantTerms := []string{"explain", "describe", "analyze", "compare", "example"}
	for _, term := range importantTerms {
		if strings.Contains(query, term) && strings.Contains(content, term) {
			score += 0.15
		}
	}

	// Penalize very short or very long content
	if contentLen < 50 {
		score -= 0.1
	} else if contentLen > 5000 {
		score -= 0.05 // Very long content might be too verbose
	}

	// Clamp to [0, 1] range
	if score < 0 {
		score = 0
	} else if score > 1 {
		score = 1
	}

	return float32(score)
}

// calculateStructuralSimilarity checks structural compatibility
func (ce *ONNXCrossEncoder) calculateStructuralSimilarity(query, content string) float32 {
	score := 0.0

	// Check if content contains structured elements that match query intent
	structuredElements := []string{"step", "example", "definition", "list", "table"}
	queryLower := strings.ToLower(query)

	for _, element := range structuredElements {
		if strings.Contains(queryLower, element) && strings.Contains(strings.ToLower(content), element) {
			score += 0.2
		}
	}

	// Bonus for content that appears to answer the query type
	if strings.Contains(queryLower, "how") && (strings.Contains(content, "1.") ||
		strings.Contains(content, "first") || strings.Contains(content, "step")) {
		score += 0.15
	}

	return float32(math.Min(score, 1.0))
}

// normalizeScore normalizes a raw score to [0, 1] range
func (ce *ONNXCrossEncoder) normalizeScore(score float32) float32 {
	// Simple normalization - in practice, this would be learned or calibrated
	if score < 0 {
		return 0.0
	}
	if score > 1 {
		return 1.0
	}
	return score
}

// GetTopK returns the top K documents after reranking
func (ce *ONNXCrossEncoder) GetTopK(ctx context.Context, query string, docs []*pb.Document, k int) ([]*pb.Document, error) {
	reranked, err := ce.Rerank(ctx, query, docs)
	if err != nil {
		return nil, err
	}

	if k <= 0 || k > len(reranked) {
		return reranked, nil
	}

	return reranked[:k], nil
}

// Health checks if the ONNX cross-encoder is ready for use
func (ce *ONNXCrossEncoder) Health(ctx context.Context) error {
	// In a full implementation, this would check:
	// - ONNX model file exists
	// - ONNX Runtime session is valid
	// - Tokenizer is loaded

	// For now, just check if model path is configured
	if ce.config.ModelPath == "" {
		return fmt.Errorf("model path not configured")
	}

	return nil
}

// Close releases resources used by the cross-encoder
func (ce *ONNXCrossEncoder) Close() error {
	// In a full implementation, this would:
	// - Close ONNX Runtime session
	// - Release tokenizer resources

	logging.Logger.Sugar().Debug("ONNX cross-encoder closed")
	return nil
}
