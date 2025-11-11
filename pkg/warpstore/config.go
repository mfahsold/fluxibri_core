// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpstore - Configuration management for Warp-Core
// Phase 1.3: Centralized environment variable loading

package warpstore

import (
	"log"
	"strconv"
	"strings"
	"time"

	cfgutil "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/spf13/viper"
)

const (
	defaultExactCandidateCutoff = 128
	defaultExactKThreshold      = 32
)

// Config holds Warp-Core runtime configuration parameters.
// All values can be overridden via environment variables (WARP_*).
type Config struct {
	// Query tuning
	CandidateMultiplier int     // WARP_CANDIDATE_MULTIPLIER: Candidates per cluster = k × multiplier (default: 5)
	TauFloor            float64 // WARP_TAU_FLOOR: Minimum adaptive threshold (default: 0.12)
	TauScale            float64 // WARP_TAU_SCALE: Threshold scaling factor (default: 1.5)
	TauAlpha            float64 // WARP_TAU_ALPHA: Exponential smoothing factor for adaptive tau (default: 0.3)
	TauAdaptive         bool    // WARP_TAU_ADAPTIVE: Enable adaptive tau updates (default: true)

	// Memory management
	CbCrCacheSize int // WARP_CBCR_CACHE_SIZE: LRU cache capacity for residuals (default: 10000)

	// Logging
	LogLevel string // WARP_LOG_LEVEL: Verbosity (DEBUG/INFO/WARN/ERROR, default: INFO)

	// Video encoding (memvid)
	MemvidCRF    int    // WARP_MEMVID_CRF: H.264 quality 0-51, lower=better (default: 23)
	MemvidPreset string // WARP_MEMVID_PRESET: Encoding speed (ultrafast/fast/medium/slow, default: medium)

	// IVF parameters
	YIndexNList           int // WARP_Y_INDEX_NLIST: Number of IVF clusters (0=auto, default: 0)
	YIndexNProbe          int // WARP_Y_INDEX_NPROBE: Clusters to search (0=auto, default: 0)
	YIndexMode            string
	YIndexMaxErr          int
	YIndexWindow          int
	YIndexAdaptiveEpsilon bool // WARP_Y_INDEX_ADAPTIVE_EPSILON: Enable adaptive epsilon tuning (default: true)

	// PQ configuration
	PQEnabled         bool    // WARP_PQ_ENABLED: Enable Product Quantization stage (default: false)
	PQSubspaces       int     // WARP_PQ_M: Number of PQ subspaces (default: 16)
	PQCentroids       int     // WARP_PQ_K: Centroids per subspace (default: 256)
	PQUseRotation     bool    // WARP_PQ_OPQ: Enable OPQ rotation (default: false)
	PQAutoThreshold   int     // WARP_PQ_AUTO_THRESHOLD: Minimum corpus size to auto-enable PQ (default: 100000)
	QuantizeMode      string  // WARP_QUANTIZE: none|pq|auto (default: auto)
	ANNRecallTarget   float64 // WARP_ANN_RECALL_TARGET: Desired Recall@K baseline for ANN tuning (default: 0.95)
	ANNExactRerankTop int     // WARP_ANN_EXACT_RERANK_TOP: Exact rerank on top-N ANN hits (default: 50, 0=disabled)
	PQCacheCapacity   int     // WARP_PQ_CACHE_CAPACITY: PQ centroid cache capacity (0=disabled, default: 256)

	// Refinement mode
	RefinerMode string // WARP_REFINER_MODE: ycbr/pq/avq/hybrid/adaptive/exact (default: ycbr)
	// Exact refinement overrides
	ExactCandidateCutoff int // WARP_EXACT_MAX_CANDIDATES: Prefer exact rerank when candidates ≤ cutoff (default: 128)
	ExactKThreshold      int // WARP_EXACT_MAX_K: Prefer exact rerank when k ≤ threshold (default: 32)

	// Energy profile
	Energy energy.Profile // Derived from ENERGY_MODE (default: balanced)

	// Video decode preferences
	ForceCPUDecode     bool          // WARP_FORCE_CPU_DECODE: force CPU residual decoding (default: false)
	PreferredGPUDecode string        // WARP_GPU_DECODER: preferred GPU backend (cuda/vulkan)
	GPUProfile         string        // WARP_GPU_PROFILE: pre-defined GPU profile (e.g. adreno)
	GPUMaxInFlight     int           // WARP_GPU_MAX_INFLIGHT: maximum concurrent GPU refinements (0 = unlimited, default: 4)
	GPUScratchMB       int           // WARP_GPU_SCRATCH_MB: total GPU scratch workspace in MB (0 = disabled, default: 1024)
	GPUScratchPerOpMB  int           // WARP_GPU_SCRATCH_PER_OP_MB: per-operation scratch reservation (0 = auto)
	IVFClusterAlertPct float64       // WARP_IVF_CLUSTER_ALERT_PCT: fraction threshold for heavy IVF clusters (default: 0.05)
	IVFClusterAlertTop int           // WARP_IVF_CLUSTER_ALERT_TOP: number of heavy clusters to expose (default: 3)
	GPUSignalTTL       time.Duration // WARP_GPU_SIGNAL_TTL: TTL for cached GPU signals (default: 5s)

	// ThreeStage multipliers (Phase 5.7.4)
	ThreeStageM1 float64 // WARP_THREESTAGE_M1: Stage 1→2 candidate multiplier (default: 3.5)
	ThreeStageM2 float64 // WARP_THREESTAGE_M2: Stage 2→3 candidate multiplier (default: 2.0)

	// Graph front-end prototype (HNSW / DiskANN)
	GraphFrontendMode       string // WARP_GRAPH_FRONTEND: disabled|hnsw (default: disabled)
	GraphHNSWM              int    // WARP_GRAPH_HNSW_M: HNSW neighbor degree (default: 16)
	GraphHNSWEfConstruction int    // WARP_GRAPH_HNSW_EF_CONSTRUCTION: construction search width (default: 200)
	GraphHNSWEfSearch       int    // WARP_GRAPH_HNSW_EF_SEARCH: base efSearch for queries (default: 64)
	GraphHNSWSeed           int64  // WARP_GRAPH_HNSW_SEED: optional seed for graph determinism (0=random)

	// Streaming PCA auto-rebuild (Phase 5 follow-up)
	AutoRebuildEnabled         bool // WARP_PCA_AUTOREBUILD: enable background PCA variance monitor (default: false)
	AutoRebuildCheckSeconds    int  // WARP_PCA_CHECK_SECONDS: poll interval for variance monitor (default: 60)
	AutoRebuildMinMinutes      int  // WARP_PCA_MIN_MINUTES: minimum time Y variance stays below floor before signalling (default: 15)
	AutoRebuildCooldownMinutes int  // WARP_PCA_COOLDOWN_MINUTES: cooldown between rebuild suggestions (default: 180)

	// GPU fused decode
	EnableNVJPEGFused bool // WARP_NVJPEG_FUSED: enable nvJPEG fused decode path (default: false)
}

// DefaultConfig returns default configuration values.
func DefaultConfig() *Config {
	return &Config{
		CandidateMultiplier:        5,
		TauFloor:                   0.12,
		TauScale:                   1.5,
		TauAlpha:                   0.3,
		TauAdaptive:                true,
		CbCrCacheSize:              10000,
		LogLevel:                   "INFO",
		MemvidCRF:                  23,
		MemvidPreset:               "medium",
		YIndexNList:                0, // Auto-compute
		YIndexNProbe:               0, // Auto-compute
		YIndexMode:                 "",
		YIndexMaxErr:               defaultYIndexMaxError,
		YIndexWindow:               defaultYIndexWindow,
		YIndexAdaptiveEpsilon:      true,
		PQEnabled:                  false,
		PQSubspaces:                16,
		PQCentroids:                256,
		PQUseRotation:              false,
		PQAutoThreshold:            100000,
		QuantizeMode:               "",
		ANNRecallTarget:            0.95,
		ANNExactRerankTop:          50,
		PQCacheCapacity:            256,
		RefinerMode:                "ycbr",
		ExactCandidateCutoff:       defaultExactCandidateCutoff,
		ExactKThreshold:            defaultExactKThreshold,
		Energy:                     energy.NewProfile(energy.Balanced),
		ForceCPUDecode:             false,
		PreferredGPUDecode:         "",
		GPUProfile:                 "",
		GPUMaxInFlight:             4,
		GPUScratchMB:               1024,
		GPUScratchPerOpMB:          0,
		IVFClusterAlertPct:         0.05,
		IVFClusterAlertTop:         3,
		GPUSignalTTL:               5 * time.Second,
		ThreeStageM1:               3.5, // Balanced default
		ThreeStageM2:               2.0, // Balanced default
		AutoRebuildEnabled:         false,
		AutoRebuildCheckSeconds:    60,
		AutoRebuildMinMinutes:      15,
		AutoRebuildCooldownMinutes: 180,
		EnableNVJPEGFused:          false,
		GraphFrontendMode:          "disabled",
		GraphHNSWM:                 16,
		GraphHNSWEfConstruction:    200,
		GraphHNSWEfSearch:          64,
		GraphHNSWSeed:              0,
	}
}

// LoadConfig loads configuration from Viper-backed settings, falling back to defaults.
func LoadConfig() *Config {
	cfg := DefaultConfig()

	// Query tuning
	cfg.CandidateMultiplier = getConfigInt("WARP_CANDIDATE_MULTIPLIER", cfg.CandidateMultiplier)
	cfg.TauFloor = getConfigFloat("WARP_TAU_FLOOR", cfg.TauFloor)
	cfg.TauScale = getConfigFloat("WARP_TAU_SCALE", cfg.TauScale)
	cfg.TauAlpha = getConfigFloat("WARP_TAU_ALPHA", cfg.TauAlpha)
	cfg.TauAdaptive = getConfigBool("WARP_TAU_ADAPTIVE", cfg.TauAdaptive)

	// Memory
	cfg.CbCrCacheSize = getConfigInt("WARP_CBCR_CACHE_SIZE", cfg.CbCrCacheSize)

	// Logging
	cfg.LogLevel = strings.ToUpper(getConfigString("WARP_LOG_LEVEL", cfg.LogLevel))
	if cfg.LogLevel != "DEBUG" && cfg.LogLevel != "INFO" && cfg.LogLevel != "WARN" && cfg.LogLevel != "ERROR" {
		log.Printf("[WARN] Invalid WARP_LOG_LEVEL=%s, using INFO", cfg.LogLevel)
		cfg.LogLevel = "INFO"
	}

	// Memvid
	cfg.MemvidCRF = getConfigInt("WARP_MEMVID_CRF", cfg.MemvidCRF)
	if cfg.MemvidCRF < 0 || cfg.MemvidCRF > 51 {
		log.Printf("[WARN] Invalid WARP_MEMVID_CRF=%d (range 0-51), using default 23", cfg.MemvidCRF)
		cfg.MemvidCRF = 23
	}
	cfg.MemvidPreset = getConfigString("WARP_MEMVID_PRESET", cfg.MemvidPreset)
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
	cfg.YIndexNList = getConfigInt("WARP_Y_INDEX_NLIST", cfg.YIndexNList)
	cfg.YIndexNProbe = getConfigInt("WARP_Y_INDEX_NPROBE", cfg.YIndexNProbe)
	cfg.YIndexMode = strings.ToLower(strings.TrimSpace(getConfigString("WARP_Y_INDEX_MODE", cfg.YIndexMode)))
	cfg.YIndexMaxErr = getConfigInt("WARP_Y_INDEX_MAX_ERROR", cfg.YIndexMaxErr)
	if cfg.YIndexMaxErr <= 0 {
		cfg.YIndexMaxErr = defaultYIndexMaxError
	}
	cfg.YIndexWindow = getConfigInt("WARP_Y_INDEX_WINDOW", cfg.YIndexWindow)
	if cfg.YIndexWindow <= 0 {
		cfg.YIndexWindow = defaultYIndexWindow
	}
	cfg.YIndexAdaptiveEpsilon = getConfigBool("WARP_Y_INDEX_ADAPTIVE_EPSILON", cfg.YIndexAdaptiveEpsilon)

	// Refinement
	cfg.RefinerMode = strings.ToLower(getConfigString("WARP_REFINER_MODE", cfg.RefinerMode))
	validModes := map[string]bool{
		"ycbr": true, "pq": true, "avq": true,
		"hybrid": true, "hybrid-avq": true, "adaptive": true,
		"exact": true,
	}
	if !validModes[cfg.RefinerMode] {
		log.Printf("[WARN] Invalid WARP_REFINER_MODE=%s, using ycbr", cfg.RefinerMode)
		cfg.RefinerMode = "ycbr"
	}
	cfg.ExactCandidateCutoff = getConfigInt("WARP_EXACT_MAX_CANDIDATES", cfg.ExactCandidateCutoff)
	if cfg.ExactCandidateCutoff <= 0 {
		cfg.ExactCandidateCutoff = defaultExactCandidateCutoff
	}
	cfg.ExactKThreshold = getConfigInt("WARP_EXACT_MAX_K", cfg.ExactKThreshold)
	if cfg.ExactKThreshold <= 0 {
		cfg.ExactKThreshold = defaultExactKThreshold
	}

	// PQ configuration (depends on refined mode)
	cfg.PQEnabled = getConfigBool("WARP_PQ_ENABLED", cfg.PQEnabled)
	if !viper.IsSet("WARP_PQ_ENABLED") && cfg.RefinerMode == "pq" {
		// Preserve legacy behaviour: enable PQ automatically when refiner mode is pq
		cfg.PQEnabled = true
	}
	cfg.PQSubspaces = getConfigInt("WARP_PQ_M", cfg.PQSubspaces)
	if cfg.PQSubspaces <= 0 {
		cfg.PQSubspaces = 16
	}
	cfg.PQCentroids = getConfigInt("WARP_PQ_K", cfg.PQCentroids)
	if cfg.PQCentroids <= 0 {
		cfg.PQCentroids = 256
	}
	cfg.PQUseRotation = getConfigBool("WARP_PQ_OPQ", cfg.PQUseRotation)
	cfg.PQAutoThreshold = getConfigInt("WARP_PQ_AUTO_THRESHOLD", cfg.PQAutoThreshold)
	if cfg.PQAutoThreshold <= 0 {
		cfg.PQAutoThreshold = 100000
	}
	cfg.QuantizeMode = strings.ToLower(strings.TrimSpace(getConfigString("WARP_QUANTIZE", cfg.QuantizeMode)))
	switch cfg.QuantizeMode {
	case "", "auto":
		cfg.QuantizeMode = ""
	case "pq", "none":
	default:
		log.Printf("[WARN] Invalid WARP_QUANTIZE=%s, using auto", cfg.QuantizeMode)
		cfg.QuantizeMode = ""
	}
	cfg.ANNRecallTarget = getConfigFloat("WARP_ANN_RECALL_TARGET", cfg.ANNRecallTarget)
	if cfg.ANNRecallTarget <= 0 {
		cfg.ANNRecallTarget = 0.95
	}
	cfg.ANNExactRerankTop = getConfigInt("WARP_ANN_EXACT_RERANK_TOP", cfg.ANNExactRerankTop)
	if cfg.ANNExactRerankTop < 0 {
		cfg.ANNExactRerankTop = 0
	}
	cfg.PQCacheCapacity = getConfigInt("WARP_PQ_CACHE_CAPACITY", cfg.PQCacheCapacity)
	if cfg.PQCacheCapacity < 0 {
		log.Printf("[WARN] Invalid WARP_PQ_CACHE_CAPACITY=%d (must be ≥0); disabling PQ cache", cfg.PQCacheCapacity)
		cfg.PQCacheCapacity = 0
	}

	// Energy
	rawEnergy := cfgutil.GetStringWithFallback("ENERGY_MODE", cfg.Energy.String())
	profile := energy.ParseProfile(rawEnergy)
	if profile.Mode == energy.Unknown {
		if strings.TrimSpace(rawEnergy) != "" {
			log.Printf("[WARN] Invalid ENERGY_MODE=%s, using balanced", rawEnergy)
		}
		profile = energy.NewProfile(energy.Balanced)
	}
	cfg.Energy = profile

	// Video decode preferences
	cfg.ForceCPUDecode = getConfigBool("WARP_FORCE_CPU_DECODE", cfg.ForceCPUDecode)
	cfg.PreferredGPUDecode = strings.ToLower(getConfigString("WARP_GPU_DECODER", cfg.PreferredGPUDecode))
	cfg.GPUProfile = strings.ToLower(getConfigString("WARP_GPU_PROFILE", cfg.GPUProfile))
	cfg.GPUMaxInFlight = getConfigInt("WARP_GPU_MAX_INFLIGHT", cfg.GPUMaxInFlight)
	if cfg.GPUMaxInFlight < 0 {
		cfg.GPUMaxInFlight = 0
	}
	cfg.GPUScratchMB = getConfigInt("WARP_GPU_SCRATCH_MB", cfg.GPUScratchMB)
	if cfg.GPUScratchMB < 0 {
		cfg.GPUScratchMB = 0
	}
	cfg.GPUScratchPerOpMB = getConfigInt("WARP_GPU_SCRATCH_PER_OP_MB", cfg.GPUScratchPerOpMB)
	if cfg.GPUScratchPerOpMB < 0 {
		cfg.GPUScratchPerOpMB = 0
	}
	cfg.GPUSignalTTL = getConfigDuration("WARP_GPU_SIGNAL_TTL", cfg.GPUSignalTTL)
	if cfg.GPUSignalTTL <= 0 {
		cfg.GPUSignalTTL = 5 * time.Second
	}
	cfg.IVFClusterAlertPct = getConfigFloat("WARP_IVF_CLUSTER_ALERT_PCT", cfg.IVFClusterAlertPct)
	cfg.IVFClusterAlertTop = getConfigInt("WARP_IVF_CLUSTER_ALERT_TOP", cfg.IVFClusterAlertTop)

	// ThreeStage multipliers (Phase 5.7.4)
	cfg.ThreeStageM1 = getConfigFloat("WARP_THREESTAGE_M1", cfg.ThreeStageM1)
	if cfg.ThreeStageM1 < 1.0 || cfg.ThreeStageM1 > 10.0 {
		log.Printf("[WARN] Invalid WARP_THREESTAGE_M1=%.2f (range 1.0-10.0), using default 3.5", cfg.ThreeStageM1)
		cfg.ThreeStageM1 = 3.5
	}
	cfg.ThreeStageM2 = getConfigFloat("WARP_THREESTAGE_M2", cfg.ThreeStageM2)
	if cfg.ThreeStageM2 < 1.0 || cfg.ThreeStageM2 > 10.0 {
		log.Printf("[WARN] Invalid WARP_THREESTAGE_M2=%.2f (range 1.0-10.0), using default 2.0", cfg.ThreeStageM2)
		cfg.ThreeStageM2 = 2.0
	}

	cfg.GraphFrontendMode = strings.ToLower(getConfigString("WARP_GRAPH_FRONTEND", cfg.GraphFrontendMode))
	if cfg.GraphFrontendMode == "" {
		cfg.GraphFrontendMode = "disabled"
	}
	cfg.GraphHNSWM = getConfigInt("WARP_GRAPH_HNSW_M", cfg.GraphHNSWM)
	if cfg.GraphHNSWM <= 0 {
		cfg.GraphHNSWM = 16
	}
	cfg.GraphHNSWEfConstruction = getConfigInt("WARP_GRAPH_HNSW_EF_CONSTRUCTION", cfg.GraphHNSWEfConstruction)
	if cfg.GraphHNSWEfConstruction <= 0 {
		cfg.GraphHNSWEfConstruction = 200
	}
	cfg.GraphHNSWEfSearch = getConfigInt("WARP_GRAPH_HNSW_EF_SEARCH", cfg.GraphHNSWEfSearch)
	if cfg.GraphHNSWEfSearch <= 0 {
		cfg.GraphHNSWEfSearch = 64
	}
	cfg.GraphHNSWSeed = int64(getConfigInt("WARP_GRAPH_HNSW_SEED", int(cfg.GraphHNSWSeed)))

	// Streaming PCA auto-rebuild controls
	cfg.AutoRebuildEnabled = getConfigBool("WARP_PCA_AUTOREBUILD", cfg.AutoRebuildEnabled)
	cfg.AutoRebuildCheckSeconds = getConfigInt("WARP_PCA_CHECK_SECONDS", cfg.AutoRebuildCheckSeconds)
	if cfg.AutoRebuildCheckSeconds <= 0 {
		cfg.AutoRebuildCheckSeconds = 60
	}
	cfg.AutoRebuildMinMinutes = getConfigInt("WARP_PCA_MIN_MINUTES", cfg.AutoRebuildMinMinutes)
	if cfg.AutoRebuildMinMinutes <= 0 {
		cfg.AutoRebuildMinMinutes = 15
	}
	cfg.AutoRebuildCooldownMinutes = getConfigInt("WARP_PCA_COOLDOWN_MINUTES", cfg.AutoRebuildCooldownMinutes)
	if cfg.AutoRebuildCooldownMinutes <= 0 {
		cfg.AutoRebuildCooldownMinutes = 180
	}

	// nvJPEG fused decode toggle
	cfg.EnableNVJPEGFused = getConfigBool("WARP_NVJPEG_FUSED", cfg.EnableNVJPEGFused)

	return cfg
}

// Helper functions for Viper-backed configuration parsing

func getConfigInt(key string, fallback int) int {
	if !viper.IsSet(key) {
		return fallback
	}
	raw := strings.TrimSpace(viper.GetString(key))
	if raw == "" {
		// value explicitly set but empty – treat as fallback
		return fallback
	}
	val, err := strconv.Atoi(raw)
	if err != nil {
		log.Printf("[WARN] Invalid integer for %s=%s, using default %d", key, raw, fallback)
		return fallback
	}
	return val
}

func getConfigFloat(key string, fallback float64) float64 {
	if !viper.IsSet(key) {
		return fallback
	}
	raw := strings.TrimSpace(viper.GetString(key))
	if raw == "" {
		return fallback
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		log.Printf("[WARN] Invalid float for %s=%s, using default %.2f", key, raw, fallback)
		return fallback
	}
	return val
}

func getConfigString(key, fallback string) string {
	if !viper.IsSet(key) {
		return fallback
	}
	value := strings.TrimSpace(viper.GetString(key))
	if value == "" {
		return fallback
	}
	return value
}

func getConfigBool(key string, fallback bool) bool {
	if !viper.IsSet(key) {
		return fallback
	}
	return viper.GetBool(key)
}

func getConfigDuration(key string, fallback time.Duration) time.Duration {
	if !viper.IsSet(key) {
		return fallback
	}
	raw := strings.TrimSpace(viper.GetString(key))
	if raw == "" {
		return fallback
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	log.Printf("[WARN] Invalid duration for %s=%s, using default %s", key, raw, fallback)
	return fallback
}

// EnergyProfile returns the parsed energy profile corresponding to the
// configured ENERGY_MODE value. Callers receive a balanced profile when cfg is
// nil or the mode is invalid.
func (c *Config) EnergyProfile() energy.Profile {
	if c == nil {
		return energy.NewProfile(energy.Balanced)
	}
	if c.Energy.Mode == energy.Unknown {
		return energy.NewProfile(energy.Balanced)
	}
	return c.Energy
}
