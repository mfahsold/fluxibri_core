package orchestrator

import (
	"testing"
	"time"
)

func TestDefaultTimeoutConfig(t *testing.T) {
	// Save original and restore after test
	original := GetTimeoutConfig()
	defer SetTimeoutConfig(original)

	ResetTimeoutConfig()
	tc := GetTimeoutConfig()

	if tc.BackendType == "" {
		t.Error("BackendType should not be empty")
	}

	if tc.TokensPerSecond <= 0 {
		t.Errorf("TokensPerSecond should be positive, got %f", tc.TokensPerSecond)
	}

	// Verify all complexity tiers have timeouts configured
	complexities := []QueryComplexity{ComplexitySimple, ComplexityMedium, ComplexityComplex}
	for _, c := range complexities {
		timeout := tc.TimeoutForComplexity(c)
		if timeout <= 0 {
			t.Errorf("Timeout for %s should be positive, got %v", c, timeout)
		}
	}
}

func TestTimeoutForComplexity_LlamaServer(t *testing.T) {
	// Test llama-server backend (slower: 1.25 tps)
	tc := &TimeoutConfig{
		BackendType:     "llama-server",
		TokensPerSecond: 1.25,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple:  calculateTimeout(25, 1.25),
			ComplexityMedium:  calculateTimeout(75, 1.25),
			ComplexityComplex: calculateTimeout(450, 1.25),
		},
	}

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
			timeout := tc.TimeoutForComplexity(tt.complexity)
			seconds := int(timeout.Seconds())

			if seconds < tt.minSeconds || seconds > tt.maxSeconds {
				t.Errorf("TimeoutForComplexity(%s) = %ds, want %d-%ds (%s)",
					tt.complexity, seconds, tt.minSeconds, tt.maxSeconds, tt.reason)
			}

			// Verify TimeoutSeconds() compatibility method
			timeoutSec := tc.TimeoutSeconds(tt.complexity)
			if timeoutSec != seconds {
				t.Errorf("TimeoutSeconds() = %d, but TimeoutForComplexity() = %d (should match)",
					timeoutSec, seconds)
			}
		})
	}
}

func TestTimeoutForComplexity_Vulkan(t *testing.T) {
	// Test vulkan backend (faster: 2.34 tps)
	tc := &TimeoutConfig{
		BackendType:     "vulkan",
		TokensPerSecond: 2.34,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple:  calculateTimeout(25, 2.34),
			ComplexityMedium:  calculateTimeout(75, 2.34),
			ComplexityComplex: calculateTimeout(450, 2.34),
		},
	}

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
			timeout := tc.TimeoutForComplexity(tt.complexity)
			seconds := int(timeout.Seconds())

			if seconds < tt.minSeconds || seconds > tt.maxSeconds {
				t.Errorf("TimeoutForComplexity(%s) = %ds, want %d-%ds (%s)",
					tt.complexity, seconds, tt.minSeconds, tt.maxSeconds, tt.reason)
			}
		})
	}
}

func TestCalculateTimeout(t *testing.T) {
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
			timeout := calculateTimeout(tt.expectedTokens, tt.tps)
			seconds := timeout.Seconds()

			if seconds < tt.wantMin || seconds > tt.wantMax {
				t.Errorf("calculateTimeout(%d, %.2f) = %.1fs, want %.1f-%.1fs",
					tt.expectedTokens, tt.tps, seconds, tt.wantMin, tt.wantMax)
			}
		})
	}
}

func TestTimeoutForComplexity_UnknownComplexity(t *testing.T) {
	tc := &TimeoutConfig{
		BackendType:     "test",
		TokensPerSecond: 1.0,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple: 10 * time.Second,
			// ComplexityMedium intentionally omitted to test fallback
		},
	}

	// Test with complexity not in map (should use fallback)
	timeout := tc.TimeoutForComplexity(ComplexityMedium)

	// Should return fallback timeout (2 minutes)
	if timeout != 2*time.Minute {
		t.Errorf("TimeoutForComplexity(unmapped complexity) = %v, want 2m (fallback)", timeout)
	}
}

func TestSetAndResetTimeoutConfig(t *testing.T) {
	// Save original
	original := GetTimeoutConfig()
	originalBackend := original.BackendType

	// Create custom config
	custom := &TimeoutConfig{
		BackendType:     "test-backend",
		TokensPerSecond: 10.0,
		BaseTimeouts: map[QueryComplexity]time.Duration{
			ComplexitySimple: 5 * time.Second,
		},
	}

	// Set custom config
	SetTimeoutConfig(custom)
	current := GetTimeoutConfig()

	if current.BackendType != "test-backend" {
		t.Errorf("After SetTimeoutConfig, BackendType = %s, want test-backend", current.BackendType)
	}

	if current.TokensPerSecond != 10.0 {
		t.Errorf("After SetTimeoutConfig, TokensPerSecond = %f, want 10.0", current.TokensPerSecond)
	}

	// Reset to default
	ResetTimeoutConfig()
	reset := GetTimeoutConfig()

	if reset.BackendType != originalBackend {
		t.Errorf("After ResetTimeoutConfig, BackendType = %s, want %s (original)", reset.BackendType, originalBackend)
	}

	// Restore original (cleanup)
	SetTimeoutConfig(original)
}

func TestTimeoutConfigConsistency(t *testing.T) {
	// Verify that TimeoutSeconds() and TimeoutForComplexity() always agree
	tc := DefaultTimeoutConfig()

	complexities := []QueryComplexity{ComplexitySimple, ComplexityMedium, ComplexityComplex}

	for _, c := range complexities {
		duration := tc.TimeoutForComplexity(c)
		seconds := tc.TimeoutSeconds(c)

		expectedSeconds := int(duration.Seconds())
		if seconds != expectedSeconds {
			t.Errorf("Inconsistency for %s: TimeoutSeconds()=%d but TimeoutForComplexity()=%ds",
				c, seconds, expectedSeconds)
		}
	}
}
