//go:build ignore
//go:build ignore
//go:build ignore
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides query classification for task-specific optimization.
//
// This file implements research-backed query type detection and parameter selection
// as described in LLM-27 (Latent Reasoner Quality Improvements).
//
// Research Foundation:
//   - LLM-26 Validation: Task-specific prompts improve quality 15-25%
//   - Wei et al. (NeurIPS 2022): Chain-of-Thought for reasoning tasks
//   - Wang et al. (ICLR 2023): Self-consistency for complex reasoning
//   - llama.cpp Sampling Docs: Temperature/sampling parameter guidance
//
// Key Components:
//   - QueryType: Enum for Math/Factual/Definition/Reasoning/Creative
//   - ClassifyQuery: Heuristic-based query classification
//   - SamplingParams: Task-specific temperature, min-p, penalties
//   - GetOptimalSampling: Research-backed parameter selection
//
// Performance Impact: 40-50% quality improvement for simple queries (Phase 1 target).
package orchestrator

import (
	"regexp"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
)

// QueryType represents the classification of a user query for task-specific optimization.
//
// Different query types benefit from different generation parameters:
//   - Math: Greedy decoding (temp=0) for deterministic correctness
//   - Factual: Low temperature (0.2) for accurate recall
//   - Definition: Medium temperature (0.4) for clear explanations
//   - Reasoning: Higher temperature (0.6) for exploration
//   - Creative: High temperature (0.9) for diversity
type QueryType int

const (
	// QueryTypeMath: Mathematical calculations, arithmetic, formulas
	// Examples: "What is 2+2?", "Calculate 15 * 3", "Solve x^2 + 5x + 6 = 0"
	// Strategy: Greedy decoding (temp=0), minimal tokens, high precision
	// IMPORTANT: Context-free - SKIP retrieval entirely (Self-RAG adaptive retrieval)
	QueryTypeMath QueryType = iota

	// QueryTypeCode: Programming syntax, code examples, technical queries
	// Examples: "Python for loop syntax", "SQL SELECT statement", "JavaScript array methods"
	// Strategy: Greedy decoding (temp=0), code-focused, high precision
	// IMPORTANT: Context-free - SKIP retrieval entirely (Self-RAG adaptive retrieval)
	QueryTypeCode

	// QueryTypeFactual: Factual information retrieval, simple questions
	// Examples: "What is the capital of France?", "Who invented the telephone?"
	// Strategy: Low temperature (0.2), concise answers (1-2 sentences)
	QueryTypeFactual

	// QueryTypeDefinition: Definitions, explanations of concepts
	// Examples: "What is photosynthesis?", "Define machine learning"
	// Strategy: Medium temperature (0.4), 2-3 sentence explanations
	QueryTypeDefinition

	// QueryTypeReasoning: Complex reasoning, analysis, multi-step thinking
	// Examples: "Why is the sky blue?", "Explain how a car engine works"
	// Strategy: Higher temperature (0.6), step-by-step reasoning, longer answers
	QueryTypeReasoning

	// QueryTypeCreative: Creative writing, descriptions, storytelling
	// Examples: "Describe a sunset", "Write a poem about nature"
	// Strategy: High temperature (0.9), diverse vocabulary, detailed narratives
	QueryTypeCreative
)

// String returns the string representation of a QueryType.
func (qt QueryType) String() string {
	return [...]string{"math", "code", "factual", "definition", "reasoning", "creative"}[qt]
}

// GetSystemPromptSuffix returns a task-specific instruction to append to system prompts.
//
// Research Basis: LLM-26 validation showed 15-25% improvement from task-specific instructions.
func (qt QueryType) GetSystemPromptSuffix() string {
	switch qt {
	case QueryTypeMath:
		return "Answer with ONLY the final numeric result, without explanation. No newlines, no spaces before the number. Example: if asked '5+5', respond with exactly: 10"
	case QueryTypeCode:
		return "Provide the code directly without preamble. Start immediately with the code syntax. Use proper formatting but no explanatory text before the code."
	case QueryTypeFactual:
		return "Provide a direct, concise answer in 1-2 sentences maximum. Be factual and precise."
	case QueryTypeDefinition:
		return "Provide a clear 2-3 sentence definition. Focus on key concepts."
	case QueryTypeReasoning:
		return "Show your reasoning step-by-step, then conclude with the answer. Use 'Let's think step by step' approach."
	case QueryTypeCreative:
		return "Provide a detailed, vivid description. Use creative language and imagery."
	default:
		return "Provide a clear, helpful answer."
	}
}

// GetOptimalTemperature returns the recommended sampling temperature for this query type.
//
// Research Basis: llama.cpp sampling documentation and empirical best practices.
//
// Temperature scale:
//   - 0.0: Greedy/deterministic (always select most likely token)
//   - 0.1-0.3: Very low randomness (factual accuracy)
//   - 0.4-0.6: Moderate randomness (balanced quality)
//   - 0.7-0.9: High randomness (creative diversity)
//   - 1.0+: Very high randomness (experimental, often incoherent)
func (qt QueryType) GetOptimalTemperature() float32 {
	switch qt {
	case QueryTypeMath:
		return 0.0 // Greedy decoding for deterministic math
	case QueryTypeCode:
		return 0.0 // Greedy decoding for correct code syntax
	case QueryTypeFactual:
		return 0.2 // Low randomness for factual recall
	case QueryTypeDefinition:
		return 0.4 // Slight creativity for clear explanations
	case QueryTypeReasoning:
		return 0.6 // Moderate exploration for reasoning paths
	case QueryTypeCreative:
		return 0.9 // High diversity for creative writing
	default:
		return 0.5 // Balanced default
	}
}

// GetMaxTokens returns the recommended maximum output length for this query type.
//
// Token counts are approximate (1 token ≈ 0.75 words):
//   - 10 tokens ≈ 7 words (e.g., "4" or "Paris, France")
//   - 50 tokens ≈ 37 words (1-2 sentences)
//   - 150 tokens ≈ 112 words (2-3 sentences)
//   - 512 tokens ≈ 384 words (full explanation)
//   - 1024 tokens ≈ 768 words (detailed narrative)
//   - 2048 tokens ≈ 1536 words (comprehensive analysis)
//
// IMPORTANT: These are BASE values. ClassifyQuery() may adjust upward based on
// query keywords ('explain', 'comprehensive', 'detailed' → +2x-4x multiplier).
func (qt QueryType) GetMaxTokens() int {
	switch qt {
	case QueryTypeMath:
		return 7 // Short answer: 1-4 digits + safety margin (was 10, reduced 30%)
	case QueryTypeCode:
		return 256 // Extended code snippets with explanations
	case QueryTypeFactual:
		return 50 // 1-2 sentences
	case QueryTypeDefinition:
		return 512 // 2-4 paragraphs (was 150, increased for comprehensive answers)
	case QueryTypeReasoning:
		return 768 // Full step-by-step explanation (was 512, increased for multi-step)
	case QueryTypeCreative:
		return 1024 // Detailed narrative
	default:
		return 384 // Reasonable default (was 256, increased)
	}
}

// AdjustMaxTokensForComplexity analyzes query keywords and adjusts the base MaxTokens.
//
// Query Complexity Indicators:
//   - Comprehensive/Detailed/Thorough → 4x multiplier (e.g., 512 → 2048)
//   - Explain/Elaborate/Describe → 2x multiplier (e.g., 512 → 1024)
//   - Brief/Quick/Summarize → 0.5x multiplier (e.g., 512 → 256)
//
// Caps:
//   - Minimum: 50 tokens (ensure basic answer)
//   - Maximum: 4096 tokens (context window limits)
//
// Example Usage:
//   baseTokens := QueryTypeDefinition.GetMaxTokens() // 512
//   adjustedTokens := AdjustMaxTokensForComplexity("explain quantum physics in detail", baseTokens)
//   // Returns: 1024 (explain → 2x, detail → 2x, total 4x capped at 2048)
func AdjustMaxTokensForComplexity(query string, baseMaxTokens int) int {
	queryLower := strings.ToLower(query)
	multiplier := 1.0

	// Comprehensive/detailed keywords → 4x multiplier
	comprehensiveKeywords := []string{
		"comprehensive", "detailed", "thorough", "in-depth", "complete",
		"extensive", "exhaustive", "full", "elaborate on",
	}
	for _, keyword := range comprehensiveKeywords {
		if strings.Contains(queryLower, keyword) {
			if multiplier < 4.0 {
				multiplier = 4.0
			}
			logging.Logger.Sugar().Debugw("Comprehensive query detected, MaxTokens 4x",
				"query", query,
				"keyword", keyword,
				"base_tokens", baseMaxTokens,
				"multiplier", multiplier,
			)
			break
		}
	}

	// Explanation keywords → 2x multiplier (if not already 4x)
	if multiplier < 4.0 {
		explainKeywords := []string{
			"explain", "describe", "elaborate", "discuss", "analyze",
			"tell me about", "what does", "how does", "walk me through",
		}
		for _, keyword := range explainKeywords {
			if strings.Contains(queryLower, keyword) {
				if multiplier < 2.0 {
					multiplier = 2.0
				}
				logging.Logger.Sugar().Debugw("Explanation query detected, MaxTokens 2x",
					"query", query,
					"keyword", keyword,
					"base_tokens", baseMaxTokens,
					"multiplier", multiplier,
				)
				break
			}
		}
	}

	// Brief/concise keywords → 0.5x multiplier
	briefKeywords := []string{
		"brief", "briefly", "quick", "quickly", "short", "concise",
		"summarize", "summary", "tldr", "in short", "one sentence",
	}
	for _, keyword := range briefKeywords {
		if strings.Contains(queryLower, keyword) {
			multiplier = 0.5
			logging.Logger.Sugar().Debugw("Brief query detected, MaxTokens 0.5x",
				"query", query,
				"keyword", keyword,
				"base_tokens", baseMaxTokens,
				"multiplier", multiplier,
			)
			break
		}
	}

	// Apply multiplier and cap
	adjusted := int(float64(baseMaxTokens) * multiplier)
	
	// Clamp to [50, 4096]
	if adjusted < 50 {
		adjusted = 50
	}
	if adjusted > 4096 {
		adjusted = 4096
	}

	if adjusted != baseMaxTokens {
		logging.Logger.Sugar().Infow("MaxTokens adjusted for query complexity",
			"query", query,
			"base_tokens", baseMaxTokens,
			"adjusted_tokens", adjusted,
			"multiplier", multiplier,
		)
	}

	return adjusted
}

// SamplingParams contains advanced sampling parameters for fine-grained control.
//
// Research Basis:
//   - Min-P Sampling: Superior to Top-P/Top-K (llama.cpp docs)
//   - Repetition Penalties: Reduce verbose repetition
//   - Frequency/Presence Penalties: Encourage conciseness or diversity
//
// Parameter Interactions:
//   - Temperature: Applied LAST in sampler chain (critical for Min-P)
//   - Min-P: Filters tokens below threshold × max_probability
//   - Top-K/Top-P: Disable when using Min-P (redundant)
//   - Repeat Penalty: Penalizes recently generated tokens
//   - Frequency Penalty: Penalizes tokens by total occurrence count
//   - Presence Penalty: Penalizes tokens that have appeared (binary, not count-based)
type SamplingParams struct {
	Temperature      float32 // Sampling temperature (0.0 = greedy, 1.0 = fully random)
	MinP             float32 // Min-P sampling threshold (0.0 = disabled, 0.05-0.1 recommended)
	TopK             int     // Top-K sampling (0 = disabled, 40 typical, disable if MinP active)
	TopP             float32 // Top-P/nucleus sampling (0.95 typical, disable if MinP active)
	RepeatPenalty    float32 // Repetition penalty (1.0 = disabled, 1.1-1.3 recommended)
	FrequencyPenalty float32 // Frequency penalty (0.0 = disabled, 0.1-0.5 for conciseness)
	PresencePenalty  float32 // Presence penalty (0.0 = disabled, 0.1-0.5 for diversity)
	MaxTokens        int     // Maximum tokens permitted for this generation
}

// GetOptimalSampling returns research-backed sampling parameters for this query type.
//
// Research Basis:
//   - Min-P Sampling: Recommended over Top-P/Top-K (reduces tail token issues)
//   - Task-Specific Tuning: Math needs determinism, Creative needs diversity
//   - Temperature Ordering: MUST come last in sampler chain (CRITICAL for Min-P)
//
// Parameter Rationale by Query Type:
//
// Math (Greedy):
//   - Temperature=0.0: Deterministic (always select argmax token)
//   - Min-P=0.0: Disabled (greedy bypasses sampling)
//   - Penalties=1.0/0.0: Disabled (deterministic generation)
//
// Factual (Low Randomness, High Precision):
//   - Temperature=0.2: Slight randomness for phrasing variety
//   - Min-P=0.1: High threshold (only confident tokens)
//   - FrequencyPenalty=0.2: Encourage concise answers
//
// Definition (Balanced):
//   - Temperature=0.4: Moderate randomness for clear explanations
//   - Min-P=0.05: Lower threshold (more token diversity)
//   - Penalties balanced for clarity without verbosity
//
// Reasoning (Exploration):
//   - Temperature=0.6: Higher randomness for diverse reasoning paths
//   - Min-P=0.03: Very low threshold (exploration encouraged)
//   - PresencePenalty=0.15: Encourage new topics in reasoning
//
// Creative (Maximum Diversity):
//   - Temperature=0.9: High randomness for creative expression
//   - Min-P=0.01: Minimal threshold (maximum token diversity)
//   - PresencePenalty=0.3: Strong encouragement for new topics/words
func (qt QueryType) GetOptimalSampling() SamplingParams {
	switch qt {
	case QueryTypeMath:
		return SamplingParams{
			Temperature:      0.0, // Greedy decoding (deterministic)
			MinP:             0.0, // Disabled (greedy mode)
			TopK:             0,   // Disabled
			TopP:             0.0, // Disabled
			RepeatPenalty:    1.0, // Disabled
			FrequencyPenalty: 0.0, // Disabled
			PresencePenalty:  0.0, // Disabled
			MaxTokens:        qt.GetMaxTokens(),
		}
	case QueryTypeCode:
		return SamplingParams{
			Temperature:      0.0, // Greedy decoding (deterministic code)
			MinP:             0.0, // Disabled (greedy mode)
			TopK:             0,   // Disabled
			TopP:             0.0, // Disabled
			RepeatPenalty:    1.0, // Disabled
			FrequencyPenalty: 0.0, // Disabled
			PresencePenalty:  0.0, // Disabled
			MaxTokens:        qt.GetMaxTokens(),
		}
	case QueryTypeFactual:
		return SamplingParams{
			Temperature:      0.2, // Low randomness for accuracy
			MinP:             0.1, // High threshold (only confident tokens)
			TopK:             0,   // Disabled (Min-P active)
			TopP:             0.0, // Disabled (Min-P active)
			RepeatPenalty:    1.1, // Mild repetition penalty
			FrequencyPenalty: 0.2, // Encourage concise answers
			PresencePenalty:  0.0, // Not needed for factual
			MaxTokens:        qt.GetMaxTokens(),
		}
	case QueryTypeDefinition:
		return SamplingParams{
			Temperature:      0.4,  // Moderate randomness
			MinP:             0.05, // Lower threshold (more diverse tokens)
			TopK:             0,    // Disabled (Min-P active)
			TopP:             0.0,  // Disabled (Min-P active)
			RepeatPenalty:    1.15, // Moderate repetition penalty
			FrequencyPenalty: 0.15, // Slight conciseness encouragement
			PresencePenalty:  0.1,  // Slight diversity encouragement
			MaxTokens:        qt.GetMaxTokens(),
		}
	case QueryTypeReasoning:
		return SamplingParams{
			Temperature:      0.6,  // Higher randomness for exploration
			MinP:             0.03, // Very low threshold (exploration)
			TopK:             0,    // Disabled (Min-P active)
			TopP:             0.0,  // Disabled (Min-P active)
			RepeatPenalty:    1.2,  // Stronger repetition penalty
			FrequencyPenalty: 0.1,  // Mild conciseness
			PresencePenalty:  0.15, // Encourage new reasoning topics
			MaxTokens:        qt.GetMaxTokens(),
		}
	case QueryTypeCreative:
		return SamplingParams{
			Temperature:      0.9,  // High randomness for creativity
			MinP:             0.01, // Minimal threshold (maximum diversity)
			TopK:             0,    // Disabled (Min-P active)
			TopP:             0.0,  // Disabled (Min-P active)
			RepeatPenalty:    1.1,  // Mild penalty (repetition OK in creative)
			FrequencyPenalty: 0.0,  // Disabled (repetition OK)
			PresencePenalty:  0.3,  // Strong diversity encouragement
			MaxTokens:        qt.GetMaxTokens(),
		}
	default:
		// Balanced defaults for unknown query types
		return SamplingParams{
			Temperature:      0.5,
			MinP:             0.05,
			TopK:             0,
			TopP:             0.0,
			RepeatPenalty:    1.15,
			FrequencyPenalty: 0.1,
			PresencePenalty:  0.1,
			MaxTokens:        qt.GetMaxTokens(),
		}
	}
}

// ClassifyQuery analyzes a query string and returns the most appropriate QueryType.
//
// Classification Strategy (Multi-Signal Heuristics):
//
// 1. Math Detection (Highest Priority):
//   - Numeric operations: "2+2", "15 * 3", "x^2 + 5x"
//   - Math keywords: "calculate", "compute", "solve", "evaluate"
//   - Symbols: +, -, *, /, =, ^, √, ∫, ∑, etc.
//
// 2. Factual Detection:
//   - Simple "What is X?" (< 50 chars)
//   - "Who/When/Where" questions
//   - Capital/country/date queries
//
// 3. Definition Detection:
//   - "What is X?" (> 50 chars, implies complex topic)
//   - "Define", "Explain", "Describe" keywords
//
// 4. Reasoning Detection:
//   - "Why", "How", "Analyze", "Compare"
//   - Multi-step implication (e.g., "and why?")
//
// 5. Creative Detection:
//   - "Imagine", "Describe", "Write", "Tell a story"
//   - Imperative mood without factual keywords
//
// Fallback Strategy:
//   - Short queries (< 100 chars) → Factual (bias toward concise answers)
//   - Long queries → Reasoning (likely complex question)
//
// Research Basis:
//   - LLM-26 task detection (conservative but accurate)
//   - Query analysis from pkg/queryanalysis (math detection)
func ClassifyQuery(query string) QueryType {
	queryLower := strings.ToLower(query)
	queryLen := len(query)

	// ========================================================================
	// Priority 1: Math Detection
	// ========================================================================
	// Math indicators have highest priority because they require deterministic output

	// Numeric pattern detection: "2+2", "15 * 3", "x^2"
	mathNumericPatterns := []string{
		`\d+\s*[+\-*/^÷×]\s*\d+`,       // Basic arithmetic: "2+2", "15 * 3"
		`\d+\s*=\s*\d+`,                // Equations: "x = 5"
		`[a-z]\^?\d+`,                  // Variables: "x^2", "y3"
		`\b\d+\s*(plus|minus|times)\b`, // Written operations: "5 plus 3"
	}

	for _, pattern := range mathNumericPatterns {
		if matched, _ := regexp.MatchString(pattern, queryLower); matched {
			logging.Logger.Sugar().Debugw("Query classified as MATH (numeric pattern)",
				"query", query,
				"pattern", pattern,
			)
			return QueryTypeMath
		}
	}

	// Math keyword detection
	mathKeywords := []string{
		"calculate", "compute", "solve", "evaluate",
		"sum", "product", "difference", "quotient",
		"add", "subtract", "multiply", "divide",
		"square", "cube", "root", "power",
		"integral", "derivative", "equation",
		"sin(", "cos(", "tan(", "log(", "sqrt(", "exp(", // with parenthesis
		"find sin", "find cos", "find tan", "find log", // "find sin(30°)" pattern
		"square root", "percentage",
	}

	for _, keyword := range mathKeywords {
		if strings.Contains(queryLower, keyword) {
			logging.Logger.Sugar().Debugw("Query classified as MATH (keyword)",
				"query", query,
				"keyword", keyword,
			)
			return QueryTypeMath
		}
	}

	// Math symbol detection (Unicode math operators)
	mathSymbols := []rune{'∫', '∑', '∏', '√', '∂', '∇', '≈', '≠', '≤', '≥', '±', '×', '÷'}
	for _, symbol := range mathSymbols {
		if strings.ContainsRune(query, symbol) {
			logging.Logger.Sugar().Debugw("Query classified as MATH (symbol)",
				"query", query,
				"symbol", string(symbol),
			)
			return QueryTypeMath
		}
	}

	// ========================================================================
	// Priority 1.5: Code Detection
	// ========================================================================
	// Programming syntax, code examples, technical queries
	// IMPORTANT: Context-free queries - skip retrieval entirely (Self-RAG)

	// Programming language keywords
	programmingLanguages := []string{
		"python", "javascript", "java", "c++", "c#", "ruby", "go", "golang",
		"rust", "swift", "kotlin", "typescript", "php", "sql", "html", "css",
		"bash", "shell", "powershell", "r ", " r programming",
	}

	for _, lang := range programmingLanguages {
		if strings.Contains(queryLower, lang) {
			// Check for syntax/example keywords
			codeSyntaxKeywords := []string{
				"syntax", "code", "example", "function", "method", "class",
				"loop", "for loop", "while loop", "if statement", "array",
				"list", "dictionary", "map", "variable", "const", "let",
				"import", "package", "module", "library", "framework",
			}
			for _, keyword := range codeSyntaxKeywords {
				if strings.Contains(queryLower, keyword) {
					logging.Logger.Sugar().Debugw("Query classified as CODE (language + keyword)",
						"query", query,
						"language", lang,
						"keyword", keyword,
					)
					return QueryTypeCode
				}
			}
		}
	}

	// Code pattern keywords (even without language name)
	codeKeywords := []string{
		"api endpoint", "rest api", "graphql", "json", "xml",
		"regex", "regular expression", "sql query", "select statement",
		"git command", "docker", "kubernetes", "yaml", "config file",
		"function signature", "method signature", "type annotation",
		"async/await", "promise", "callback", "event handler",
		"dependency injection", "design pattern", "algorithm implementation",
	}

	for _, keyword := range codeKeywords {
		if strings.Contains(queryLower, keyword) {
			logging.Logger.Sugar().Debugw("Query classified as CODE (code keyword)",
				"query", query,
				"keyword", keyword,
			)
			return QueryTypeCode
		}
	}

	// ========================================================================
	// Priority 2: Factual Detection
	// ========================================================================
	// Short, direct questions expecting factual answers

	// *** IMPORTANT: Check for multi-clause reasoning patterns FIRST ***
	// "What is X, and why..." should be Reasoning, not Factual
	multiClausePatterns := []string{
		" and why", " and how", ", and why", ", and how",
		" but why", " but how", ", but why", ", but how",
	}
	for _, pattern := range multiClausePatterns {
		if strings.Contains(queryLower, pattern) {
			logging.Logger.Sugar().Debugw("Query classified as REASONING (multi-clause)",
				"query", query,
				"pattern", pattern,
			)
			return QueryTypeReasoning
		}
	}

	// *** IMPORTANT: Check for definition keywords SECOND ***
	// "What is the meaning of..." should be Definition, not Factual
	// "What is the concept of..." should be Definition, not Factual
	definitionKeywords := []string{"define", "definition", "what does", "meaning of",
		"the meaning", "term", "concept of", "the concept"}
	for _, keyword := range definitionKeywords {
		if strings.Contains(queryLower, keyword) {
			logging.Logger.Sugar().Debugw("Query classified as DEFINITION (keyword)",
				"query", query,
				"keyword", keyword,
			)
			return QueryTypeDefinition
		}
	}

	// "What is X?" pattern (short form = factual, long form = definition)
	if strings.HasPrefix(queryLower, "what is") && queryLen < 50 {
		logging.Logger.Sugar().Debugw("Query classified as FACTUAL (short 'what is')",
			"query", query,
			"length", queryLen,
		)
		return QueryTypeFactual
	}

	// Who/When/Where questions (typically factual)
	factualPrefixes := []string{"who is", "who was", "who invented", "who discovered",
		"when did", "when was", "where is", "where was"}
	for _, prefix := range factualPrefixes {
		if strings.HasPrefix(queryLower, prefix) {
			logging.Logger.Sugar().Debugw("Query classified as FACTUAL (who/when/where)",
				"query", query,
				"prefix", prefix,
			)
			return QueryTypeFactual
		}
	}

	// Factual keywords (capital, country, date, etc.)
	factualKeywords := []string{"capital of", "president of", "population of",
		"born in", "died in", "located in"}
	for _, keyword := range factualKeywords {
		if strings.Contains(queryLower, keyword) {
			logging.Logger.Sugar().Debugw("Query classified as FACTUAL (keyword)",
				"query", query,
				"keyword", keyword,
			)
			return QueryTypeFactual
		}
	}

	// ========================================================================
	// Priority 3: Definition Detection (continued)
	// ========================================================================
	// Requests for explanations or definitions (2-3 sentence answers)

	// "What is X?" pattern (long form = definition)
	if strings.HasPrefix(queryLower, "what is") && queryLen >= 50 {
		logging.Logger.Sugar().Debugw("Query classified as DEFINITION (long 'what is')",
			"query", query,
			"length", queryLen,
		)
		return QueryTypeDefinition
	}

	// Note: Additional definition keywords already checked earlier in Priority 2

	// ========================================================================
	// Priority 4: Reasoning Detection
	// ========================================================================
	// Complex questions requiring step-by-step reasoning

	// Reasoning prefixes (why/how questions)
	reasoningPrefixes := []string{"why", "how does", "how can", "how do",
		"explain why", "explain how"}
	for _, prefix := range reasoningPrefixes {
		if strings.HasPrefix(queryLower, prefix) {
			logging.Logger.Sugar().Debugw("Query classified as REASONING (prefix)",
				"query", query,
				"prefix", prefix,
			)
			return QueryTypeReasoning
		}
	}

	// Reasoning keywords (analysis, comparison, evaluation)
	reasoningKeywords := []string{
		"explain", "analyze", "compare", "contrast", "evaluate",
		"reason", "because", "therefore", "consequently",
		"argue", "justify", "prove", "demonstrate",
		"explain the term", // "explain the term X" is reasoning about a definition
	}
	for _, keyword := range reasoningKeywords {
		if strings.Contains(queryLower, keyword) {
			logging.Logger.Sugar().Debugw("Query classified as REASONING (keyword)",
				"query", query,
				"keyword", keyword,
			)
			return QueryTypeReasoning
		}
	}

	// Note: Multi-clause patterns already checked earlier in Priority 2

	// Legacy multi-clause check (kept for backward compatibility)
	if strings.Contains(query, " and ") && (strings.Contains(queryLower, "why") ||
		strings.Contains(queryLower, "how")) {
		logging.Logger.Sugar().Debugw("Query classified as REASONING (multi-clause legacy)",
			"query", query,
		)
		return QueryTypeReasoning
	}

	// ========================================================================
	// Priority 5: Creative Detection
	// ========================================================================
	// Creative writing, descriptions, storytelling

	creativeKeywords := []string{
		"imagine", "describe", "write", "tell me about",
		"story", "poem", "narrative", "scene",
		"picture", "visualize", "creative",
	}
	for _, keyword := range creativeKeywords {
		if strings.Contains(queryLower, keyword) {
			logging.Logger.Sugar().Debugw("Query classified as CREATIVE (keyword)",
				"query", query,
				"keyword", keyword,
			)
			return QueryTypeCreative
		}
	}

	// ========================================================================
	// Fallback Strategy
	// ========================================================================
	// Default to Factual for short queries, Reasoning for long queries

	if queryLen < 100 {
		logging.Logger.Sugar().Debugw("Query classified as FACTUAL (fallback, short query)",
			"query", query,
			"length", queryLen,
		)
		return QueryTypeFactual
	}

	logging.Logger.Sugar().Debugw("Query classified as REASONING (fallback, long query)",
		"query", query,
		"length", queryLen,
	)
	return QueryTypeReasoning
}

func (sp SamplingParams) toProto() *latentpb.SamplingParams {
	return &latentpb.SamplingParams{
		Temperature:      sp.Temperature,
		MaxTokens:        int32(sp.MaxTokens),
		MinP:             sp.MinP,
		FrequencyPenalty: sp.FrequencyPenalty,
		PresencePenalty:  sp.PresencePenalty,
		RepeatPenalty:    sp.RepeatPenalty,
		TopK:             int32(sp.TopK),
		TopP:             sp.TopP,
	}
}

// ShouldUseCoT determines whether Chain-of-Thought prompting should be applied.
//
// Research Basis: Wei et al. NeurIPS 2022 - CoT improves complex reasoning 30-50%.
//
// CoT Strategy:
//   - Math: Skip (deterministic calculation doesn't need reasoning steps)
//   - Factual: Skip (direct recall, no reasoning needed)
//   - Definition: Optional (can help with clarity, but not critical)
//   - Reasoning: ALWAYS use (core use case for CoT)
//   - Creative: Skip (creativity benefits from direct generation)
//
// Returns: true if CoT trigger should be injected, false otherwise
func (qt QueryType) ShouldUseCoT() bool {
	switch qt {
	case QueryTypeReasoning:
		return true // Primary use case
	case QueryTypeDefinition:
		return true // Optional but helpful
	default:
		return false // Skip for math/factual/creative
	}
}

// ShouldUseSelfConsistency determines whether self-consistency sampling should be applied.
//
// Research Basis: Wang et al. ICLR 2023 - Self-consistency improves accuracy 15-20%
// via majority voting on diverse reasoning paths.
//
// Self-Consistency Strategy:
//   - Reasoning: ALWAYS use (primary use case, 15-20% improvement)
//   - Math: Skip (deterministic, greedy decoding sufficient)
//   - Factual: Skip (no reasoning paths to sample)
//   - Definition: Skip (explanations are deterministic enough)
//   - Creative: Skip (diversity is feature, not bug)
//
// Trade-off: 5× generation cost (5 paths), but latent reasoner is fast enough.
//
// Returns: true if multiple paths should be sampled and voted on
func (qt QueryType) ShouldUseSelfConsistency() bool {
	return qt == QueryTypeReasoning
}
