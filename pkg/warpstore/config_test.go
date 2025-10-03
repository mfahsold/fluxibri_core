// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"os"
	"testing"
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
}

func TestLoadConfig_Defaults(t *testing.T) {
	// Clear any env vars that might interfere
	clearWarpEnv(t)

	cfg := LoadConfig()

	if cfg.CandidateMultiplier != 5 {
		t.Errorf("Expected default CandidateMultiplier=5, got %d", cfg.CandidateMultiplier)
	}
	if cfg.RefinerMode != "ycbr" {
		t.Errorf("Expected default RefinerMode=ycbr, got %s", cfg.RefinerMode)
	}
}

func TestLoadConfig_EnvOverrides(t *testing.T) {
	// Set test environment variables
	os.Setenv("WARP_CANDIDATE_MULTIPLIER", "10")
	os.Setenv("WARP_TAU_FLOOR", "0.20")
	os.Setenv("WARP_CBCR_CACHE_SIZE", "50000")
	os.Setenv("WARP_LOG_LEVEL", "DEBUG")
	os.Setenv("WARP_MEMVID_CRF", "18")
	os.Setenv("WARP_MEMVID_PRESET", "fast")
	os.Setenv("WARP_REFINER_MODE", "hybrid")
	os.Setenv("ENERGY_MODE", "performance")
	defer clearWarpEnv(t)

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
		{"EnergyMode", cfg.EnergyMode, "performance"},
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearWarpEnv(t)
			os.Setenv(tt.envKey, tt.envValue)
			defer os.Unsetenv(tt.envKey)

			cfg := LoadConfig()
			if !tt.checkFunc(cfg) {
				t.Errorf("%s: invalid value not handled correctly", tt.name)
			}
		})
	}
}

func TestLoadConfig_IVFOverrides(t *testing.T) {
	os.Setenv("WARP_Y_INDEX_NLIST", "2000")
	os.Setenv("WARP_Y_INDEX_NPROBE", "256")
	defer clearWarpEnv(t)

	cfg := LoadConfig()

	if cfg.YIndexNList != 2000 {
		t.Errorf("Expected YIndexNList=2000, got %d", cfg.YIndexNList)
	}
	if cfg.YIndexNProbe != 256 {
		t.Errorf("Expected YIndexNProbe=256, got %d", cfg.YIndexNProbe)
	}
}

// Helper: Clear all WARP_* environment variables
func clearWarpEnv(t *testing.T) {
	t.Helper()
	envs := []string{
		"WARP_CANDIDATE_MULTIPLIER",
		"WARP_TAU_FLOOR",
		"WARP_TAU_SCALE",
		"WARP_CBCR_CACHE_SIZE",
		"WARP_LOG_LEVEL",
		"WARP_MEMVID_CRF",
		"WARP_MEMVID_PRESET",
		"WARP_Y_INDEX_NLIST",
		"WARP_Y_INDEX_NPROBE",
		"WARP_REFINER_MODE",
		"ENERGY_MODE",
	}
	for _, e := range envs {
		os.Unsetenv(e)
	}
}
