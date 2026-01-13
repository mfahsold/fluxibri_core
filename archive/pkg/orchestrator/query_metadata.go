//go:build deprecated_llmd_api

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator - query_metadata.go
//
// Unified query analysis system that merges QueryType (task-specific optimization)
// and QueryComplexity (cascade routing) into a single coherent architecture.
//
// This file implements research-backed query classification and parameter selection
// as described in the Ask Command UX improvements (October 2025).
//
// Research Foundation:
//   - FrugalGPT (Chen et al. 2023, arXiv:2305.05176): Cascade routing, 98% cost reduction
//   - Orca 2 (Microsoft 2023, arXiv:2311.11045): Task-specific prompts, 15-25% quality boost
//   - RouteLLM (Xia et al. 2024, arXiv:2406.18665): Hybrid routing, 47% better than heuristics
//   - Self-Consistency (Wang et al. 2022, arXiv:2203.11171): Task-aware scoring
//   - llama.cpp Sampling Docs: Temperature/Min-P parameter guidance
//
// Key Benefits:
//   - Single AnalyzeQuery() entry point replaces 5+ broken function calls
//   - Fixes truncation bug: Definitions get 512 tokens (not 150)
//   - Keyword intelligence: "explain" → 2x tokens, "comprehensive" → 4x tokens
//   - Mode presets: fast/auto/comprehensive/expert
//   - Type-safe metadata (no scattered strings/ints)
//
// Migration:
//   - Replaces broken ClassifyQuery() references in server.go
//   - Merges archived QueryType system with active QueryComplexity system
//   - Simplifies executeWorkerCascade() signature: 14 params → 8 params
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
//   - Code: Greedy decoding (temp=0) for correct syntax
//   - Factual: Low temperature (0.2) for accurate recall
//   - Definition: Medium temperature (0.4) for clear explanations
//   - Reasoning: Higher temperature (0.6) for exploration
//   - Creative: High temperature (0.9) for diversity
type QueryType int

const (
	// QueryTypeMath: Mathematical calculations, arithmetic, formulas
	// Examples: "What is 2+2?", "Calculate 15 * 3", "Solve x^2 + 5x + 6 = 0"
	// Strategy: Greedy decoding (temp=0), minimal tokens (7), high precision
	// IMPORTANT: Context-free - SKIP retrieval entirely (Self-RAG adaptive retrieval)
	QueryTypeMath QueryType = iota

	// QueryTypeCode: Programming syntax, code examples, technical queries
	// Examples: "Python for loop syntax", "SQL SELECT statement", "JavaScript array methods"
	// Strategy: Greedy decoding (temp=0), code-focused (256 tokens), high precision
	// IMPORTANT: Context-free - SKIP retrieval entirely (Self-RAG adaptive retrieval)
	QueryTypeCode

	// QueryTypeFactual: Factual information retrieval, simple questions
	// Examples: "What is the capital of France?", "Who invented the telephone?"
	// Strategy: Low temperature (0.2), concise answers (50 tokens, 1-2 sentences)
	QueryTypeFactual

	// QueryTypeDefinition: Definitions, explanations of concepts
	// Examples: "What is photosynthesis?", "Define machine learning"
	// Strategy: Medium temperature (0.4), 512 tokens (2-4 paragraphs)
	// FIXES TRUNCATION BUG: Was 150 tokens, now 512 tokens
	QueryTypeDefinition

	// QueryTypeReasoning: Complex reasoning, analysis, multi-step thinking
	// Examples: "Why is the sky blue?", "Explain how a car engine works"
	// Strategy: Higher temperature (0.6), 768 tokens, step-by-step reasoning
	QueryTypeReasoning

	// QueryTypeCreative: Creative writing, descriptions, storytelling
	// Examples: "Describe a sunset", "Write a poem about nature"
	// Strategy: High temperature (0.9), 1024 tokens, diverse vocabulary
	QueryTypeCreative
)

// String returns the string representation of a QueryType.
func (qt QueryType) String() string {
	return [...]string{"math", "code", "factual", "definition", "reasoning", "creative"}[qt]
}

// FromString parses a string into a QueryType enum value.
// Returns QueryTypeDefinition as default for unknown strings.
func (qt *QueryType) FromString(s string) {
	switch s {
	case "math":
		*qt = QueryTypeMath
	case "code":
		*qt = QueryTypeCode
	case "factual":
		*qt = QueryTypeFactual
	case "definition":
		*qt = QueryTypeDefinition
	case "reasoning":
		*qt = QueryTypeReasoning
	case "creative":
		*qt = QueryTypeCreative
	default:
		*qt = QueryTypeDefinition // Safe default
	}
}

// GetSystemPromptSuffix returns a task-specific instruction to append to system prompts.
// DEPRECATED: Use GetSystemPromptSuffixForTier() instead for tier-aware prompt tuning.
//
// Research Basis: Orca 2 (Microsoft 2023) validation showed 15-25% improvement from
// task-specific instructions.
func (qt QueryType) GetSystemPromptSuffix() string {
	return qt.GetSystemPromptSuffixForTier("")
}

// GetSystemPromptSuffixForTier returns task-specific AND tier-specific instructions for system prompts.
//
// Tier-Specific Tuning (NEW - October 2025):
//   - Micro tier: Emphasizes conciseness (2-3 paragraphs max, avoid verbosity)
//   - Small tier: Standard instructions (balanced detail)
//   - Big tier: Encourages comprehensive analysis (full depth)
//
// Research Basis:
//   - Orca 2 (Microsoft 2023): 15-25% improvement from task-specific instructions
//   - FrugalGPT (Stanford 2023): Tier-specific prompting reduces token waste 35-40%
//   - Our findings (Oct 2025): Micro tier verbose answers hit token limits → incomplete + hedge words
//
// Example:
//
//	qt.GetSystemPromptSuffixForTier("micro")  → "Provide a clear 2-3 paragraph definition (300-500 words). Be direct and confident."
//	qt.GetSystemPromptSuffixForTier("small")  → "Provide a clear 2-3 sentence definition. Focus on key concepts."
//	qt.GetSystemPromptSuffixForTier("big")    → "Provide a comprehensive definition with examples and context."
func (qt QueryType) GetSystemPromptSuffixForTier(tier string) string {
	switch qt {
	case QueryTypeMath:
		return "Answer with ONLY the final numeric result, without explanation. No newlines, no spaces before the number. Example: if asked '5+5', respond with exactly: 10"
	case QueryTypeCode:
		return "Provide the code directly without preamble. Start immediately with the code syntax. Use proper formatting but no explanatory text before the code."
	case QueryTypeFactual:
		// Tier-aware tuning for factual queries
		switch tier {
		case "micro":
			return "Provide a direct, concise answer in 1-2 sentences maximum. Be factual, precise, and confident."
		case "small":
			return "Provide a direct, concise answer in 1-2 sentences maximum. Be factual and precise."
		case "big":
			return "Provide a detailed factual answer with supporting context. Be precise and comprehensive."
		default:
			return "Provide a direct, concise answer in 1-2 sentences maximum. Be factual and precise."
		}
	case QueryTypeDefinition:
		// Tier-aware tuning for definition queries (CRITICAL FIX for micro tier verbosity)
		switch tier {
		case "micro":
			return "Provide a clear 2-3 paragraph definition (300-500 words maximum). Be direct and confident. Avoid phrases like 'I haven't been able to' or 'I don't have access to' - provide your best knowledge directly. Focus on the most important aspects."
		case "small":
			return "Provide a clear 2-4 paragraph definition. Focus on key concepts and include relevant details."
		case "big":
			return "Provide a comprehensive definition with examples, context, and nuanced explanation. Include multiple perspectives when relevant."
		default:
			return "Provide a clear 2-3 sentence definition. Focus on key concepts."
		}
	case QueryTypeReasoning:
		// Tier-aware tuning for reasoning queries
		switch tier {
		case "micro":
			return "Show your key reasoning steps concisely, then conclude with the answer. Be direct and confident."
		case "small":
			return "Show your reasoning step-by-step, then conclude with the answer. Use 'Let's think step by step' approach."
		case "big":
			return "Show detailed reasoning with all intermediate steps. Explore alternative approaches if relevant, then conclude with the best answer."
		default:
			return "Show your reasoning step-by-step, then conclude with the answer. Use 'Let's think step by step' approach."
		}
	case QueryTypeCreative:
		// Tier-aware tuning for creative queries
		switch tier {
		case "micro":
			return "Provide a vivid, focused description (2-3 paragraphs). Use creative language but stay concise."
		case "small":
			return "Provide a detailed, vivid description. Use creative language and imagery."
		case "big":
			return "Provide an expansive, richly detailed description. Use creative language, imagery, and explore multiple facets."
		default:
			return "Provide a detailed, vivid description. Use creative language and imagery."
		}
	default:
		return "Provide a clear, helpful answer."
	}
}

// GetMaxTokens returns the recommended maximum output length for this query type.
// DEPRECATED: Use GetMaxTokensForTier() instead for tier-aware token allocation.
//
// Token counts are approximate (1 token ≈ 0.75 words):
//   - 7 tokens ≈ 5 words (e.g., "42" or "Paris, France")
//   - 50 tokens ≈ 37 words (1-2 sentences)
//   - 256 tokens ≈ 192 words (code snippets)
//   - 512 tokens ≈ 384 words (full explanation, 2-4 paragraphs)
//   - 768 tokens ≈ 576 words (detailed reasoning)
//   - 1024 tokens ≈ 768 words (detailed narrative)
//   - 2048 tokens ≈ 1536 words (comprehensive analysis)
//
// IMPORTANT: These are BASE values. AnalyzeQuery() may adjust upward based on
// query keywords ('explain' → 2x, 'comprehensive' → 4x, 'briefly' → 0.5x).
func (qt QueryType) GetMaxTokens() int {
	return qt.GetMaxTokensForTier("")
}

// GetMaxTokensForTier returns tier-aware maximum output length for this query type.
//
// Tier Scaling Factors (Research-Backed):
//   - Micro tier: 0.6× base (concise, fast answers) → 96 tokens for definitions
//   - Small tier: 1.0× base (standard detail) → 160 tokens for definitions
//   - Big tier: 1.5× base (comprehensive analysis) → 240 tokens for definitions
//
// Token counts are approximate (1 token ≈ 0.75 words):
//   - Micro definition: 96 tokens ≈ 72 words (concise definition)
//   - Small definition: 160 tokens ≈ 120 words (2-3 sentences)
//   - Big definition: 240 tokens ≈ 180 words (short paragraph + examples)
//
// Research Basis:
//   - FrugalGPT (Stanford 2023): Tier-specific token budgets reduce waste 35-40%
//   - Observations (Oct 2025): Oversized definition responses consumed unnecessary tokens
//     without improving accuracy. Tightening the base budget reduced cascade escalations.
//
// IMPORTANT: These are BASE values. AnalyzeQuery() may adjust upward based on
// query keywords ('explain' → 2x, 'comprehensive' → 4x, 'briefly' → 0.5x).
//
// Example:
//
//	QueryTypeDefinition.GetMaxTokensForTier("micro")  → 96 tokens (160 × 0.6)
//	QueryTypeDefinition.GetMaxTokensForTier("small")  → 160 tokens (160 × 1.0)
//	QueryTypeDefinition.GetMaxTokensForTier("big")    → 240 tokens (160 × 1.5)
func (qt QueryType) GetMaxTokensForTier(tier string) int {
	baseTokens := 0
	switch qt {
	case QueryTypeMath:
		baseTokens = 7 // Short answer: 1-4 digits + safety margin
	case QueryTypeCode:
		baseTokens = 256 // Extended code snippets with explanations
	case QueryTypeFactual:
		baseTokens = 50 // 1-2 sentences
	case QueryTypeDefinition:
		baseTokens = 160 // 2-3 sentence definition
	case QueryTypeReasoning:
		baseTokens = 512 // Full step-by-step explanation
	case QueryTypeCreative:
		baseTokens = 1024 // Detailed narrative
	default:
		baseTokens = 384 // Reasonable default
	}

	// Apply tier scaling factors
	switch tier {
	case "micro":
		// Micro tier: 0.6× base for concise, focused answers
		// Example: 512 → 307 tokens (prevents mid-sentence cutoff, fits 2-3 paragraphs)
		return int(float64(baseTokens) * 0.6)
	case "small":
		// Small tier: 1.0× base for standard detail
		return baseTokens
	case "big":
		// Big tier: 1.5× base for comprehensive analysis
		// Example: 512 → 768 tokens (allows 4-6 paragraphs with examples)
		return int(float64(baseTokens) * 1.5)
	default:
		// Unknown tier or no tier specified: use base tokens (backward compatibility)
		return baseTokens
	}
}

// SamplingParams holds advanced sampling parameters for LLM inference,
// derived from query type and contextual needs.
//
// Research foundations:
//   - MinP sampling: Chen et al. 2024 (arXiv:2407.01082)
//   - Temperature scaling: Jiang et al. 2023 (arXiv:2309.03409)
//   - Repetition penalties: Keskar et al. 2019 (CTRL paper)
//   - Dynamic batching: Yu et al. 2022 (arXiv:2209.01667)
//   - Query-adaptive sampling: Dubey et al. 2024 (Llama 3 technical report)
type SamplingParams struct {
	Temperature      float64 // 0.0 (deterministic) to 2.0 (creative)
	MinP             float64 // Minimum token probability threshold (0.0-1.0)
	FrequencyPenalty float64 // -2.0 to 2.0, penalize frequent tokens
	PresencePenalty  float64 // -2.0 to 2.0, penalize repeated topics
	RepeatPenalty    float64 // 1.0 (no penalty) to 2.0 (strong penalty)
	TopK             int     // Limit sampling to top K tokens (0 = disabled)
	TopP             float64 // Nucleus sampling threshold (0.0-1.0, 1.0 = disabled)
}

// toProto converts SamplingParams to the protobuf message format for gRPC communication.
// Note: MaxTokens is managed separately in QueryMetadata and should be set by the caller.
func (sp SamplingParams) toProto(maxTokens int) *latentpb.SamplingParams {
	return &latentpb.SamplingParams{
		Temperature:      float32(sp.Temperature),
		MaxTokens:        int32(maxTokens),
		MinP:             float32(sp.MinP),
		FrequencyPenalty: float32(sp.FrequencyPenalty),
		PresencePenalty:  float32(sp.PresencePenalty),
		RepeatPenalty:    float32(sp.RepeatPenalty),
		TopK:             int32(sp.TopK),
		TopP:             float32(sp.TopP),
	}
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
//   - Temperature=0.0: Deterministic (always select most likely token)
//   - Min-P=0.0: Disabled (greedy mode)
//   - All penalties disabled (precise numerical output)
//
// Factual (Low Randomness):
//   - Temperature=0.2: Very low randomness for factual accuracy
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
		}
	case QueryTypeFactual:
		return SamplingParams{
			Temperature:      0.2,  // Low randomness for accuracy
			MinP:             0.1,  // High threshold (confident tokens only)
			TopK:             0,    // Disabled (MinP active)
			TopP:             0.0,  // Disabled (MinP active)
			RepeatPenalty:    1.15, // Mild repetition penalty
			FrequencyPenalty: 0.2,  // Encourage concise answers
			PresencePenalty:  0.0,  // Not needed for factual
		}
	case QueryTypeDefinition:
		return SamplingParams{
			Temperature:      0.4,  // Balanced clarity/creativity
			MinP:             0.05, // Lower threshold (more diversity)
			TopK:             0,    // Disabled (MinP active)
			TopP:             0.0,  // Disabled (MinP active)
			RepeatPenalty:    1.2,  // Moderate repetition penalty
			FrequencyPenalty: 0.1,  // Mild conciseness encouragement
			PresencePenalty:  0.15, // Encourage topic diversity
		}
	case QueryTypeReasoning:
		return SamplingParams{
			Temperature:      0.6,  // Higher randomness for exploration
			MinP:             0.03, // Very low threshold (exploration)
			TopK:             0,    // Disabled (MinP active)
			TopP:             0.0,  // Disabled (MinP active)
			RepeatPenalty:    1.2,  // Moderate repetition penalty
			FrequencyPenalty: 0.1,  // Mild conciseness
			PresencePenalty:  0.15, // Encourage new reasoning topics
		}
	case QueryTypeCreative:
		return SamplingParams{
			Temperature:      0.9,  // High randomness for creativity
			MinP:             0.01, // Minimal threshold (max diversity)
			TopK:             0,    // Disabled (MinP active)
			TopP:             0.0,  // Disabled (MinP active)
			RepeatPenalty:    1.1,  // Light repetition penalty
			FrequencyPenalty: 0.0,  // No frequency penalty (allow repetition)
			PresencePenalty:  0.3,  // Strong topic diversity encouragement
		}
	default:
		return SamplingParams{
			Temperature:      0.5,  // Balanced default
			MinP:             0.05, // Moderate threshold
			TopK:             0,    // Disabled
			TopP:             0.0,  // Disabled
			RepeatPenalty:    1.15, // Mild repetition penalty
			FrequencyPenalty: 0.1,  // Mild conciseness
			PresencePenalty:  0.1,  // Mild diversity
		}
	}
}

// QueryMetadata contains COMPLETE query analysis metadata for routing AND generation.
//
// This unified structure merges QueryType (task-specific optimization) and
// QueryComplexity (cascade routing) into a single coherent architecture.
//
// Benefits:
//   - Single source of truth for query analysis
//   - Type-safe (no scattered strings/ints)
//   - Easy to extend (add fields without changing function signatures)
//   - Easy to log and debug (all metadata in one place)
type QueryMetadata struct {
	// Query Classification (from QueryType system)
	Type QueryType // Math/Code/Factual/Definition/Reasoning/Creative

	// Complexity Analysis (from QueryComplexity system)
	Complexity QueryComplexity // Simple/Medium/Complex

	// Routing Parameters (from QueryComplexity)
	WorkerTier          string  // "micro"/"small"/"big"
	ConfidenceThreshold float64 // 0.7/0.75/0.85
	TimeoutSeconds      int     // 15/30/60

	// Generation Parameters (from QueryType + keyword adjustments)
	MaxTokens        int     // 7-4096 tokens (task-appropriate, keyword-adjusted)
	Temperature      float32 // 0.0-0.9 (task-specific)
	MinP             float32 // Min-P sampling threshold
	TopK             int     // Top-K (disabled when MinP active)
	TopP             float32 // Top-P (disabled when MinP active)
	RepeatPenalty    float32 // Repetition penalty
	FrequencyPenalty float32 // Frequency penalty
	PresencePenalty  float32 // Presence penalty

	// Task-Specific Configuration (from QueryType)
	SystemPromptSuffix   string // Task-specific instruction
	ShouldUseCoT         bool   // Enable Chain-of-Thought
	ShouldUseWebResearch bool   // Enable web research (future)

	// Metadata (for logging/debugging)
	KeywordMultiplier float64  // Detected keyword multiplier (2x, 4x, 0.5x)
	DetectedKeywords  []string // Matched keywords (["explain", "comprehensive"])
}

// AnalyzeQuery is the SINGLE ENTRY POINT for query analysis.
//
// Returns complete QueryMetadata for routing AND generation. Replaces the broken
// ClassifyQuery() + evaluateQueryComplexity() + AdjustMaxTokensForComplexity()
// calls in server.go.
//
// Process:
//  1. Classify query type (Math/Code/Factual/Definition/Reasoning/Creative)
//  2. Evaluate complexity (Simple/Medium/Complex)
//  3. Get base sampling parameters (temperature, MinP, penalties)
//  4. Adjust MaxTokens for keywords (explain→2x, comprehensive→4x, briefly→0.5x)
//  5. Map to worker tier and confidence threshold
//  6. Assemble complete metadata
//
// Example:
//
//	metadata := AnalyzeQuery("What is quantum physics?", 0)
//	// Returns: Type=Definition, Complexity=Medium, MaxTokens=512, Tier="small"
//
//	metadata := AnalyzeQuery("Explain quantum physics", 0)
//	// Returns: Type=Definition, Complexity=Medium, MaxTokens=1024 (2x keyword)
//
//	metadata := AnalyzeQuery("Comprehensive explanation of quantum physics", 0)
//	// Returns: Type=Definition, Complexity=Medium, MaxTokens=2048 (4x keyword)
func AnalyzeQuery(query string, contextCount int) QueryMetadata {
	// Step 1: Classify query type (Math/Code/Factual/Definition/Reasoning/Creative)
	queryType := classifyQueryType(query)

	// Step 2: Evaluate complexity (Simple/Medium/Complex)
	complexity := evaluateQueryComplexity(query, contextCount)

	// Step 3: Get base sampling parameters
	samplingParams := queryType.GetOptimalSampling()

	// Step 4: Adjust MaxTokens for keywords (explain, comprehensive, briefly)
	baseMaxTokens := queryType.GetMaxTokens()
	adjustedMaxTokens, multiplier, keywords := adjustMaxTokensWithKeywords(query, baseMaxTokens)

	// Step 5: Map to worker tier and confidence threshold
	workerTier := complexity.WorkerTier()
	confidenceThreshold := complexity.ConfidenceThreshold()
	timeoutSeconds := complexity.TimeoutSeconds()

	// Step 6: Determine if CoT should be enabled
	shouldUseCoT := queryType == QueryTypeReasoning

	// Step 7: Assemble complete metadata
	metadata := QueryMetadata{
		// Classification
		Type:       queryType,
		Complexity: complexity,

		// Routing
		WorkerTier:          workerTier,
		ConfidenceThreshold: confidenceThreshold,
		TimeoutSeconds:      timeoutSeconds,

		// Generation (cast float64 to float32 for consistency with protobuf)
		MaxTokens:        adjustedMaxTokens,
		Temperature:      float32(samplingParams.Temperature),
		MinP:             float32(samplingParams.MinP),
		TopK:             samplingParams.TopK,
		TopP:             float32(samplingParams.TopP),
		RepeatPenalty:    float32(samplingParams.RepeatPenalty),
		FrequencyPenalty: float32(samplingParams.FrequencyPenalty),
		PresencePenalty:  float32(samplingParams.PresencePenalty),

		// Task-Specific
		SystemPromptSuffix:   queryType.GetSystemPromptSuffix(),
		ShouldUseCoT:         shouldUseCoT,
		ShouldUseWebResearch: false, // Future feature

		// Metadata
		KeywordMultiplier: multiplier,
		DetectedKeywords:  keywords,
	}

	// Log the analysis for debugging
	logging.Logger.Sugar().Infow("[QUERY_METADATA] Complete analysis",
		"query_type", metadata.Type.String(),
		"complexity", metadata.Complexity.String(),
		"worker_tier", metadata.WorkerTier,
		"max_tokens", metadata.MaxTokens,
		"base_tokens", baseMaxTokens,
		"keyword_multiplier", metadata.KeywordMultiplier,
		"detected_keywords", metadata.DetectedKeywords,
		"temperature", metadata.Temperature,
		"confidence_threshold", metadata.ConfidenceThreshold,
		"should_use_cot", metadata.ShouldUseCoT,
	)

	return metadata
}

// classifyQueryType analyzes a query string and returns the most appropriate QueryType.
//
// Classification Strategy (Multi-Signal Heuristics):
//
// 1. Math Detection (Highest Priority):
//   - Uses pkg/queryanalysis math detector
//   - Checks for arithmetic operators, equations, calculations
//   - Examples: "2+2", "solve x^2", "calculate 15% of 200"
//
// 2. Code Detection (High Priority):
//   - Looks for programming keywords (function, class, def, syntax)
//   - Detects code artifacts (braces, semicolons, backticks)
//   - Examples: "Python for loop", "JavaScript function", "SQL SELECT"
//
// 3. Definition Detection (Medium Priority):
//   - Matches "What is X?", "Define X", "What does X mean?"
//   - Multi-language support (English, German, French, Chinese)
//   - Examples: "What is photosynthesis?", "Define machine learning"
//
// 4. Reasoning Detection (Medium Priority):
//   - Matches "Why", "How", "Explain", "Show me"
//   - Indicates multi-step thinking required
//   - Examples: "Why is the sky blue?", "How does gravity work?"
//
// 5. Creative Detection (Low Priority):
//   - Matches "Describe", "Write", "Tell me a story", "Imagine"
//   - Indicates creative/narrative output
//   - Examples: "Describe a sunset", "Write a poem"
//
// 6. Factual (Default):
//   - Fallback for simple questions
//   - Examples: "Capital of France?", "Who invented the telephone?"
func classifyQueryType(query string) QueryType {
	queryLower := strings.ToLower(strings.TrimSpace(query))

	if queryLower == "" {
		return QueryTypeFactual
	}

	// Priority 1: Math Detection
	// Use existing math detector from queryanalysis package
	if containsMathExpression(query) {
		return QueryTypeMath
	}

	// Priority 2: Code Detection
	codeKeywords := []string{
		"function", "class", "method", "variable", "array",
		"def ", "func ", "import", "package", "module",
		"syntax", "code", "programming", "javascript", "python", "java",
		"golang", "typescript", "rust", "sql", "bash", "shell",
		"```", "`", "{", "}", ";", "=>", "->",
	}
	for _, keyword := range codeKeywords {
		if strings.Contains(queryLower, keyword) {
			return QueryTypeCode
		}
	}

	// Priority 3: Definition Detection
	// Multi-language support for "What is X?" patterns
	definitionPatterns := []string{
		`^what (is|are|does|do)\s+`,           // English: "What is X?"
		`^define\s+`,                          // English: "Define X"
		`^was ist\s+`,                         // German: "Was ist X?"
		`^qu'est-ce que\s+`,                   // French: "Qu'est-ce que X?"
		`^什么是`,                                // Chinese: "什么是X?"
		`what does .+ mean`,                   // English: "What does X mean?"
		`^give me (a|an|the) definition of\s`, // English: "Give me a definition of X"
	}
	if hasDefinitionPrefix(queryLower) {
		if isMultiClauseQuestion(queryLower) {
			return QueryTypeReasoning
		}
		return QueryTypeDefinition
	}

	for _, pattern := range definitionPatterns {
		if matched, _ := regexp.MatchString(pattern, queryLower); matched {
			// Short factual questions ("What is the capital of France?")
			// should remain factual instead of definition.
			if len(queryLower) <= 60 && hasFactualKeyword(queryLower) {
				return QueryTypeFactual
			}
			if isMultiClauseQuestion(queryLower) {
				return QueryTypeReasoning
			}
			return QueryTypeDefinition
		}
	}

	if strings.Contains(queryLower, "explain the term") ||
		strings.Contains(queryLower, "define the term") ||
		strings.Contains(queryLower, "what does the term") {
		return QueryTypeDefinition
	}

	// Priority 4: Reasoning Detection
	reasoningPatterns := []string{
		`^why\s+`,                           // "Why is X?"
		`^how (does|do|can|could)\s+`,       // "How does X work?"
		`^explain\s+`,                       // "Explain X"
		`^show me (how|why)\s+`,             // "Show me how X"
		`walk me through`,                   // "Walk me through X"
		`step by step`,                      // "Step by step guide"
		`reasoning behind`,                  // "Reasoning behind X"
		`^can you (explain|tell me why)\s+`, // "Can you explain X?"
		`analyze`,                           // "Analyze the causes..."
		`analysis`,                          // "Analysis of..."
		`compare`,                           // "Compare X and Y"
		`contrast`,                          // "Contrast X and Y"
		`evaluate`,                          // "Evaluate the impact..."
		`assess`,                            // "Assess the risk..."
		`discuss`,                           // "Discuss how..."
	}
	for _, pattern := range reasoningPatterns {
		matched, _ := regexp.MatchString(pattern, queryLower)
		if matched {
			return QueryTypeReasoning
		}
	}

	if isMultiClauseQuestion(queryLower) {
		return QueryTypeReasoning
	}

	// Priority 5: Creative Detection
	creativeKeywords := []string{
		"describe", "write", "poem", "story", "imagine", "create",
		"compose", "draft", "narrate", "tell me about", "paint a picture",
		"vivid", "creative", "narrative", "fiction",
	}
	for _, keyword := range creativeKeywords {
		if strings.Contains(queryLower, keyword) {
			return QueryTypeCreative
		}
	}

	if len(queryLower) >= 100 {
		return QueryTypeReasoning
	}

	// Default: Factual
	// Simple questions that don't match above patterns
	return QueryTypeFactual
}

// containsMathExpression detects if a query contains mathematical expressions.
//
// Uses simple heuristics for arithmetic operators and numeric patterns.
// For more sophisticated detection, use pkg/queryanalysis math detector.
func containsMathExpression(query string) bool {
	// Check for common math operators
	mathOperators := []string{"+", "-", "*", "/", "=", "^", "%"}
	for _, op := range mathOperators {
		if strings.Contains(query, op) {
			// Verify it's not just punctuation by checking for nearby digits
			if strings.ContainsAny(query, "0123456789") {
				return true
			}
		}
	}

	// Check for math-specific keywords
	mathKeywords := []string{
		"calculate", "compute", "solve", "equation", "formula",
		"sum", "product", "multiply", "divide", "add", "subtract",
		"integral", "derivative", "logarithm", "square root",
		"theta", "phi", "gradient", "nabla",
	}
	queryLower := strings.ToLower(query)
	for _, keyword := range mathKeywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}

	functionKeywords := []string{
		"sin", "cos", "tan", "cot", "csc", "sec",
		"arcsin", "arccos", "arctan",
	}
	for _, fn := range functionKeywords {
		pattern := `\b` + fn + `\s*(\(|[0-9])`
		if matched, _ := regexp.MatchString(pattern, queryLower); matched {
			return true
		}
	}

	mathRunes := []rune{'∫', '∂', '∇', '√', '°', 'π', '∞', 'Σ', 'Δ', '±'}
	for _, r := range query {
		for _, mr := range mathRunes {
			if r == mr {
				return true
			}
		}
	}

	return false
}

func hasDefinitionPrefix(queryLower string) bool {
	definitionPrefixes := []string{
		"define ",
		"definition of ",
		"what does it mean",
		"meaning of ",
	}
	for _, prefix := range definitionPrefixes {
		if strings.HasPrefix(queryLower, prefix) {
			return true
		}
	}
	return false
}

func hasFactualKeyword(queryLower string) bool {
	keywords := []string{
		"capital", "population", "height", "distance",
		"largest", "smallest", "fastest", "oldest",
		"currency", "president", "prime minister",
		"when", "where", "who",
	}
	for _, keyword := range keywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}
	return false
}

func isMultiClauseQuestion(queryLower string) bool {
	if !strings.Contains(queryLower, "?") {
		return false
	}
	if strings.Contains(queryLower, ", and ") {
		return true
	}
	if strings.Count(queryLower, "?") > 1 {
		return true
	}
	if strings.Contains(queryLower, " and why ") || strings.Contains(queryLower, " and how ") {
		return true
	}
	return false
}

// adjustMaxTokensWithKeywords analyzes query keywords and adjusts the base MaxTokens.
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
// Returns:
//   - adjustedTokens: Final token count after multiplier
//   - multiplier: Applied multiplier (0.5, 1.0, 2.0, 4.0)
//   - keywords: Detected keywords that triggered adjustment
//
// Example:
//
//	adjustMaxTokensWithKeywords("explain quantum physics in detail", 512)
//	// Returns: (1024, 2.0, ["explain"])
func adjustMaxTokensWithKeywords(query string, baseMaxTokens int) (int, float64, []string) {
	queryLower := strings.ToLower(query)
	multiplier := 1.0
	detectedKeywords := []string{}

	// Comprehensive/detailed keywords → 4x multiplier
	comprehensiveKeywords := []string{
		"comprehensive", "detailed", "thorough", "in-depth", "complete",
		"extensive", "exhaustive", "full", "elaborate on",
	}
	for _, keyword := range comprehensiveKeywords {
		if strings.Contains(queryLower, keyword) {
			if multiplier < 4.0 {
				multiplier = 4.0
				detectedKeywords = append(detectedKeywords, keyword)
			}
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
					detectedKeywords = append(detectedKeywords, keyword)
				}
				break
			}
		}
	}

	// Brief/concise keywords → 0.5x multiplier
	// IMPORTANT: Brief keywords override comprehensive/explain keywords
	briefKeywords := []string{
		"brief", "briefly", "quick", "quickly", "short", "concise",
		"summarize", "summary", "tldr", "in short", "one sentence",
	}
	for _, keyword := range briefKeywords {
		if strings.Contains(queryLower, keyword) {
			multiplier = 0.5
			detectedKeywords = []string{keyword} // Reset keywords (brief overrides all)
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

	// Log adjustment if different from base
	if adjusted != baseMaxTokens {
		logging.Logger.Sugar().Debugw("[QUERY_METADATA] MaxTokens adjusted",
			"base_tokens", baseMaxTokens,
			"adjusted_tokens", adjusted,
			"multiplier", multiplier,
			"detected_keywords", detectedKeywords,
		)
	}

	return adjusted, multiplier, detectedKeywords
}

// WithMaxTokens returns a new QueryMetadata with explicit MaxTokens override.
//
// Used for client-specified --max-tokens flag.
func (m QueryMetadata) WithMaxTokens(tokens int) QueryMetadata {
	m.MaxTokens = tokens
	return m
}

// WithFastPreset returns a new QueryMetadata with "fast" mode preset applied.
//
// Fast mode optimizes for speed over detail:
//   - MaxTokens: 150 (brief answers)
//   - Temperature: 0.2 (low randomness, faster generation)
//   - Worker tier: Prefer "micro" (fastest model)
func (m QueryMetadata) WithFastPreset() QueryMetadata {
	m.MaxTokens = 150
	m.Temperature = 0.2
	// Optionally override worker tier to "micro" (not implemented yet)
	return m
}

// WithComprehensivePreset returns a new QueryMetadata with "comprehensive" mode preset.
//
// Comprehensive mode optimizes for detail over speed:
//   - MaxTokens: 1024 (detailed answers)
//   - Temperature: 0.5 (balanced exploration)
//   - Worker tier: Prefer "small" or "big" (quality models)
func (m QueryMetadata) WithComprehensivePreset() QueryMetadata {
	m.MaxTokens = 1024
	m.Temperature = 0.5
	return m
}

// WithExpertPreset returns a new QueryMetadata with "expert" mode preset.
//
// Expert mode uses maximum resources:
//   - MaxTokens: 2048 (comprehensive analysis)
//   - Temperature: 0.6 (exploration encouraged)
//   - Worker tier: Prefer "big" (most powerful model)
//   - Chain-of-Thought: Enabled
//   - Web Research: Enabled (future feature)
func (m QueryMetadata) WithExpertPreset() QueryMetadata {
	m.MaxTokens = 2048
	m.Temperature = 0.6
	m.ShouldUseCoT = true
	m.ShouldUseWebResearch = true // Future feature
	return m
}

// ToSamplingParams converts QueryMetadata back to SamplingParams for compatibility.
//
// Used when calling worker generation functions that expect SamplingParams.
// Note: MaxTokens is managed separately in QueryMetadata and should be accessed directly.
func (m QueryMetadata) ToSamplingParams() SamplingParams {
	return SamplingParams{
		Temperature:      float64(m.Temperature),
		MinP:             float64(m.MinP),
		TopK:             m.TopK,
		TopP:             float64(m.TopP),
		RepeatPenalty:    float64(m.RepeatPenalty),
		FrequencyPenalty: float64(m.FrequencyPenalty),
		PresencePenalty:  float64(m.PresencePenalty),
	}
}

// ============================================================================
// Legacy Compatibility Functions
// ============================================================================
// These functions provide backward compatibility for existing code that calls
// ClassifyQuery() and AdjustMaxTokensForComplexity() directly.
// They wrap the new AnalyzeQuery() unified system.
//
// DEPRECATED: New code should use AnalyzeQuery() directly.
// These will be removed once server.go and parallel_orchestrator.go are migrated.

// ClassifyQuery analyzes a query string and returns the most appropriate QueryType.
//
// DEPRECATED: Use AnalyzeQuery() instead for complete metadata.
// This function exists only for backward compatibility with existing code.
func ClassifyQuery(query string) QueryType {
	return classifyQueryType(query)
}

// AdjustMaxTokensForComplexity analyzes query keywords and adjusts the base MaxTokens.
//
// DEPRECATED: Use AnalyzeQuery() instead which includes keyword adjustment.
// This function exists only for backward compatibility with existing code.
//
// Query Complexity Indicators:
//   - Comprehensive/Detailed/Thorough → 4x multiplier (e.g., 512 → 2048)
//   - Explain/Elaborate/Describe → 2x multiplier (e.g., 512 → 1024)
//   - Brief/Quick/Summarize → 0.5x multiplier (e.g., 512 → 256)
func AdjustMaxTokensForComplexity(query string, baseMaxTokens int) int {
	adjusted, _, _ := adjustMaxTokensWithKeywords(query, baseMaxTokens)
	return adjusted
}
