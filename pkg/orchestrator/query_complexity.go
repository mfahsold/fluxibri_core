// Package orchestrator implements multi-backend LLM inference orchestration,
// providing intelligent selection between different model backends based on
// query complexity, hardware constraints, and performance optimization.
// Key components include:
//   - Query complexity analysis and tier-based routing (Simple/Medium/Complex)
//   - Backend selection with feature/hardware matching
//   - Latency-aware worker management and cascading
//   - Latent space reasoning for complex queries
//   - Session-aware prompt engineering and preprocessing
//
// The package integrates research from FrugalGPT cascade routing and implements
// cost-effective LLM inference through tiered backend utilization.
package orchestrator

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/mfahsold/fluxibri_core/pkg/queryanalysis"
)

// TierType represents the worker tier (Micro, Small, Big)
type TierType int

const (
	TierMicro TierType = iota
	TierSmall
	TierBig
)

func (t TierType) String() string {
	switch t {
	case TierMicro:
		return "micro"
	case TierSmall:
		return "small"
	case TierBig:
		return "big"
	default:
		return "unknown"
	}
}

func (t TierType) ModelName() string {
	return t.String()
}

func (t TierType) NextDown() TierType {
	switch t {
	case TierBig:
		return TierSmall
	case TierSmall:
		return TierMicro
	default:
		return TierMicro
	}
}

func (t TierType) NextUp() TierType {
	switch t {
	case TierMicro:
		return TierSmall
	case TierSmall:
		return TierBig
	default:
		return TierBig
	}
}

// QueryComplexity represents the complexity tier of a query
type QueryComplexity int

const (
	// ComplexitySimple: FAQ, lookups, single fact retrieval (<50 tokens expected)
	ComplexitySimple QueryComplexity = iota
	// ComplexityMedium: RAG tasks, summaries, analysis (50-200 tokens expected)
	ComplexityMedium
	// ComplexityComplex: Generation, multi-step reasoning, synthesis (>200 tokens expected)
	ComplexityComplex
)

// String returns string representation of complexity
func (c QueryComplexity) String() string {
	switch c {
	case ComplexitySimple:
		return "simple"
	case ComplexityMedium:
		return "medium"
	case ComplexityComplex:
		return "complex"
	default:
		return "unknown"
	}
}

// WorkerTier maps complexity to worker type
func (c QueryComplexity) WorkerTier() string {
	switch c {
	case ComplexitySimple:
		return "micro"
	case ComplexityMedium:
		return "small"
	case ComplexityComplex:
		return "big"
	default:
		return "small" // Safe default
	}
}

// TierDecision contains the result of the query tier classifier.
type TierDecision struct {
	Tier        TierType
	Score       float64
	QueryLength int
	WordCount   int
	IsComplex   bool
	Reasons     []string
}

// classifyQueryTier analyses a query and returns the recommended tier decision.
// The heuristics follow the original selectWorkerTier logic but live here so that
// query classification, complexity scoring, and tier selection share a single module.
func classifyQueryTier(query string, isComplex bool) TierDecision {
	trimmed := strings.TrimSpace(query)
	queryLength := len(trimmed)
	wordCount := len(strings.Fields(trimmed))

	score := 0.0
	reasons := make([]string, 0, 4)

	// Factor 1: Query length (max contribution: 0.3)
	switch {
	case queryLength > 500:
		score += 0.3
		reasons = append(reasons, "length>500")
	case queryLength > 200:
		score += 0.15
		reasons = append(reasons, "length>200")
	}

	// Factor 2: Word count (max contribution: 0.3)
	switch {
	case wordCount > 30:
		score += 0.3
		reasons = append(reasons, "words>30")
	case wordCount > 15:
		score += 0.15
		reasons = append(reasons, "words>15")
	}

	// Factor 3: Explicit complexity flag (max contribution: 0.4)
	if isComplex {
		score += 0.4
		reasons = append(reasons, "complexity_flag")
	}

	var tier TierType
	switch {
	case score < 0.3:
		tier = TierMicro
	case score < 0.6:
		tier = TierSmall
	default:
		tier = TierBig
	}

	return TierDecision{
		Tier:        tier,
		Score:       score,
		QueryLength: queryLength,
		WordCount:   wordCount,
		IsComplex:   isComplex,
		Reasons:     reasons,
	}
}

// evaluateQueryComplexity analyzes query characteristics to determine complexity
// Based on FrugalGPT cascade routing research (arXiv:2305.05176)
//
// Complexity tiers follow FrugalGPT guidance:
// - Simple: FAQ, factual lookups, single-variable math (cheap models sufficient)
// - Medium: RAG tasks, summaries, multi-variable math (standard models)
// - Complex: Multi-step reasoning, generation, synthesis (powerful models needed)
func evaluateQueryComplexity(query string, contextCount int) QueryComplexity {
	query = strings.TrimSpace(query)

	// Token estimation (rough approximation: 1 token ≈ 4 chars for English, 1-2 for Chinese/German)
	tokenCount := len(query) / 4

	// Keyword patterns for simple queries (FAQ, lookups)
	simplePatterns := []string{
		`^(what is|was ist|qu'est-ce que)\s+\w+\??$`,         // "What is X?"
		`^(who is|wer ist|qui est)\s+\w+\??$`,                // "Who is X?"
		`^(when|wann|quand)\s+(is|are|war|waren)\s+`,         // "When is/are X?"
		`^(where|wo|où)\s+(is|are|ist|sind)\s+`,              // "Where is/are X?"
		`^(how many|wie viele|combien)\s+`,                   // "How many X?"
		`^(öffnungszeiten|opening hours|heures d'ouverture)`, // Opening hours
		`^(define|definiere|définir)\s+\w+`,                  // "Define X"
		`^(list|liste|énumérer)\s+\w+`,                       // "List X"
	}

	// Medium patterns (RAG tasks, summaries, analysis, basic math)
	mediumPatterns := []string{
		`\b(summarize|zusammenfassen|résumer)\s+`,    // "Summarize X"
		`\b(list|liste|énumérer)\s+(the|die|les)\s+`, // "List the X" (more than simple list)
		`\b(describe|beschreibe|décrire)\s+`,         // "Describe X"
	}

	// Complex patterns (generation, multi-step reasoning)
	// NOTE: These are checked AFTER math patterns to avoid false positives
	complexPatterns := []string{
		`\b(write|schreibe|écrire)\s+(a|an|eine|un)\s+`,                        // "Write a/an X"
		`\b(create|erstelle|créer)\s+(a|an|eine|un)\s+`,                        // "Create a/an X"
		`\b(explain|erkläre|expliquer)\s+(how|why|wie|warum|comment|pourquoi)`, // "Explain how/why"
		`\b(compare|vergleiche|comparer)\s+\w+\s+(and|with|und|mit|et|avec)`,   // "Compare X and Y"
		`\b(analyze|analysiere|analyser)\s+`,                                   // "Analyze X"
		`\b(design|entwerfe|concevoir)\s+`,                                     // "Design X"
		`\b(develop|entwickle|développer)\s+`,                                  // "Develop X"
		`\b(implement|implementiere|implémenter)\s+`,                           // "Implement X"
		`\b(step.by.step|schritt.für.schritt|étape.par.étape)`,                 // Step-by-step requests
		`\b(detailed|ausführlich|détaillé)\s+`,                                 // "Detailed X"
		`\b(comprehensive|umfassend|complet)\s+`,                               // "Comprehensive X"
	}

	queryLower := strings.ToLower(query)

	// ============================================================================
	// PRIORITY 1: Math & Logic Detection (Atomic Task Classification + CoT Integration)
	// ============================================================================
	// FrugalGPT insight: Math/logic queries can be "simple" (single operation) or
	// "medium" (multi-step). The Latent Reasoner can decompose complex math into
	// atomic subtasks that cheaper models handle individually.
	//
	// INTEGRATION: CoT preprocessing from LLM-26 can enhance math analysis by 30-50%
	// through automated reasoning triggers. This allows certain complex math problems
	// to remain in lower tiers if CoT would make them tractable for cheaper models.
	//
	// Uses shared MathDetector from pkg/queryanalysis for consistency with
	// latent_reasoner.go and other components. CoT detection uses LLM-26 keywords.
	//
	// Examples:
	// - "2 + 2" → SIMPLE (micro tier, direct answer)
	// - "If x² = 16 and x > 0, what is x + 5?" → MEDIUM (small tier, 2 atomic steps + CoT)
	// - "Solve system: 2x+3y=7, 4x-y=5, then find x²+y²" → COMPLEX (needs decomposition)

	mathDetector := queryanalysis.NewMathDetector()
	mathAnalysis := mathDetector.Analyze(query)

	// Check if CoT preprocessing would apply to this math query
	// CoT keywords: calculate, solve, analyze, why, how many, explain, compare, deduce, reasoning, prove, derive
	cotKeywords := []string{
		"calculate", "solve", "analyze", "why", "how many", "explain",
		"compare", "deduce", "reasoning", "prove", "derive",
	}
	wouldGetCoT := false
	for _, keyword := range cotKeywords {
		if strings.Contains(queryLower, keyword) {
			wouldGetCoT = true
			break
		}
	}

	if mathAnalysis.OverallScore > 0.3 { // Threshold for "is this math?"
		mathOps := mathAnalysis.OperationCount
		logicalOps := mathAnalysis.LogicalOpCount

		// NOTE: We no longer check for problem-solving keywords to distinguish bare calculations
		// from natural language queries because single-operation math is trivial regardless
		// of phrasing. "7*8" and "What is 7*8?" have identical computational complexity.

		// =========================================================================
		// PRIORITY 1: Check for COMPLEX math first (system, calculus, proofs)
		// =========================================================================
		// System of equations, calculus, multi-step proofs → COMPLEX
		// Examples: "Solve 3 equations with 3 unknowns", "Integrate by parts", "Prove theorem"
		// CoT STILL APPLIES: Even complex math gets CoT, but still needs more powerful models
		// CRITICAL: Check this BEFORE medium tier to avoid misclassification
		if mathOps > 5 || logicalOps > 2 ||
			regexp.MustCompile(`\b(system|prove|derive|integrate|differentiate)\b`).MatchString(queryLower) {
			return ComplexityComplex
		}

		// =========================================================================
		// PRIORITY 2: Simple math (bare calculations with or without natural language wrappers)
		// =========================================================================
		// Single-operation math → SIMPLE (micro tier, direct answer)
		// Examples: "2+2", "x=5", "What is 7*8?", "Calculate sqrt(16)"
		// RATIONALE: Single arithmetic operation is trivial regardless of phrasing
		// Natural language wrappers ("what is", "calculate") don't change computational complexity
		// Task-aware confidence (worker_cascade.go) already boosts structured tasks by 50%
		// so micro tier can handle these with high confidence (see Test 1 validation: 0.90 conf)
		if mathOps <= 1 && logicalOps == 0 && len(query) < 100 {
			return ComplexitySimple
		}

		// =========================================================================
		// PRIORITY 3: Medium math (multi-step, CoT-eligible)
		// =========================================================================
		// Multi-variable or 2-3 step problems → MEDIUM (latent reasoner decomposes)
		// Examples: "If x²=16, what is x?" (problem-solving keyword + equation)
		//           "x²=16 and x>0, find x+5" (2 steps: solve, then add)
		// CoT ENHANCEMENT: If CoT would apply, definitely keep in medium tier
		// because CoT elicits 30-50% better reasoning performance (LLM-26 research)
		// This prevents unnecessary escalation to complex tier for tractable problems
		if mathOps <= 5 && logicalOps <= 2 {
			// CoT can help with multi-step reasoning, so prefer medium tier
			// This prevents unnecessary escalation to complex tier for tractable problems
			return ComplexityMedium
		}

		// CoT-ELIGIBLE PROBLEMS: 4-7 operations with explicit reasoning keywords
		// Examples: "calculate the area...", "explain why x = ..."
		// CoT benefits (30-50% improvement) can make these tractable for medium tier
		if mathOps <= 7 && logicalOps <= 3 && wouldGetCoT {
			return ComplexityMedium
		}

		// Default for unclassified math: medium (safe for most cases)
		// CoT is beneficial here for any remaining algebraic reasoning
		return ComplexityMedium
	}

	// ============================================================================
	// PRIORITY 2: Simple Patterns (FAQ, Lookups)
	// ============================================================================
	for _, pattern := range simplePatterns {
		if matched, _ := regexp.MatchString(pattern, queryLower); matched {
			// Simple query IF short and has context available
			if tokenCount < 50 && contextCount > 0 {
				return ComplexitySimple
			}
			// Falls to medium if longer or no context
			break
		}
	}

	// ============================================================================
	// PRIORITY 3: Multi-Question Detection (Atomic Decomposition Candidates)
	// ============================================================================
	// FrugalGPT + Latent Space Computing: Multiple questions can be decomposed
	// into atomic subtasks that workers handle in parallel, then aggregate.
	//
	// Examples:
	// - "What is X? And what is Y?" → 2 atomic tasks (parallel execution)
	// - "List A, B, and C" → 3 atomic tasks (parallel execution)
	questionMarks := strings.Count(query, "?")
	if questionMarks > 2 {
		// 3+ questions → MEDIUM (latent reasoner decomposes into atomic tasks)
		// Not COMPLEX because each subtask is simple, just needs orchestration
		return ComplexityMedium
	}

	// ============================================================================
	// PRIORITY 4: Complex Patterns (Generation, Multi-Step Reasoning)
	// ============================================================================
	// These require true synthesis/generation, not just atomic decomposition
	for _, pattern := range complexPatterns {
		if matched, _ := regexp.MatchString(pattern, queryLower); matched {
			return ComplexityComplex
		}
	}

	// ============================================================================
	// PRIORITY 5: Medium Patterns (RAG, Summaries)
	// ============================================================================
	for _, pattern := range mediumPatterns {
		if matched, _ := regexp.MatchString(pattern, queryLower); matched {
			return ComplexityMedium
		}
	}

	// ============================================================================
	// PRIORITY 6: Heuristics (Fallback Classification)
	// ============================================================================

	// Heuristic: Sentence count (multiple sentences suggest decomposable tasks)
	sentences := strings.Count(query, ".") + strings.Count(query, "!") + questionMarks
	if sentences > 3 {
		// Multiple sentences → MEDIUM (latent reasoner can decompose)
		// Changed from COMPLEX to allow atomic task orchestration
		return ComplexityMedium
	}

	// Heuristic: Word count
	words := len(strings.Fields(query))
	if words < 10 {
		// Short queries with context = simple (FAQ-like)
		if contextCount > 0 {
			return ComplexitySimple
		}
		// Short queries without context = medium (need retrieval)
		return ComplexityMedium
	}

	if words > 30 {
		// Long queries = medium by default (let latent reasoner decide if decomposable)
		// Changed from COMPLEX to enable atomic task orchestration
		return ComplexityMedium
	}

	// Heuristic: Special character density
	// UPDATED: Math symbols already handled above, so only check code/formula density
	specialChars := 0
	for _, r := range query {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r) &&
			!strings.ContainsRune("+-*/=<>²³√?.,!;:", r) { // Exclude common math/punctuation
			specialChars++
		}
	}
	// High density of unusual special chars (code, regex, etc.) → COMPLEX
	if float64(specialChars)/float64(len(query)) > 0.20 {
		return ComplexityComplex
	}

	// Heuristic: Context availability
	// - No context = medium (needs retrieval + reasoning)
	// - Some context = medium (RAG task)
	// - Rich context (>5 docs) = could be simple IF query is short
	if contextCount == 0 {
		return ComplexityMedium
	}

	if contextCount > 5 && words < 15 {
		return ComplexitySimple
	}

	// Default: medium complexity (most RAG queries, allows atomic decomposition)
	return ComplexityMedium
}

// ConfidenceThreshold returns the minimum confidence required before escalation
// Based on FrugalGPT research: 0.7 baseline, 0.85 for high precision
func (c QueryComplexity) ConfidenceThreshold() float64 {
	switch c {
	case ComplexitySimple:
		return 0.7 // Micro → Small (allow more failures, simple queries are cheap)
	case ComplexityMedium:
		return 0.85 // Small → Big (high precision, avoid expensive escalations)
	case ComplexityComplex:
		return 1.0 // Big never escalates (terminal tier)
	default:
		return 0.8
	}
}

// TimeoutSeconds returns recommended timeout per complexity tier.
// This method now delegates to the unified TimeoutConfig system which provides
// backend-aware timeout calculation. This resolves the hardcoded timeout issue
// and implements dynamic backend-aware timeouts (DRY principle).
//
// Deprecated: Prefer using GetTimeoutConfig().TimeoutSeconds(complexity) directly
// for better testability and to make the dependency on timeout configuration explicit.
func (c QueryComplexity) TimeoutSeconds() int {
	return GetTimeoutConfig().TimeoutSeconds(c)
}
