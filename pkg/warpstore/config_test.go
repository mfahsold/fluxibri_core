// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"math"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestDefaultConfig(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Load Default Configuration")
	cfg := DefaultConfig()
	logger.Success("Default configuration loaded")
	logger.SectionEnd("Load Default Configuration")

	logger.SectionStart("Validate Default Values")
	testutil.AssertEqual(t, 5, cfg.CandidateMultiplier, "CandidateMultiplier should default to 5")
	testutil.AssertEqual(t, 0.12, cfg.TauFloor, "TauFloor should default to 0.12")
	testutil.AssertEqual(t, 1.5, cfg.TauScale, "TauScale should default to 1.5")
	testutil.AssertEqual(t, 0.3, cfg.TauAlpha, "TauAlpha should default to 0.3")
	testutil.AssertTrue(t, cfg.TauAdaptive, "TauAdaptive should default to true")
	testutil.AssertEqual(t, 10000, cfg.CbCrCacheSize, "CbCrCacheSize should default to 10000")
	testutil.AssertEqual(t, "INFO", cfg.LogLevel, "LogLevel should default to INFO")
	testutil.AssertEqual(t, defaultYIndexMaxError, cfg.YIndexMaxErr, "YIndexMaxErr should match default")
	testutil.AssertEqual(t, defaultYIndexWindow, cfg.YIndexWindow, "YIndexWindow should match default")
	testutil.AssertFalse(t, cfg.PQEnabled, "PQEnabled should default to false")
	testutil.AssertEqual(t, 16, cfg.PQSubspaces, "PQSubspaces should default to 16")
	testutil.AssertEqual(t, 256, cfg.PQCentroids, "PQCentroids should default to 256")
	testutil.AssertFalse(t, cfg.PQUseRotation, "PQUseRotation should default to false")
	testutil.AssertEqual(t, 100000, cfg.PQAutoThreshold, "PQAutoThreshold should default to 100000")
	testutil.AssertEqual(t, "", cfg.QuantizeMode, "QuantizeMode should default to empty (auto)")
	testutil.AssertTrue(t, math.Abs(cfg.ANNRecallTarget-0.95) < 1e-6, "ANNRecallTarget should default to 0.95")
	testutil.AssertEqual(t, 5*time.Second, cfg.GPUSignalTTL, "GPUSignalTTL should default to 5s")
	logger.Success("All default configuration values validated")
	logger.SectionEnd("Validate Default Values")
}

func TestLoadConfig_Defaults(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Reset and Load Configuration")
	resetWarpConfig(t)
	cfg := LoadConfig()
	logger.Success("Configuration loaded with defaults")
	logger.SectionEnd("Reset and Load Configuration")

	logger.SectionStart("Validate Default Configuration Values")
	testutil.AssertEqual(t, 5, cfg.CandidateMultiplier, "CandidateMultiplier should default to 5")
	testutil.AssertEqual(t, "ycbr", cfg.RefinerMode, "RefinerMode should default to ycbr")
	testutil.AssertFalse(t, cfg.ForceCPUDecode, "ForceCPUDecode should default to false")
	testutil.AssertEqual(t, "", cfg.YIndexMode, "YIndexMode should default to empty")
	testutil.AssertEqual(t, defaultYIndexMaxError, cfg.YIndexMaxErr, "YIndexMaxErr should match default")
	testutil.AssertEqual(t, defaultYIndexWindow, cfg.YIndexWindow, "YIndexWindow should match default")
	testutil.AssertEqual(t, 4, cfg.GPUMaxInFlight, "GPUMaxInFlight should default to 4")
	testutil.AssertEqual(t, 1024, cfg.GPUScratchMB, "GPUScratchMB should default to 1024")
	testutil.AssertEqual(t, 0, cfg.GPUScratchPerOpMB, "GPUScratchPerOpMB should default to 0")
	testutil.AssertEqual(t, 0.05, cfg.IVFClusterAlertPct, "IVFClusterAlertPct should default to 0.05")
	testutil.AssertEqual(t, 3, cfg.IVFClusterAlertTop, "IVFClusterAlertTop should default to 3")
	testutil.AssertEqual(t, 0.3, cfg.TauAlpha, "TauAlpha should default to 0.3")
	testutil.AssertTrue(t, cfg.TauAdaptive, "TauAdaptive should default to true")
	testutil.AssertEqual(t, 5*time.Second, cfg.GPUSignalTTL, "GPUSignalTTL should default to 5s")
	testutil.AssertEqual(t, "disabled", cfg.GraphFrontendMode, "GraphFrontendMode should default to disabled")
	testutil.AssertEqual(t, 16, cfg.GraphHNSWM, "GraphHNSWM should default to 16")
	testutil.AssertEqual(t, 200, cfg.GraphHNSWEfConstruction, "GraphHNSWEfConstruction should default to 200")
	testutil.AssertEqual(t, 64, cfg.GraphHNSWEfSearch, "GraphHNSWEfSearch should default to 64")
	testutil.AssertEqual(t, int64(0), cfg.GraphHNSWSeed, "GraphHNSWSeed should default to 0")
	testutil.AssertFalse(t, cfg.PQEnabled, "PQEnabled should default to false")
	testutil.AssertEqual(t, 16, cfg.PQSubspaces, "PQSubspaces should default to 16")
	testutil.AssertEqual(t, 256, cfg.PQCentroids, "PQCentroids should default to 256")
	testutil.AssertFalse(t, cfg.PQUseRotation, "PQUseRotation should default to false")
	testutil.AssertEqual(t, 100000, cfg.PQAutoThreshold, "PQAutoThreshold should default to 100000")
	testutil.AssertEqual(t, "", cfg.QuantizeMode, "QuantizeMode should default to empty (auto)")
	testutil.AssertTrue(t, math.Abs(cfg.ANNRecallTarget-0.95) < 1e-6, "ANNRecallTarget should default to 0.95")
	logger.Success("All default configuration values validated")
	logger.SectionEnd("Validate Default Configuration Values")
}

func TestLoadConfig_EnvOverrides(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Environment Overrides")
	resetWarpConfig(t)
	viper.Set("WARP_CANDIDATE_MULTIPLIER", "10")
	viper.Set("WARP_TAU_FLOOR", "0.20")
	viper.Set("WARP_CBCR_CACHE_SIZE", "50000")
	viper.Set("WARP_LOG_LEVEL", "DEBUG")
	viper.Set("WARP_TAU_ALPHA", "0.45")
	viper.Set("WARP_TAU_ADAPTIVE", "0")
	viper.Set("WARP_MEMVID_CRF", "18")
	viper.Set("WARP_MEMVID_PRESET", "fast")
	viper.Set("WARP_REFINER_MODE", "hybrid")
	viper.Set("ENERGY_MODE", "performance")
	viper.Set("WARP_FORCE_CPU_DECODE", true)
	viper.Set("WARP_GPU_DECODER", "vulkan")
	viper.Set("WARP_Y_INDEX_MODE", "learned")
	viper.Set("WARP_Y_INDEX_MAX_ERROR", "256")
	viper.Set("WARP_Y_INDEX_WINDOW", "1024")
	viper.Set("WARP_GPU_MAX_INFLIGHT", "6")
	viper.Set("WARP_GPU_SCRATCH_MB", "2048")
	viper.Set("WARP_GPU_SCRATCH_PER_OP_MB", "256")
	viper.Set("WARP_IVF_CLUSTER_ALERT_PCT", "0.10")
	viper.Set("WARP_IVF_CLUSTER_ALERT_TOP", "4")
	viper.Set("WARP_GRAPH_FRONTEND", "hnsw")
	viper.Set("WARP_GRAPH_HNSW_M", "12")
	viper.Set("WARP_GRAPH_HNSW_EF_CONSTRUCTION", "128")
	viper.Set("WARP_GRAPH_HNSW_EF_SEARCH", "48")
	viper.Set("WARP_GRAPH_HNSW_SEED", "99")
	viper.Set("WARP_PQ_ENABLED", true)
	viper.Set("WARP_PQ_M", "16")
	viper.Set("WARP_PQ_K", "512")
	viper.Set("WARP_PQ_OPQ", true)
	viper.Set("WARP_ANN_RECALL_TARGET", "0.97")
	viper.Set("WARP_GPU_SIGNAL_TTL", "7s")
	logger.Success("Environment variables set for testing overrides")
	logger.SectionEnd("Setup Environment Overrides")

	logger.SectionStart("Load Configuration with Overrides")
	cfg := LoadConfig()
	logger.Success("Configuration loaded with environment overrides")
	logger.SectionEnd("Load Configuration with Overrides")

	logger.SectionStart("Validate Environment Overrides")
	tests := []struct {
		name     string
		got      interface{}
		expected interface{}
	}{
		{"CandidateMultiplier", cfg.CandidateMultiplier, 10},
		{"TauFloor", cfg.TauFloor, 0.20},
		{"CbCrCacheSize", cfg.CbCrCacheSize, 50000},
		{"LogLevel", cfg.LogLevel, "DEBUG"},
		{"TauAlpha", cfg.TauAlpha, 0.45},
		{"TauAdaptive", cfg.TauAdaptive, false},
		{"MemvidCRF", cfg.MemvidCRF, 18},
		{"MemvidPreset", cfg.MemvidPreset, "fast"},
		{"RefinerMode", cfg.RefinerMode, "hybrid"},
		{"EnergyMode", cfg.Energy.String(), "performance"},
		{"ForceCPUDecode", cfg.ForceCPUDecode, true},
		{"PreferredGPUDecode", cfg.PreferredGPUDecode, "vulkan"},
		{"YIndexMode", cfg.YIndexMode, "learned"},
		{"YIndexMaxErr", cfg.YIndexMaxErr, 256},
		{"YIndexWindow", cfg.YIndexWindow, 1024},
		{"GPUMaxInFlight", cfg.GPUMaxInFlight, 6},
		{"GPUScratchMB", cfg.GPUScratchMB, 2048},
		{"GPUScratchPerOpMB", cfg.GPUScratchPerOpMB, 256},
		{"IVFClusterAlertPct", cfg.IVFClusterAlertPct, 0.10},
		{"IVFClusterAlertTop", cfg.IVFClusterAlertTop, 4},
		{"GraphFrontendMode", cfg.GraphFrontendMode, "hnsw"},
		{"GraphHNSWM", cfg.GraphHNSWM, 12},
		{"GraphHNSWEfConstruction", cfg.GraphHNSWEfConstruction, 128},
		{"GraphHNSWEfSearch", cfg.GraphHNSWEfSearch, 48},
		{"GraphHNSWSeed", cfg.GraphHNSWSeed, int64(99)},
		{"PQEnabled", cfg.PQEnabled, true},
		{"PQSubspaces", cfg.PQSubspaces, 16},
		{"PQCentroids", cfg.PQCentroids, 512},
		{"PQUseRotation", cfg.PQUseRotation, true},
		{"ANNRecallTarget", cfg.ANNRecallTarget, 0.97},
		{"GPUSignalTTL", cfg.GPUSignalTTL, 7 * time.Second},
	}

	for _, tt := range tests {
		testutil.AssertEqual(t, tt.expected, tt.got, "%s should match expected value", tt.name)
	}
	logger.Success("All environment overrides validated")
	logger.SectionEnd("Validate Environment Overrides")
}

func TestLoadConfig_InvalidValues(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Invalid Configuration Values")
	tests := []struct {
		name      string
		envKey    string
		envValue  string
		checkFunc func(*Config) bool
		expected  interface{}
	}{
		{
			name:     "Invalid LogLevel",
			envKey:   "WARP_LOG_LEVEL",
			envValue: "INVALID",
			checkFunc: func(cfg *Config) bool {
				return cfg.LogLevel == "INFO" // Should fallback to default
			},
		},
		{
			name:     "Invalid CRF (too high)",
			envKey:   "WARP_MEMVID_CRF",
			envValue: "100",
			checkFunc: func(cfg *Config) bool {
				return cfg.MemvidCRF == 23 // Should fallback to default
			},
		},
		{
			name:     "Invalid Preset",
			envKey:   "WARP_MEMVID_PRESET",
			envValue: "hyperspeed",
			checkFunc: func(cfg *Config) bool {
				return cfg.MemvidPreset == "medium" // Should fallback
			},
		},
		{
			name:     "Invalid GPUSignalTTL",
			envKey:   "WARP_GPU_SIGNAL_TTL",
			envValue: "invalid",
			checkFunc: func(cfg *Config) bool {
				return cfg.GPUSignalTTL == 5*time.Second
			},
		},
		{
			name:     "Invalid RefinerMode",
			envKey:   "WARP_REFINER_MODE",
			envValue: "quantum",
			checkFunc: func(cfg *Config) bool {
				return cfg.RefinerMode == "ycbr" // Should fallback
			},
		},
		{
			name:     "Invalid YIndexMaxError",
			envKey:   "WARP_Y_INDEX_MAX_ERROR",
			envValue: "-5",
			checkFunc: func(cfg *Config) bool {
				return cfg.YIndexMaxErr == defaultYIndexMaxError
			},
		},
		{
			name:     "Invalid YIndexWindow",
			envKey:   "WARP_Y_INDEX_WINDOW",
			envValue: "0",
			checkFunc: func(cfg *Config) bool {
				return cfg.YIndexWindow == defaultYIndexWindow
			},
		},
		{
			name:     "Negative GPUScratchMB",
			envKey:   "WARP_GPU_SCRATCH_MB",
			envValue: "-128",
			checkFunc: func(cfg *Config) bool {
				return cfg.GPUScratchMB == 0
			},
		},
		{
			name:     "Negative GPUScratchPerOpMB",
			envKey:   "WARP_GPU_SCRATCH_PER_OP_MB",
			envValue: "-64",
			checkFunc: func(cfg *Config) bool {
				return cfg.GPUScratchPerOpMB == 0
			},
		},
		{
			name:     "Negative GraphHNSWM",
			envKey:   "WARP_GRAPH_HNSW_M",
			envValue: "-5",
			checkFunc: func(cfg *Config) bool {
				return cfg.GraphHNSWM == 16
			},
		},
		{
			name:     "Invalid GraphHNSWEfConstruction",
			envKey:   "WARP_GRAPH_HNSW_EF_CONSTRUCTION",
			envValue: "0",
			checkFunc: func(cfg *Config) bool {
				return cfg.GraphHNSWEfConstruction == 200
			},
		},
		{
			name:     "Invalid GraphHNSWEfSearch",
			envKey:   "WARP_GRAPH_HNSW_EF_SEARCH",
			envValue: "-10",
			checkFunc: func(cfg *Config) bool {
				return cfg.GraphHNSWEfSearch == 64
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetWarpConfig(t)
			viper.Set(tt.envKey, tt.envValue)

			cfg := LoadConfig()
			testutil.AssertTrue(t, tt.checkFunc(cfg), "%s: invalid value not handled correctly", tt.name)
		})
	}
	logger.Success("All invalid value handling tests passed")
	logger.SectionEnd("Test Invalid Configuration Values")
}

func TestLoadConfig_IVFOverrides(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup IVF Configuration Overrides")
	resetWarpConfig(t)
	viper.Set("WARP_Y_INDEX_NLIST", "2000")
	viper.Set("WARP_Y_INDEX_NPROBE", "256")
	logger.Success("IVF configuration overrides set")
	logger.SectionEnd("Setup IVF Configuration Overrides")

	logger.SectionStart("Load and Validate IVF Configuration")
	cfg := LoadConfig()

	testutil.AssertEqual(t, 2000, cfg.YIndexNList, "YIndexNList should be overridden to 2000")
	testutil.AssertEqual(t, 256, cfg.YIndexNProbe, "YIndexNProbe should be overridden to 256")
	testutil.AssertEqual(t, "", cfg.YIndexMode, "YIndexMode should remain empty when not explicitly set")
	logger.Success("IVF configuration overrides validated")
	logger.SectionEnd("Load and Validate IVF Configuration")
}

// Helper: reset Viper between tests to avoid leakage
func resetWarpConfig(t *testing.T) {
	t.Helper()
	viper.Reset()
}
