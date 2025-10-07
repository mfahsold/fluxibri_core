// Package orchestrator provides timeout configuration for inference jobs.
//
// This module consolidates timeout logic that was previously scattered across
// query_complexity.go and config/config.go, following DRY (Don't Repeat Yourself)
// and KISS (Keep It Simple, Stupid) principles.
package orchestrator

import (
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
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
func DefaultTimeoutConfig() *TimeoutConfig {
	backend := config.GetStringWithFallback("FLUXIBRI_BACKEND", "llama-server")

	// Measured performance characteristics (tokens/second):
	// - llama-server HTTP: ~1.25 tps (slower due to HTTP overhead)
	// - vulkan native: ~2.34 tps (baseline)
	// - onnx: varies by model
	var tps float64
	switch backend {
	case "llama-server":
		tps = 1.25
	case "llama.cpp", "vulkan":
		tps = 2.34
	default:
		tps = 1.5 // conservative default
	}

	return &TimeoutConfig{
		BackendType:     backend,
		TokensPerSecond: tps,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			// Simple queries: ~25 tokens expected
			ComplexitySimple: calculateTimeout(25, tps),
			// Medium queries: ~75 tokens expected
			ComplexityMedium: calculateTimeout(75, tps),
			// Complex queries: ~450 tokens expected
			ComplexityComplex: calculateTimeout(450, tps),
		},
	}
}

// calculateTimeout computes timeout duration based on expected token count and backend throughput.
// Adds 20% safety margin to account for variance in generation speed.
func calculateTimeout(expectedTokens int, tokensPerSecond float64) time.Duration {
	baseSeconds := float64(expectedTokens) / tokensPerSecond
	safetyMargin := baseSeconds * 0.20 // 20% buffer
	totalSeconds := baseSeconds + safetyMargin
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
