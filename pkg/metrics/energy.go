// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package metrics

import "github.com/prometheus/client_golang/prometheus"

// Energy-Aware Orchestration Metrics
// Research basis: EcoServe (2025), DynamoLLM (2025), Green-LLM (2024)
var (
	// PowerConsumptionWatts tracks estimated power consumption per backend
	PowerConsumptionWatts = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "fluxibri_backend_power_watts",
			Help: "Estimated power consumption (Watt-seconds) per backend",
		},
		[]string{"backend", "hardware"}, // e.g., backend="llmd-vllm-gpu", hardware="gpu"
	)

	// EnergyModeRequests counts requests per energy mode
	EnergyModeRequests = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_energy_mode_requests_total",
			Help: "Total requests per energy mode (eco/balanced/performance)",
		},
		[]string{"mode"}, // eco, balanced, performance, auto
	)

	// BackendSelectionReasons tracks why a backend was selected
	BackendSelectionReasons = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_backend_selection_total",
			Help: "Backend selection count by reason (energy_constrained/high_complexity/optimal)",
		},
		[]string{"backend", "reason"},
	)

	// SolarGenerationWatts tracks current solar generation
	SolarGenerationWatts = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "fluxibri_solar_generation_watts",
			Help: "Current solar generation in Watts",
		},
	)

	// BatteryPercent tracks battery charge level
	BatteryPercent = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "fluxibri_battery_percent",
			Help: "Current battery charge percentage (0-100)",
		},
	)

	// ElectricityPriceEurKwh tracks electricity price
	ElectricityPriceEurKwh = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "fluxibri_electricity_price_eur_kwh",
			Help: "Current electricity price in EUR/kWh",
		},
	)

	// CarbonIntensityGCO2KWh tracks grid carbon intensity (Future enhancement)
	CarbonIntensityGCO2KWh = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "fluxibri_carbon_intensity_gco2_kwh",
			Help: "Current grid carbon intensity in gCO2/kWh",
		},
	)

	// EnergyBudgetAdjustments counts max_tokens adjustments
	EnergyBudgetAdjustments = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_energy_budget_adjustments_total",
			Help: "Count of max_tokens adjustments due to power budget (Sprout 2024 research)",
		},
		[]string{"direction"}, // increased, decreased, unchanged
	)

	// BackendPowerBudgetExceeded counts when backends exceed power budget
	BackendPowerBudgetExceeded = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_backend_power_budget_exceeded_total",
			Help: "Count of backend selection failures due to insufficient power budget",
		},
		[]string{"backend"},
	)

	// QueryComplexityScore tracks complexity distribution
	QueryComplexityScore = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fluxibri_query_complexity_score",
			Help:    "Distribution of query complexity scores (0.0-1.0)",
			Buckets: []float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1.0},
		},
		[]string{"query_type"}, // simple, medium, complex, very_complex
	)

	// EstimatedLatencyMs tracks predicted latency per backend
	EstimatedLatencyMs = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fluxibri_estimated_latency_ms",
			Help:    "Estimated latency in milliseconds per backend selection",
			Buckets: []float64{50, 100, 200, 500, 1000, 2000, 5000, 10000},
		},
		[]string{"backend"},
	)

	// PowerSavings tracks cumulative power savings vs always-GPU baseline
	PowerSavings = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "fluxibri_power_savings_watt_seconds_total",
			Help: "Cumulative power savings in Watt-seconds compared to always-GPU baseline",
		},
	)

	// CostSavings tracks cumulative cost savings (Euro)
	CostSavings = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "fluxibri_cost_savings_eur_total",
			Help: "Cumulative cost savings in EUR compared to always-GPU baseline",
		},
	)
)

func init() {
	// Register energy metrics with Prometheus
	prometheus.MustRegister(
		PowerConsumptionWatts,
		EnergyModeRequests,
		BackendSelectionReasons,
		SolarGenerationWatts,
		BatteryPercent,
		ElectricityPriceEurKwh,
		CarbonIntensityGCO2KWh,
		EnergyBudgetAdjustments,
		BackendPowerBudgetExceeded,
		QueryComplexityScore,
		EstimatedLatencyMs,
		PowerSavings,
		CostSavings,
	)
}
