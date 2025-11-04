//go:build deprecated_llmd_api

// Package orchestrator implements energy-aware backend selection
// REFERENCE: docs/technical/guides/Energy_API_Headers.md (Section "Implementation Checklist")
// REFERENCE: docs/technical/architecture/Multi_Backend_Strategy.md (Phase: Energy Optimization)
package orchestrator

import (
	"fmt"
	"math"
)

// EstimatedEnergyMetrics holds energy predictions for a specific backend
// based on query characteristics and complexity.
//
// Formula: total_energy_mw_s = tokens_out_estimate * backend.EnergyPerTokenMW
//
// This is used for energy budget validation and backend ranking.
// Actual energy is measured post-execution via backend telemetry.
type EstimatedEnergyMetrics struct {
	TokensOutEstimate    int     // predicted output tokens
	LatencyEstimateMS    float64 // predicted round-trip latency (ms)
	EnergyEstimateMWs    float64 // predicted energy consumption (mW·s)
	TokensPerSecEstimate float64 // throughput estimate (tokens/sec)
	EfficiencyEstimate   float64 // energy efficiency (tokens/mW)
}

// EnergyMode defines how to handle budget violations
type EnergyMode string

const (
	// EnergyModeStrict: fail (503) if budget exceeded
	EnergyModeStrict EnergyMode = "strict"
	// EnergyModeDynamic: fall back to lower-power backend if budget exceeded
	EnergyModeDynamic EnergyMode = "dynamic"
	// EnergyModeAdvisory: log warning, allow overrun (best-effort)
	EnergyModeAdvisory EnergyMode = "advisory"
)

// EnergyPriority defines backend selection optimization criterion
type EnergyPriority string

const (
	// PrioritizeLatency: favor speed over power (min latency)
	PriorityLatency EnergyPriority = "latency"
	// PrioritizeThroughput: favor throughput (max tokens/sec)
	PriorityThroughput EnergyPriority = "throughput"
	// PrioritizeEfficiency: favor power efficiency (max tokens/mW)
	PriorityEfficiency EnergyPriority = "efficiency"
	// PrioritizeBalanced: equal weight to energy and latency
	PriorityBalanced EnergyPriority = "balanced"
)

// estimateEnergyForQuery predicts energy consumption given query complexity
// and backend characteristics.
//
// Complexity-to-Tokens Mapping (heuristic, based on FrugalGPT cascade research):
//
//	Simple queries (FAQ, lookups):
//	  - avg output: 30-80 tokens
//	  - range: 10-150 tokens (95th percentile)
//
//	Medium queries (RAG, summaries, analysis):
//	  - avg output: 100-200 tokens
//	  - range: 50-400 tokens (95th percentile)
//
//	Complex queries (generation, multi-step reasoning):
//	  - avg output: 200-500+ tokens
//	  - range: 100-1024+ tokens (95th percentile)
//
// Energy Calculation:
//
//	energy_mw_s = output_tokens * backend.EnergyPerTokenMW
//
//	Where:
//	- backend.EnergyPerTokenMW = backend avg power consumption / generation throughput
//	- Excludes tokenization + embedding (typically 1-2% of total)
//
// Latency Breakdown (typical llama.cpp on CPU):
//   - Tokenization: 10-50ms
//   - Embedding: 50-100ms per prompt 1K tokens
//   - Generation: 100-500ms per 100 output tokens (depends on model size)
//   - Postprocessing: 10-50ms
//
// Example:
//
//	Query: "What is AI?" (simple)
//	→ Complexity = Simple
//	→ Tokens out estimate = 50
//	→ Backend: llama-cpu (100mW avg, 50 tokens/sec)
//	→ Energy per token: 100mW / 50 tokens/sec = 2 mW·s/token
//	→ Total energy: 50 tokens * 2 mW·s/token = 100 mW·s
func (bs *BackendSelector) estimateEnergyForQuery(
	qi QueryInfo,
	backend BackendDefinition,
) EstimatedEnergyMetrics {

	// Step 1: Predict output tokens based on complexity
	tokensOut := bs.estimateOutputTokens(qi)

	// Step 2: Calculate energy consumption
	energyMWs := float64(tokensOut) * backend.Metrics.EnergyPerTokenMW

	// Step 3: Estimate latency
	latencyMS := bs.estimateLatency(qi, backend, tokensOut)

	// Step 4: Calculate throughput
	tokensPerSec := float64(tokensOut) / (latencyMS / 1000.0)
	if math.IsNaN(tokensPerSec) || math.IsInf(tokensPerSec, 0) {
		tokensPerSec = 0
	}

	// Step 5: Calculate efficiency (tokens per mW)
	efficiency := float64(tokensOut) / energyMWs
	if energyMWs == 0 || math.IsNaN(efficiency) || math.IsInf(efficiency, 0) {
		efficiency = 0
	}

	return EstimatedEnergyMetrics{
		TokensOutEstimate:    tokensOut,
		LatencyEstimateMS:    latencyMS,
		EnergyEstimateMWs:    energyMWs,
		TokensPerSecEstimate: tokensPerSec,
		EfficiencyEstimate:   efficiency,
	}
}

// estimateOutputTokens predicts output token count from query complexity
func (bs *BackendSelector) estimateOutputTokens(qi QueryInfo) int {
	var estimate int

	// Base estimate from complexity tier
	switch qi.Complexity {
	case ComplexitySimple:
		// FAQ, lookups: short answers (avg 50 tokens)
		estimate = 50
	case ComplexityMedium:
		// RAG, summaries: moderate answers (avg 150 tokens)
		estimate = 150
	case ComplexityComplex:
		// Generation, reasoning: longer answers (avg 300 tokens)
		estimate = 300
	default:
		estimate = 150 // conservative default
	}

	// Adjust for RAG overhead (retrieval adds context complexity)
	if qi.RequiresRAG {
		estimate = int(float64(estimate) * 1.3) // +30% for reasoning over context
	}

	// Adjust for structured output (JSON schema often longer)
	if qi.StructuredOutput {
		estimate = int(float64(estimate) * 1.1) // +10% for formatting
	}

	// Voice mode typically needs shorter responses (latency constraint)
	if qi.VoiceMode {
		estimate = int(float64(estimate) * 0.7) // -30% for brevity
	}

	// Apply user preferences if available
	if userMax, ok := qi.UserPreferences["max_tokens"].(int); ok && userMax > 0 {
		estimate = userMax
	}

	// Sanity bounds
	if estimate < 10 {
		estimate = 10
	}
	if estimate > 4096 {
		estimate = 4096 // cap at standard LLM max
	}

	return estimate
}

// estimateLatency predicts round-trip latency for a query on a backend
//
// Breakdown (typical llama.cpp on CPU):
//  1. Tokenization: 10-50ms (input_tokens / 1000 * 40ms)
//  2. Embedding: (input_tokens / 1000) * 100ms
//  3. Generation: (output_tokens / backend.AvgTokensPerSec) * 1000ms
//  4. Postprocessing: 30ms
//
// Example:
//
//	Input: 100 tokens, Output: 50 tokens
//	Backend: llama-cpu (100 tokens/sec)
//	- Tokenization: 100/1000 * 40 = 4ms
//	- Embedding: 100/1000 * 100 = 10ms
//	- Generation: 50/100 * 1000 = 500ms
//	- Postprocessing: 30ms
//	- Total: ~544ms
func (bs *BackendSelector) estimateLatency(
	qi QueryInfo,
	backend BackendDefinition,
	tokensOut int,
) float64 {

	// Tokenization stage: proportional to input length
	// Heuristic: ~0.4ms per token input
	tokenizationMS := float64(qi.TextTokens) * 0.4
	if tokenizationMS < 10 {
		tokenizationMS = 10 // minimum
	}

	// Embedding stage: proportional to input
	// Heuristic: ~1ms per token input
	embeddingMS := float64(qi.TextTokens) * 1.0

	// Generation stage: depends on backend throughput
	// Formula: tokens / (tokens_per_sec) * 1000
	generationMS := 0.0
	if backend.Metrics.AvgTokensPerSec > 0 {
		generationMS = float64(tokensOut) / backend.Metrics.AvgTokensPerSec * 1000.0
	} else {
		// Fallback: use average latency metric
		generationMS = backend.Metrics.AvgLatencyMS
	}

	// Postprocessing: fixed overhead
	postprocMS := 30.0

	// Total latency
	totalMS := tokenizationMS + embeddingMS + generationMS + postprocMS

	// Apply contingency buffer (+10% for system overhead)
	totalMS *= 1.1

	return totalMS
}

// ValidateEnergyBudget checks if estimated energy fits within budget
// Returns true if within budget, false otherwise.
//
// Behavior depends on EnergyMode:
// - Strict: true only if energy <= budget exactly
// - Dynamic: true if options allow fallback (error returned separately)
// - Advisory: always true (warning logged separately)
func ValidateEnergyBudget(
	estimated float64,
	budget float64,
	mode EnergyMode,
) (bool, string) {
	if budget <= 0 {
		return true, "no budget constraint"
	}

	percentUsed := (estimated / budget) * 100.0

	switch mode {
	case EnergyModeStrict:
		if estimated <= budget {
			return true, fmt.Sprintf("within budget: %.1f%% used", percentUsed)
		}
		return false, fmt.Sprintf("budget exceeded: %.1f%% required", percentUsed)

	case EnergyModeDynamic:
		// Always pass validation; orchestrator handles fallback elsewhere
		return true, fmt.Sprintf("dynamic mode: %.1f%% used (fallback available)", percentUsed)

	case EnergyModeAdvisory:
		// Always pass; warning logged by caller
		return true, fmt.Sprintf("advisory mode: %.1f%% used (best effort)", percentUsed)

	default:
		return true, "unknown mode"
	}
}

// CalculateEnergyScore applies energy optimization weighting
//
// Priority influences which energy metric is optimized:
//
//	Latency: minimize latency (speed-of-light response)
//	- weight_latency = 1.0 - (latency / max_latency)
//	- Higher = faster
//
//	Throughput: maximize tokens/sec (batching, high concurrency)
//	- weight_throughput = tokens_per_sec / max_tokens_per_sec
//	- Higher = more tokens
//
//	Efficiency: maximize tokens/mW (power-constrained)
//	- weight_efficiency = tokens_per_mw / max_tokens_per_mw
//	- Higher = more efficient
//
//	Balanced: equal weight energy + latency
//	- weight = 0.5 * efficiency_score + 0.5 * latency_score
//
// The weight parameter (0-100) from X-Energy-Priority header modulates:
//   - 0: energy absolute priority (ignore latency)
//   - 50: balanced
//   - 100: ignore energy if 50%+ latency improvement
func CalculateEnergyScore(
	metrics EstimatedEnergyMetrics,
	priority EnergyPriority,
	weight int,
	maxLatencyMS float64,
	maxTokensPerSec float64,
	maxTokensPerMW float64,
) float64 {

	if weight < 0 {
		weight = 0
	}
	if weight > 100 {
		weight = 100
	}
	normalizedWeight := float64(weight) / 100.0

	switch priority {
	case PriorityLatency:
		// Minimize latency: penalize slow backends
		latencyScore := 1.0 - (metrics.LatencyEstimateMS / maxLatencyMS)
		if latencyScore < 0 {
			latencyScore = 0
		}
		return latencyScore * (1.0 + normalizedWeight)

	case PriorityThroughput:
		// Maximize tokens/sec: prefer fast generation
		throughputScore := metrics.TokensPerSecEstimate / maxTokensPerSec
		if throughputScore > 1.0 {
			throughputScore = 1.0
		}
		return throughputScore * (1.0 + normalizedWeight)

	case PriorityEfficiency:
		// Maximize tokens/mW: prefer low-power backends
		efficiencyScore := metrics.EfficiencyEstimate / maxTokensPerMW
		if efficiencyScore > 1.0 {
			efficiencyScore = 1.0
		}
		return efficiencyScore * (1.0 + normalizedWeight)

	case PriorityBalanced:
		// Split energy and latency equally
		latencyScore := 1.0 - (metrics.LatencyEstimateMS / maxLatencyMS)
		if latencyScore < 0 {
			latencyScore = 0
		}
		efficiencyScore := metrics.EfficiencyEstimate / maxTokensPerMW
		if efficiencyScore > 1.0 {
			efficiencyScore = 1.0
		}
		return (0.5*latencyScore + 0.5*efficiencyScore) * (1.0 + normalizedWeight*0.5)

	default:
		return 0.0
	}
}
