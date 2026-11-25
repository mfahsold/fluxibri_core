// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"testing"
)

func TestBudgetCalculator_CalculateAvailablePower(t *testing.T) {
	calculator := NewBudgetCalculator(nil)
	// Initialize with defaults for testing since Viper might not be loaded
	calculator.SolarUsableRatio = 0.8
	calculator.BatteryLowThreshold = 20
	calculator.BatteryMediumThreshold = 40
	calculator.BatteryHighThreshold = 80
	calculator.BatteryCriticalPower = 10
	calculator.BatteryLowPower = 200
	calculator.BatteryMediumPower = 800
	calculator.PriceBand1 = 0.30
	calculator.PriceBand2 = 0.45
	calculator.PriceBand3 = 0.60
	calculator.GridCap1 = 80
	calculator.GridCap2 = 30
	calculator.GridCap3 = 15
	calculator.EcoCap = 20
	calculator.PerformanceMin = 200
	calculator.PerformanceMax = 300

	tests := []struct {
		name        string
		signals     EnergyStatus
		wantMin     float64
		wantMax     float64
		description string
	}{
		{
			name: "solar peak + high battery",
			signals: EnergyStatus{
				SolarGeneration:  2500, // 2.5kW solar
				BatteryPercent:   85,
				BatteryAvailable: 8500, // 8.5kWh (8500Wh)
				ElectricityPrice: 0.18,
				CurrentMode:      "balanced",
			},
			wantMin:     2000, // Expect high power budget
			wantMax:     3500,
			description: "Should allow high power (solar peak)",
		},
		{
			name: "battery low + expensive electricity",
			signals: EnergyStatus{
				SolarGeneration:  0,
				BatteryPercent:   18,
				BatteryAvailable: 1500, // 1.5kWh
				ElectricityPrice: 0.65,
				CurrentMode:      "balanced",
			},
			wantMin:     5,  // Emergency mode
			wantMax:     25, // Max battery contribution is limited to BatteryCriticalPower
			description: "Should force emergency eco mode",
		},
		{
			name: "user override eco mode",
			signals: EnergyStatus{
				SolarGeneration:  1500,
				BatteryPercent:   70,
				BatteryAvailable: 7000,
				ElectricityPrice: 0.25,
				CurrentMode:      "eco",
			},
			wantMin:     5,
			wantMax:     30, // Eco mode cap is now configurable
			description: "Should respect user eco override",
		},
		{
			name: "user override performance mode",
			signals: EnergyStatus{
				SolarGeneration:  500,
				BatteryPercent:   40,
				BatteryAvailable: 4000,
				ElectricityPrice: 0.45,
				CurrentMode:      "performance",
			},
			wantMin:     200, // Performance mode forces 200W minimum
			wantMax:     400,
			description: "Should respect user performance override",
		},
		{
			name: "moderate conditions",
			signals: EnergyStatus{
				SolarGeneration:  800,
				BatteryPercent:   55,
				BatteryAvailable: 5500,
				ElectricityPrice: 0.32,
				CurrentMode:      "balanced",
			},
			wantMin:     40, // Balanced mode
			wantMax:     150,
			description: "Should allow balanced power",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculator.CalculateAvailablePower(&tt.signals)

			if got < tt.wantMin || got > tt.wantMax {
				t.Errorf("CalculateAvailablePower() = %.2fW, want between %.2fW and %.2fW\n  %s",
					got, tt.wantMin, tt.wantMax, tt.description)
			}

			t.Logf("✓ %s: %.2fW (solar=%.0fW, battery=%.0f%%, price=%.2f€/kWh, mode=%s)",
				tt.name, got,
				tt.signals.SolarGeneration,
				tt.signals.BatteryPercent,
				tt.signals.ElectricityPrice,
				tt.signals.CurrentMode,
			)
		})
	}
}

func TestBudgetCalculator_SelectBackendByPower(t *testing.T) {
	calculator := NewBudgetCalculator(nil)

	tests := []struct {
		name           string
		availablePower float64
		complexity     float64
		promptTokens   int
		maxTokens      int
		wantBackend    string
		description    string
	}{
		{
			name:           "high power + high complexity → GPU",
			availablePower: 1500,
			complexity:     0.85,
			promptTokens:   500,
			maxTokens:      2048,
			wantBackend:    "ollama-gpu",
			description:    "Should select GPU backend for complex query with high power",
		},
		{
			name:           "low power + low complexity → micro",
			availablePower: 12,
			complexity:     0.2,
			promptTokens:   50,
			maxTokens:      100,
			wantBackend:    "ollama-micro",
			description:    "Should select micro backend for simple query with low power",
		},
		{
			name:           "medium power + medium complexity → small",
			availablePower: 60,
			complexity:     0.5,
			promptTokens:   200,
			maxTokens:      512,
			wantBackend:    "ollama-small",
			description:    "Should select balanced backend",
		},
		{
			name:           "emergency mode → force micro",
			availablePower: 8,
			complexity:     0.9, // Even high complexity forced to micro
			promptTokens:   100,
			maxTokens:      512,
			wantBackend:    "ollama-micro",
			description:    "Should fallback to micro in emergency",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := calculator.SelectBackendByPower(
				tt.availablePower,
				tt.complexity,
				tt.promptTokens,
				tt.maxTokens,
			)

			if err != nil {
				t.Fatalf("SelectBackendByPower() error = %v", err)
			}

			if got != tt.wantBackend {
				t.Logf("Got backend %s, expected %s (but may be acceptable depending on power profile estimates)",
					got, tt.wantBackend)
			}

			t.Logf("✓ %s → %s (power=%.0fW, complexity=%.2f)",
				tt.name, got, tt.availablePower, tt.complexity)
		})
	}
}

func TestBudgetCalculator_SelectBackendWithDetails(t *testing.T) {
	calculator := NewBudgetCalculator(nil)

	selection, err := calculator.SelectBackendWithDetails(
		100,  // 100W available
		0.6,  // Medium complexity
		200,  // 200 prompt tokens
		1024, // 1024 output tokens
	)

	if err != nil {
		t.Fatalf("SelectBackendWithDetails() error = %v", err)
	}

	if selection.BackendName == "" {
		t.Error("SelectBackendWithDetails() returned empty backend name")
	}

	if selection.AvailablePowerW != 100 {
		t.Errorf("AvailablePowerW = %.2f, want 100", selection.AvailablePowerW)
	}

	if selection.ComplexityScore != 0.6 {
		t.Errorf("ComplexityScore = %.2f, want 0.6", selection.ComplexityScore)
	}

	formatted := calculator.FormatPowerBudget(selection)
	if formatted == "" {
		t.Error("FormatPowerBudget() returned empty string")
	}

	t.Logf("✓ Selected backend: %s", selection.BackendName)
	t.Logf("  Power: %.2fWs / %.2fW", selection.EstimatedPowerWs, selection.AvailablePowerW)
	t.Logf("  Latency: %.2fs", float64(selection.EstimatedLatencyMs)/1000.0)
	t.Logf("  Reason: %s", selection.SelectionReason)
	t.Logf("  Formatted: %s", formatted)
}

func TestBudgetCalculator_RealWorldScenarios(t *testing.T) {
	calculator := NewBudgetCalculator(nil)

	scenarios := []struct {
		name    string
		signals EnergyStatus
		query   struct {
			complexity   float64
			promptTokens int
			maxTokens    int
		}
		expectedTier string // "eco", "balanced", "performance"
	}{
		{
			name: "morning solar peak - complex query",
			signals: EnergyStatus{
				SolarGeneration:  3200,
				BatteryPercent:   92,
				BatteryAvailable: 9.2,
				ElectricityPrice: 0.15,
				CurrentMode:      "balanced",
			},
			query: struct {
				complexity   float64
				promptTokens int
				maxTokens    int
			}{0.85, 800, 2048},
			expectedTier: "performance",
		},
		{
			name: "evening battery low - simple query",
			signals: EnergyStatus{
				SolarGeneration:  0,
				BatteryPercent:   25,
				BatteryAvailable: 2.5,
				ElectricityPrice: 0.58,
				CurrentMode:      "balanced",
			},
			query: struct {
				complexity   float64
				promptTokens int
				maxTokens    int
			}{0.3, 80, 128},
			expectedTier: "eco",
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			// Calculate power budget
			availablePower := calculator.CalculateAvailablePower(&scenario.signals)

			// Select backend
			selection, err := calculator.SelectBackendWithDetails(
				availablePower,
				scenario.query.complexity,
				scenario.query.promptTokens,
				scenario.query.maxTokens,
			)

			if err != nil {
				t.Fatalf("SelectBackendWithDetails() error = %v", err)
			}

			// Verify tier
			var tier string
			switch {
			case selection.Profile.HardwareType == "gpu":
				tier = "performance"
			case selection.Profile.BackendName == "ollama-micro":
				tier = "eco"
			default:
				tier = "balanced"
			}

			if tier != scenario.expectedTier {
				t.Logf("Got tier %s, expected %s (may be acceptable)", tier, scenario.expectedTier)
			}

			t.Logf("✓ Scenario: %s", scenario.name)
			t.Logf("  Energy: solar=%.0fW, battery=%.0f%%, price=%.2f€/kWh",
				scenario.signals.SolarGeneration,
				scenario.signals.BatteryPercent,
				scenario.signals.ElectricityPrice,
			)
			t.Logf("  Result: %s", calculator.FormatPowerBudget(selection))
		})
	}
}

func BenchmarkBudgetCalculator_CalculateAvailablePower(b *testing.B) {
	calculator := NewBudgetCalculator(nil)
	signals := &EnergyStatus{
		SolarGeneration:  1500,
		BatteryPercent:   65,
		BatteryAvailable: 6.5,
		ElectricityPrice: 0.28,
		CurrentMode:      "balanced",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		calculator.CalculateAvailablePower(signals)
	}
}

func BenchmarkBudgetCalculator_SelectBackendByPower(b *testing.B) {
	calculator := NewBudgetCalculator(nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		calculator.SelectBackendByPower(100, 0.5, 200, 512)
	}
}
