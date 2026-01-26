// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"sort"
	"strings"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// RRFConfig holds configuration for Reciprocal Rank Fusion
type RRFConfig struct {
	K                float64 // RRF constant parameter (typically 60)
	SimilarityWeight float64 // Weight for semantic similarity ranking
	SourceWeight     float64 // Weight for source reliability ranking
	FeedbackWeight   float64 // Weight for user feedback ranking
}

// DefaultRRFConfig returns sensible defaults for RRF
func DefaultRRFConfig() RRFConfig {
	return RRFConfig{
		K:                60.0,
		SimilarityWeight: 0.5,
		SourceWeight:     0.3,
		FeedbackWeight:   0.2,
	}
}

// DocumentScore represents a document with its various ranking scores
type DocumentScore struct {
	Doc            *pb.Document
	SimilarityRank int     // Rank from semantic similarity (1-based)
	SourceRank     int     // Rank from source reliability (1-based)
	FeedbackRank   int     // Rank from user feedback (1-based)
	RRFRank        int     // Final RRF rank (1-based)
	RRFScore       float64 // Final RRF score
}

// RRFFusion implements Reciprocal Rank Fusion for combining multiple ranking sources
type RRFFusion struct {
	config RRFConfig
}

// NewRRFFusion creates a new RRF fusion instance
func NewRRFFusion(config RRFConfig) *RRFFusion {
	return &RRFFusion{config: config}
}

// Fuse combines multiple document rankings using Reciprocal Rank Fusion
func (r *RRFFusion) Fuse(ctx context.Context, docs []*pb.Document) ([]*pb.Document, error) {
	if len(docs) == 0 {
		return docs, nil
	}

	logging.Logger.Sugar().Debugw("starting RRF fusion",
		"doc_count", len(docs),
		"k", r.config.K,
	)

	// Calculate RRF scores for each document
	docScores := make([]*DocumentScore, len(docs))
	for i, doc := range docs {
		docScores[i] = &DocumentScore{
			Doc: doc,
		}
	}

	// Apply each ranking strategy
	r.applySimilarityRanking(ctx, docScores)
	r.applySourceRanking(ctx, docScores)
	r.applyFeedbackRanking(ctx, docScores)

	// Calculate final RRF scores
	r.calculateRRF(ctx, docScores)

	// Sort by RRF score (higher is better)
	sort.Slice(docScores, func(i, j int) bool {
		return docScores[i].RRFScore > docScores[j].RRFScore
	})

	// Update ranks and extract documents
	result := make([]*pb.Document, len(docScores))
	for i, ds := range docScores {
		ds.RRFRank = i + 1
		result[i] = ds.Doc
	}

	logging.Logger.Sugar().Debugw("RRF fusion completed",
		"top_score", docScores[0].RRFScore,
		"bottom_score", docScores[len(docScores)-1].RRFScore,
	)

	return result, nil
}

// applySimilarityRanking ranks documents by semantic similarity to query
func (r *RRFFusion) applySimilarityRanking(ctx context.Context, docScores []*DocumentScore) {
	// For now, use a simple heuristic based on content length and query terms
	// In a full implementation, this would use actual embedding similarity

	// Sort by content length (longer content often indicates better matches)
	sort.Slice(docScores, func(i, j int) bool {
		lenI := len(docScores[i].Doc.GetContent())
		lenJ := len(docScores[j].Doc.GetContent())
		return lenI > lenJ
	})

	// Assign ranks
	for i, ds := range docScores {
		ds.SimilarityRank = i + 1
	}
}

// applySourceRanking ranks documents by source reliability
func (r *RRFFusion) applySourceRanking(ctx context.Context, docScores []*DocumentScore) {
	// Extract source information from metadata
	for _, ds := range docScores {
		sourceScore := r.calculateSourceScore(ds.Doc)
		ds.SourceRank = int(sourceScore)
	}

	// Sort by source score (lower rank = better)
	sort.Slice(docScores, func(i, j int) bool {
		return docScores[i].SourceRank < docScores[j].SourceRank
	})

	// Reassign ranks after sorting
	for i, ds := range docScores {
		ds.SourceRank = i + 1
	}
}

// applyFeedbackRanking ranks documents by user feedback and usage patterns
func (r *RRFFusion) applyFeedbackRanking(ctx context.Context, docScores []*DocumentScore) {
	// Extract feedback information from metadata
	for _, ds := range docScores {
		feedbackScore := r.calculateFeedbackScore(ds.Doc)
		ds.FeedbackRank = int(feedbackScore)
	}

	// Sort by feedback score (lower rank = better)
	sort.Slice(docScores, func(i, j int) bool {
		return docScores[i].FeedbackRank < docScores[j].FeedbackRank
	})

	// Reassign ranks after sorting
	for i, ds := range docScores {
		ds.FeedbackRank = i + 1
	}
}

// calculateRRF computes the final RRF score for a document
func (r *RRFFusion) calculateRRF(ctx context.Context, docScores []*DocumentScore) {
	for _, ds := range docScores {
		// RRF formula: Σᵢ 1/(k + rankᵢ)
		similarityRRF := 1.0 / (r.config.K + float64(ds.SimilarityRank))
		sourceRRF := 1.0 / (r.config.K + float64(ds.SourceRank))
		feedbackRRF := 1.0 / (r.config.K + float64(ds.FeedbackRank))

		// Weighted combination
		ds.RRFScore = (r.config.SimilarityWeight * similarityRRF) +
			(r.config.SourceWeight * sourceRRF) +
			(r.config.FeedbackWeight * feedbackRRF)
	}
}

// calculateSourceScore determines source reliability based on metadata
func (r *RRFFusion) calculateSourceScore(doc *pb.Document) float64 {
	metadata := doc.GetMetadata()
	if metadata == "" {
		return 100.0 // Default low score for unknown sources
	}

	// Simple heuristic based on common reliable domains
	content := doc.GetContent()

	// Check for academic/educational indicators
	academicIndicators := []string{".edu", ".ac.", "university", "research", "paper", "study"}
	academicScore := 0.0
	for _, indicator := range academicIndicators {
		if strings.Contains(strings.ToLower(content), indicator) {
			academicScore += 10.0
		}
	}

	// Check for government/official indicators
	officialIndicators := []string{".gov", "official", "government", "ministry", "agency"}
	officialScore := 0.0
	for _, indicator := range officialIndicators {
		if strings.Contains(strings.ToLower(content), indicator) {
			officialScore += 15.0
		}
	}

	// Base score
	baseScore := 50.0

	// Penalize very short content (likely low quality)
	contentLength := len(content)
	if contentLength < 100 {
		baseScore += 20.0 // Higher rank number = worse
	} else if contentLength > 1000 {
		baseScore -= 10.0 // Longer content often indicates quality
	}

	totalScore := baseScore - academicScore - officialScore
	if totalScore < 1.0 {
		totalScore = 1.0
	}

	return totalScore
}

// calculateFeedbackScore determines feedback score based on usage patterns
func (r *RRFFusion) calculateFeedbackScore(doc *pb.Document) float64 {
	// Default score - in a full implementation, this would query
	// actual feedback data from Redis or Warp Core
	baseScore := 50.0

	// Simple heuristic: longer, more structured content gets better feedback score
	content := doc.GetContent()
	contentLength := len(content)

	if contentLength > 500 {
		baseScore -= 10.0 // Prefer substantial content
	}

	// Check for structured content indicators
	structuredIndicators := []string{"section", "chapter", "table", "figure", "list"}
	structuredScore := 0.0
	for _, indicator := range structuredIndicators {
		if strings.Contains(strings.ToLower(content), indicator) {
			structuredScore += 5.0
		}
	}

	totalScore := baseScore - structuredScore
	if totalScore < 1.0 {
		totalScore = 1.0
	}

	return totalScore
}

// GetTopK returns the top K documents after RRF fusion
func (r *RRFFusion) GetTopK(ctx context.Context, docs []*pb.Document, k int) ([]*pb.Document, error) {
	fused, err := r.Fuse(ctx, docs)
	if err != nil {
		return nil, err
	}

	if k <= 0 || k > len(fused) {
		return fused, nil
	}

	return fused[:k], nil
}

// GetDocumentScores returns detailed scoring information for analysis
func (r *RRFFusion) GetDocumentScores(ctx context.Context, docs []*pb.Document) ([]*DocumentScore, error) {
	if len(docs) == 0 {
		return nil, nil
	}

	docScores := make([]*DocumentScore, len(docs))
	for i, doc := range docs {
		docScores[i] = &DocumentScore{Doc: doc}
	}

	r.applySimilarityRanking(ctx, docScores)
	r.applySourceRanking(ctx, docScores)
	r.applyFeedbackRanking(ctx, docScores)
	r.calculateRRF(ctx, docScores)

	return docScores, nil
}
