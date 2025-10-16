// Package orchestrator provides timeout configuration for inference jobs.
//
// This module consolidates timeout logic that was previously scattered across
// query_complexity.go and config/config.go, following DRY (Don't Repeat Yourself)
// and KISS (Keep It Simple, Stupid) principles.
package orchestrator

import (
	"fmt"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// TimeoutConfig holds backend-aware timeout settings for different complexity tiers.
type TimeoutConfig struct {
	// BackendType identifies the inference backend (e.g., "llama-server", "vulkan", "onnx")
	BackendType string

	// TokensPerSecond is the measured throughput for this backend
	TokensPerSecond float64

	// BaseTimeouts maps QueryComplexity to base timeout durations
	// These are adjusted based on backend performance
	BaseTimeouts map[QueryComplexity]time.Duration
}

// DefaultTimeoutConfig returns the default timeout configuration.
// Uses environment-aware backend detection and measured performance characteristics.
//
// Configurable via environment variables:
//   - COMPLEXITY_SIMPLE_TIMEOUT_SEC: Explicit override for simple tier (bypasses calculation)
//   - COMPLEXITY_MEDIUM_TIMEOUT_SEC: Explicit override for medium tier (bypasses calculation)
//   - COMPLEXITY_COMPLEX_TIMEOUT_SEC: Explicit override for complex tier (bypasses calculation)
//   - INFERENCE_TOKENS_PER_SECOND: Override measured TPS for backend (default: backend-specific)
//   - TIMEOUT_SAFETY_MARGIN: Safety buffer as decimal (default: 0.20 = 20%)
//   - TIMEOUT_COLD_START_SEC: Cold start penalty for model loading (default: 40s)
//   - COMPLEXITY_SIMPLE_TOKENS: Expected tokens for simple queries (default: 25)
//   - COMPLEXITY_MEDIUM_TOKENS: Expected tokens for medium queries (default: 75)
//   - COMPLEXITY_COMPLEX_TOKENS: Expected tokens for complex queries (default: 450)
//
// DRY Optimization: Use explicit timeout overrides to skip calculation entirely:
//
//	COMPLEXITY_SIMPLE_TIMEOUT_SEC=25
//	COMPLEXITY_MEDIUM_TIMEOUT_SEC=25
//	COMPLEXITY_COMPLEX_TIMEOUT_SEC=25
//
// Example: For faster hardware, set INFERENCE_TOKENS_PER_SECOND=5.0
// Example: For slower startup, set TIMEOUT_COLD_START_SEC=60
func DefaultTimeoutConfig() *TimeoutConfig {
	backend := config.GetStringWithFallback("FLUXIBRI_BACKEND", "llama-server")

	// Measured performance characteristics (tokens/second):
	// These are conservative baselines measured on reference hardware.
	// Override with INFERENCE_TOKENS_PER_SECOND for your specific setup.
	//
	// Reference measurements (ARM64, 16GB RAM):
	// - llama-server HTTP: 1.25 tps (HTTP overhead + JSON parsing)
	// - llama.cpp native: 2.34 tps (CGO bindings, no HTTP)
	// - vulkan GPU: 2.34 tps (baseline, GPU-accelerated GGML kernels)
	// - onnx CPU: 1.5 tps (conservative, varies by quantization)
	//
	// Production tuning: Measure your actual TPS with:
	//   docker logs <worker> | grep "tokens_per_second" | jq .tokens_per_second | awk '{sum+=$1; n++} END {print sum/n}'
	var defaultTps float64
	switch backend {
	case "llama-server":
		defaultTps = 1.25
	case "llama.cpp", "vulkan":
		defaultTps = 2.34
	case "onnx":
		defaultTps = 1.5
	default:
		defaultTps = 1.5 // conservative fallback
	}
	tps := config.GetFloat64WithFallback("INFERENCE_TOKENS_PER_SECOND", defaultTps)

	// Safety margin: Buffer for variance in generation speed (default 20%)
	// Increase for unreliable hardware or swapping/thermal throttling scenarios
	safetyMargin := config.GetFloat64WithFallback("TIMEOUT_SAFETY_MARGIN", 0.20)

	// Cold start penalty: Time for model loading on first request (default 40s)
	// Mistral-7B Q4_K_M: ~35-45s on spinning disk, ~15-25s on NVMe SSD
	// Phi-3-mini Q4_K_M: ~10-15s (smaller model)
	// Increase if using large models (70B+) or slow storage
	//
	// NOTE: Set to 0 when model stays warm in RAM (ENABLE_KV_CACHE=1, persistent workers)
	coldStartSec := config.GetIntWithFallback("TIMEOUT_COLD_START_SEC", 40)

	// Expected token counts per complexity tier
	// These represent typical response lengths, not maximum tokens
	simpleTokens := config.GetIntWithFallback("COMPLEXITY_SIMPLE_TOKENS", 25)
	mediumTokens := config.GetIntWithFallback("COMPLEXITY_MEDIUM_TOKENS", 75)
	complexTokens := config.GetIntWithFallback("COMPLEXITY_COMPLEX_TOKENS", 450)

	// Check for explicit timeout overrides (DRY: skip calculation if user provides exact values)
	// This is useful for ARM64/low-power systems where calculation may be pessimistic
	simpleTimeoutOverride := config.GetIntWithFallback("COMPLEXITY_SIMPLE_TIMEOUT_SEC", 0)
	mediumTimeoutOverride := config.GetIntWithFallback("COMPLEXITY_MEDIUM_TIMEOUT_SEC", 0)
	complexTimeoutOverride := config.GetIntWithFallback("COMPLEXITY_COMPLEX_TIMEOUT_SEC", 0)

	// Build timeout map with either explicit overrides or calculated values
	baseTimeouts := make(map[QueryComplexity]time.Duration)

	if simpleTimeoutOverride > 0 {
		baseTimeouts[ComplexitySimple] = time.Duration(simpleTimeoutOverride) * time.Second
	} else {
		baseTimeouts[ComplexitySimple] = calculateTimeout(simpleTokens, tps, safetyMargin, coldStartSec)
	}

	if mediumTimeoutOverride > 0 {
		baseTimeouts[ComplexityMedium] = time.Duration(mediumTimeoutOverride) * time.Second
	} else {
		baseTimeouts[ComplexityMedium] = calculateTimeout(mediumTokens, tps, safetyMargin, coldStartSec)
	}

	if complexTimeoutOverride > 0 {
		baseTimeouts[ComplexityComplex] = time.Duration(complexTimeoutOverride) * time.Second
	} else {
		baseTimeouts[ComplexityComplex] = calculateTimeout(complexTokens, tps, safetyMargin, coldStartSec)
	}

	// Structured logging: Show complete timeout configuration (DRY: all config in one place)
	logging.Logger.Sugar().Infow("⏱️ [TIMEOUT_CONFIG_INITIALIZED] Timeout configuration loaded",
		"backend", backend,
		"tokens_per_second", tps,
		"safety_margin_percent", safetyMargin * 100,
		"cold_start_sec", coldStartSec,
		"simple_timeout_sec", int(baseTimeouts[ComplexitySimple].Seconds()),
		"medium_timeout_sec", int(baseTimeouts[ComplexityMedium].Seconds()),
		"complex_timeout_sec", int(baseTimeouts[ComplexityComplex].Seconds()),
		"simple_override", simpleTimeoutOverride > 0,
		"medium_override", mediumTimeoutOverride > 0,
		"complex_override", complexTimeoutOverride > 0,
		"config_source", map[string]string{
			"FLUXIBRI_BACKEND":                backend,
			"INFERENCE_TOKENS_PER_SECOND":     fmt.Sprintf("%.2f", tps),
			"TIMEOUT_SAFETY_MARGIN":           fmt.Sprintf("%.2f", safetyMargin),
			"TIMEOUT_COLD_START_SEC":          fmt.Sprintf("%d", coldStartSec),
			"COMPLEXITY_SIMPLE_TIMEOUT_SEC":   fmt.Sprintf("%d", simpleTimeoutOverride),
			"COMPLEXITY_MEDIUM_TIMEOUT_SEC":   fmt.Sprintf("%d", mediumTimeoutOverride),
			"COMPLEXITY_COMPLEX_TIMEOUT_SEC":  fmt.Sprintf("%d", complexTimeoutOverride),
		},
	)

	return &TimeoutConfig{
		BackendType:     backend,
		TokensPerSecond: tps,
		BaseTimeouts:    baseTimeouts,
	}
}

// calculateTimeout computes timeout duration based on expected token count and backend throughput.
// Adds configurable safety margin to account for variance in generation speed.
// Adds cold start penalty for model loading on first request.
//
// Formula: timeout = (expectedTokens / tokensPerSecond) * (1 + safetyMargin) + coldStartSec
//
// Example: 75 tokens @ 2.34 tps with 20% margin and 40s cold start:
//
//	= (75 / 2.34) * 1.20 + 40
//	= 32.05 * 1.20 + 40
//	= 38.46 + 40
//	= 78.46s ≈ 78s
func calculateTimeout(expectedTokens int, tokensPerSecond float64, safetyMargin float64, coldStartSec int) time.Duration {
	baseSeconds := float64(expectedTokens) / tokensPerSecond
	marginSeconds := baseSeconds * safetyMargin
	// CRITICAL FIX: Add cold start penalty (was missing!)
	totalSeconds := baseSeconds + marginSeconds + float64(coldStartSec)
	
	// Structured logging for timeout calculation (DRY: centralized formula)
	logging.Logger.Sugar().Debugw("⏱️ [TIMEOUT_CALCULATION] Calculated timeout for inference",
		"expected_tokens", expectedTokens,
		"tokens_per_second", tokensPerSecond,
		"base_seconds", baseSeconds,
		"safety_margin_percent", safetyMargin * 100,
		"margin_seconds", marginSeconds,
		"cold_start_seconds", coldStartSec,
		"total_seconds", totalSeconds,
		"formula", fmt.Sprintf("%.2f (base) + %.2f (margin) + %d (cold) = %.2f", baseSeconds, marginSeconds, coldStartSec, totalSeconds),
	)
	
	return time.Duration(totalSeconds) * time.Second
}

// TimeoutForComplexity returns the recommended timeout for a given complexity tier.
// This replaces the scattered timeout logic in QueryComplexity.TimeoutSeconds()
// and config.JobTimeout*() functions.
func (tc *TimeoutConfig) TimeoutForComplexity(complexity QueryComplexity) time.Duration {
	if timeout, ok := tc.BaseTimeouts[complexity]; ok {
		return timeout
	}
	// Fallback for unknown complexity (shouldn't happen with proper QueryComplexity enum)
	return 2 * time.Minute
}

// TimeoutSeconds returns timeout in seconds for compatibility with existing Job.Timeout field.
func (tc *TimeoutConfig) TimeoutSeconds(complexity QueryComplexity) int {
	return int(tc.TimeoutForComplexity(complexity).Seconds())
}

// Global default timeout configuration (lazy-initialized on first access)
var (
	globalTimeoutConfig *TimeoutConfig
	globalTimeoutMutex  sync.RWMutex
)

// GetTimeoutConfig returns the current global timeout configuration.
// Tests can override this via SetTimeoutConfig.
// Uses lazy initialization to avoid package init delays.
func GetTimeoutConfig() *TimeoutConfig {
	globalTimeoutMutex.RLock()
	if globalTimeoutConfig != nil {
		defer globalTimeoutMutex.RUnlock()
		return globalTimeoutConfig
	}
	globalTimeoutMutex.RUnlock()

	// Need to initialize - upgrade to write lock
	globalTimeoutMutex.Lock()
	defer globalTimeoutMutex.Unlock()

	// Double-check after acquiring write lock (another goroutine may have initialized)
	if globalTimeoutConfig == nil {
		globalTimeoutConfig = DefaultTimeoutConfig()
	}
	return globalTimeoutConfig
}

// SetTimeoutConfig updates the global timeout configuration.
// Primarily used for testing with custom backend characteristics.
func SetTimeoutConfig(tc *TimeoutConfig) {
	globalTimeoutMutex.Lock()
	defer globalTimeoutMutex.Unlock()
	globalTimeoutConfig = tc
}

// ResetTimeoutConfig restores default timeout configuration.
// Used in tests to ensure clean state.
func ResetTimeoutConfig() {
	globalTimeoutMutex.Lock()
	defer globalTimeoutMutex.Unlock()
	globalTimeoutConfig = DefaultTimeoutConfig()
}
