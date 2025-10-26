// REFERENCE: docs/technical/guides/Energy_API_Headers.md
// REFERENCE: docs/technical/architecture/Multi_Backend_Strategy.md
package orchestrator

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// TestEstimateEnergyForQuery validates energy prediction heuristic
func TestEstimateEnergyForQuery(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Creating minimal backend selector")
	selector := &BackendSelector{
		registry: BackendRegistry{
			Backends: []BackendDefinition{
				{
					Name:        "llama-cpu",
					Priority:    5,
					Description: "CPU baseline",
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  50.0,
						AvgLatencyMS:     1000.0,
						EnergyPerTokenMW: 2.0,
					},
				},
				{
					Name:        "llama-gpu",
					Priority:    8,
					Description: "GPU accelerated",
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  200.0,
						AvgLatencyMS:     250.0,
						EnergyPerTokenMW: 1.5,
					},
				},
			},
		},
	}

	tests := []struct {
		name      string
		query     QueryInfo
		backend   BackendDefinition
		validator func(t *testing.T, metrics EstimatedEnergyMetrics)
	}{
		{
			name: "simple query (FAQ)",
			query: QueryInfo{
				Text:       "What is AI?",
				TextTokens: 50,
				Complexity: ComplexitySimple,
			},
			backend: selector.registry.Backends[0], // llama-cpu
			validator: func(t *testing.T, m EstimatedEnergyMetrics) {
				// Simple: ~50 tokens output
				testutil.AssertTrue(t, m.TokensOutEstimate >= 40 && m.TokensOutEstimate <= 70,
					"Expected ~50 tokens for simple query, got %d", m.TokensOutEstimate)
				// Energy = 50 tokens * 2 mW/token = 100 mW·s
				testutil.AssertTrue(t, m.EnergyEstimateMWs >= 80 && m.EnergyEstimateMWs <= 150,
					"Expected ~100 mW·s, got %.1f", m.EnergyEstimateMWs)
				logger.Metric("simple_energy", m.EnergyEstimateMWs, "mW·s")
				logger.Metric("simple_tokens", m.TokensOutEstimate, "count")
			},
		},
		{
			name: "medium query (RAG)",
			query: QueryInfo{
				Text:        "Summarize this document about machine learning",
				TextTokens:  200,
				Complexity:  ComplexityMedium,
				RequiresRAG: true,
			},
			backend: selector.registry.Backends[1], // llama-gpu
			validator: func(t *testing.T, m EstimatedEnergyMetrics) {
				// Medium + RAG: ~150 * 1.3 = ~195 tokens output
				testutil.AssertTrue(t, m.TokensOutEstimate >= 150 && m.TokensOutEstimate <= 250,
					"Expected ~195 tokens for medium RAG query, got %d", m.TokensOutEstimate)
				// Energy = 195 * 1.5 = ~292 mW·s
				testutil.AssertTrue(t, m.EnergyEstimateMWs >= 200 && m.EnergyEstimateMWs <= 400,
					"Expected ~300 mW·s, got %.1f", m.EnergyEstimateMWs)
				logger.Metric("medium_rag_energy", m.EnergyEstimateMWs, "mW·s")
				logger.Metric("medium_rag_tokens", m.TokensOutEstimate, "count")
			},
		},
		{
			name: "complex query (generation)",
			query: QueryInfo{
				Text:       "Write a detailed technical explanation of neural networks",
				TextTokens: 500,
				Complexity: ComplexityComplex,
			},
			backend: selector.registry.Backends[1], // llama-gpu
			validator: func(t *testing.T, m EstimatedEnergyMetrics) {
				// Complex: ~300 tokens output
				testutil.AssertTrue(t, m.TokensOutEstimate >= 250 && m.TokensOutEstimate <= 400,
					"Expected ~300 tokens for complex query, got %d", m.TokensOutEstimate)
				// Energy = 300 * 1.5 = ~450 mW·s
				testutil.AssertTrue(t, m.EnergyEstimateMWs >= 350 && m.EnergyEstimateMWs <= 600,
					"Expected ~450 mW·s, got %.1f", m.EnergyEstimateMWs)
				logger.Metric("complex_energy", m.EnergyEstimateMWs, "mW·s")
				logger.Metric("complex_tokens", m.TokensOutEstimate, "count")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger.Step("Estimating energy for: %s", tt.name)
			metrics := selector.estimateEnergyForQuery(tt.query, tt.backend)
			logger.SectionStart("Metrics breakdown")
			logger.Metric("tokens_out", metrics.TokensOutEstimate, "count")
			logger.Metric("latency_ms", metrics.LatencyEstimateMS, "ms")
			logger.Metric("energy_mw_s", metrics.EnergyEstimateMWs, "mW·s")
			logger.Metric("throughput", metrics.TokensPerSecEstimate, "tokens/sec")
			logger.Metric("efficiency", metrics.EfficiencyEstimate, "tokens/mW")
			tt.validator(t, metrics)
			logger.Success("✅ Validation passed")
		})
	}
}

// TestEnergyBudgetValidation validates energy budget enforcement
func TestEnergyBudgetValidation(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	tests := []struct {
		name          string
		estimated     float64
		budget        float64
		mode          EnergyMode
		expectValid   bool
		expectMessage string
	}{
		{
			name:          "within budget (strict mode)",
			estimated:     50000,
			budget:        75000,
			mode:          EnergyModeStrict,
			expectValid:   true,
			expectMessage: "within budget",
		},
		{
			name:          "exceeds budget (strict mode)",
			estimated:     100000,
			budget:        50000,
			mode:          EnergyModeStrict,
			expectValid:   false,
			expectMessage: "budget exceeded",
		},
		{
			name:          "fallback available (dynamic mode)",
			estimated:     100000,
			budget:        50000,
			mode:          EnergyModeDynamic,
			expectValid:   true,
			expectMessage: "dynamic mode",
		},
		{
			name:          "advisory mode (no constraint)",
			estimated:     200000,
			budget:        50000,
			mode:          EnergyModeAdvisory,
			expectValid:   true,
			expectMessage: "advisory mode",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger.Step("Testing: %s", tt.name)
			valid, msg := ValidateEnergyBudget(tt.estimated, tt.budget, tt.mode)
			testutil.AssertEqual(t, valid, tt.expectValid,
				"Expected valid=%v, got %v. Message: %s", tt.expectValid, valid, msg)
			testutil.AssertTrue(t, len(msg) > 0, "Expected non-empty message")
			logger.Metric("result", msg, "status")
			logger.Success("✅ Validation correct")
		})
	}
}

// TestEnergyPriorityScoring validates priority weighting in backend selection
func TestEnergyPriorityScoring(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	metrics := EstimatedEnergyMetrics{
		TokensOutEstimate:    256,
		LatencyEstimateMS:    500.0,
		EnergyEstimateMWs:    12500,
		TokensPerSecEstimate: 100.0,
		EfficiencyEstimate:   20.5,
	}

	tests := []struct {
		name      string
		priority  EnergyPriority
		weight    int
		validator func(t *testing.T, score float64)
	}{
		{
			name:     "latency priority (weight 50)",
			priority: PriorityLatency,
			weight:   50,
			validator: func(t *testing.T, score float64) {
				testutil.AssertTrue(t, score > 0, "Expected positive latency score, got %.2f", score)
				logger.Metric("latency_score", score, "unitless")
			},
		},
		{
			name:     "efficiency priority (weight 100)",
			priority: PriorityEfficiency,
			weight:   100,
			validator: func(t *testing.T, score float64) {
				testutil.AssertTrue(t, score > 0, "Expected positive efficiency score, got %.2f", score)
				logger.Metric("efficiency_score", score, "unitless")
			},
		},
		{
			name:     "throughput priority (weight 75)",
			priority: PriorityThroughput,
			weight:   75,
			validator: func(t *testing.T, score float64) {
				testutil.AssertTrue(t, score > 0, "Expected positive throughput score, got %.2f", score)
				logger.Metric("throughput_score", score, "unitless")
			},
		},
		{
			name:     "balanced priority (weight 50)",
			priority: PriorityBalanced,
			weight:   50,
			validator: func(t *testing.T, score float64) {
				testutil.AssertTrue(t, score > 0, "Expected positive balanced score, got %.2f", score)
				logger.Metric("balanced_score", score, "unitless")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger.Step("Calculating score for: %s", tt.name)
			score := CalculateEnergyScore(
				metrics,
				tt.priority,
				tt.weight,
				1000.0, // maxLatencyMS
				500.0,  // maxTokensPerSec
				50.0,   // maxTokensPerMW
			)
			logger.Metric("priority", string(tt.priority), "priority")
			logger.Metric("weight", tt.weight, "%")
			logger.Metric("final_score", score, "unitless")
			tt.validator(t, score)
			logger.Success("✅ Score calculated successfully")
		})
	}
}

// TestFilterByEnergyBudgetNew validates energy-aware filtering
func TestFilterByEnergyBudgetNew(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up backend candidates")
	selector := &BackendSelector{
		registry: BackendRegistry{
			Backends: []BackendDefinition{
				{
					Name: "efficient_micro",
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  50.0,
						AvgLatencyMS:     2000.0,
						EnergyPerTokenMW: 1.0, // Most efficient
					},
				},
				{
					Name: "balanced_small",
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  100.0,
						AvgLatencyMS:     1000.0,
						EnergyPerTokenMW: 2.0,
					},
				},
				{
					Name: "fast_gpu",
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  500.0,
						AvgLatencyMS:     200.0,
						EnergyPerTokenMW: 5.0, // Most power-hungry
					},
				},
			},
		},
	}

	query := QueryInfo{
		Text:       "test query",
		TextTokens: 100,
		Complexity: ComplexityMedium,
	}

	tests := []struct {
		name              string
		budget            float64
		mode              EnergyMode
		expectMinBackends int
		validator         func(t *testing.T, candidates []BackendDefinition)
	}{
		{
			name:              "strict mode: within budget",
			budget:            1000, // All should fit
			mode:              EnergyModeStrict,
			expectMinBackends: 1,
			validator: func(t *testing.T, candidates []BackendDefinition) {
				testutil.AssertTrue(t, len(candidates) > 0, "Expected candidates, got empty")
				// Should return sorted by efficiency
				if len(candidates) > 1 {
					testutil.AssertTrue(t,
						candidates[0].Metrics.EnergyPerTokenMW <= candidates[1].Metrics.EnergyPerTokenMW,
						"Expected candidates sorted by efficiency")
				}
			},
		},
		{
			name:              "dynamic mode: fallback to most efficient",
			budget:            100,
			mode:              EnergyModeDynamic,
			expectMinBackends: 1,
			validator: func(t *testing.T, candidates []BackendDefinition) {
				testutil.AssertTrue(t, len(candidates) > 0, "Expected at least 1 candidate for fallback")
				// Should return most efficient
				testutil.AssertEqual(t, candidates[0].Name, "efficient_micro",
					"Expected most efficient backend as fallback")
			},
		},
		{
			name:              "advisory mode: return all",
			budget:            50, // Very tight
			mode:              EnergyModeAdvisory,
			expectMinBackends: 3,
			validator: func(t *testing.T, candidates []BackendDefinition) {
				testutil.AssertEqual(t, len(candidates), 3,
					"Expected all 3 backends in advisory mode, got %d", len(candidates))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger.Step("Testing energy budget filter: %s (budget=%.0f mW·s)", tt.name, tt.budget)
			logger.Metric("budget", tt.budget, "mW·s")
			logger.Metric("mode", string(tt.mode), "mode")

			candidates := selector.filterByEnergyBudgetNew(
				selector.registry.Backends,
				query,
				tt.budget,
				tt.mode,
			)

			logger.Metric("result_count", len(candidates), "backends")
			testutil.AssertTrue(t, len(candidates) >= tt.expectMinBackends,
				"Expected at least %d candidates, got %d", tt.expectMinBackends, len(candidates))
			tt.validator(t, candidates)
			logger.Success("✅ Filter test passed")
		})
	}
}

// TestBackendSelectorWithEnergyHeaders validates end-to-end energy selection
// (Integration test combining all components)
func TestBackendSelectorWithEnergyHeaders(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Creating backend selector with energy-aware options")
	selector := &BackendSelector{
		registry: BackendRegistry{
			Backends: []BackendDefinition{
				{
					Name:     "llama-cpu",
					Priority: 5,
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  50.0,
						AvgLatencyMS:     1000.0,
						EnergyPerTokenMW: 2.0,
					},
				},
				{
					Name:     "llama-gpu-adreno",
					Priority: 8,
					Metrics: PerformanceMetrics{
						AvgTokensPerSec:  200.0,
						AvgLatencyMS:     250.0,
						EnergyPerTokenMW: 1.0,
					},
				},
			},
		},
	}

	query := QueryInfo{
		Text:       "Explain quantum computing",
		TextTokens: 200,
		Complexity: ComplexityMedium,
	}

	tests := []struct {
		name          string
		options       SelectionOptions
		expectBackend string
		reason        string
	}{
		{
			name: "efficiency priority with medium budget",
			options: SelectionOptions{
				EnergyBudgetMWs:      50000,
				EnergyMode:           EnergyModeStrict,
				EnergyPriority:       PriorityEfficiency,
				EnergyPriorityWeight: 80,
			},
			expectBackend: "llama-gpu-adreno",
			reason:        "GPU is more efficient (1.0 mW/token vs 2.0)",
		},
		{
			name: "latency priority with low budget fallback",
			options: SelectionOptions{
				EnergyBudgetMWs:      10000, // Very tight
				EnergyMode:           EnergyModeDynamic,
				EnergyPriority:       PriorityLatency,
				EnergyPriorityWeight: 50,
			},
			expectBackend: "llama-gpu-adreno",
			reason:        "GPU preferred for latency, dynamic mode allows fallback",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger.Step("Test scenario: %s", tt.name)
			logger.Metric("budget", tt.options.EnergyBudgetMWs, "mW·s")
			logger.Metric("priority", string(tt.options.EnergyPriority), "priority")
			logger.Metric("reason", tt.reason, "explanation")

			backend, err := selector.SelectBackend(nil, query, tt.options)
			testutil.AssertNoError(t, err, "Failed to select backend")
			testutil.AssertEqual(t, backend.Name, tt.expectBackend,
				"Expected backend %s, got %s (reason: %s)",
				tt.expectBackend, backend.Name, tt.reason)

			logger.Success("✅ Selected: %s", backend.Name)
		})
	}
}
