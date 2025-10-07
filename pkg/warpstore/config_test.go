// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"math"
	"testing"

	"github.com/spf13/viper"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.CandidateMultiplier != 5 {
		t.Errorf("Expected CandidateMultiplier=5, got %d", cfg.CandidateMultiplier)
	}
	if cfg.TauFloor != 0.12 {
		t.Errorf("Expected TauFloor=0.12, got %.2f", cfg.TauFloor)
	}
	if cfg.CbCrCacheSize != 10000 {
		t.Errorf("Expected CbCrCacheSize=10000, got %d", cfg.CbCrCacheSize)
	}
	if cfg.LogLevel != "INFO" {
		t.Errorf("Expected LogLevel=INFO, got %s", cfg.LogLevel)
	}
	if cfg.YIndexMaxErr != defaultYIndexMaxError {
		t.Errorf("Expected YIndexMaxErr=%d, got %d", defaultYIndexMaxError, cfg.YIndexMaxErr)
	}
	if cfg.YIndexWindow != defaultYIndexWindow {
		t.Errorf("Expected YIndexWindow=%d, got %d", defaultYIndexWindow, cfg.YIndexWindow)
	}
	if cfg.PQEnabled {
		t.Errorf("Expected PQEnabled=false by default")
	}
	if cfg.PQSubspaces != 16 {
		t.Errorf("Expected PQSubspaces=16, got %d", cfg.PQSubspaces)
	}
	if cfg.PQCentroids != 256 {
		t.Errorf("Expected PQCentroids=256, got %d", cfg.PQCentroids)
	}
	if cfg.PQUseRotation {
		t.Errorf("Expected PQUseRotation=false by default")
	}
	if cfg.PQAutoThreshold != 100000 {
		t.Errorf("Expected PQAutoThreshold=100000, got %d", cfg.PQAutoThreshold)
	}
	if cfg.QuantizeMode != "" {
		t.Errorf("Expected QuantizeMode to default to auto (empty), got %q", cfg.QuantizeMode)
	}
	if math.Abs(cfg.ANNRecallTarget-0.95) > 1e-6 {
		t.Errorf("Expected ANNRecallTarget=0.95, got %.2f", cfg.ANNRecallTarget)
	}
}

func TestLoadConfig_Defaults(t *testing.T) {
	resetWarpConfig(t)

	cfg := LoadConfig()

	if cfg.CandidateMultiplier != 5 {
		t.Errorf("Expected default CandidateMultiplier=5, got %d", cfg.CandidateMultiplier)
	}
	if cfg.RefinerMode != "ycbr" {
		t.Errorf("Expected default RefinerMode=ycbr, got %s", cfg.RefinerMode)
	}
	if cfg.ForceCPUDecode {
		t.Errorf("Expected ForceCPUDecode to default to false")
	}
	if cfg.YIndexMode != "" {
		t.Errorf("Expected YIndexMode empty, got %s", cfg.YIndexMode)
	}
	if cfg.YIndexMaxErr != defaultYIndexMaxError {
		t.Errorf("Expected YIndexMaxErr default %d, got %d", defaultYIndexMaxError, cfg.YIndexMaxErr)
	}
	if cfg.YIndexWindow != defaultYIndexWindow {
		t.Errorf("Expected YIndexWindow default %d, got %d", defaultYIndexWindow, cfg.YIndexWindow)
	}
	if cfg.GPUMaxInFlight != 4 {
		t.Errorf("Expected GPUMaxInFlight=4, got %d", cfg.GPUMaxInFlight)
	}
	if cfg.GPUScratchMB != 1024 {
		t.Errorf("Expected GPUScratchMB=1024, got %d", cfg.GPUScratchMB)
	}
	if cfg.GPUScratchPerOpMB != 0 {
		t.Errorf("Expected GPUScratchPerOpMB=0, got %d", cfg.GPUScratchPerOpMB)
	}
	if cfg.IVFClusterAlertPct != 0.05 {
		t.Errorf("Expected IVFClusterAlertPct=0.05, got %.2f", cfg.IVFClusterAlertPct)
	}
	if cfg.IVFClusterAlertTop != 3 {
		t.Errorf("Expected IVFClusterAlertTop=3, got %d", cfg.IVFClusterAlertTop)
	}
	if cfg.GraphFrontendMode != "disabled" {
		t.Errorf("Expected GraphFrontendMode=disabled, got %s", cfg.GraphFrontendMode)
	}
	if cfg.GraphHNSWM != 16 {
		t.Errorf("Expected GraphHNSWM=16, got %d", cfg.GraphHNSWM)
	}
	if cfg.GraphHNSWEfConstruction != 200 {
		t.Errorf("Expected GraphHNSWEfConstruction=200, got %d", cfg.GraphHNSWEfConstruction)
	}
	if cfg.GraphHNSWEfSearch != 64 {
		t.Errorf("Expected GraphHNSWEfSearch=64, got %d", cfg.GraphHNSWEfSearch)
	}
	if cfg.GraphHNSWSeed != 0 {
		t.Errorf("Expected GraphHNSWSeed=0, got %d", cfg.GraphHNSWSeed)
	}
	if cfg.PQEnabled {
		t.Errorf("Expected PQEnabled=false by default")
	}
	if cfg.PQSubspaces != 16 {
		t.Errorf("Expected PQSubspaces=16, got %d", cfg.PQSubspaces)
	}
	if cfg.PQCentroids != 256 {
		t.Errorf("Expected PQCentroids=256, got %d", cfg.PQCentroids)
	}
	if cfg.PQUseRotation {
		t.Errorf("Expected PQUseRotation=false by default")
	}
	if cfg.PQAutoThreshold != 100000 {
		t.Errorf("Expected PQAutoThreshold=100000, got %d", cfg.PQAutoThreshold)
	}
	if cfg.QuantizeMode != "" {
		t.Errorf("Expected QuantizeMode to default to auto (empty), got %q", cfg.QuantizeMode)
	}
	if math.Abs(cfg.ANNRecallTarget-0.95) > 1e-6 {
		t.Errorf("Expected ANNRecallTarget=0.95, got %.2f", cfg.ANNRecallTarget)
	}
}

func TestLoadConfig_EnvOverrides(t *testing.T) {
	resetWarpConfig(t)
	viper.Set("WARP_CANDIDATE_MULTIPLIER", "10")
	viper.Set("WARP_TAU_FLOOR", "0.20")
	viper.Set("WARP_CBCR_CACHE_SIZE", "50000")
	viper.Set("WARP_LOG_LEVEL", "DEBUG")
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

	cfg := LoadConfig()

	tests := []struct {
		name     string
		got      interface{}
		expected interface{}
	}{
		{"CandidateMultiplier", cfg.CandidateMultiplier, 10},
		{"TauFloor", cfg.TauFloor, 0.20},
		{"CbCrCacheSize", cfg.CbCrCacheSize, 50000},
		{"LogLevel", cfg.LogLevel, "DEBUG"},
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
	}

	for _, tt := range tests {
		if tt.got != tt.expected {
			t.Errorf("%s: expected %v, got %v", tt.name, tt.expected, tt.got)
		}
	}
}

func TestLoadConfig_InvalidValues(t *testing.T) {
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
			if !tt.checkFunc(cfg) {
				t.Errorf("%s: invalid value not handled correctly", tt.name)
			}
		})
	}
}

func TestLoadConfig_IVFOverrides(t *testing.T) {
	resetWarpConfig(t)
	viper.Set("WARP_Y_INDEX_NLIST", "2000")
	viper.Set("WARP_Y_INDEX_NPROBE", "256")

	cfg := LoadConfig()

	if cfg.YIndexNList != 2000 {
		t.Errorf("Expected YIndexNList=2000, got %d", cfg.YIndexNList)
	}
	if cfg.YIndexNProbe != 256 {
		t.Errorf("Expected YIndexNProbe=256, got %d", cfg.YIndexNProbe)
	}
	if cfg.YIndexMode != "" {
		t.Errorf("Expected YIndexMode to remain empty when not set, got %s", cfg.YIndexMode)
	}
}

// Helper: reset Viper between tests to avoid leakage
func resetWarpConfig(t *testing.T) {
	t.Helper()
	viper.Reset()
}
