// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"fmt"
	"math"
	"sort"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
)

// BudgetCalculator computes available power budget based on energy signals
type BudgetCalculator struct {
	profileRegistry *PowerProfileRegistry

	// Solar & Battery config
	SolarUsableRatio     float64
	BatteryMinLevel      float64
	BatteryDischargeRate float64

	// Thresholds
	BatteryLowThreshold    float64
	BatteryMediumThreshold float64
	BatteryHighThreshold   float64

	// Power Limits
	BatteryCriticalPower float64
	BatteryLowPower      float64
	BatteryMediumPower   float64

	// Grid Price bands
	PriceBand1 float64
	PriceBand2 float64
	PriceBand3 float64

	GridCap1 float64
	GridCap2 float64
	GridCap3 float64

	GridCheapThreshold float64
	GridCheapPower     float64

	// Mode caps
	EcoCap         float64
	PerformanceMin float64
	PerformanceMax float64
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

		SolarUsableRatio:     viper.GetFloat64("ENG_SOLAR_RATIO") / 100.0,
		BatteryMinLevel:      viper.GetFloat64("ENG_BATTERY_MIN"),
		BatteryDischargeRate: viper.GetFloat64("ENG_BATTERY_DISCHARGE_RATE"),

		BatteryLowThreshold:    viper.GetFloat64("ENG_BATTERY_LOW"),
		BatteryMediumThreshold: viper.GetFloat64("ENG_BATTERY_MED"),
		BatteryHighThreshold:   viper.GetFloat64("ENG_BATTERY_HIGH"),

		BatteryCriticalPower: viper.GetFloat64("ENG_BATTERY_CRIT_W"),
		BatteryLowPower:      viper.GetFloat64("ENG_BATTERY_LOW_W"),
		BatteryMediumPower:   viper.GetFloat64("ENG_BATTERY_MED_W"),

		PriceBand1: viper.GetFloat64("ENG_PRICE_BAND_1"),
		PriceBand2: viper.GetFloat64("ENG_PRICE_BAND_2"),
		PriceBand3: viper.GetFloat64("ENG_PRICE_BAND_3"),

		GridCap1: viper.GetFloat64("ENG_PRICE_CAP_1"),
		GridCap2: viper.GetFloat64("ENG_PRICE_CAP_2"),
		GridCap3: viper.GetFloat64("ENG_PRICE_CAP_3"),

		GridCheapThreshold: viper.GetFloat64("ENG_PRICE_CHEAP"),
		GridCheapPower:     viper.GetFloat64("ENG_PRICE_CHEAP_W"),

		EcoCap:         viper.GetFloat64("ENG_MODE_ECO_W"),
		PerformanceMin: viper.GetFloat64("ENG_MODE_PERF_MIN_W"),
		PerformanceMax: viper.GetFloat64("ENG_MODE_PERF_MAX_W"),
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

	// Record cluster overhead from Kepler
	if signals.ClusterPowerWatts > 0 {
		logging.Logger.Sugar().Infof("Current cluster power drain: %.2fW", signals.ClusterPowerWatts)
	}

	var availablePower float64

	// 1. Solar generation (use up to 80% for inference, reserve 20% for household)
	if solar > 0 {
		availablePower = solar * 0.8
		logging.Logger.Sugar().Debugf("Solar contribution: %.2fW (80%% of %.2fW generation)",
			availablePower, solar)
	}

	// 2. Battery contribution (two sources):
	//  - batteryAvail (if the inverter provides available energy in mWh)
	//  - BatteryDischargeRate (configurable discharge capability)
	// Battery percent fallback (some tests set BatteryLevel not BatteryPercent)
	if batteryPct == 0 && signals.BatteryLevel > 0 {
		batteryPct = signals.BatteryLevel
	}

	batteryContribution := 0.0
	if batteryAvail > 0 {
		// batteryAvail is in Wh (Watt-hours).
		// Conservative: use max 10% of available capacity as sustained power in Watts
		// e.g. 10kWh (10,000Wh) -> 1,000W sustained contribution
		batteryContribution = batteryAvail * 0.1
		logging.Logger.Sugar().Debugf("Battery contribution (from Wh): %.2fW (10%% of %.2fWh available)",
			batteryContribution, batteryAvail)
	}

	// If a discharge rate is configured, allow a sustained contribution scaled by battery percent
	if bc.BatteryDischargeRate > 0 && batteryPct > 0 {
		dc := bc.BatteryDischargeRate * (batteryPct / 100.0)
		if dc > batteryContribution {
			batteryContribution = dc
		}
		logging.Logger.Sugar().Debugf("Battery contribution (from discharge rate): %.2fW (pct %.1f%%)", dc, batteryPct)
	}

	// Compute solar contribution
	solarContribution := solar * bc.SolarUsableRatio

	// 3. Battery level constraints (protect battery health)
	if batteryPct > 0 {
		switch {
		case batteryPct < bc.BatteryLowThreshold:
			// Critical: force emergency mode
			batteryContribution = math.Min(batteryContribution, bc.BatteryCriticalPower)
			logging.Logger.Sugar().Warnf("Battery critical (%.1f%%), limiting battery contribution to %.2fW", batteryPct, bc.BatteryCriticalPower)

		case batteryPct < bc.BatteryMediumThreshold:
			// Low: restrict battery use
			batteryContribution = math.Min(batteryContribution, bc.BatteryLowPower)
			logging.Logger.Sugar().Infof("Battery low (%.1f%%), limiting battery contribution to %.2fW", batteryPct, bc.BatteryLowPower)

		case batteryPct < bc.BatteryHighThreshold:
			// Medium/Good: balanced battery use
			batteryContribution = math.Min(batteryContribution, bc.BatteryMediumPower)
			logging.Logger.Sugar().Debugf("Battery medium (%.1f%%), limiting battery contribution to %.2fW", batteryPct, bc.BatteryMediumPower)
		}
	}

	// 4. Electricity price constraints (€/kWh)
	// Use either ElectricityPrice or fallback to GridPrice (some sources use different fields)
	if price == 0 && signals.GridPrice > 0 {
		price = signals.GridPrice
	}

	if price > 0 {
		// Determine an allowed grid-backed contribution based on price bands
		gridCap := 0.0
		assigned := false
		switch {
		case price > bc.PriceBand3:
			gridCap = bc.GridCap3
			assigned = true
		case price > bc.PriceBand2:
			gridCap = bc.GridCap2
			assigned = true
		case price > bc.PriceBand1:
			gridCap = bc.GridCap1
			assigned = true
		case price < bc.GridCheapThreshold && bc.GridCheapThreshold > 0:
			// Cheap grid: allow large grid-backed workloads
			gridCap = bc.GridCheapPower
			assigned = true
		}

		if assigned {
			// If grid is cheap (very large cap), allow grid-backed workloads up to gridCap in addition to battery
			if gridCap > 1000 {
				availablePower = batteryContribution + gridCap
				logging.Logger.Sugar().Infof("Cheap grid: allowing total battery+grid up to %.2fW", gridCap)
			} else {
				// Exception: if battery is healthy and solar is low, prioritize battery (battery_priority)
				if batteryPct > 50 && solarContribution < 500 {
					availablePower = batteryContribution + solarContribution
					logging.Logger.Sugar().Infof("Battery priority: allowing battery-backed workload %.2fW (battery_pct=%.1f%%)", batteryContribution, batteryPct)
				} else {
					// Otherwise cap TOTAL (solar + battery) to gridCap (price-constrained)
					total := solarContribution + batteryContribution
					availablePower = math.Min(total, gridCap)
					if total > gridCap {
						logging.Logger.Sugar().Infof("Capping total available power to %.2fW due to price %.3f €/kWh", gridCap, price)
					}
				}
			}
		} else {
			// Price provided but no bands match (unlikely) — default to solar + battery
			availablePower = solarContribution + batteryContribution
		}
	} else {
		// No price signal — allow solar + battery
		availablePower = solarContribution + batteryContribution
	}

	// Night/grid fallback: ensure minimal workload when no solar and battery low
	if solarContribution == 0 && batteryPct >= 20 && price > 0.30 {
		if availablePower < 200 {
			availablePower = 200
			logging.Logger.Sugar().Infof("Night/grid fallback: setting minimum available power to 200W")
		}
	}

	// 5. User override mode
	switch mode {
	case "eco":
		// Force eco mode regardless of energy availability
		availablePower = math.Min(availablePower, bc.EcoCap)
		logging.Logger.Sugar().Infof("User override: eco mode, limiting to %.2fW", bc.EcoCap)

	case "performance":
		// User requests high performance, allow more power but cap to safe upper bound
		availablePower = math.Max(availablePower, bc.PerformanceMin)
		// Cap performance to avoid runaway budgets
		availablePower = math.Min(availablePower, bc.PerformanceMax)
		logging.Logger.Sugar().Infof("User override: performance mode, clamped to %.0f-%.0fW range, final %.2fW",
			bc.PerformanceMin, bc.PerformanceMax, availablePower)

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
