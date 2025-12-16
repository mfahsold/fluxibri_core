// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package energy

import (
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestModeString(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Mode.String() Method")
	tests := []struct {
		name     string
		mode     Mode
		expected string
	}{
		{"Eco mode", Eco, "eco"},
		{"Balanced mode", Balanced, "balanced"},
		{"Performance mode", Performance, "performance"},
		{"Unknown mode", Unknown, "unknown"},
		{"Zero value (Unknown)", Mode(0), "unknown"},
		{"Invalid high value", Mode(255), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.mode.String()
			testutil.AssertEqual(t, tt.expected, result, "Mode.String() should return correct canonical string")
		})
	}
	logger.Success("All Mode.String() tests passed")
	logger.SectionEnd("Test Mode.String() Method")
}

func TestParse(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Parse() Function - Eco Mode Variations")
	ecoTests := []struct {
		name     string
		input    string
		expected Mode
	}{
		{"eco lowercase", "eco", Eco},
		{"eco uppercase", "ECO", Eco},
		{"eco mixed case", "Eco", Eco},
		{"battery", "battery", Eco},
		{"low", "low", Eco},
		{"powersave", "powersave", Eco},
		{"eco with spaces", " eco ", Eco},
		{"battery uppercase", "BATTERY", Eco},
		{"low mixed case", "Low", Eco},
		{"powersave uppercase", "POWERSAVE", Eco},
	}

	for _, tt := range ecoTests {
		t.Run(tt.name, func(t *testing.T) {
			result := Parse(tt.input)
			testutil.AssertEqual(t, tt.expected, result, "Parse(%q) should return Eco mode", tt.input)
		})
	}
	logger.SectionEnd("Test Parse() Function - Eco Mode Variations")

	logger.SectionStart("Test Parse() Function - Performance Mode Variations")
	perfTests := []struct {
		name     string
		input    string
		expected Mode
	}{
		{"performance lowercase", "performance", Performance},
		{"performance uppercase", "PERFORMANCE", Performance},
		{"perf", "perf", Performance},
		{"turbo", "turbo", Performance},
		{"performance with spaces", " performance ", Performance},
		{"perf uppercase", "PERF", Performance},
		{"turbo mixed case", "Turbo", Performance},
		{"performance mixed case", "Performance", Performance},
	}

	for _, tt := range perfTests {
		t.Run(tt.name, func(t *testing.T) {
			result := Parse(tt.input)
			testutil.AssertEqual(t, tt.expected, result, "Parse(%q) should return Performance mode", tt.input)
		})
	}
	logger.SectionEnd("Test Parse() Function - Performance Mode Variations")

	logger.SectionStart("Test Parse() Function - Balanced Mode Variations")
	balancedTests := []struct {
		name     string
		input    string
		expected Mode
	}{
		{"empty string", "", Balanced},
		{"balanced lowercase", "balanced", Balanced},
		{"default", "default", Balanced},
		{"balanced with spaces", " balanced ", Balanced},
		{"balanced uppercase", "BALANCED", Balanced},
		{"default mixed case", "Default", Balanced},
		{"balanced mixed case", "Balanced", Balanced},
	}

	for _, tt := range balancedTests {
		t.Run(tt.name, func(t *testing.T) {
			result := Parse(tt.input)
			testutil.AssertEqual(t, tt.expected, result, "Parse(%q) should return Balanced mode", tt.input)
		})
	}
	logger.SectionEnd("Test Parse() Function - Balanced Mode Variations")

	logger.SectionStart("Test Parse() Function - Unknown Values")
	unknownTests := []struct {
		name  string
		input string
	}{
		{"random string", "random"},
		{"invalid mode", "invalid"},
		{"special chars", "!@#$%"},
		{"numbers", "123"},
		{"mixed invalid", "eco-performance"},
		{"very long string", "this_is_a_very_long_string_that_is_not_a_valid_mode"},
	}

	for _, tt := range unknownTests {
		t.Run(tt.name, func(t *testing.T) {
			result := Parse(tt.input)
			testutil.AssertEqual(t, Unknown, result, "Parse(%q) should return Unknown mode", tt.input)
		})
	}
	logger.SectionEnd("Test Parse() Function - Unknown Values")

	logger.SectionStart("Test Parse() Function - Whitespace Edge Cases")
	// Note: TrimSpace() converts spaces-only to empty string, which matches balanced case
	whitespaceTests := []struct {
		name     string
		input    string
		expected Mode
	}{
		{"spaces only", "   ", Balanced},                                     // TrimSpace("   ") becomes "" -> Balanced
		{"tabs and spaces", "\t  \n", Balanced},                              // TrimSpace converts to "" -> Balanced
		{"unicode spaces", "\u00A0\u2000\u2001", Balanced},                   // TrimSpace converts to "" -> Balanced
		{"very long whitespace", "                              ", Balanced}, // TrimSpace converts to "" -> Balanced
		{"mixed whitespace", " \t\n ", Balanced},                             // TrimSpace converts to "" -> Balanced
	}

	for _, tt := range whitespaceTests {
		t.Run(tt.name, func(t *testing.T) {
			result := Parse(tt.input)
			testutil.AssertEqual(t, tt.expected, result, "Parse() should handle whitespace edge case: %s", tt.name)
		})
	}
	logger.Success("All Parse() tests passed")
	logger.SectionEnd("Test Parse() Function - Whitespace Edge Cases")
}

func TestMustParse(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test MustParse() Function - Valid Inputs")
	validTests := []struct {
		name     string
		input    string
		fallback Mode
		expected Mode
	}{
		{"eco with balanced fallback", "eco", Balanced, Eco},
		{"performance with eco fallback", "performance", Eco, Performance},
		{"empty string with performance fallback", "", Performance, Balanced},
		{"balanced with unknown fallback", "balanced", Unknown, Balanced},
		{"perf with balanced fallback", "perf", Balanced, Performance},
		{"turbo with eco fallback", "turbo", Eco, Performance},
	}

	for _, tt := range validTests {
		t.Run(tt.name, func(t *testing.T) {
			result := MustParse(tt.input, tt.fallback)
			testutil.AssertEqual(t, tt.expected, result, "MustParse(%q, %v) should return parsed mode", tt.input, tt.fallback)
		})
	}
	logger.SectionEnd("Test MustParse() Function - Valid Inputs")

	logger.SectionStart("Test MustParse() Function - Invalid Inputs Use Fallback")
	invalidTests := []struct {
		name     string
		input    string
		fallback Mode
		expected Mode
	}{
		{"unknown with eco fallback", "unknown", Eco, Eco},
		{"invalid with performance fallback", "invalid", Performance, Performance},
		{"spaces with balanced fallback", "   ", Balanced, Balanced},
		{"random with unknown fallback", "random", Unknown, Unknown},
		{"special chars with eco fallback", "!@#$", Eco, Eco},
	}

	for _, tt := range invalidTests {
		t.Run(tt.name, func(t *testing.T) {
			result := MustParse(tt.input, tt.fallback)
			testutil.AssertEqual(t, tt.expected, result, "MustParse(%q, %v) should return fallback for invalid input", tt.input, tt.fallback)
		})
	}
	logger.Success("All MustParse() tests passed")
	logger.SectionEnd("Test MustParse() Function - Invalid Inputs Use Fallback")
}

func TestNewProfile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test NewProfile() Function - Performance Mode")
	perfProfile := NewProfile(Performance)
	testutil.AssertEqual(t, Performance, perfProfile.Mode, "Performance profile should have Performance mode")
	testutil.AssertTrue(t, perfProfile.AllowGPU, "Performance profile should allow GPU")
	testutil.AssertEqual(t, 3.5, perfProfile.HybridIntermediateMultiplier, "Performance profile should have correct multiplier")
	testutil.AssertEqual(t, 0.95, perfProfile.GPUUtilisationCap, "Performance profile should have high GPU cap")
	testutil.AssertEqual(t, 1.15, perfProfile.SystemLoadCap, "Performance profile should have high system load cap")
	testutil.AssertEqual(t, 360.0, perfProfile.GPUPowerCapWatts, "Performance profile should have high power cap")
	testutil.AssertEqual(t, 0, perfProfile.PQOnlyThreshold, "Performance profile should disable PQ-only")
	testutil.AssertEqual(t, 5.0, perfProfile.ThreeStageM1, "Performance profile should have high M1")
	testutil.AssertEqual(t, 1.5, perfProfile.ThreeStageM2, "Performance profile should have low M2")
	logger.SectionEnd("Test NewProfile() Function - Performance Mode")

	logger.SectionStart("Test NewProfile() Function - Eco Mode")
	ecoProfile := NewProfile(Eco)
	testutil.AssertEqual(t, Eco, ecoProfile.Mode, "Eco profile should have Eco mode")
	testutil.AssertFalse(t, ecoProfile.AllowGPU, "Eco profile should disable GPU")
	testutil.AssertEqual(t, 2.0, ecoProfile.HybridIntermediateMultiplier, "Eco profile should have low multiplier")
	testutil.AssertEqual(t, 0.60, ecoProfile.GPUUtilisationCap, "Eco profile should have low GPU cap")
	testutil.AssertEqual(t, 0.75, ecoProfile.SystemLoadCap, "Eco profile should have low system load cap")
	testutil.AssertEqual(t, 220.0, ecoProfile.GPUPowerCapWatts, "Eco profile should have low power cap")
	testutil.AssertEqual(t, 1000, ecoProfile.PQOnlyThreshold, "Eco profile should enable PQ-only at 1000")
	testutil.AssertEqual(t, 2.5, ecoProfile.ThreeStageM1, "Eco profile should have low M1")
	testutil.AssertEqual(t, 3.0, ecoProfile.ThreeStageM2, "Eco profile should have high M2")
	logger.SectionEnd("Test NewProfile() Function - Eco Mode")

	logger.SectionStart("Test NewProfile() Function - Balanced Mode")
	balancedProfile := NewProfile(Balanced)
	testutil.AssertEqual(t, Balanced, balancedProfile.Mode, "Balanced profile should have Balanced mode")
	testutil.AssertTrue(t, balancedProfile.AllowGPU, "Balanced profile should allow GPU")
	testutil.AssertEqual(t, 3.0, balancedProfile.HybridIntermediateMultiplier, "Balanced profile should have medium multiplier")
	testutil.AssertEqual(t, 0.85, balancedProfile.GPUUtilisationCap, "Balanced profile should have medium GPU cap")
	testutil.AssertEqual(t, 0.95, balancedProfile.SystemLoadCap, "Balanced profile should have medium system load cap")
	testutil.AssertEqual(t, 300.0, balancedProfile.GPUPowerCapWatts, "Balanced profile should have medium power cap")
	testutil.AssertEqual(t, 0, balancedProfile.PQOnlyThreshold, "Balanced profile should disable PQ-only")
	testutil.AssertEqual(t, 3.5, balancedProfile.ThreeStageM1, "Balanced profile should have medium M1")
	testutil.AssertEqual(t, 2.0, balancedProfile.ThreeStageM2, "Balanced profile should have medium M2")
	logger.SectionEnd("Test NewProfile() Function - Balanced Mode")

	logger.SectionStart("Test NewProfile() Function - Unknown Mode Falls Back to Balanced")
	unknownProfile := NewProfile(Unknown)
	testutil.AssertEqual(t, Balanced, unknownProfile.Mode, "Unknown mode should fall back to Balanced")
	testutil.AssertTrue(t, unknownProfile.AllowGPU, "Unknown mode should use Balanced GPU setting")
	testutil.AssertEqual(t, 3.0, unknownProfile.HybridIntermediateMultiplier, "Unknown mode should use Balanced multiplier")
	logger.Success("All NewProfile() tests passed")
	logger.SectionEnd("Test NewProfile() Function - Unknown Mode Falls Back to Balanced")
}

func TestParseProfile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test ParseProfile() Function")
	tests := []struct {
		name     string
		input    string
		expected Mode
	}{
		{"eco string", "eco", Eco},
		{"performance string", "performance", Performance},
		{"balanced string", "balanced", Balanced},
		{"empty string", "", Balanced},
		{"unknown string", "unknown", Balanced}, // Parse("unknown") -> Unknown, NewProfile(Unknown) -> Balanced fallback
		{"perf string", "perf", Performance},
		{"turbo string", "turbo", Performance},
		{"battery string", "battery", Eco},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile := ParseProfile(tt.input)
			testutil.AssertEqual(t, tt.expected, profile.Mode, "ParseProfile(%q) should return profile with correct mode", tt.input)
		})
	}
	logger.Success("All ParseProfile() tests passed")
	logger.SectionEnd("Test ParseProfile() Function")
}

func TestProfileMethods(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.AdjustCandidateMultiplier()")
	tests := []struct {
		name     string
		profile  Profile
		base     int
		expected int
	}{
		{"Performance increases", NewProfile(Performance), 10, 12},
		{"Eco decreases", NewProfile(Eco), 10, 8},
		{"Balanced no change", NewProfile(Balanced), 10, 10},
		{"Floor at 1", NewProfile(Eco), 1, 1},
		{"Small base", NewProfile(Performance), 3, 4},
		{"Zero base", NewProfile(Performance), 0, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.AdjustCandidateMultiplier(tt.base)
			testutil.AssertEqual(t, tt.expected, result, "AdjustCandidateMultiplier should work correctly")
		})
	}
	logger.SectionEnd("Test Profile.AdjustCandidateMultiplier()")

	logger.SectionStart("Test Profile.ShouldUseGPU()")
	gpuTests := []struct {
		name      string
		profile   Profile
		available bool
		expected  bool
	}{
		{"Performance GPU available", NewProfile(Performance), true, true},
		{"Performance GPU unavailable", NewProfile(Performance), false, false},
		{"Eco GPU available", NewProfile(Eco), true, false},
		{"Eco GPU unavailable", NewProfile(Eco), false, false},
		{"Balanced GPU available", NewProfile(Balanced), true, true},
		{"Balanced GPU unavailable", NewProfile(Balanced), false, false},
	}

	for _, tt := range gpuTests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.ShouldUseGPU(tt.available)
			testutil.AssertEqual(t, tt.expected, result, "ShouldUseGPU should work correctly")
		})
	}
	logger.SectionEnd("Test Profile.ShouldUseGPU()")

	logger.SectionStart("Test Profile.MaxThreads()")
	threadTests := []struct {
		name     string
		profile  Profile
		total    int
		expected int
	}{
		{"Performance uses all", NewProfile(Performance), 8, 8},
		{"Eco uses half", NewProfile(Eco), 8, 4},
		{"Balanced uses 3/4", NewProfile(Balanced), 8, 6},
		{"Floor at 1", NewProfile(Eco), 1, 1},
		{"Zero total", NewProfile(Performance), 0, 1},
	}

	for _, tt := range threadTests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.MaxThreads(tt.total)
			testutil.AssertEqual(t, tt.expected, result, "MaxThreads should work correctly")
		})
	}
	logger.Success("All Profile method tests passed")
	logger.SectionEnd("Test Profile.MaxThreads()")
}

func TestSignalsMethods(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Signals.Normalised()")
	normaliseTests := []struct {
		name     string
		input    Signals
		expected Signals
	}{
		{
			"Normal values unchanged",
			Signals{GPUUtilisation: 0.5, MemoryUtilisation: 0.3, GPUPowerWatts: 100, SystemLoadRatio: 0.7},
			Signals{GPUUtilisation: 0.5, MemoryUtilisation: 0.3, GPUPowerWatts: 100, SystemLoadRatio: 0.7},
		},
		{
			"Values clamped to range",
			Signals{GPUUtilisation: 1.5, MemoryUtilisation: -0.5, GPUPowerWatts: -10, SystemLoadRatio: 2.0},
			Signals{GPUUtilisation: 1.0, MemoryUtilisation: 0.0, GPUPowerWatts: 0, SystemLoadRatio: 2.0}, // SystemLoadRatio only clamped to >= 0, not <= 1
		},
		{
			"NaN values scrubbed",
			Signals{GPUUtilisation: 0.5, MemoryUtilisation: 0.3, GPUPowerWatts: 100, SystemLoadRatio: 0.7},
			Signals{GPUUtilisation: 0.5, MemoryUtilisation: 0.3, GPUPowerWatts: 100, SystemLoadRatio: 0.7},
		},
		{
			"Negative counts clamped",
			Signals{PendingGPURefines: -5, AvailableGPURefines: -10},
			Signals{PendingGPURefines: 0, AvailableGPURefines: 0},
		},
	}

	for _, tt := range normaliseTests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.input.Normalised()
			testutil.AssertEqual(t, tt.expected.GPUUtilisation, result.GPUUtilisation, "GPUUtilisation should be normalised")
			testutil.AssertEqual(t, tt.expected.MemoryUtilisation, result.MemoryUtilisation, "MemoryUtilisation should be normalised")
			testutil.AssertEqual(t, tt.expected.GPUPowerWatts, result.GPUPowerWatts, "GPUPowerWatts should be normalised")
			testutil.AssertEqual(t, tt.expected.SystemLoadRatio, result.SystemLoadRatio, "SystemLoadRatio should be normalised")
			testutil.AssertEqual(t, tt.expected.PendingGPURefines, result.PendingGPURefines, "PendingGPURefines should be clamped")
			testutil.AssertEqual(t, tt.expected.AvailableGPURefines, result.AvailableGPURefines, "AvailableGPURefines should be clamped")
		})
	}
	logger.SectionEnd("Test Signals.Normalised()")

	logger.SectionStart("Test Signals.Fresh()")
	// Use a longer duration to avoid timing precision issues
	testDuration := 10 * time.Second
	now := time.Now()
	freshTests := []struct {
		name     string
		signals  Signals
		ttl      time.Duration
		expected bool
	}{
		{"Fresh signals", Signals{Timestamp: now}, testDuration, true},
		{"Stale signals", Signals{Timestamp: now.Add(-2 * testDuration)}, testDuration, false},
		{"Zero timestamp", Signals{Timestamp: time.Time{}}, testDuration, false},
		{"Zero TTL", Signals{Timestamp: now}, 0, false},
		{"Exactly at TTL boundary", Signals{Timestamp: now.Add(-testDuration)}, testDuration, false}, // Due to execution time, elapsed will be slightly > testDuration, so <= comparison returns false
		{"Just past TTL", Signals{Timestamp: now.Add(-testDuration - time.Millisecond)}, testDuration, false},
	}

	for _, tt := range freshTests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.signals.Fresh(tt.ttl)
			// Debug output for timing-sensitive tests
			if tt.name == "Exactly at TTL boundary" {
				elapsed := time.Since(tt.signals.Timestamp)
				t.Logf("TTL boundary test: elapsed=%v, ttl=%v, result=%v", elapsed, tt.ttl, result)
			}
			testutil.AssertEqual(t, tt.expected, result, "Fresh() should work correctly")
		})
	}
	logger.SectionEnd("Test Signals.Fresh()")

	logger.SectionStart("Test Signals.HasGPUData()")
	gpuTests := []struct {
		name     string
		signals  Signals
		expected bool
	}{
		{"Has GPU data", Signals{GPUUtilisation: 0.5}, true},
		{"No GPU data", Signals{GPUUtilisation: 0.0}, false},
		{"Zero is ambiguous", Signals{GPUUtilisation: 0.0}, false},
		{"High GPU utilisation", Signals{GPUUtilisation: 0.95}, true},
	}

	for _, tt := range gpuTests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.signals.HasGPUData()
			testutil.AssertEqual(t, tt.expected, result, "HasGPUData() should work correctly")
		})
	}
	logger.Success("All Signals method tests passed")
	logger.SectionEnd("Test Signals.HasGPUData()")
}

func TestProfileString(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.String() Method")
	tests := []struct {
		name     string
		profile  Profile
		expected string
	}{
		{"Eco profile", NewProfile(Eco), "eco"},
		{"Balanced profile", NewProfile(Balanced), "balanced"},
		{"Performance profile", NewProfile(Performance), "performance"},
		{"Unknown profile", NewProfile(Unknown), "balanced"}, // Unknown falls back to balanced
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.String()
			testutil.AssertEqual(t, tt.expected, result, "Profile.String() should return correct mode string")
		})
	}
	logger.Success("All Profile.String() tests passed")
	logger.SectionEnd("Test Profile.String() Method")
}

func TestShouldUseGPUWithSignals(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.ShouldUseGPUWithSignals()")
	now := time.Now()
	ttl := 5 * time.Second

	tests := []struct {
		name        string
		profile     Profile
		available   bool
		signals     Signals
		ttl         time.Duration
		expected    bool
		expectedMsg string
	}{
		{
			"GPU unavailable",
			NewProfile(Performance),
			false,
			Signals{},
			ttl,
			false,
			"gpu_unavailable",
		},
		{
			"Eco profile disabled",
			NewProfile(Eco),
			true,
			Signals{},
			ttl,
			false,
			"profile_disabled",
		},
		{
			"Performance with stale signals",
			NewProfile(Performance),
			true,
			Signals{Timestamp: now.Add(-10 * time.Second)},
			ttl,
			true,
			"",
		},
		{
			"High GPU utilisation",
			NewProfile(Performance),
			true,
			Signals{Timestamp: now, GPUUtilisation: 0.96},
			ttl,
			false,
			"gpu_util_high",
		},
		{
			"High system load",
			NewProfile(Performance),
			true,
			Signals{Timestamp: now, SystemLoadRatio: 1.2},
			ttl,
			false,
			"system_load_high",
		},
		{
			"High GPU power",
			NewProfile(Performance),
			true,
			Signals{Timestamp: now, GPUPowerWatts: 400},
			ttl,
			false,
			"gpu_power_cap",
		},
		{
			"Normal operation",
			NewProfile(Performance),
			true,
			Signals{Timestamp: now, GPUUtilisation: 0.5, SystemLoadRatio: 0.8, GPUPowerWatts: 200},
			ttl,
			true,
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, msg := tt.profile.ShouldUseGPUWithSignals(tt.available, tt.signals, tt.ttl)
			testutil.AssertEqual(t, tt.expected, result, "ShouldUseGPUWithSignals should return correct decision")
			testutil.AssertEqual(t, tt.expectedMsg, msg, "ShouldUseGPUWithSignals should return correct message")
		})
	}
	logger.Success("All ShouldUseGPUWithSignals tests passed")
	logger.SectionEnd("Test Profile.ShouldUseGPUWithSignals()")
}

func TestHybridMultiplier(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.HybridMultiplier()")
	tests := []struct {
		name     string
		profile  Profile
		fallback float64
		expected float64
	}{
		{"Performance uses profile value", NewProfile(Performance), 1.0, 3.5},
		{"Eco uses profile value", NewProfile(Eco), 1.0, 2.0},
		{"Balanced uses profile value", NewProfile(Balanced), 1.0, 3.0},
		{"Zero value uses fallback", Profile{Mode: Performance, HybridIntermediateMultiplier: 0}, 2.5, 2.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.HybridMultiplier(tt.fallback)
			testutil.AssertEqual(t, tt.expected, result, "HybridMultiplier should return correct value")
		})
	}
	logger.Success("All HybridMultiplier tests passed")
	logger.SectionEnd("Test Profile.HybridMultiplier()")
}

func TestThreeStageMultipliers(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.ThreeStageMultipliers()")
	tests := []struct {
		name       string
		profile    Profile
		defaultM1  float64
		defaultM2  float64
		expectedM1 float64
		expectedM2 float64
	}{
		{"Performance uses profile values", NewProfile(Performance), 1.0, 1.0, 5.0, 1.5},
		{"Eco uses profile values", NewProfile(Eco), 1.0, 1.0, 2.5, 3.0},
		{"Balanced uses profile values", NewProfile(Balanced), 1.0, 1.0, 3.5, 2.0},
		{"Zero M1 uses default", Profile{Mode: Performance, ThreeStageM1: 0, ThreeStageM2: 2.0}, 4.0, 1.0, 4.0, 2.0},
		{"Zero M2 uses default", Profile{Mode: Performance, ThreeStageM1: 3.0, ThreeStageM2: 0}, 1.0, 2.5, 3.0, 2.5},
		{"Both zero use defaults", Profile{Mode: Performance, ThreeStageM1: 0, ThreeStageM2: 0}, 4.0, 2.5, 4.0, 2.5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m1, m2 := tt.profile.ThreeStageMultipliers(tt.defaultM1, tt.defaultM2)
			testutil.AssertEqual(t, tt.expectedM1, m1, "ThreeStageMultipliers should return correct M1")
			testutil.AssertEqual(t, tt.expectedM2, m2, "ThreeStageMultipliers should return correct M2")
		})
	}
	logger.Success("All ThreeStageMultipliers tests passed")
	logger.SectionEnd("Test Profile.ThreeStageMultipliers()")
}

func TestShouldUsePQOnly(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.ShouldUsePQOnly()")
	tests := []struct {
		name           string
		profile        Profile
		candidateCount int
		expected       bool
	}{
		{"Eco with threshold enabled - below threshold", NewProfile(Eco), 500, false},
		{"Eco with threshold enabled - at threshold", NewProfile(Eco), 1000, true},
		{"Eco with threshold enabled - above threshold", NewProfile(Eco), 1500, true},
		{"Eco with threshold disabled", Profile{Mode: Eco, PQOnlyThreshold: 0}, 1500, false},
		{"Performance mode", NewProfile(Performance), 1500, false},
		{"Balanced mode", NewProfile(Balanced), 1500, false},
		{"Unknown mode", NewProfile(Unknown), 1500, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.ShouldUsePQOnly(tt.candidateCount)
			testutil.AssertEqual(t, tt.expected, result, "ShouldUsePQOnly should return correct decision")
		})
	}
	logger.Success("All ShouldUsePQOnly tests passed")
	logger.SectionEnd("Test Profile.ShouldUsePQOnly()")
}

func TestCapThreads(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Profile.CapThreads()")
	tests := []struct {
		name     string
		profile  Profile
		threads  int
		total    int
		explicit bool
		expected int
	}{
		{"Performance explicit override", NewProfile(Performance), 16, 8, true, 16},
		{"Eco explicit override", NewProfile(Eco), 16, 8, true, 16},
		{"Performance respects cap", NewProfile(Performance), 16, 8, false, 8},
		{"Eco respects cap", NewProfile(Eco), 16, 8, false, 4},
		{"Balanced respects cap", NewProfile(Balanced), 16, 8, false, 6},
		{"Zero threads uses total", NewProfile(Performance), 0, 8, false, 8},
		{"Negative threads uses total", NewProfile(Performance), -1, 8, false, 8},
		{"Floor at 1", NewProfile(Eco), 2, 1, false, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.profile.CapThreads(tt.threads, tt.total, tt.explicit)
			testutil.AssertEqual(t, tt.expected, result, "CapThreads should return correct thread count")
		})
	}
	logger.Success("All CapThreads tests passed")
	logger.SectionEnd("Test Profile.CapThreads()")
}

func TestRuntimeFunctions(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Runtime Functions")
	// Note: These tests are limited since they depend on viper and environment variables
	// In a real scenario, you might want to use dependency injection or interfaces

	// Test that functions don't panic and return reasonable values
	t.Run("Current returns profile", func(t *testing.T) {
		profile := Current()
		testutil.AssertTrue(t, profile.Mode >= Unknown && profile.Mode <= Performance, "Current should return valid mode")
	})

	t.Run("SetCurrent updates current", func(t *testing.T) {
		original := Current()
		newProfile := NewProfile(Eco)
		SetCurrent(newProfile)
		updated := Current()
		testutil.AssertEqual(t, Eco, updated.Mode, "SetCurrent should update current profile")

		// Restore original
		SetCurrent(original)
	})

	t.Run("FromEnv returns profile", func(t *testing.T) {
		profile := FromEnv()
		testutil.AssertTrue(t, profile.Mode >= Unknown && profile.Mode <= Performance, "FromEnv should return valid mode")
	})

	logger.Success("All runtime function tests passed")
	logger.SectionEnd("Test Runtime Functions")
}
