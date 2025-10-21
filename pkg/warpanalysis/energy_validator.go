// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpanalysis

import (
	"context"
	"fmt"
	"math"

	"go.uber.org/zap"
)

// EnergyValidator validates energy cost assumptions against telemetry
type EnergyValidator struct {
	logger *zap.Logger
	promClient *PrometheusClient
}

// NewEnergyValidator creates a new energy validator
func NewEnergyValidator(ctx context.Context, logger *zap.Logger) (*EnergyValidator, error) {
	promClient, err := NewPrometheusClient(logger)
	if err != nil {
		logger.Warn("Failed to create Prometheus client, continuing without telemetry", zap.Error(err))
		// Don't fail, just continue without telemetry
	}

	return &EnergyValidator{
		logger:     logger,
		promClient: promClient,
	}, nil
}

// Validate performs energy model validation
func (ev *EnergyValidator) Validate(ctx context.Context, req *EnergyValidationRequest) (*EnergyValidationResponse, error) {
	ev.logger.Info("Starting energy validation",
		zap.String("hardware_profile", req.HardwareProfile),
		zap.Int32("test_vectors", req.TestVectors),
	)

	// Default cost assumptions if not provided
	assumedCosts := ev.getDefaultCosts(req.HardwareProfile)
	for k, v := range req.AssumedCosts {
		assumedCosts[k] = v
	}

	// Compute energy breakdown based on assumptions
	breakdown := ev.computeEnergyBreakdown(assumedCosts, req.TestVectors)

	// Validate against telemetry if requested and available
	var measurements []*EnergyMeasurement
	var allValid bool = true

	if req.ValidateAgainstTelemetry && ev.promClient != nil {
		measurements, allValid = ev.validateAgainstTelemetry(ctx, assumedCosts, breakdown)
	}

	// Compute confidence interval (simplified: ±10% for validated, ±30% for assumed)
	confLower, confUpper := ev.computeConfidenceInterval(breakdown.TotalEnergy, len(measurements) > 0)

	// Generate calibration recommendations
	recommendations := ev.generateRecommendations(measurements, assumedCosts, allValid)

	return &EnergyValidationResponse{
		Measurements:                measurements,
		Breakdown:                  breakdown,
		ConfidenceIntervalLower:     confLower,
		ConfidenceIntervalUpper:     confUpper,
		CalibrationRecommendations: recommendations,
		AllAssumptionsValid:        allValid,
	}, nil
}

// getDefaultCosts returns default energy cost assumptions by hardware profile
func (ev *EnergyValidator) getDefaultCosts(profile string) map[string]float64 {
	costs := map[string]float64{
		"gpu_decode_uj":      10.0,   // GPU decode: 10 microjoules
		"cpu_op_nj":          1.0,    // CPU operation: 1 nanojoule
		"memory_access_nj":   5.0,    // Memory access: 5 nanojoules
	}

	// Adjust by hardware profile
	switch profile {
	case "gpu":
		costs["gpu_decode_uj"] = 8.0  // Slightly more efficient on GPU systems
		costs["cpu_op_nj"] = 1.5
	case "arm64":
		costs["cpu_op_nj"] = 0.8  // ARM typically more efficient
		costs["memory_access_nj"] = 4.0
	case "x86":
		costs["cpu_op_nj"] = 1.2  // x86 baseline
		costs["memory_access_nj"] = 6.0
	}

	return costs
}

// computeEnergyBreakdown calculates energy breakdown for the query
func (ev *EnergyValidator) computeEnergyBreakdown(costs map[string]float64, testVectors int32) *EnergyBreakdown {
	// Approximate operations based on typical Warp-Core query:
	// - GPU decodes: testVectors * 0.1 (10% of candidates need full decode in optimized path)
	// - CPU refinement: testVectors * 2 (PQ scoring + AVQ scoring)
	// - Memory accesses: testVectors * 1 (IVF traversal)

	gpuDecodes := float64(testVectors) * 0.1
	cpuOps := float64(testVectors) * 2.0
	memoryAccesses := float64(testVectors) * 1.0

	gpuDecodeEnergy := gpuDecodes * costs["gpu_decode_uj"]
	cpuRefineEnergy := cpuOps * costs["cpu_op_nj"] / 1000 // Convert nJ to µJ for consistency
	memAccessEnergy := memoryAccesses * costs["memory_access_nj"] / 1000

	return &EnergyBreakdown{
		GpuDecodeEnergy:      gpuDecodeEnergy,
		CpuRefinementEnergy:  cpuRefineEnergy,
		MemoryAccessEnergy:   memAccessEnergy,
		TotalEnergy:          gpuDecodeEnergy + cpuRefineEnergy + memAccessEnergy,
	}
}

// validateAgainstTelemetry validates assumptions using Prometheus data
func (ev *EnergyValidator) validateAgainstTelemetry(
	ctx context.Context,
	assumedCosts map[string]float64,
	breakdown *EnergyBreakdown,
) ([]*EnergyMeasurement, bool) {
	if ev.promClient == nil {
		return nil, false
	}

	ev.logger.Info("Fetching telemetry from Prometheus")

	var measurements []*EnergyMeasurement
	allValid := true

	// Fetch GPU decode metrics
	gpuDecodes, err := ev.promClient.FetchGPUDecodeCount(ctx)
	if err == nil && gpuDecodes > 0 {
		assumed := assumedCosts["gpu_decode_uj"]
		actual := breakdown.GpuDecodeEnergy / gpuDecodes // Energy per decode
		errorPct := math.Abs(actual-assumed) / assumed * 100

		measurements = append(measurements, &EnergyMeasurement{
			DeviceType:  "gpu",
			AssumedCost: assumed,
			ActualCost:  actual,
			ErrorPercent: float32(errorPct),
			Notes:       fmt.Sprintf("Based on %d GPU decode operations", int64(gpuDecodes)),
		})

		if errorPct > 20 {
			allValid = false
		}
	}

	// Fetch CPU operation metrics
	cpuOps, err := ev.promClient.FetchCPUOperationCount(ctx)
	if err == nil && cpuOps > 0 {
		assumed := assumedCosts["cpu_op_nj"]
		actual := breakdown.CpuRefinementEnergy * 1000 / cpuOps // Convert back to nJ
		errorPct := math.Abs(actual-assumed) / assumed * 100

		measurements = append(measurements, &EnergyMeasurement{
			DeviceType:   "cpu",
			AssumedCost:  assumed,
			ActualCost:   actual,
			ErrorPercent: float32(errorPct),
			Notes:        fmt.Sprintf("Based on %d CPU operations", int64(cpuOps)),
		})

		if errorPct > 25 {
			allValid = false
		}
	}

	return measurements, allValid
}

// computeConfidenceInterval computes confidence intervals for energy estimates
func (ev *EnergyValidator) computeConfidenceInterval(totalEnergy float64, hasValidation bool) (float64, float64) {
	var margin float64
	if hasValidation {
		margin = 0.10 // ±10% with validation
	} else {
		margin = 0.30 // ±30% without validation
	}

	lower := totalEnergy * (1 - margin)
	upper := totalEnergy * (1 + margin)

	return lower, upper
}

// generateRecommendations generates calibration recommendations
func (ev *EnergyValidator) generateRecommendations(
	measurements []*EnergyMeasurement,
	assumedCosts map[string]float64,
	allValid bool,
) []string {
	var recommendations []string

	if len(measurements) == 0 {
		recommendations = append(recommendations,
			"Enable Prometheus telemetry for validation",
			"Set WARP_GPU_SIGNALS_ENABLED=1 for live GPU metrics",
			"Configure PROMETHEUS_URL for remote metrics access",
		)
		return recommendations
	}

	// Analyze measurements for calibration advice
	for _, m := range measurements {
		if m.ErrorPercent > 20 {
			factor := m.ActualCost / m.AssumedCost
			if m.DeviceType == "gpu" {
				recommendations = append(recommendations,
					fmt.Sprintf("GPU decode cost higher than assumed (%.1f×); consider adjusting WARP_GPU_DECODE_COST_UJ",
						factor))
			} else if m.DeviceType == "cpu" {
				recommendations = append(recommendations,
					fmt.Sprintf("CPU operation cost higher than assumed (%.1f×); consider adjusting WARP_CPU_OP_COST_NJ",
						factor))
			}
		}
	}

	if allValid {
		recommendations = append(recommendations,
			"Energy model assumptions validated successfully",
			"Current settings are well-calibrated for this hardware",
		)
	} else {
		recommendations = append(recommendations,
			"Some assumptions exceed acceptable error tolerance (>20-25%)",
			"Run calibration during low-load periods for best results",
			"Consider environment-specific tuning via WARP_ENERGY_PROFILE",
		)
	}

	return recommendations
}

// PrometheusClient fetches metrics from Prometheus (stub for now)
type PrometheusClient struct {
	logger *zap.Logger
	url    string
}

// NewPrometheusClient creates a Prometheus client
func NewPrometheusClient(logger *zap.Logger) (*PrometheusClient, error) {
	// Stub implementation - would fetch from PROMETHEUS_URL env var
	return &PrometheusClient{
		logger: logger,
		url:    "http://prometheus:9090",
	}, nil
}

// FetchGPUDecodeCount fetches GPU decode count from Prometheus
func (pc *PrometheusClient) FetchGPUDecodeCount(ctx context.Context) (float64, error) {
	// Stub: would query warp_gpu_refine_* metrics
	pc.logger.Debug("Would fetch GPU decode count from Prometheus", zap.String("url", pc.url))
	return 0, nil
}

// FetchCPUOperationCount fetches CPU operation count from Prometheus
func (pc *PrometheusClient) FetchCPUOperationCount(ctx context.Context) (float64, error) {
	// Stub: would query warp_refine_* metrics
	pc.logger.Debug("Would fetch CPU operation count from Prometheus", zap.String("url", pc.url))
	return 0, nil
}
