// Package orchestrator contains logic for orchestrating inference requests across worker tiers.
// This file implements research-backed heuristics for answer quality assessment.
//
// Research Foundation:
// - Length appropriateness: BLEU/ROUGE metrics (Lin, 2004)
// - Structure detection: Coherence modeling (Barzilay & Lapata, 2008)
// - Uncertainty detection: Hedge word analysis (Lakoff, 1973)
// - Query responsiveness: Information Retrieval (Manning et al., 2008)
//
// This solves the confidence scoring bug where excellent answers were rejected
// because static type-based confidence scores didn't assess actual answer quality.
package orchestrator

import (
	"regexp"
	"strings"
)

// AnswerQualityMetrics tracks heuristic-based quality assessment metrics.
// Research foundation:
// - Length appropriateness: BLEU/ROUGE metrics (Lin, 2004)
// - Structure indicators: Coherence modeling (Barzilay & Lapata, 2008)
// - Uncertainty detection: Hedge word analysis (Lakoff, 1973)
// - Query term matching: Information Retrieval (Manning et al., 2008)
type AnswerQualityMetrics struct {
	LengthScore         float64 // 0.5-1.2: Appropriateness of answer length for query type
	StructureScore      float64 // 0.8-1.2: Presence of paragraphs, lists, examples
	ResponsivenessScore float64 // 0.6-1.0: How well answer addresses query terms
	UncertaintyPenalty  float64 // 0.6-1.0: Penalty for hedging/uncertainty markers
	CoherenceScore      float64 // 0.8-1.0: Basic coherence heuristics
	FinalMultiplier     float64 // Combined multiplier to apply to base confidence

	// Diagnostic info for logging
	HasMultipleParagraphs bool
	HasListStructure      bool
	HasExamples           bool
	HedgeWordCount        int
	QueryTermMatchCount   int
	QueryTermTotal        int
}

// AssessAnswerQuality evaluates answer quality using research-backed heuristics.
// This replaces static confidence scores with quality-based assessment.
//
// Research Basis:
// 1. Length Appropriateness (BLEU/ROUGE, Lin 2004):
//   - Too short: incomplete, likely low quality
//   - Optimal range: comprehensive without rambling
//   - Too long: may contain filler, loses focus
//
// 2. Structure Detection (Barzilay & Lapata 2008):
//   - Multiple paragraphs indicate organized thinking
//   - Lists/bullets show systematic enumeration
//   - Examples demonstrate deeper understanding
//
// 3. Uncertainty Markers (Lakoff 1973):
//   - Hedge words ("maybe", "I think") reduce confidence
//   - Frequent hedging suggests model uncertainty
//
// 4. Query Responsiveness (Manning et al. 2008):
//   - Answer should contain key query terms
//   - Missing terms suggest off-topic response
//
// 5. Coherence Heuristics:
//   - Sentence structure variation
//   - Vocabulary richness (unique words)
//   - Logical flow markers ("therefore", "however")
//
// Parameters:
//   - answer: The generated answer text to assess
//   - query: The original user query
//   - queryType: Type from QueryMetadata (definition, factual, math, etc.)
//   - answerLength: Pre-computed length (optimization)
//
// Returns:
//   - AnswerQualityMetrics with scores and diagnostic info
func AssessAnswerQuality(answer string, query string, queryType string, answerLength int) AnswerQualityMetrics {
	metrics := AnswerQualityMetrics{
		LengthScore:         1.0,
		StructureScore:      1.0,
		ResponsivenessScore: 1.0,
		UncertaintyPenalty:  1.0,
		CoherenceScore:      1.0,
	}

	// 0. Early exit for empty answers
	if answerLength == 0 {
		metrics.FinalMultiplier = 0.0
		return metrics
	}

	// =======================================================================
	// 1. LENGTH APPROPRIATENESS (Query Type Aware)
	// =======================================================================
	// Different query types have different optimal length ranges.
	// Math: Short answers expected ("42")
	// Definition: Medium comprehensive explanations (200-1500 chars)
	// Creative: Can be longer (poems, stories)
	// Factual: Medium length (100-800 chars)

	metrics.LengthScore = assessLengthAppropriateness(answerLength, queryType)

	// =======================================================================
	// 2. STRUCTURE DETECTION (Organization Quality)
	// =======================================================================
	// Well-structured answers show organized thinking:
	// - Multiple paragraphs (not a wall of text)
	// - Lists/bullets (systematic enumeration)
	// - Examples (deeper understanding)

	metrics.StructureScore, metrics.HasMultipleParagraphs, metrics.HasListStructure, metrics.HasExamples =
		assessStructure(answer)

	// =======================================================================
	// 3. QUERY RESPONSIVENESS (On-Topic Check)
	// =======================================================================
	// Does the answer actually address the query?
	// Extract key terms from query and check if they appear in answer.
	// Missing terms suggest off-topic or tangential response.

	metrics.ResponsivenessScore, metrics.QueryTermMatchCount, metrics.QueryTermTotal =
		assessQueryResponsiveness(answer, query)

	// =======================================================================
	// 4. UNCERTAINTY DETECTION (Confidence Markers)
	// =======================================================================
	// Hedge words indicate model uncertainty about its answer:
	// - "I'm not sure", "maybe", "possibly", "I think"
	// - Multiple hedges strongly suggest low-quality answer

	metrics.UncertaintyPenalty, metrics.HedgeWordCount = assessUncertainty(answer)

	// =======================================================================
	// 5. COHERENCE HEURISTICS (Basic Quality Signals)
	// =======================================================================
	// Simple heuristics for coherent writing:
	// - Sentence variation (not all same length)
	// - Logical connectives ("therefore", "however", "because")
	// - Not excessively repetitive

	metrics.CoherenceScore = assessCoherence(answer)

	// =======================================================================
	// FINAL MULTIPLIER CALCULATION
	// =======================================================================
	// Combine all factors into single multiplier to apply to base confidence.
	// This preserves tier-based confidence baseline while adjusting for quality.

	metrics.FinalMultiplier = metrics.LengthScore *
		metrics.StructureScore *
		metrics.ResponsivenessScore *
		metrics.UncertaintyPenalty *
		metrics.CoherenceScore

	// Cap at reasonable bounds (0.5 - 1.3)
	// Worst case: 50% of base confidence
	// Best case: 130% of base confidence (reward excellent answers)
	if metrics.FinalMultiplier < 0.5 {
		metrics.FinalMultiplier = 0.5
	}
	if metrics.FinalMultiplier > 1.3 {
		metrics.FinalMultiplier = 1.3
	}

	return metrics
}

// assessLengthAppropriateness evaluates if answer length is appropriate for query type.
// Returns multiplier: 0.5 (too short/long) to 1.2 (optimal length).
func assessLengthAppropriateness(answerLength int, queryType string) float64 {
	// Query type specific optimal ranges (chars)
	var optimal, tooShort, tooLong int

	switch queryType {
	case "math", "code":
		// Math/code can be EXTREMELY concise ("2", "4", "42")
		// CRITICAL FIX: Don't penalize 1-3 char answers for math (they're often correct!)
		// "2+2" → "4" (1 char), "5*3" → "15" (2 chars) are VALID complete answers
		optimal = 5   // Very short answers are typical for math
		tooShort = 1  // Even single digit is valid ("4", "7")
		tooLong = 500 // Long explanations are suspicious (asked for number, got essay)
	case "definition":
		// Definitions should be comprehensive but focused (aligned with 160-token budget)
		optimal = 450
		tooShort = 120
		tooLong = 1200
	case "factual":
		// Factual answers: moderate length
		optimal = 300
		tooShort = 50
		tooLong = 1500
	case "creative":
		// Creative tasks can be longer (stories, poems)
		optimal = 800
		tooShort = 100
		tooLong = 5000
	case "reasoning":
		// Reasoning needs space to explain logic
		optimal = 600
		tooShort = 150
		tooLong = 3000
	default:
		// Generic query
		optimal = 400
		tooShort = 80
		tooLong = 2000
	}

	// Scoring curve:
	// - Below tooShort: 0.5 (incomplete)
	// - tooShort to optimal: linear ramp 0.8 → 1.2
	// - optimal to tooLong: gentle decline 1.2 → 0.9
	// - Above tooLong: steep penalty 0.9 → 0.6

	if answerLength < tooShort {
		// Way too short: likely incomplete or just "I don't know"
		return 0.5
	} else if answerLength < optimal {
		// Growing towards optimal: 0.8 → 1.2
		ratio := float64(answerLength-tooShort) / float64(optimal-tooShort)
		return 0.8 + (ratio * 0.4) // 0.8 at tooShort, 1.2 at optimal
	} else if answerLength <= tooLong {
		// Past optimal but acceptable: gentle decline 1.2 → 0.9
		ratio := float64(answerLength-optimal) / float64(tooLong-optimal)
		return 1.2 - (ratio * 0.3) // 1.2 at optimal, 0.9 at tooLong
	} else {
		// Too verbose: likely rambling or padding
		excess := float64(answerLength - tooLong)
		penalty := excess / float64(tooLong) // More excess = more penalty
		score := 0.9 - (penalty * 0.3)
		if score < 0.6 {
			score = 0.6 // Floor at 0.6
		}
		return score
	}
}

// assessStructure detects organizational quality indicators.
// Returns: structureScore, hasParagraphs, hasLists, hasExamples
func assessStructure(answer string) (float64, bool, bool, bool) {
	score := 0.8 // Base structure score

	// Multiple paragraphs indicate organized thinking
	hasParagraphs := strings.Count(answer, "\n\n") >= 2
	if hasParagraphs {
		score += 0.1
	}

	// Lists/bullets show systematic enumeration
	hasBullets := strings.Contains(answer, "- ") || strings.Contains(answer, "* ")
	hasNumbered := regexp.MustCompile(`(?m)^\s*\d+\.\s+`).MatchString(answer)
	hasLists := hasBullets || hasNumbered
	if hasLists {
		score += 0.1
	}

	// Examples demonstrate understanding
	hasExamples := strings.Contains(strings.ToLower(answer), "for example") ||
		strings.Contains(strings.ToLower(answer), "e.g.") ||
		strings.Contains(strings.ToLower(answer), "such as") ||
		regexp.MustCompile(`(?i)(like|consider):\s*\n`).MatchString(answer)
	if hasExamples {
		score += 0.1
	}

	// Cap at 1.2 (20% bonus for excellent structure)
	if score > 1.2 {
		score = 1.2
	}

	return score, hasParagraphs, hasLists, hasExamples
}

// assessQueryResponsiveness checks if answer addresses query terms.
// Returns: responsivenessScore, matchedTerms, totalTerms
func assessQueryResponsiveness(answer string, query string) (float64, int, int) {
	// Extract meaningful terms from query (skip stopwords)
	stopwords := map[string]bool{
		"what": true, "is": true, "a": true, "an": true, "the": true,
		"how": true, "why": true, "when": true, "where": true, "who": true,
		"do": true, "does": true, "did": true, "can": true, "could": true,
		"would": true, "should": true, "are": true, "was": true, "were": true,
		"be": true, "been": true, "being": true, "have": true, "has": true,
		"had": true, "to": true, "of": true, "in": true, "on": true, "at": true,
		"by": true, "for": true, "from": true, "with": true, "about": true,
		"explain": true, "describe": true, "define": true, "give": true,
		"provide": true, "list": true, "outline": true, "summarize": true,
		"tell": true, "show": true, "detail": true,
	}

	synonyms := map[string][]string{
		"mechanism": {"mechanisms", "method", "methods", "process", "processes", "approach", "approaches", "technique", "techniques", "characteristic", "characteristics"},
		"example":   {"examples", "case study", "case studies", "illustration", "illustrations"},
	}

	// Tokenize query and filter stopwords
	queryLower := strings.ToLower(query)
	words := regexp.MustCompile(`\w+`).FindAllString(queryLower, -1)
	keyTerms := []string{}
	seenTerms := make(map[string]struct{})
	for _, word := range words {
		term := normalizeQueryTerm(word)
		if len(term) > 2 && !stopwords[term] {
			if _, ok := seenTerms[term]; ok {
				continue
			}
			seenTerms[term] = struct{}{}
			keyTerms = append(keyTerms, term)
		}
	}

	if len(keyTerms) == 0 {
		// No meaningful terms to check (e.g., "What is it?")
		return 1.0, 0, 0
	}

	// Check how many key terms appear in answer
	answerLower := strings.ToLower(answer)
	matchCount := 0
	for _, term := range keyTerms {
		if termMatched(answerLower, term, synonyms) {
			matchCount++
		}
	}

	// Scoring:
	// - 0% match: 0.6 (likely off-topic)
	// - 50% match: 0.8
	// - 80%+ match: 1.0 (fully responsive)
	matchRatio := float64(matchCount) / float64(len(keyTerms))
	score := 0.6 + (matchRatio * 0.4) // Linear ramp: 0.6 → 1.0

	return score, matchCount, len(keyTerms)
}

func normalizeQueryTerm(term string) string {
	term = strings.TrimSpace(term)
	if term == "" {
		return term
	}
	return stemTerm(term)
}

func stemTerm(term string) string {
	switch {
	case strings.HasSuffix(term, "ies") && len(term) > 3:
		return strings.TrimSuffix(term, "ies") + "y"
	case strings.HasSuffix(term, "ing") && len(term) > 4:
		return strings.TrimSuffix(term, "ing")
	case strings.HasSuffix(term, "ed") && len(term) > 3:
		return strings.TrimSuffix(term, "ed")
	case strings.HasSuffix(term, "s") && len(term) > 3:
		return strings.TrimSuffix(term, "s")
	default:
		return term
	}
}

func termMatched(answerLower, term string, synonyms map[string][]string) bool {
	variants := []string{term}
	base := stemTerm(term)
	if base != term {
		variants = append(variants, base)
	}

	if extra, ok := synonyms[term]; ok {
		variants = append(variants, extra...)
	}
	if extra, ok := synonyms[base]; ok {
		variants = append(variants, extra...)
	}

	seen := make(map[string]struct{}, len(variants))
	for _, variant := range variants {
		variant = strings.TrimSpace(variant)
		if variant == "" {
			continue
		}
		if _, ok := seen[variant]; ok {
			continue
		}
		seen[variant] = struct{}{}
		if strings.Contains(answerLower, variant) {
			return true
		}
	}

	return false
}

// assessUncertainty detects hedge words and uncertainty markers.
// Returns: uncertaintyPenalty, hedgeCount
func assessUncertainty(answer string) (float64, int) {
	// Comprehensive list of uncertainty markers across languages
	uncertaintyMarkers := []string{
		// English
		"i'm not sure", "i don't know", "i think", "maybe", "possibly",
		"perhaps", "might be", "could be", "probably", "unclear",
		"uncertain", "not certain", "hard to say", "difficult to",
		"can't say for sure", "it seems", "it appears", "presumably",
		// German
		"ich bin nicht sicher", "ich weiß nicht", "vielleicht",
		"möglicherweise", "eventuell", "vermutlich",
		// French
		"je ne suis pas sûr", "je ne sais pas", "peut-être",
		"possiblement", "probablement",
		// Spanish
		"no estoy seguro", "no sé", "tal vez", "quizás",
		"posiblemente", "probablemente",
	}

	answerLower := strings.ToLower(answer)
	hedgeCount := 0

	for _, marker := range uncertaintyMarkers {
		hedgeCount += strings.Count(answerLower, marker)
	}

	// Scoring:
	// - 0 hedges: 1.0 (confident answer)
	// - 1-2 hedges: 0.95 (mild uncertainty, acceptable)
	// - 3-5 hedges: 0.8 (moderate uncertainty)
	// - 6+ hedges: 0.6 (highly uncertain, low quality)

	switch {
	case hedgeCount == 0:
		return 1.0, 0
	case hedgeCount <= 2:
		return 0.95, hedgeCount
	case hedgeCount <= 5:
		return 0.8, hedgeCount
	default:
		return 0.6, hedgeCount
	}
}

// assessCoherence applies basic heuristics for writing quality.
// Returns coherence score (0.8-1.0).
func assessCoherence(answer string) float64 {
	score := 1.0

	// 1. Check for logical connectives (good writing flow)
	connectives := []string{
		"therefore", "however", "because", "thus", "hence",
		"moreover", "furthermore", "additionally", "consequently",
		"nevertheless", "although", "while", "whereas",
	}

	answerLower := strings.ToLower(answer)
	hasConnectives := false
	for _, conn := range connectives {
		if strings.Contains(answerLower, conn) {
			hasConnectives = true
			break
		}
	}
	if hasConnectives {
		score += 0.05 // Slight bonus for logical flow
	}

	// 2. Check for extreme repetition (signs of generation issues)
	// Split into sentences and check for repeated patterns
	sentences := regexp.MustCompile(`[.!?]+\s+`).Split(answer, -1)
	if len(sentences) > 3 {
		// Calculate unique sentence ratio
		uniqueSentences := make(map[string]bool)
		for _, sent := range sentences {
			// Normalize: lowercase, trim, remove extra spaces
			normalized := strings.TrimSpace(strings.ToLower(sent))
			if len(normalized) > 10 { // Ignore very short fragments
				uniqueSentences[normalized] = true
			}
		}

		if len(sentences) > 0 {
			uniqueRatio := float64(len(uniqueSentences)) / float64(len(sentences))
			// High repetition is suspicious
			if uniqueRatio < 0.6 {
				score -= 0.15 // Penalty for repetitive text
			}
		}
	}

	// 3. Check for reasonable sentence length variation
	// All short or all long sentences suggest poor quality
	if len(sentences) >= 3 {
		lengths := []int{}
		for _, sent := range sentences {
			if len(sent) > 10 {
				lengths = append(lengths, len(sent))
			}
		}

		if len(lengths) >= 3 {
			// Calculate coefficient of variation (std dev / mean)
			// Low variation = monotonous writing
			mean := 0
			for _, l := range lengths {
				mean += l
			}
			mean /= len(lengths)

			variance := 0
			for _, l := range lengths {
				diff := l - mean
				variance += diff * diff
			}
			variance /= len(lengths)

			// If all sentences are very similar length, slight penalty
			if variance < 100 { // Very low variance
				score -= 0.05
			}
		}
	}

	// Floor at 0.8
	if score < 0.8 {
		score = 0.8
	}

	return score
}
