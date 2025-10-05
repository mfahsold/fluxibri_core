// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpstore - Configuration management for Warp-Core
// Phase 1.3: Centralized environment variable loading

package warpstore

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

// Config holds Warp-Core runtime configuration parameters.
// All values can be overridden via environment variables (WARP_*).
type Config struct {
	// Query tuning
	CandidateMultiplier int     // WARP_CANDIDATE_MULTIPLIER: Candidates per cluster = k × multiplier (default: 5)
	TauFloor            float64 // WARP_TAU_FLOOR: Minimum adaptive threshold (default: 0.12)
	TauScale            float64 // WARP_TAU_SCALE: Threshold scaling factor (default: 1.5)

	// Memory management
	CbCrCacheSize int // WARP_CBCR_CACHE_SIZE: LRU cache capacity for residuals (default: 10000)

	// Logging
	LogLevel string // WARP_LOG_LEVEL: Verbosity (DEBUG/INFO/WARN/ERROR, default: INFO)

	// Video encoding (memvid)
	MemvidCRF    int    // WARP_MEMVID_CRF: H.264 quality 0-51, lower=better (default: 23)
	MemvidPreset string // WARP_MEMVID_PRESET: Encoding speed (ultrafast/fast/medium/slow, default: medium)

	// IVF parameters
	YIndexNList  int // WARP_Y_INDEX_NLIST: Number of IVF clusters (0=auto, default: 0)
	YIndexNProbe int // WARP_Y_INDEX_NPROBE: Clusters to search (0=auto, default: 0)

	// Refinement mode
	RefinerMode string // WARP_REFINER_MODE: ycbr/pq/avq/hybrid/adaptive (default: ycbr)

	// Energy mode
	EnergyMode string // ENERGY_MODE: eco/balanced/performance (default: balanced)

	// ThreeStage multipliers (Phase 5.7.4)
	ThreeStageM1 float64 // WARP_THREESTAGE_M1: Stage 1→2 candidate multiplier (default: 3.5)
	ThreeStageM2 float64 // WARP_THREESTAGE_M2: Stage 2→3 candidate multiplier (default: 2.0)
}

// DefaultConfig returns default configuration values.
func DefaultConfig() *Config {
	return &Config{
		CandidateMultiplier: 5,
		TauFloor:            0.12,
		TauScale:            1.5,
		CbCrCacheSize:       10000,
		LogLevel:            "INFO",
		MemvidCRF:           23,
		MemvidPreset:        "medium",
		YIndexNList:         0, // Auto-compute
		YIndexNProbe:        0, // Auto-compute
		RefinerMode:         "ycbr",
		EnergyMode:          "balanced",
		ThreeStageM1:        3.5, // Balanced default
		ThreeStageM2:        2.0, // Balanced default
	}
}

// LoadConfig loads configuration from environment variables.
// Falls back to defaults if env vars are not set or invalid.
func LoadConfig() *Config {
	cfg := DefaultConfig()

	// Query tuning
	cfg.CandidateMultiplier = getEnvInt("WARP_CANDIDATE_MULTIPLIER", cfg.CandidateMultiplier)
	cfg.TauFloor = getEnvFloat("WARP_TAU_FLOOR", cfg.TauFloor)
	cfg.TauScale = getEnvFloat("WARP_TAU_SCALE", cfg.TauScale)

	// Memory
	cfg.CbCrCacheSize = getEnvInt("WARP_CBCR_CACHE_SIZE", cfg.CbCrCacheSize)

	// Logging
	cfg.LogLevel = strings.ToUpper(getEnvString("WARP_LOG_LEVEL", cfg.LogLevel))
	if cfg.LogLevel != "DEBUG" && cfg.LogLevel != "INFO" && cfg.LogLevel != "WARN" && cfg.LogLevel != "ERROR" {
		log.Printf("[WARN] Invalid WARP_LOG_LEVEL=%s, using INFO", cfg.LogLevel)
		cfg.LogLevel = "INFO"
	}

	// Memvid
	cfg.MemvidCRF = getEnvInt("WARP_MEMVID_CRF", cfg.MemvidCRF)
	if cfg.MemvidCRF < 0 || cfg.MemvidCRF > 51 {
		log.Printf("[WARN] Invalid WARP_MEMVID_CRF=%d (range 0-51), using default 23", cfg.MemvidCRF)
		cfg.MemvidCRF = 23
	}
	cfg.MemvidPreset = getEnvString("WARP_MEMVID_PRESET", cfg.MemvidPreset)
	validPresets := map[string]bool{
		"ultrafast": true, "superfast": true, "veryfast": true,
		"faster": true, "fast": true, "medium": true,
		"slow": true, "slower": true, "veryslow": true,
	}
	if !validPresets[cfg.MemvidPreset] {
		log.Printf("[WARN] Invalid WARP_MEMVID_PRESET=%s, using medium", cfg.MemvidPreset)
		cfg.MemvidPreset = "medium"
	}

	// IVF
	cfg.YIndexNList = getEnvInt("WARP_Y_INDEX_NLIST", cfg.YIndexNList)
	cfg.YIndexNProbe = getEnvInt("WARP_Y_INDEX_NPROBE", cfg.YIndexNProbe)

	// Refinement
	cfg.RefinerMode = strings.ToLower(getEnvString("WARP_REFINER_MODE", cfg.RefinerMode))
	validModes := map[string]bool{
		"ycbr": true, "pq": true, "avq": true,
		"hybrid": true, "hybrid-avq": true, "adaptive": true,
	}
	if !validModes[cfg.RefinerMode] {
		log.Printf("[WARN] Invalid WARP_REFINER_MODE=%s, using ycbr", cfg.RefinerMode)
		cfg.RefinerMode = "ycbr"
	}

	// Energy
	rawEnergy := getEnvString("ENERGY_MODE", cfg.EnergyMode)
	if mode := energy.Parse(rawEnergy); mode != energy.Unknown {
		cfg.EnergyMode = mode.String()
	} else {
		if strings.TrimSpace(rawEnergy) != "" {
			log.Printf("[WARN] Invalid ENERGY_MODE=%s, using balanced", rawEnergy)
		}
		cfg.EnergyMode = energy.Balanced.String()
	}

	// ThreeStage multipliers (Phase 5.7.4)
	cfg.ThreeStageM1 = getEnvFloat("WARP_THREESTAGE_M1", cfg.ThreeStageM1)
	if cfg.ThreeStageM1 < 1.0 || cfg.ThreeStageM1 > 10.0 {
		log.Printf("[WARN] Invalid WARP_THREESTAGE_M1=%.2f (range 1.0-10.0), using default 3.5", cfg.ThreeStageM1)
		cfg.ThreeStageM1 = 3.5
	}
	cfg.ThreeStageM2 = getEnvFloat("WARP_THREESTAGE_M2", cfg.ThreeStageM2)
	if cfg.ThreeStageM2 < 1.0 || cfg.ThreeStageM2 > 10.0 {
		log.Printf("[WARN] Invalid WARP_THREESTAGE_M2=%.2f (range 1.0-10.0), using default 2.0", cfg.ThreeStageM2)
		cfg.ThreeStageM2 = 2.0
	}

	return cfg
}

// Helper functions for environment variable parsing

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
		log.Printf("[WARN] Invalid integer for %s=%s, using default %d", key, v, defaultVal)
	}
	return defaultVal
}

func getEnvFloat(key string, defaultVal float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
		log.Printf("[WARN] Invalid float for %s=%s, using default %.2f", key, v, defaultVal)
	}
	return defaultVal
}

func getEnvString(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// EnergyProfile returns the parsed energy profile corresponding to the
// configured ENERGY_MODE value. Callers receive a balanced profile when cfg is
// nil or the mode is invalid.
func (c *Config) EnergyProfile() energy.Profile {
	if c == nil {
		return energy.NewProfile(energy.Balanced)
	}
	return energy.ParseProfile(c.EnergyMode)
}
