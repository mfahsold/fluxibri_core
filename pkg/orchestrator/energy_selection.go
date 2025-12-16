// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"time"

	energypkg "github.com/mfahsold/fluxibri_core/pkg/energy"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// EnergyAwareSelectionResult contains backend selection with energy context
type EnergyAwareSelectionResult struct {
	BackendName        string
	AvailablePowerW    float64
	EstimatedPowerWs   float64
	EstimatedLatencyMs int64
	ComplexityScore    float64
	SelectionReason    string
	AdjustedMaxTokens  int
	OriginalMaxTokens  int
	PowerProfile       energypkg.PowerProfile
}

// SelectBackendEnergyAware performs research-informed energy-aware backend selection
//
// Research basis:
//   - EcoServe (2025): Carbon-aware scheduling, 47% emission reduction
//   - Sprout (2024): Dynamic max_tokens, 40% carbon reduction
//   - Green-LLM (2024): Renewable energy workload allocation
//   - DynamoLLM (2025): Heterogeneous hardware routing
//
// Returns: Backend selection with power budget and adjusted max_tokens
func (s *Server) SelectBackendEnergyAware(
	ctx context.Context,
	energySignals *pb.EnergySignals,
	queryText string,
	requestedMaxTokens int,
) (*EnergyAwareSelectionResult, error) {

	// Initialize energy budget calculator
	if energypkg.GlobalPowerProfileRegistry == nil {
		energypkg.InitGlobalPowerProfileRegistry()
	}
	calculator := energypkg.NewBudgetCalculator(nil)

	// Convert proto signals to energy status
	energyStatus := protoToEnergyStatus(energySignals)

	// Calculate available power budget
	availablePower := calculator.CalculateAvailablePower(energyStatus)

	// Analyze query complexity (0.0-1.0)
	complexity := s.calculateComplexityScore(queryText)

	// Estimate token counts
	promptTokens := estimatePromptTokens(queryText)
	maxTokens := requestedMaxTokens
	if maxTokens == 0 {
		maxTokens = 512 // default
	}

	// Research Finding (Sprout 2024): Dynamic max_tokens based on power budget
	// 40% carbon reduction via generation directives
	adjustedMaxTokens := adjustMaxTokensByPowerBudget(maxTokens, availablePower)

	// Select backend based on power budget and complexity
	selection, err := calculator.SelectBackendWithDetails(
		availablePower,
		complexity,
		promptTokens,
		adjustedMaxTokens,
	)

	if err != nil {
		logging.Logger.Sugar().Warnw("⚡ [ENERGY] Backend selection failed, using fallback",
			"error", err,
			"fallback", "ollama-micro",
		)

		// Fallback to micro tier
		return &EnergyAwareSelectionResult{
			BackendName:        "ollama-micro",
			AvailablePowerW:    availablePower,
			EstimatedPowerWs:   10.0,
			ComplexityScore:    complexity,
			SelectionReason:    "fallback",
			AdjustedMaxTokens:  adjustedMaxTokens,
			OriginalMaxTokens:  requestedMaxTokens,
		}, nil
	}

	// Track power consumption metrics
	trackPowerMetrics(selection, energyStatus)

	// Log energy-aware selection
	logging.Logger.Sugar().Infow("⚡ [ENERGY] Energy-aware backend selected",
		"backend", selection.BackendName,
		"available_power_w", selection.AvailablePowerW,
		"estimated_power_ws", selection.EstimatedPowerWs,
		"estimated_latency_ms", selection.EstimatedLatencyMs,
		"complexity", selection.ComplexityScore,
		"reason", selection.SelectionReason,
		"max_tokens_original", requestedMaxTokens,
		"max_tokens_adjusted", adjustedMaxTokens,
		"solar_w", energyStatus.SolarGeneration,
		"battery_pct", energyStatus.BatteryPercent,
		"price_eur_kwh", energyStatus.ElectricityPrice,
		"mode", energyStatus.CurrentMode,
	)

	return &EnergyAwareSelectionResult{
		BackendName:        selection.BackendName,
		AvailablePowerW:    selection.AvailablePowerW,
		EstimatedPowerWs:   selection.EstimatedPowerWs,
		EstimatedLatencyMs: selection.EstimatedLatencyMs,
		ComplexityScore:    selection.ComplexityScore,
		SelectionReason:    selection.SelectionReason,
		AdjustedMaxTokens:  adjustedMaxTokens,
		OriginalMaxTokens:  requestedMaxTokens,
		PowerProfile:       selection.Profile,
	}, nil
}

// calculateComplexityScore returns a complexity score (0.0 = simple, 1.0 = very complex)
//
// Factors:
//   - Query length (tokens)
//   - Keywords (explain, analyze, comprehensive, etc.)
//   - Code syntax detection
//   - Math/reasoning keywords
func (s *Server) calculateComplexityScore(query string) float64 {
	complexity := 0.0

	// Base: Query length
	tokens := estimatePromptTokens(query)
	if tokens > 500 {
		complexity += 0.3
	} else if tokens > 200 {
		complexity += 0.2
	} else if tokens > 100 {
		complexity += 0.1
	}

	// Complexity keywords
	complexKeywords := []string{
		"explain", "analyze", "comprehensive", "detailed",
		"compare", "contrast", "evaluate", "discuss",
		"essay", "report", "research", "investigation",
	}

	queryLower := query
	for _, keyword := range complexKeywords {
		if containsSubstr(queryLower, keyword) {
			complexity += 0.15
		}
	}

	// Code detection
	if containsCodeSyntax(query) {
		complexity += 0.2
	}

	// Math/reasoning
	if containsMathKeywords(query) {
		complexity += 0.15
	}

	// Cap at 1.0
	if complexity > 1.0 {
		complexity = 1.0
	}

	return complexity
}

// adjustMaxTokensByPowerBudget implements Sprout (2024) generation directives
//
// Research: 40% carbon reduction via dynamic token limits
// - Low power (<20W): max 256 tokens (emergency)
// - Medium power (20-50W): max 512 tokens (eco)
// - High power (50-100W): max 1024 tokens (balanced)
// - Very high power (>100W): full request (performance)
func adjustMaxTokensByPowerBudget(requestedTokens int, availablePower float64) int {
	if requestedTokens == 0 {
		requestedTokens = 512 // default
	}

	switch {
	case availablePower < 15:
		// Emergency mode: short answers only
		return minInt(requestedTokens, 128)

	case availablePower < 25:
		// Severe eco mode: very short answers
		return minInt(requestedTokens, 256)

	case availablePower < 50:
		// Eco mode: medium answers
		return minInt(requestedTokens, 512)

	case availablePower < 100:
		// Balanced mode: allow most queries
		return minInt(requestedTokens, 1024)

	default:
		// Performance mode: full request
		return requestedTokens
	}
}

// protoToEnergyStatus converts proto energy signals to energy.EnergyStatus
func protoToEnergyStatus(signals *pb.EnergySignals) *energypkg.EnergyStatus {
	if signals == nil {
		// Fallback: Assume balanced energy conditions
		return &energypkg.EnergyStatus{
			SolarGeneration:  500,  // Moderate solar
			BatteryPercent:   60,   // Medium battery
			BatteryAvailable: 6.0,  // 6 mWh
			ElectricityPrice: 0.30, // Moderate price
			CurrentMode:      "balanced",
			Timestamp:        time.Now(),
		}
	}

	return &energypkg.EnergyStatus{
		SolarGeneration:  signals.GetSolarGenerationW(),
		BatteryPercent:   signals.GetBatteryPercent(),
		BatteryAvailable: signals.GetBatteryAvailableMwh(),
		ElectricityPrice: signals.GetElectricityPriceEurKwh(),
		CurrentMode:      signals.GetCurrentMode(),
		CurrentTier:      signals.GetCurrentTier(),
		EnergyBudget:     signals.GetEnergyBudgetMws(),
		HardwareStatus:   signals.GetHardwareStatus(),
		Timestamp:        time.Now(),
	}
}

// trackPowerMetrics exports power consumption metrics to Prometheus
//
// Metrics:
//   - fluxibri_backend_power_watts: Current power consumption per backend
//   - fluxibri_energy_mode_requests_total: Request count per energy mode
//   - fluxibri_backend_selection_total: Selection count by reason
func trackPowerMetrics(selection energypkg.BackendSelection, status *energypkg.EnergyStatus) {
	// Power consumption gauge
	if metrics.PowerConsumptionWatts != nil {
		metrics.PowerConsumptionWatts.WithLabelValues(
			selection.BackendName,
			selection.Profile.HardwareType,
		).Set(selection.EstimatedPowerWs)
	}

	// Energy mode counter
	mode := status.CurrentMode
	if mode == "" {
		mode = "auto"
	}
	if metrics.EnergyModeRequests != nil {
		metrics.EnergyModeRequests.WithLabelValues(mode).Inc()
	}

	// Backend selection reason counter
	if metrics.BackendSelectionReasons != nil {
		metrics.BackendSelectionReasons.WithLabelValues(
			selection.BackendName,
			selection.SelectionReason,
		).Inc()
	}

	// Solar/battery status gauges
	if metrics.SolarGenerationWatts != nil {
		metrics.SolarGenerationWatts.Set(status.SolarGeneration)
	}
	if metrics.BatteryPercent != nil {
		metrics.BatteryPercent.Set(status.BatteryPercent)
	}
	if metrics.ElectricityPriceEurKwh != nil {
		metrics.ElectricityPriceEurKwh.Set(status.ElectricityPrice)
	}
}

// estimatePromptTokens estimates token count for a query
// Simple heuristic: ~4 characters per token
func estimatePromptTokens(query string) int {
	return len(query) / 4
}

// Helper functions
func containsSubstr(s, substr string) bool {
	// Simple substring search
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func containsCodeSyntax(query string) bool {
	codeKeywords := []string{
		"function", "class", "import", "def", "const", "var", "let",
		"{", "}", "(", ")", "[", "]", ";",
	}
	for _, keyword := range codeKeywords {
		if containsSubstr(query, keyword) {
			return true
		}
	}
	return false
}

func containsMathKeywords(query string) bool {
	mathKeywords := []string{
		"calculate", "solve", "equation", "formula", "proof",
		"theorem", "derivative", "integral",
	}
	for _, keyword := range mathKeywords {
		if containsSubstr(query, keyword) {
			return true
		}
	}
	return false
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
