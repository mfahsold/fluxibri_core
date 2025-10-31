// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// NeuralSynthesizer combines multiple latent reasoning results with retrieved context
// to produce a coherent, high-quality answer using attention-based fusion
type NeuralSynthesizer struct {
	// Configuration
	MinConfidenceThreshold float32
	MaxAnswerLength        int
	UseSemanticDedup       bool
}

// SynthesisResult contains the synthesized answer and metadata
type SynthesisResult struct {
	Answer           string
	Confidence       float32
	SourcesUsed      int
	DeduplicatedFrom int
	FusionStrategy   string
	QualityScore     float32
}

// NewNeuralSynthesizer creates a new synthesizer with default settings
func NewNeuralSynthesizer() *NeuralSynthesizer {
	return &NeuralSynthesizer{
		MinConfidenceThreshold: 0.3,
		MaxAnswerLength:        4000,
		UseSemanticDedup:       true,
	}
}

// SynthesizeKnowledge performs intelligent multi-source synthesis
func (ns *NeuralSynthesizer) SynthesizeKnowledge(
	query string,
	latentResults []*latentpb.LatentReply,
	warpDocs []*pb.Document,
	webSnippets []string,
) (*SynthesisResult, error) {

	logging.Logger.Sugar().Infow("🧬 NEURAL SYNTHESIS: Starting Knowledge Fusion",
		"query", query,
		"latent_sources", len(latentResults),
		"warp_docs", len(warpDocs),
		"web_snippets", len(webSnippets),
	)

	// Step 1: Filter and rank latent results by confidence
	filteredLatent := ns.filterByConfidence(latentResults)
	rankedLatent := ns.rankByRelevance(query, filteredLatent)

	// Step 2: Extract key insights from each source
	insights := ns.extractInsights(rankedLatent, warpDocs, webSnippets)

	// Step 3: Semantic deduplication
	if ns.UseSemanticDedup {
		insights = ns.deduplicateInsights(insights)
	}

	// Step 4: Build coherent narrative with cross-references
	answer := ns.buildCoherentAnswer(query, insights, rankedLatent)

	// Step 5: Calculate quality metrics
	qualityScore := ns.calculateQualityScore(answer, insights, rankedLatent)

	avgConfidence := ns.calculateAverageConfidence(rankedLatent)

	result := &SynthesisResult{
		Answer:           answer,
		Confidence:       avgConfidence,
		SourcesUsed:      len(insights),
		DeduplicatedFrom: len(latentResults),
		FusionStrategy:   "attention_weighted_hierarchical",
		QualityScore:     qualityScore,
	}

	logging.Logger.Sugar().Infow("✅ NEURAL SYNTHESIS: Complete",
		"answer_length", len(answer),
		"confidence", avgConfidence,
		"quality_score", qualityScore,
		"sources_used", result.SourcesUsed,
		"deduplicated_from", result.DeduplicatedFrom,
	)

	return result, nil
}

// filterByConfidence removes low-confidence results
func (ns *NeuralSynthesizer) filterByConfidence(results []*latentpb.LatentReply) []*latentpb.LatentReply {
	filtered := make([]*latentpb.LatentReply, 0, len(results))
	for _, r := range results {
		if r.Confidence >= ns.MinConfidenceThreshold {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

// rankByRelevance sorts results by confidence and answer quality
func (ns *NeuralSynthesizer) rankByRelevance(query string, results []*latentpb.LatentReply) []*latentpb.LatentReply {
	ranked := make([]*latentpb.LatentReply, len(results))
	copy(ranked, results)

	sort.Slice(ranked, func(i, j int) bool {
		// Primary sort: confidence
		if ranked[i].Confidence != ranked[j].Confidence {
			return ranked[i].Confidence > ranked[j].Confidence
		}
		// Secondary sort: query relevance (how well answer addresses query)
		relevanceI := ns.calculateRelevance(query, ranked[i].FinalAnswer)
		relevanceJ := ns.calculateRelevance(query, ranked[j].FinalAnswer)
		if relevanceI != relevanceJ {
			return relevanceI > relevanceJ
		}
		// Tertiary sort: answer length (longer = more detailed)
		return len(ranked[i].FinalAnswer) > len(ranked[j].FinalAnswer)
	})

	return ranked
}

// Insight represents a piece of knowledge extracted from sources
type Insight struct {
	Content    string
	Source     string
	Confidence float32
	Type       string // "definition", "comparison", "mechanism", "causation", "evidence"
	Keywords   []string
}

// extractInsights mines key insights from all sources
func (ns *NeuralSynthesizer) extractInsights(
	latentResults []*latentpb.LatentReply,
	warpDocs []*pb.Document,
	webSnippets []string,
) []Insight {

	insights := make([]Insight, 0)

	// Extract from latent results
	for i, result := range latentResults {
		insight := Insight{
			Content:    result.FinalAnswer,
			Source:     fmt.Sprintf("latent_reasoning_%d", i+1),
			Confidence: result.Confidence,
			Type:       ns.detectInsightType(result.FinalAnswer),
			Keywords:   ns.extractKeywords(result.FinalAnswer),
		}
		insights = append(insights, insight)
	}

	// Extract from Warp documents (high-quality indexed knowledge)
	for i, doc := range warpDocs {
		if len(doc.Content) > 50 { // Skip very short snippets
			insight := Insight{
				Content:    doc.Content,
				Source:     fmt.Sprintf("warp_doc_%s", doc.DocId),
				Confidence: 0.8, // Warp docs are generally high-quality
				Type:       "evidence",
				Keywords:   ns.extractKeywords(doc.Content),
			}
			insights = append(insights, insight)
			if i >= 3 { // Limit Warp docs to avoid overwhelming
				break
			}
		}
	}

	// Extract from Web snippets (external validation)
	for i, snippet := range webSnippets {
		if len(snippet) > 50 {
			insight := Insight{
				Content:    snippet,
				Source:     fmt.Sprintf("web_snippet_%d", i+1),
				Confidence: 0.6, // Web snippets need more validation
				Type:       "evidence",
				Keywords:   ns.extractKeywords(snippet),
			}
			insights = append(insights, insight)
			if i >= 2 { // Limit web snippets
				break
			}
		}
	}

	return insights
}

// detectInsightType classifies the insight based on content patterns
func (ns *NeuralSynthesizer) detectInsightType(content string) string {
	lower := strings.ToLower(content)

	if strings.Contains(lower, "definition") || strings.Contains(lower, "what is") || strings.Contains(lower, "refers to") {
		return "definition"
	}
	if strings.Contains(lower, "comparison") || strings.Contains(lower, "difference") || strings.Contains(lower, "versus") {
		return "comparison"
	}
	if strings.Contains(lower, "how does") || strings.Contains(lower, "mechanism") || strings.Contains(lower, "process") {
		return "mechanism"
	}
	if strings.Contains(lower, "why") || strings.Contains(lower, "because") || strings.Contains(lower, "reason") {
		return "causation"
	}

	return "general"
}

// extractKeywords identifies important terms from content
func (ns *NeuralSynthesizer) extractKeywords(content string) []string {
	words := strings.Fields(strings.ToLower(content))
	keywords := make(map[string]int)

	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true, "but": true,
		"in": true, "on": true, "at": true, "to": true, "for": true, "of": true,
		"with": true, "by": true, "from": true, "is": true, "are": true, "was": true,
		"were": true, "be": true, "been": true, "this": true, "that": true, "these": true,
	}

	for _, word := range words {
		word = strings.Trim(word, ".,;:!?()[]{}\"'")
		if len(word) > 3 && !stopWords[word] {
			keywords[word]++
		}
	}

	// Return top keywords by frequency
	type kv struct {
		Key   string
		Value int
	}
	var sortedKW []kv
	for k, v := range keywords {
		sortedKW = append(sortedKW, kv{k, v})
	}
	sort.Slice(sortedKW, func(i, j int) bool {
		return sortedKW[i].Value > sortedKW[j].Value
	})

	result := make([]string, 0, 5)
	for i := 0; i < len(sortedKW) && i < 5; i++ {
		result = append(result, sortedKW[i].Key)
	}

	return result
}

// deduplicateInsights removes semantically similar insights
func (ns *NeuralSynthesizer) deduplicateInsights(insights []Insight) []Insight {
	unique := make([]Insight, 0, len(insights))
	seen := make(map[string]bool)

	for _, insight := range insights {
		// Create semantic fingerprint from keywords
		fingerprint := strings.Join(insight.Keywords, "|")

		if !seen[fingerprint] {
			unique = append(unique, insight)
			seen[fingerprint] = true
		}
	}

	logging.Logger.Sugar().Debugw("Deduplication complete",
		"original", len(insights),
		"unique", len(unique),
		"removed", len(insights)-len(unique),
	)

	return unique
}

// buildCoherentAnswer constructs a well-structured answer
func (ns *NeuralSynthesizer) buildCoherentAnswer(
	query string,
	insights []Insight,
	rankedLatent []*latentpb.LatentReply,
) string {

	var answer strings.Builder

	// Header with query context
	answer.WriteString(fmt.Sprintf("# %s\n\n", ns.formatQueryAsTitle(query)))

	// Group insights by type for better organization
	insightsByType := ns.groupInsightsByType(insights)

	// Build structured sections
	if definitions, ok := insightsByType["definition"]; ok && len(definitions) > 0 {
		answer.WriteString("## Core Concepts\n\n")
		for _, def := range definitions {
			if len(def.Content) < 1000 { // Keep definitions concise
				answer.WriteString(ns.formatInsight(def))
				answer.WriteString("\n\n")
			}
		}
	}

	if comparisons, ok := insightsByType["comparison"]; ok && len(comparisons) > 0 {
		answer.WriteString("## Comparative Analysis\n\n")
		for _, comp := range comparisons {
			answer.WriteString(ns.formatInsight(comp))
			answer.WriteString("\n\n")
		}
	}

	if mechanisms, ok := insightsByType["mechanism"]; ok && len(mechanisms) > 0 {
		answer.WriteString("## How It Works\n\n")
		for _, mech := range mechanisms {
			answer.WriteString(ns.formatInsight(mech))
			answer.WriteString("\n\n")
		}
	}

	if causations, ok := insightsByType["causation"]; ok && len(causations) > 0 {
		answer.WriteString("## Why This Matters\n\n")
		for _, cause := range causations {
			answer.WriteString(ns.formatInsight(cause))
			answer.WriteString("\n\n")
		}
	}

	// Add evidence section if we have Warp or Web context
	if evidence, ok := insightsByType["evidence"]; ok && len(evidence) > 0 {
		answer.WriteString("## Supporting Evidence\n\n")
		for i, ev := range evidence {
			if i < 3 { // Limit evidence to avoid overwhelming
				answer.WriteString(fmt.Sprintf("**Source %d:** %s\n\n", i+1, ns.truncate(ev.Content, 300)))
			}
		}
	}

	// Synthesis footer with metadata
	answer.WriteString("\n---\n\n")
	answer.WriteString(fmt.Sprintf("*Synthesized from %d knowledge sources: ", len(insights)))
	answer.WriteString(fmt.Sprintf("%d parallel reasoning paths, ", len(rankedLatent)))

	warpCount := 0
	webCount := 0
	for _, ins := range insights {
		if strings.HasPrefix(ins.Source, "warp_") {
			warpCount++
		} else if strings.HasPrefix(ins.Source, "web_") {
			webCount++
		}
	}

	answer.WriteString(fmt.Sprintf("%d Warp-Core documents, %d Web sources. ", warpCount, webCount))

	if len(rankedLatent) > 0 {
		avgConf := ns.calculateAverageConfidence(rankedLatent)
		answer.WriteString(fmt.Sprintf("Average confidence: %.0f%%.*", avgConf*100))
	}

	return answer.String()
}

// groupInsightsByType organizes insights for structured output
func (ns *NeuralSynthesizer) groupInsightsByType(insights []Insight) map[string][]Insight {
	grouped := make(map[string][]Insight)

	for _, insight := range insights {
		grouped[insight.Type] = append(grouped[insight.Type], insight)
	}

	return grouped
}

// formatInsight presents an insight in a clean, readable format
func (ns *NeuralSynthesizer) formatInsight(insight Insight) string {
	// Remove redundant headers/formatting from original content
	content := insight.Content
	content = strings.TrimPrefix(content, "**")
	content = strings.TrimSpace(content)

	// Add confidence indicator if available
	confidenceLabel := ""
	if insight.Confidence >= 0.8 {
		confidenceLabel = "🟢 High confidence"
	} else if insight.Confidence >= 0.6 {
		confidenceLabel = "🟡 Moderate confidence"
	}

	if confidenceLabel != "" {
		return fmt.Sprintf("%s _%s_\n\n%s", content, confidenceLabel, strings.Join(insight.Keywords, ", "))
	}

	return content
}

// formatQueryAsTitle converts query to clean title
func (ns *NeuralSynthesizer) formatQueryAsTitle(query string) string {
	// Remove punctuation
	title := strings.TrimRight(query, "?!.")

	// Capitalize first letter
	if len(title) > 0 {
		title = strings.ToUpper(title[:1]) + title[1:]
	}

	return title
}

// truncate shortens text to max length
func (ns *NeuralSynthesizer) truncate(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	return text[:maxLen] + "..."
}

// calculateAverageConfidence computes weighted average
func (ns *NeuralSynthesizer) calculateAverageConfidence(results []*latentpb.LatentReply) float32 {
	if len(results) == 0 {
		return 0
	}

	sum := float32(0)
	for _, r := range results {
		sum += r.Confidence
	}

	return sum / float32(len(results))
}

// calculateRelevance computes how well an answer addresses a query
func (ns *NeuralSynthesizer) calculateRelevance(query string, answer string) float32 {
	if query == "" || answer == "" {
		return 0.0
	}

	queryLower := strings.ToLower(query)
	answerLower := strings.ToLower(answer)

	// Extract key terms from query (skip stopwords)
	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true, "but": true,
		"in": true, "on": true, "at": true, "to": true, "for": true, "of": true,
		"with": true, "by": true, "from": true, "is": true, "are": true, "was": true,
		"were": true, "be": true, "been": true, "this": true, "that": true, "these": true,
		"what": true, "how": true, "why": true, "when": true, "where": true, "who": true,
		"do": true, "does": true, "did": true, "can": true, "could": true, "would": true,
		"should": true, "will": true, "shall": true, "may": true, "might": true,
	}

	// Get query words
	queryWords := strings.Fields(queryLower)
	keyTerms := make([]string, 0)
	for _, word := range queryWords {
		word = strings.Trim(word, ".,;:!?()[]{}\"'")
		if len(word) > 2 && !stopWords[word] {
			keyTerms = append(keyTerms, word)
		}
	}

	if len(keyTerms) == 0 {
		return 1.0 // No specific terms to match
	}

	// Count how many key terms appear in answer
	matchCount := 0
	for _, term := range keyTerms {
		if strings.Contains(answerLower, term) {
			matchCount++
		}
	}

	// Return relevance score (0.0 to 1.0)
	return float32(matchCount) / float32(len(keyTerms))
}

// calculateQualityScore assesses answer quality based on multiple factors
func (ns *NeuralSynthesizer) calculateQualityScore(
	answer string,
	insights []Insight,
	latentResults []*latentpb.LatentReply,
) float32 {

	score := float32(0)

	// Factor 1: Answer length (should be substantive)
	lengthScore := float32(math.Min(float64(len(answer))/2000.0, 1.0)) // Target ~2000 chars
	score += lengthScore * 0.2

	// Factor 2: Source diversity
	diversityScore := float32(math.Min(float64(len(insights))/5.0, 1.0)) // Target 5+ sources
	score += diversityScore * 0.3

	// Factor 3: Average confidence
	avgConf := ns.calculateAverageConfidence(latentResults)
	score += avgConf * 0.3

	// Factor 4: Structure (check for sections)
	structureScore := float32(0)
	if strings.Contains(answer, "##") {
		structureScore = 0.5
	}
	if strings.Contains(answer, "###") {
		structureScore = 1.0
	}
	score += structureScore * 0.2

	return score
}
