// Copyright © 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"go.uber.org/zap"
)

// PreviewBuilder constructs interactive preview responses from local retrieval results
type PreviewBuilder struct {
	logger *zap.Logger
}

// NewPreviewBuilder creates a new preview builder instance
func NewPreviewBuilder(logger *zap.Logger) *PreviewBuilder {
	return &PreviewBuilder{
		logger: logger,
	}
}

// PreviewResponse contains the local preview and web research opportunities
type PreviewResponse struct {
	PreviewAnswer        string
	LocalDocs            []*pb.Document
	Coverage             float32
	WebOpportunities     []string
	RecommendWebResearch bool
	CoverageExplanation  string
}

// BuildLocalPreview generates a preview answer using only Warp-Core documents
// This uses the micro tier with maxTokens=200 for a concise preview
func (pb *PreviewBuilder) BuildLocalPreview(
	ctx context.Context,
	docs []*pb.Document,
	query string,
	coverage float32,
	generateAnswerFunc func(context.Context, string, int, string) (string, error),
) (*PreviewResponse, error) {
	start := time.Now()
	pb.logger.Info("building local preview",
		zap.String("query", query),
		zap.Int("num_docs", len(docs)),
		zap.Float32("coverage", coverage),
	)

	// Build preview answer using micro tier (200 tokens max)
	previewPrompt := pb.buildPreviewPrompt(query, docs)
	previewAnswer, err := generateAnswerFunc(ctx, previewPrompt, 200, "micro")
	if err != nil {
		return nil, fmt.Errorf("preview generation failed: %w", err)
	}

	// Analyze what web research could add
	opportunities := pb.analyzeWebOpportunities(query, docs, coverage)

	// Build coverage explanation
	explanation := pb.buildCoverageExplanation(coverage, len(docs))

	// Determine if web research is recommended
	recommend := pb.shouldRecommendWebResearch(coverage, opportunities)

	duration := time.Since(start)
	pb.logger.Info("preview built successfully",
		zap.Duration("duration", duration),
		zap.Int("preview_length", len(previewAnswer)),
		zap.Int("num_opportunities", len(opportunities)),
		zap.Bool("recommend_web", recommend),
	)

	return &PreviewResponse{
		PreviewAnswer:        previewAnswer,
		LocalDocs:            docs,
		Coverage:             coverage,
		WebOpportunities:     opportunities,
		RecommendWebResearch: recommend,
		CoverageExplanation:  explanation,
	}, nil
}

// buildPreviewPrompt constructs a prompt for generating a concise preview answer
func (pb *PreviewBuilder) buildPreviewPrompt(query string, docs []*pb.Document) string {
	var promptBuilder strings.Builder

	// System instruction for preview mode
	promptBuilder.WriteString("You are providing a BRIEF preview answer based on local documents only. ")
	promptBuilder.WriteString("Keep your response concise (2-3 sentences) and factual. ")
	promptBuilder.WriteString("If local documents don't fully cover the topic, mention what's available.\n\n")

	// Add document context (top 3 docs for brevity)
	if len(docs) > 0 {
		promptBuilder.WriteString("Local documents:\n")
		maxDocs := 3
		if len(docs) < maxDocs {
			maxDocs = len(docs)
		}
		for i := 0; i < maxDocs; i++ {
			doc := docs[i]
			// Use doc_id as title (metadata is JSON string, parse if needed)
			title := doc.GetDocId()
			if title == "" {
				title = fmt.Sprintf("Document %d", i+1)
			}
			snippet := doc.GetContent()
			if len(snippet) > 200 {
				snippet = snippet[:200] + "..."
			}
			promptBuilder.WriteString(fmt.Sprintf("%d. %s: %s\n", i+1, title, snippet))
		}
		promptBuilder.WriteString("\n")
	}

	// User query
	promptBuilder.WriteString(fmt.Sprintf("Question: %s\n\n", query))
	promptBuilder.WriteString("Brief answer (based on local documents above):")

	return promptBuilder.String()
}

// analyzeWebOpportunities determines what web research could enhance
func (pb *PreviewBuilder) analyzeWebOpportunities(
	query string,
	localDocs []*pb.Document,
	coverage float32,
) []string {
	opportunities := []string{}

	// Gap 1: Recency (if query asks for recent/latest/current)
	if pb.hasRecencyGap(query, localDocs) {
		opportunities = append(opportunities, "Recent information (2024-2025)")
	}

	// Gap 2: Examples (if query asks for examples/cases/instances)
	if pb.hasExampleGap(query) {
		opportunities = append(opportunities, "Real-world examples and case studies")
	}

	// Gap 3: Breadth (if coverage is low AND we have some docs)
	if coverage < 0.50 && len(localDocs) > 0 {
		opportunities = append(opportunities, "Additional perspectives and sources")
	}

	// Gap 4: Authority (if query is academic/research-oriented)
	if pb.hasAuthorityGap(query) {
		opportunities = append(opportunities, "Authoritative sources (academic, government)")
	}

	// Gap 5: Current events (if query is news-related)
	if pb.hasNewsGap(query) {
		opportunities = append(opportunities, "Latest news and updates")
	}

	return opportunities
}

// hasRecencyGap checks if query requires recent information
func (pb *PreviewBuilder) hasRecencyGap(query string, docs []*pb.Document) bool {
	queryLower := strings.ToLower(query)
	recencyKeywords := []string{
		"recent", "latest", "current", "today", "this week", "this month",
		"this year", "2024", "2025", "now", "newest", "modern",
	}

	for _, keyword := range recencyKeywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}

	// Check if docs are old (pre-2024)
	// Note: metadata is JSON string, would need parsing for date checks
	// For now, skip date-based recency detection in docs
	if len(docs) > 0 {
		// Simplified: if query mentions recency, assume gap exists
		// (Full implementation would parse metadata JSON for dates)
		for _, keyword := range recencyKeywords {
			if strings.Contains(queryLower, keyword) {
				return true
			}
		}
	}

	return false
}

// hasExampleGap checks if query requests examples
func (pb *PreviewBuilder) hasExampleGap(query string) bool {
	queryLower := strings.ToLower(query)
	exampleKeywords := []string{
		"example", "examples", "case study", "case studies",
		"instance", "instances", "demonstrate", "show me",
		"real-world", "practical", "application",
	}

	for _, keyword := range exampleKeywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}

	return false
}

// hasAuthorityGap checks if query requires authoritative sources
func (pb *PreviewBuilder) hasAuthorityGap(query string) bool {
	queryLower := strings.ToLower(query)
	academicKeywords := []string{
		"research", "study", "studies", "paper", "academic",
		"scientific", "evidence", "peer-reviewed", "journal",
		"theory", "hypothesis", "experiment", "data",
	}

	for _, keyword := range academicKeywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}

	return false
}

// hasNewsGap checks if query is news-related
func (pb *PreviewBuilder) hasNewsGap(query string) bool {
	queryLower := strings.ToLower(query)
	newsKeywords := []string{
		"news", "happened", "announcement", "announced",
		"breaking", "update", "updates", "event", "incident",
	}

	for _, keyword := range newsKeywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}

	return false
}

// buildCoverageExplanation generates human-readable coverage explanation
func (pb *PreviewBuilder) buildCoverageExplanation(coverage float32, numDocs int) string {
	switch {
	case coverage >= 0.80:
		return fmt.Sprintf("✓ Comprehensive local coverage - found %d relevant documents", numDocs)
	case coverage >= 0.50:
		return fmt.Sprintf("⚠️ Moderate local coverage - found %d documents with some gaps", numDocs)
	case coverage >= 0.25:
		return fmt.Sprintf("⚠️ Limited local coverage - only %d relevant documents found", numDocs)
	default:
		if numDocs == 0 {
			return "⚠️ No local documents found for this query"
		}
		return fmt.Sprintf("⚠️ Minimal local coverage - found %d documents with low relevance", numDocs)
	}
}

// shouldRecommendWebResearch determines if web research should be suggested
func (pb *PreviewBuilder) shouldRecommendWebResearch(coverage float32, opportunities []string) bool {
	// Recommend if coverage is below threshold AND we have identified opportunities
	const coverageThreshold = 0.75
	return coverage < coverageThreshold && len(opportunities) > 0
}

// GetCoverageLabel returns a human-readable coverage label
func GetCoverageLabel(coverage float32) string {
	switch {
	case coverage >= 0.80:
		return "high"
	case coverage >= 0.50:
		return "moderate"
	case coverage >= 0.25:
		return "low"
	default:
		return "minimal"
	}
}
