package orchestrator

import (
	"regexp"
	"strings"
	"unicode"
)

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
	// PRIORITY 1: Math & Logic Detection (Atomic Task Classification)
	// ============================================================================
	// FrugalGPT insight: Math/logic queries can be "simple" (single operation) or
	// "medium" (multi-step). The Latent Reasoner can decompose complex math into
	// atomic subtasks that cheaper models handle individually.
	//
	// Examples:
	// - "2 + 2" → SIMPLE (micro tier, direct answer)
	// - "If x² = 16 and x > 0, what is x + 5?" → MEDIUM (small tier, 2 atomic steps)
	// - "Solve system: 2x+3y=7, 4x-y=5, then find x²+y²" → COMPLEX (needs decomposition)

	// Math indicators
	hasMathSymbols := strings.ContainsAny(query, "+-*/=<>²³√∑∫")
	hasNumbers := regexp.MustCompile(`\d+`).MatchString(query)
	hasVariables := regexp.MustCompile(`\b[a-z]\b|\b[xyz]\s*[²³⁴]?`).MatchString(queryLower)

	if hasMathSymbols || (hasNumbers && hasVariables) {
		// Count atomic math operations to determine complexity
		mathOps := strings.Count(query, "+") + strings.Count(query, "-") +
			strings.Count(query, "*") + strings.Count(query, "/") +
			strings.Count(query, "=")

		// Count logical conjunctions (indicates multi-step reasoning)
		logicalOps := strings.Count(queryLower, " and ") + strings.Count(queryLower, " or ") +
			strings.Count(queryLower, " then ") + strings.Count(queryLower, " if ")

		// Single-variable, single-operation math → SIMPLE (can be atomic)
		// Examples: "2+2", "x=5", "sqrt(16)"
		if mathOps <= 2 && logicalOps == 0 && len(strings.Fields(query)) < 15 {
			return ComplexitySimple
		}

		// Multi-variable or 2-3 step problems → MEDIUM (latent reasoner decomposes)
		// Examples: "x²=16 and x>0, find x+5" (2 steps: solve, then add)
		// FIXED: Avoid routing math to complex tier (unblocks latent steering testing)
		if mathOps <= 5 && logicalOps <= 2 {
			return ComplexityMedium
		}

		// System of equations, calculus, multi-step proofs → COMPLEX
		// Examples: "Solve 3 equations with 3 unknowns", "Integrate by parts"
		if mathOps > 5 || logicalOps > 2 ||
			regexp.MustCompile(`\b(system|prove|derive|integrate|differentiate)\b`).MatchString(queryLower) {
			return ComplexityComplex
		}

		// Default for unclassified math: medium (safe for most cases)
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
