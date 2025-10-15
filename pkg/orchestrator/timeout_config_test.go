package orchestrator

import (
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestDefaultTimeoutConfig(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	// Save original and restore after test
	original := GetTimeoutConfig()
	defer SetTimeoutConfig(original)

	logger.Step("Resetting timeout config to defaults")
	ResetTimeoutConfig()
	tc := GetTimeoutConfig()

	logger.SectionStart("Validate Default Config")
	testutil.AssertTrue(t, tc.BackendType != "", "BackendType should not be empty")
	logger.Metric("backend_type", tc.BackendType, "type")

	testutil.AssertTrue(t, tc.TokensPerSecond > 0, "TokensPerSecond should be positive, got %f", tc.TokensPerSecond)
	logger.Metric("tokens_per_second", tc.TokensPerSecond, "tps")

	// Verify all complexity tiers have timeouts configured
	complexities := []QueryComplexity{ComplexitySimple, ComplexityMedium, ComplexityComplex}
	for _, c := range complexities {
		timeout := tc.TimeoutForComplexity(c)
		testutil.AssertTrue(t, timeout > 0, "Timeout for %s should be positive, got %v", c, timeout)
		logger.Metric(c.String()+"_timeout", int(timeout.Seconds()), "seconds")
	}

	logger.Success("Default config validated: backend=%s, tps=%.2f",
		tc.BackendType, tc.TokensPerSecond)
	logger.SectionEnd("Validate Default Config")
}

func TestTimeoutForComplexity_LlamaServer(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing llama-server backend timeouts (1.25 tps)")

	// Test llama-server backend (slower: 1.25 tps)
	tc := &TimeoutConfig{
		BackendType:     "llama-server",
		TokensPerSecond: 1.25,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple:  calculateTimeout(25, 1.25, 0.20, 40),
			ComplexityMedium:  calculateTimeout(75, 1.25, 0.20, 40),
			ComplexityComplex: calculateTimeout(450, 1.25, 0.20, 40),
		},
	}
	logger.Metric("backend", tc.BackendType, "type")
	logger.Metric("tps", tc.TokensPerSecond, "rate")

	tests := []struct {
		name       string
		complexity QueryComplexity
		minSeconds int // minimum expected timeout
		maxSeconds int // maximum expected timeout
		reason     string
	}{
		{
			name:       "simple_queries_llama_server",
			complexity: ComplexitySimple,
			minSeconds: 20, // 25 tokens / 1.25 tps = 20s base
			maxSeconds: 30, // with 20% safety margin
			reason:     "Simple queries should timeout around 20-30s for llama-server (1.25 tps)",
		},
		{
			name:       "medium_queries_llama_server",
			complexity: ComplexityMedium,
			minSeconds: 60, // 75 tokens / 1.25 tps = 60s base
			maxSeconds: 80, // with 20% safety margin
			reason:     "Medium queries should timeout around 60-80s for llama-server",
		},
		{
			name:       "complex_queries_llama_server",
			complexity: ComplexityComplex,
			minSeconds: 360, // 450 tokens / 1.25 tps = 360s base
			maxSeconds: 450, // with 20% safety margin
			reason:     "Complex queries should timeout around 360-450s for llama-server",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.TableRow(t, "Timeout Range", map[string]interface{}{
				"complexity": tt.complexity.String(),
				"min":        tt.minSeconds,
				"max":        tt.maxSeconds,
				"reason":     tt.reason,
			})

			timeout := tc.TimeoutForComplexity(tt.complexity)
			seconds := int(timeout.Seconds())
			logger.Metric(tt.complexity.String()+"_timeout", seconds, "seconds")

			testutil.AssertTrue(t, seconds >= tt.minSeconds && seconds <= tt.maxSeconds,
				"TimeoutForComplexity(%s) = %ds, want %d-%ds (%s)",
				tt.complexity, seconds, tt.minSeconds, tt.maxSeconds, tt.reason)

			// Verify TimeoutSeconds() compatibility method
			timeoutSec := tc.TimeoutSeconds(tt.complexity)
			testutil.AssertEqual(t, timeoutSec, seconds,
				"TimeoutSeconds() = %d, but TimeoutForComplexity() = %d (should match)",
				timeoutSec, seconds)

			logger.Success("%s timeout validated: %ds (range: %d-%ds)",
				tt.complexity.String(), seconds, tt.minSeconds, tt.maxSeconds)
		})
	}
}

func TestTimeoutForComplexity_Vulkan(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing Vulkan backend timeouts (2.34 tps - faster)")

	// Test vulkan backend (faster: 2.34 tps)
	tc := &TimeoutConfig{
		BackendType:     "vulkan",
		TokensPerSecond: 2.34,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple:  calculateTimeout(25, 2.34, 0.20, 40),
			ComplexityMedium:  calculateTimeout(75, 2.34, 0.20, 40),
			ComplexityComplex: calculateTimeout(450, 2.34, 0.20, 40),
		},
	}
	logger.Metric("backend", tc.BackendType, "type")
	logger.Metric("tps", tc.TokensPerSecond, "rate")

	tests := []struct {
		name       string
		complexity QueryComplexity
		minSeconds int
		maxSeconds int
		reason     string
	}{
		{
			name:       "simple_queries_vulkan",
			complexity: ComplexitySimple,
			minSeconds: 10, // 25 tokens / 2.34 tps ≈ 10.7s base
			maxSeconds: 15, // with safety margin
			reason:     "Vulkan is faster (2.34 tps), so simple queries timeout sooner",
		},
		{
			name:       "medium_queries_vulkan",
			complexity: ComplexityMedium,
			minSeconds: 30, // 75 tokens / 2.34 tps ≈ 32s base
			maxSeconds: 40,
			reason:     "Vulkan medium queries complete faster than llama-server",
		},
		{
			name:       "complex_queries_vulkan",
			complexity: ComplexityComplex,
			minSeconds: 180, // 450 tokens / 2.34 tps ≈ 192s base
			maxSeconds: 240,
			reason:     "Vulkan complex queries roughly half the timeout of llama-server",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.TableRow(t, "Timeout Range", map[string]interface{}{
				"complexity": tt.complexity.String(),
				"min":        tt.minSeconds,
				"max":        tt.maxSeconds,
			})

			timeout := tc.TimeoutForComplexity(tt.complexity)
			seconds := int(timeout.Seconds())
			logger.Metric(tt.complexity.String()+"_timeout", seconds, "seconds")

			testutil.AssertTrue(t, seconds >= tt.minSeconds && seconds <= tt.maxSeconds,
				"TimeoutForComplexity(%s) = %ds, want %d-%ds (%s)",
				tt.complexity, seconds, tt.minSeconds, tt.maxSeconds, tt.reason)

			logger.Success("%s: %ds (range: %d-%ds)", tt.complexity.String(), seconds, tt.minSeconds, tt.maxSeconds)
		})
	}
}

func TestCalculateTimeout(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing timeout calculation formula")

	tests := []struct {
		name           string
		expectedTokens int
		tps            float64
		wantMin        float64 // minimum expected seconds
		wantMax        float64 // maximum expected seconds
	}{
		{
			name:           "25_tokens_at_1.25_tps",
			expectedTokens: 25,
			tps:            1.25,
			wantMin:        20.0, // 25/1.25 = 20s
			wantMax:        24.0, // +20% = 24s
		},
		{
			name:           "75_tokens_at_2.34_tps",
			expectedTokens: 75,
			tps:            2.34,
			wantMin:        32.0, // 75/2.34 ≈ 32s
			wantMax:        39.0, // +20% ≈ 38s
		},
		{
			name:           "450_tokens_at_1.25_tps",
			expectedTokens: 450,
			tps:            1.25,
			wantMin:        360.0, // 450/1.25 = 360s
			wantMax:        432.0, // +20% = 432s
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.TableRow(t, "Calculation", map[string]interface{}{
				"tokens": tt.expectedTokens,
				"tps":    tt.tps,
				"range":  map[string]float64{"min": tt.wantMin, "max": tt.wantMax},
			})

			timeout := calculateTimeout(tt.expectedTokens, tt.tps, 0.20, 40)
			seconds := timeout.Seconds()
			logger.Metric("calculated_timeout", seconds, "seconds")

			testutil.AssertTrue(t, seconds >= tt.wantMin && seconds <= tt.wantMax,
				"calculateTimeout(%d, %.2f) = %.1fs, want %.1f-%.1fs",
				tt.expectedTokens, tt.tps, seconds, tt.wantMin, tt.wantMax)

			logger.Success("%d tokens @ %.2f tps = %.1fs (range: %.1f-%.1fs)",
				tt.expectedTokens, tt.tps, seconds, tt.wantMin, tt.wantMax)
		})
	}
}

func TestTimeoutForComplexity_UnknownComplexity(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing fallback timeout for unmapped complexity")

	tc := &TimeoutConfig{
		BackendType:     "test",
		TokensPerSecond: 1.0,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple: 10 * time.Second,
			// ComplexityMedium intentionally omitted to test fallback
		},
	}
	logger.Metric("mapped_complexities", []string{"simple"}, "configured")

	logger.Step("Requesting timeout for unmapped ComplexityMedium")
	timeout := tc.TimeoutForComplexity(ComplexityMedium)
	logger.Metric("fallback_timeout", int(timeout.Seconds()), "seconds")

	// Should return fallback timeout (2 minutes)
	testutil.AssertEqual(t, timeout, 2*time.Minute,
		"TimeoutForComplexity(unmapped complexity) = %v, want 2m (fallback)", timeout)

	logger.Success("Fallback timeout correctly returned: %v", timeout)
}

func TestSetAndResetTimeoutConfig(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	// Save original
	original := GetTimeoutConfig()
	originalBackend := original.BackendType
	logger.Step("Saving original config: backend=%s", originalBackend)

	logger.SectionStart("Test Custom Config")
	// Create custom config
	custom := &TimeoutConfig{
		BackendType:     "test-backend",
		TokensPerSecond: 10.0,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple: 5 * time.Second,
		},
	}
	logger.Metric("custom_backend", custom.BackendType, "type")
	logger.Metric("custom_tps", custom.TokensPerSecond, "rate")

	// Set custom config
	SetTimeoutConfig(custom)
	current := GetTimeoutConfig()

	testutil.AssertEqual(t, current.BackendType, "test-backend",
		"After SetTimeoutConfig, BackendType = %s, want test-backend", current.BackendType)
	testutil.AssertEqual(t, current.TokensPerSecond, 10.0,
		"After SetTimeoutConfig, TokensPerSecond = %f, want 10.0", current.TokensPerSecond)

	logger.Success("Custom config applied: backend=%s, tps=%.2f",
		current.BackendType, current.TokensPerSecond)
	logger.SectionEnd("Test Custom Config")

	logger.SectionStart("Test Reset")
	// Reset to default
	ResetTimeoutConfig()
	reset := GetTimeoutConfig()

	testutil.AssertEqual(t, reset.BackendType, originalBackend,
		"After ResetTimeoutConfig, BackendType = %s, want %s (original)",
		reset.BackendType, originalBackend)

	logger.Success("Config reset to original: backend=%s", reset.BackendType)
	logger.SectionEnd("Test Reset")

	// Restore original (cleanup)
	SetTimeoutConfig(original)
}

func TestTimeoutConfigConsistency(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Verifying TimeoutSeconds() and TimeoutForComplexity() consistency")

	// Verify that TimeoutSeconds() and TimeoutForComplexity() always agree
	tc := DefaultTimeoutConfig()
	logger.Metric("backend", tc.BackendType, "type")
	logger.Metric("tps", tc.TokensPerSecond, "rate")

	complexities := []QueryComplexity{ComplexitySimple, ComplexityMedium, ComplexityComplex}

	for _, c := range complexities {
		duration := tc.TimeoutForComplexity(c)
		seconds := tc.TimeoutSeconds(c)

		expectedSeconds := int(duration.Seconds())
		testutil.AssertEqual(t, seconds, expectedSeconds,
			"Inconsistency for %s: TimeoutSeconds()=%d but TimeoutForComplexity()=%ds",
			c, seconds, expectedSeconds)

		logger.Metric(c.String()+"_consistent", seconds, "seconds")
		logger.Success("%s: both methods return %ds", c.String(), seconds)
	}
}
