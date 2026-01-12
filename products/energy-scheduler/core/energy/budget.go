// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"fmt"
	"math"
	"sort"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// BudgetCalculator computes available power budget based on energy signals
type BudgetCalculator struct {
	profileRegistry        *PowerProfileRegistry
	SolarUsableRatio       float64
	BatteryMinLevel        float64
	BatteryDischargeRate   float64
	GridCheapThreshold     float64
	GridExpensiveThreshold float64
}

// NewBudgetCalculator creates a new calculator with power profiles
func NewBudgetCalculator(registry *PowerProfileRegistry) *BudgetCalculator {
	if registry == nil {
		registry = GlobalPowerProfileRegistry
	}
	if registry == nil {
		// Initialize global registry if not done
		InitGlobalPowerProfileRegistry()
		registry = GlobalPowerProfileRegistry
	}

	return &BudgetCalculator{
		profileRegistry: registry,
	}
}

// CalculateAvailablePower returns max Watts available for inference
//
// Algorithm:
//  1. Calculate base power from solar generation
//  2. Add battery contribution (conservative: 10% of available capacity)
//  3. Apply constraints based on battery level
//  4. Apply constraints based on electricity price
//  5. Apply user override mode (eco/balanced/performance)
//
// Returns: Available power in Watts
func (bc *BudgetCalculator) CalculateAvailablePower(signals *EnergyStatus) float64 {
	solar := signals.SolarGeneration
	batteryPct := signals.BatteryPercent
	batteryAvail := signals.BatteryAvailable
	price := signals.ElectricityPrice
	mode := signals.CurrentMode

	var availablePower float64

	// 1. Solar generation (use up to 80% for inference, reserve 20% for household)
	if solar > 0 {
		availablePower = solar * 0.8
		logging.Logger.Sugar().Debugf("Solar contribution: %.2fW (80%% of %.2fW generation)",
			availablePower, solar)
	}

	// 2. Battery contribution (convert mWh to Watts, assume query takes ~1 minute)
	if batteryAvail > 0 {
		// batteryAvail is in mWh (milliwatt-hours)
		// Convert to Watts available for 1 minute: (mWh * 1000) / 60
		batteryPowerPerMinute := (batteryAvail * 1000) / 60.0
		// Conservative: use max 10% of available battery power per query
		batteryContribution := batteryPowerPerMinute * 0.1
		availablePower += batteryContribution

		logging.Logger.Sugar().Debugf("Battery contribution: %.2fW (10%% of %.2fW available)",
			batteryContribution, batteryPowerPerMinute)
	}

	// 3. Battery level constraints (protect battery health)
	if batteryPct > 0 {
		switch {
		case batteryPct < 20:
			// Critical: force emergency eco mode (max 10W)
			availablePower = math.Min(availablePower, 10)
			logging.Logger.Sugar().Warnf("Battery critical (%.1f%%), limiting to 10W", batteryPct)

		case batteryPct < 40:
			// Low: restrict to eco mode (max 20W)
			availablePower = math.Min(availablePower, 20)
			logging.Logger.Sugar().Infof("Battery low (%.1f%%), limiting to 20W", batteryPct)

		case batteryPct < 60:
			// Medium: balanced mode (max 50W)
			availablePower = math.Min(availablePower, 50)
			logging.Logger.Sugar().Debugf("Battery medium (%.1f%%), limiting to 50W", batteryPct)
		}
	}

	// 4. Electricity price constraints (€/kWh)
	if price > 0 {
		switch {
		case price > 0.60:
			// Very expensive: emergency eco (max 15W)
			availablePower = math.Min(availablePower, 15)
			logging.Logger.Sugar().Warnf("Electricity very expensive (%.3f €/kWh), limiting to 15W", price)

		case price > 0.45:
			// Expensive: eco mode (max 30W)
			availablePower = math.Min(availablePower, 30)
			logging.Logger.Sugar().Infof("Electricity expensive (%.3f €/kWh), limiting to 30W", price)

		case price > 0.30:
			// Moderate: balanced mode (max 80W)
			availablePower = math.Min(availablePower, 80)
			logging.Logger.Sugar().Debugf("Electricity moderate (%.3f €/kWh), limiting to 80W", price)
		}
	}

	// 5. User override mode
	switch mode {
	case "eco":
		// Force eco mode regardless of energy availability
		availablePower = math.Min(availablePower, 20)
		logging.Logger.Sugar().Infof("User override: eco mode, limiting to 20W")

	case "performance":
		// User requests high performance, allow more power
		availablePower = math.Max(availablePower, 200)
		logging.Logger.Sugar().Infof("User override: performance mode, allowing 200W minimum")

	case "balanced":
		// Default balanced behavior (no override)
		// Falls through to calculated power
	}

	// Ensure minimum 5W (always allow micro tier)
	if availablePower < 5 {
		availablePower = 5
	}

	logging.Logger.Sugar().Infof("Calculated available power: %.2fW (mode=%s, solar=%.0fW, battery=%.0f%%, price=%.3f€/kWh)",
		availablePower, mode, solar, batteryPct, price)

	return availablePower
}

// BackendCandidate represents a backend with its estimated power consumption
type BackendCandidate struct {
	Name               string
	Profile            PowerProfile
	EstimatedPowerWs   float64
	EstimatedLatencyMs int64
	FitsInBudget       bool
}

// SelectBackendByPower chooses backend that fits within power budget
//
// Selection strategy:
//  1. Filter backends by power budget
//  2. If complexity > 0.7, prioritize high-performance backends
//  3. Otherwise, prioritize low-power backends
//  4. Return first backend that fits budget
//
// Returns: Backend profile name (e.g., "ollama-micro", "ollama-gpu")
func (bc *BudgetCalculator) SelectBackendByPower(
	availablePower float64,
	complexity float64, // 0.0-1.0
	promptTokens, maxTokens int,
) (string, error) {
	profiles := bc.profileRegistry.ListProfiles()
	if len(profiles) == 0 {
		return "", fmt.Errorf("no power profiles registered")
	}

	// Calculate power consumption for each backend
	candidates := make([]BackendCandidate, 0, len(profiles))
	for _, profile := range profiles {
		estimatedPower := profile.EstimatePowerConsumption(promptTokens, maxTokens)
		estimatedLatency := profile.EstimateLatencyMs(promptTokens, maxTokens)

		candidate := BackendCandidate{
			Name:               profile.BackendName,
			Profile:            profile,
			EstimatedPowerWs:   estimatedPower,
			EstimatedLatencyMs: estimatedLatency,
			FitsInBudget:       estimatedPower <= availablePower,
		}

		candidates = append(candidates, candidate)
	}

	// Sort backends by power consumption
	// If complexity is high, sort descending (prefer high-performance)
	// Otherwise, sort ascending (prefer low-power)
	if complexity > 0.7 {
		// High complexity: prefer high-performance backends (descending power)
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].EstimatedPowerWs > candidates[j].EstimatedPowerWs
		})
		logging.Logger.Sugar().Debugf("High complexity (%.2f), prioritizing performance backends", complexity)
	} else {
		// Low/medium complexity: prefer low-power backends (ascending power)
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].EstimatedPowerWs < candidates[j].EstimatedPowerWs
		})
		logging.Logger.Sugar().Debugf("Low complexity (%.2f), prioritizing efficiency backends", complexity)
	}

	// Find first backend within budget
	for _, candidate := range candidates {
		if candidate.FitsInBudget {
			logging.Logger.Sugar().Infow("Backend selected",
				"backend", candidate.Name,
				"estimated_power_ws", candidate.EstimatedPowerWs,
				"available_power_w", availablePower,
				"estimated_latency_ms", candidate.EstimatedLatencyMs,
				"complexity", complexity,
			)

			return candidate.Name, nil
		}
	}

	// Fallback: always allow micro tier (emergency mode)
	fallback := "ollama-micro"
	logging.Logger.Sugar().Warnw("No backend fits power budget, falling back to emergency mode",
		"backend", fallback,
		"available_power_w", availablePower,
	)

	return fallback, nil
}

// SelectBackendWithDetails returns both the backend name and detailed selection info
func (bc *BudgetCalculator) SelectBackendWithDetails(
	availablePower float64,
	complexity float64,
	promptTokens, maxTokens int,
) (BackendSelection, error) {
	backendName, err := bc.SelectBackendByPower(availablePower, complexity, promptTokens, maxTokens)
	if err != nil {
		return BackendSelection{}, err
	}

	profile, err := bc.profileRegistry.GetProfile(backendName)
	if err != nil {
		return BackendSelection{}, err
	}

	estimatedPower := profile.EstimatePowerConsumption(promptTokens, maxTokens)
	estimatedLatency := profile.EstimateLatencyMs(promptTokens, maxTokens)

	return BackendSelection{
		BackendName:        backendName,
		Profile:            profile,
		AvailablePowerW:    availablePower,
		EstimatedPowerWs:   estimatedPower,
		EstimatedLatencyMs: estimatedLatency,
		ComplexityScore:    complexity,
		SelectionReason:    determineSelectionReason(availablePower, complexity, profile),
	}, nil
}

// BackendSelection contains detailed information about backend selection
type BackendSelection struct {
	BackendName        string
	Profile            PowerProfile
	AvailablePowerW    float64
	EstimatedPowerWs   float64
	EstimatedLatencyMs int64
	ComplexityScore    float64
	SelectionReason    string
}

func determineSelectionReason(availablePower, complexity float64, profile PowerProfile) string {
	estimatedPower := profile.EstimatePowerConsumption(100, 512) // Rough estimate

	switch {
	case availablePower < 20:
		return "energy_constrained"
	case complexity > 0.7:
		return "high_complexity"
	case estimatedPower > availablePower:
		return "power_budget_exceeded"
	default:
		return "optimal"
	}
}

// FormatPowerBudget returns a human-readable power budget summary
func (bc *BudgetCalculator) FormatPowerBudget(selection BackendSelection) string {
	return fmt.Sprintf("Backend: %s | Power: %.2fWs / %.2fW budget | Latency: %.2fs | Complexity: %.2f | Reason: %s",
		selection.BackendName,
		selection.EstimatedPowerWs,
		selection.AvailablePowerW,
		float64(selection.EstimatedLatencyMs)/1000.0,
		selection.ComplexityScore,
		selection.SelectionReason,
	)
}
