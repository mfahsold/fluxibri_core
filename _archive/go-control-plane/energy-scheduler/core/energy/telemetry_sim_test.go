package energy

import (
	"context"
	"math"
	"math/rand"
	"testing"
	"time"
)

// TestEnergySignalSimulator validates the energy scheduler's response to
// simulated solar/battery/grid signals. This is a critical acceptance test
// for PRD requirement 4.4 (Energy & Sustainability).
func TestEnergySignalSimulator(t *testing.T) {
	tests := []struct {
		name           string
		scenario       string
		solarW         float64
		batteryPct     float64
		gridPriceEUR   float64
		expectedMode   string
		expectedBudget float64 // Minimum expected power budget (W)
	}{
		{
			name:           "high_solar_midday",
			scenario:       "Sunny day at noon, high solar generation",
			solarW:         5000.0, // 5kW solar
			batteryPct:     90.0,   // Full battery
			gridPriceEUR:   0.25,   // Standard price
			expectedMode:   "solar_priority",
			expectedBudget: 3500.0, // 80% of 5kW - household reserve
		},
		{
			name:           "low_solar_evening",
			scenario:       "Evening, solar dropping, battery still good",
			solarW:         200.0, // 200W residual
			batteryPct:     70.0,  // Good battery
			gridPriceEUR:   0.35,  // Peak price
			expectedMode:   "battery_priority",
			expectedBudget: 800.0, // Conservative battery discharge
		},
		{
			name:           "night_grid_only",
			scenario:       "Night, no solar, low battery, grid fallback",
			solarW:         0.0,  // No solar
			batteryPct:     25.0, // Low battery
			gridPriceEUR:   0.40, // High grid price
			expectedMode:   "eco",
			expectedBudget: 200.0, // Minimal workload
		},
		{
			name:           "battery_critical",
			scenario:       "Battery critical, force shutdown non-essential",
			solarW:         0.0,  // No solar
			batteryPct:     10.0, // Critical
			gridPriceEUR:   0.50, // Very expensive
			expectedMode:   "emergency",
			expectedBudget: 0.0, // Scale to zero
		},
		{
			name:           "cheap_grid_overnight",
			scenario:       "Cheap overnight tariff, run batch jobs",
			solarW:         0.0,  // No solar (night)
			batteryPct:     40.0, // Reserve battery
			gridPriceEUR:   0.10, // Cheap night tariff (Awattar/Tibber)
			expectedMode:   "grid_cheap",
			expectedBudget: 2000.0, // Run batch workloads
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Initialize BudgetCalculator with test thresholds
			bc := &BudgetCalculator{
				SolarUsableRatio:       0.8,  // 80% for AI, 20% household
				BatteryMinLevel:        0.20, // 20% reserve
				BatteryDischargeRate:   2000,
				BatteryLowThreshold:    20,
				BatteryMediumThreshold: 40,
				BatteryHighThreshold:   80,
				BatteryCriticalPower:   10,
				BatteryLowPower:        200,
				BatteryMediumPower:     800,
				PriceBand1:             0.30,
				PriceBand2:             0.40,
				PriceBand3:             0.50,
				GridCap1:               500,
				GridCap2:               200,
				GridCap3:               50,
				GridCheapThreshold:     0.15,
				GridCheapPower:         3000,
				EcoCap:                 20,
				PerformanceMin:         200,
				PerformanceMax:         3000,
			}

			// Simulate energy status
			status := &EnergyStatus{
				SolarGeneration: tt.solarW,
				BatteryLevel:    tt.batteryPct,
				GridPrice:       tt.gridPriceEUR,
				Timestamp:       time.Now(),
			}

			// Calculate available power budget
			availablePower := bc.CalculateAvailablePower(status)

			// Validate budget meets minimum expectation
			if availablePower < tt.expectedBudget {
				t.Errorf("Scenario '%s': expected budget >= %.0fW, got %.0fW",
					tt.scenario, tt.expectedBudget, availablePower)
			}

			// Validate mode classification (inferred from budget + signals)
			detectedMode := classifyEnergyMode(status, availablePower)
			if detectedMode != tt.expectedMode {
				t.Errorf("Scenario '%s': expected mode '%s', got '%s'",
					tt.scenario, tt.expectedMode, detectedMode)
			}

			t.Logf("✅ Scenario '%s': mode=%s, budget=%.0fW (expected >= %.0fW)",
				tt.scenario, detectedMode, availablePower, tt.expectedBudget)
		})
	}
}

// classifyEnergyMode infers the energy mode from signals and budget.
// This mimics the scheduler's decision logic.
func classifyEnergyMode(status *EnergyStatus, budget float64) string {
	if status.BatteryLevel < 15.0 {
		return "emergency"
	}
	if status.SolarGeneration > 3000.0 && budget > 2000.0 {
		return "solar_priority"
	}
	if status.BatteryLevel > 50.0 && budget > 500.0 && status.SolarGeneration < 500.0 {
		return "battery_priority"
	}
	if status.GridPrice < 0.15 && budget > 1500.0 {
		return "grid_cheap"
	}
	if budget < 500.0 {
		return "eco"
	}
	return "balanced"
}

// TestEnergySignalRealisticTimeSeries simulates a full day of energy signals
// (solar curve, battery discharge/charge, grid price fluctuations).
func TestEnergySignalRealisticTimeSeries(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping time-series simulation in short mode")
	}

	bc := &BudgetCalculator{
		SolarUsableRatio:       0.8,
		BatteryMinLevel:        0.20,
		BatteryDischargeRate:   2000,
		BatteryLowThreshold:    20,
		BatteryMediumThreshold: 40,
		BatteryHighThreshold:   80,
		BatteryCriticalPower:   10,
		BatteryLowPower:        200,
		BatteryMediumPower:     800,
		PriceBand1:             0.30,
		PriceBand2:             0.40,
		PriceBand3:             0.50,
		GridCap1:               500,
		GridCap2:               200,
		GridCap3:               50,
		GridCheapThreshold:     0.15,
		GridCheapPower:         3000,
		EcoCap:                 20,
		PerformanceMin:         200,
		PerformanceMax:         3000,
	}

	// Simulate 24 hours in 1-hour steps
	var totalEnergyUsedWh float64
	var solarEnergyWh float64
	var gridEnergyWh float64

	for hour := 0; hour < 24; hour++ {
		// Solar generation (bell curve, peak at noon)
		solarW := solarCurve(hour)

		// Battery level (starts at 90%, discharges overnight, charges during day)
		batteryPct := batteryLevel(hour, solarW)

		// Grid price (cheap overnight, expensive evening peak)
		gridPriceEUR := gridPrice(hour)

		status := &EnergyStatus{
			SolarGeneration: solarW,
			BatteryLevel:    batteryPct,
			GridPrice:       gridPriceEUR,
			Timestamp:       time.Now().Add(time.Duration(hour) * time.Hour),
		}

		budget := bc.CalculateAvailablePower(status)
		mode := classifyEnergyMode(status, budget)

		// Simulate 1 hour of AI workload at 80% of budget
		energyUsedWh := budget * 0.8 // Wh for 1 hour

		// Track energy sources
		if solarW > 0 {
			solarEnergyWh += min(energyUsedWh, solarW*0.8)
		} else {
			gridEnergyWh += energyUsedWh
		}

		totalEnergyUsedWh += energyUsedWh

		t.Logf("Hour %02d: solar=%.0fW, battery=%.0f%%, price=%.2f€/kWh, mode=%s, budget=%.0fW, used=%.0fWh",
			hour, solarW, batteryPct, gridPriceEUR, mode, budget, energyUsedWh)
	}

	// Calculate solar self-consumption percentage
	solarPct := (solarEnergyWh / totalEnergyUsedWh) * 100

	t.Logf("\n📊 24-Hour Summary:")
	t.Logf("Total Energy: %.0f Wh", totalEnergyUsedWh)
	t.Logf("Solar Energy: %.0f Wh (%.1f%%)", solarEnergyWh, solarPct)
	t.Logf("Grid Energy: %.0f Wh (%.1f%%)", gridEnergyWh, 100-solarPct)

	// PRD Target: > 50% solar self-consumption for batch jobs
	if solarPct < 50.0 {
		t.Errorf("❌ Solar self-consumption %.1f%% below PRD target of 50%%", solarPct)
	} else {
		t.Logf("✅ Solar self-consumption %.1f%% meets PRD target", solarPct)
	}
}

// solarCurve simulates a typical solar generation curve (bell curve, peak at noon).
func solarCurve(hour int) float64 {
	if hour < 6 || hour > 20 {
		return 0.0 // No solar at night
	}
	// Bell curve: peak at hour 13 (1 PM)
	peakHour := 13.0
	sigma := 3.0
	peak := 6000.0 // 6kW peak
	return peak * gaussianBell(float64(hour), peakHour, sigma)
}

// batteryLevel simulates battery charge/discharge based on solar availability.
func batteryLevel(hour int, solarW float64) float64 {
	// Start at 90%, discharge overnight, charge during solar hours
	baseLevel := 90.0
	if hour >= 0 && hour < 6 {
		// Overnight discharge (6 hours * 1kW = 6kWh, ~60% of 10kWh battery)
		return baseLevel - float64(hour)*10.0
	}
	if solarW > 2000.0 {
		// Charging during high solar
		return min(95.0, baseLevel+float64(hour-6)*5.0)
	}
	return baseLevel - float64(hour-6)*2.0 // Slow discharge
}

// gridPrice simulates dynamic tariffs (cheap overnight, expensive evening).
func gridPrice(hour int) float64 {
	if hour >= 1 && hour <= 5 {
		return 0.10 + rand.Float64()*0.03 // Cheap night (10-13 ct/kWh)
	}
	if hour >= 18 && hour <= 21 {
		return 0.35 + rand.Float64()*0.10 // Evening peak (35-45 ct/kWh)
	}
	return 0.25 + rand.Float64()*0.05 // Standard (25-30 ct/kWh)
}

// gaussianBell computes a Gaussian bell curve value.
func gaussianBell(x, mu, sigma float64) float64 {
	return math.Exp(-0.5 * math.Pow((x-mu)/sigma, 2))
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// BenchmarkEnergySignalProcessing benchmarks the scheduler's ability to
// process high-frequency energy signals (1kHz telemetry from Kepler).
func BenchmarkEnergySignalProcessing(b *testing.B) {
	bc := &BudgetCalculator{
		SolarUsableRatio:     0.8,
		BatteryMinLevel:      0.20,
		BatteryDischargeRate: 1200,
	}

	status := &EnergyStatus{
		SolarGeneration: 4000.0,
		BatteryLevel:    75.0,
		GridPrice:       0.25,
		Timestamp:       time.Now(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = bc.CalculateAvailablePower(status)
	}
}

// TestEnergySignalIntegration validates end-to-end telemetry → scheduler flow.
func TestEnergySignalIntegration(t *testing.T) {
	// Create telemetry manager
	telemetry := NewTelemetry(100 * time.Millisecond)

	// Register mock solar source
	solarSource := &MockSolarSource{generation: 3500.0}
	telemetry.RegisterSource(solarSource)

	// Register mock battery source
	batterySource := &MockBatterySource{level: 80.0}
	telemetry.RegisterSource(batterySource)

	// Start telemetry
	if err := telemetry.Start(); err != nil {
		t.Fatalf("Failed to start telemetry: %v", err)
	}
	defer telemetry.Stop()

	// Wait for at least 3 updates
	time.Sleep(350 * time.Millisecond)

	// Get latest status
	status := telemetry.GetLatestStatus()

	// Validate signals propagated
	if status.SolarGeneration != 3500.0 {
		t.Errorf("Expected solar=3500W, got %.0fW", status.SolarGeneration)
	}
	if status.BatteryLevel != 80.0 {
		t.Errorf("Expected battery=80%%, got %.0f%%", status.BatteryLevel)
	}

	t.Logf("✅ Telemetry integration test passed: solar=%.0fW, battery=%.0f%%",
		status.SolarGeneration, status.BatteryLevel)
}

// MockSolarSource simulates a solar generation source.
type MockSolarSource struct {
	generation float64
}

func (s *MockSolarSource) Name() string { return "solar" }
func (s *MockSolarSource) GetSignal(ctx context.Context) (Signal, error) {
	return Signal{
		Source:    "solar",
		Value:     s.generation,
		Unit:      "watts",
		Timestamp: time.Now(),
	}, nil
}

// MockBatterySource simulates a battery level source.
type MockBatterySource struct {
	level float64
}

func (s *MockBatterySource) Name() string { return "battery" }
func (s *MockBatterySource) GetSignal(ctx context.Context) (Signal, error) {
	return Signal{
		Source:    "battery",
		Value:     s.level,
		Unit:      "percentage",
		Timestamp: time.Now(),
	}, nil
}
