// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestComputeIVFParams_AutoMode(t *testing.T) {
	cfg := DefaultConfig()

	tests := []struct {
		name          string
		n             int
		expectedNList int
		expectedRange [2]int // Min/max for nProbe
	}{
		{"Small corpus (10k)", 10000, 400, [2]int{50, 51}},
		{"Medium corpus (100k)", 100000, 1264, [2]int{158, 159}}, // 4*sqrt(100000) = 1264.9 → 1264
		{"Large corpus (1M)", 1000000, 4000, [2]int{500, 501}},
		{"Very large (10M, capped)", 10000000, 8000, [2]int{1000, 1001}},
		{"Tiny corpus (min bound)", 100, 100, [2]int{32, 33}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := testutil.NewLogger(t)
			perf := testutil.NewPerformanceTracker(t)
			defer func() { logger.Summary(); perf.Report() }()

			logger.SectionStart("Compute Parameters")
			params := ComputeIVFParams(tt.n, cfg)
			logger.SectionEnd("Compute Parameters")

			logger.SectionStart("Validate NList")
			testutil.AssertEqual(t, tt.expectedNList, params.NList, "NList parameter")
			logger.SectionEnd("Validate NList")

			logger.SectionStart("Validate NProbe Range")
			testutil.AssertTrue(t, params.NProbe >= tt.expectedRange[0] && params.NProbe <= tt.expectedRange[1],
				"NProbe in expected range [%d, %d], got %d", tt.expectedRange[0], tt.expectedRange[1], params.NProbe)
			logger.Success("IVF parameters computed correctly")
			logger.SectionEnd("Validate NProbe Range")
		})
	}
}

func TestComputeIVFParams_EnvOverride(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Config")
	cfg := &Config{
		YIndexNList:  2000,
		YIndexNProbe: 256,
	}
	logger.SectionEnd("Setup Config")

	logger.SectionStart("Compute Parameters")
	params := ComputeIVFParams(1000000, cfg)
	logger.SectionEnd("Compute Parameters")

	logger.SectionStart("Validate Overrides")
	testutil.AssertEqual(t, 2000, params.NList, "overridden NList")
	testutil.AssertEqual(t, 256, params.NProbe, "overridden NProbe")
	logger.Success("Environment overrides applied correctly")
	logger.SectionEnd("Validate Overrides")
}

func TestComputeIVFParams_PartialOverride(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Config")
	// User specifies NList but not NProbe → auto-compute NProbe
	cfg := &Config{
		YIndexNList:  3000,
		YIndexNProbe: 0, // Not specified
	}
	logger.SectionEnd("Setup Config")

	logger.SectionStart("Compute Parameters")
	params := ComputeIVFParams(1000000, cfg)
	logger.SectionEnd("Compute Parameters")

	logger.SectionStart("Validate Partial Override")
	testutil.AssertEqual(t, 3000, params.NList, "specified NList")
	expectedNProbe := 375 // 3000/8
	testutil.AssertEqual(t, expectedNProbe, params.NProbe, "auto-computed NProbe")
	logger.Success("Partial override with auto-computation works correctly")
	logger.SectionEnd("Validate Partial Override")
}

func TestComputeNProbe(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Cases")
	tests := []struct {
		nlist    int
		expected int
	}{
		{100, 32},    // Min bound (100/8=12 < 32)
		{256, 32},    // Still min bound
		{512, 64},    // 512/8 = 64
		{1000, 125},  // 1000/8 = 125
		{4000, 500},  // 4000/8 = 500
		{8000, 1000}, // 8000/8 = 1000
		{32, 32},     // nProbe = nList (capped)
	}
	logger.SectionEnd("Setup Test Cases")

	logger.SectionStart("Test NProbe Computation")
	for _, tt := range tests {
		got := computeNProbe(tt.nlist)
		testutil.AssertEqual(t, tt.expected, got, "computeNProbe(%d)", tt.nlist)
	}
	logger.Success("All NProbe computations correct")
	logger.SectionEnd("Test NProbe Computation")
}

func TestShouldUseIVF(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Cases")
	tests := []struct {
		n        int
		expected bool
	}{
		{100, false},
		{1000, false},
		{9999, false},
		{10000, true},
		{100000, true},
		{1000000, true},
	}
	logger.SectionEnd("Setup Test Cases")

	logger.SectionStart("Test IVF Decision Logic")
	for _, tt := range tests {
		got := ShouldUseIVF(tt.n)
		testutil.AssertEqual(t, tt.expected, got, "ShouldUseIVF(%d)", tt.n)
	}
	logger.Success("IVF decision logic works correctly")
	logger.SectionEnd("Test IVF Decision Logic")
}

func TestComputeIVFStats(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Parameters")
	cfg := DefaultConfig()
	n := 1000000
	params := ComputeIVFParams(n, cfg)
	logger.SectionEnd("Setup Parameters")

	logger.SectionStart("Compute Stats")
	stats := ComputeIVFStats(n, params, cfg)
	logger.SectionEnd("Compute Stats")

	logger.SectionStart("Validate Stats")
	testutil.AssertEqual(t, n, stats.CorpusSize, "corpus size")
	testutil.AssertTrue(t, stats.SearchRatio > 0 && stats.SearchRatio <= 1, "search ratio in valid range")
	testutil.AssertTrue(t, stats.AvgClusterSize > 0, "average cluster size positive")
	testutil.AssertTrue(t, stats.IVFEnabled, "IVF enabled for large corpus")
	testutil.AssertTrue(t, stats.ConfigSource != "", "config source set")
	testutil.AssertTrue(t, stats.OptimizationTip != "", "optimization tip set")
	logger.Success("IVF statistics computed correctly")
	logger.SectionEnd("Validate Stats")

	logger.SectionStart("Log Stats")
	t.Logf("IVF Stats for %d vectors:", n)
	t.Logf("  NList: %d, NProbe: %d", stats.NList, stats.NProbe)
	t.Logf("  SearchRatio: %.1f%%", stats.SearchRatio*100)
	t.Logf("  AvgClusterSize: %.0f", stats.AvgClusterSize)
	t.Logf("  SearchSetSize: %.0f candidates", stats.SearchSetSize)
	t.Logf("  Tip: %s", stats.OptimizationTip)
	logger.SectionEnd("Log Stats")
}

func TestComputeIVFStats_SmallCorpus(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Small Corpus")
	cfg := DefaultConfig()
	n := 1000 // Below IVF threshold
	logger.SectionEnd("Setup Small Corpus")

	logger.SectionStart("Compute Parameters and Stats")
	params := ComputeIVFParams(n, cfg)
	stats := ComputeIVFStats(n, params, cfg)
	logger.SectionEnd("Compute Parameters and Stats")

	logger.SectionStart("Validate IVF Disabled")
	testutil.AssertFalse(t, stats.IVFEnabled, "IVF disabled for small corpus")
	logger.Success("IVF correctly disabled for corpus < 10k")
	logger.SectionEnd("Validate IVF Disabled")
}

func TestComputeIVFStats_WithOverride(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Override Config")
	cfg := &Config{
		YIndexNList:  5000,
		YIndexNProbe: 500,
	}
	n := 1000000
	logger.SectionEnd("Setup Override Config")

	logger.SectionStart("Compute Parameters and Stats")
	params := ComputeIVFParams(n, cfg)
	stats := ComputeIVFStats(n, params, cfg)
	logger.SectionEnd("Compute Parameters and Stats")

	logger.SectionStart("Validate Config Source")
	testutil.AssertEqual(t, "env override (WARP_Y_INDEX_NLIST)", stats.ConfigSource, "config source indicates override")
	logger.Success("Config source correctly indicates environment override")
	logger.SectionEnd("Validate Config Source")
}

// Benchmark IVF parameter computation
func BenchmarkComputeIVFParams(b *testing.B) {
	cfg := DefaultConfig()
	n := 1000000

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ComputeIVFParams(n, cfg)
	}
}

func BenchmarkComputeIVFStats(b *testing.B) {
	cfg := DefaultConfig()
	n := 1000000
	params := ComputeIVFParams(n, cfg)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ComputeIVFStats(n, params, cfg)
	}
}

// Integration test: Config + IVF params together
func TestIntegration_ConfigAndIVF(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Viper Config")
	viper.Reset()
	viper.Set("WARP_Y_INDEX_NLIST", "3000")
	viper.Set("WARP_CANDIDATE_MULTIPLIER", "10")
	t.Cleanup(viper.Reset)
	logger.SectionEnd("Setup Viper Config")

	logger.SectionStart("Load Config and Compute Parameters")
	cfg := LoadConfig()
	params := ComputeIVFParams(1000000, cfg)
	logger.SectionEnd("Load Config and Compute Parameters")

	logger.SectionStart("Validate Configuration")
	testutil.AssertEqual(t, 10, cfg.CandidateMultiplier, "candidate multiplier from config")
	testutil.AssertEqual(t, 3000, params.NList, "NList respects config")
	logger.SectionEnd("Validate Configuration")

	logger.SectionStart("Compute and Log Stats")
	stats := ComputeIVFStats(1000000, params, cfg)
	t.Logf("Integration test results:")
	t.Logf("  CandidateMultiplier: %d", cfg.CandidateMultiplier)
	t.Logf("  NList: %d, NProbe: %d", stats.NList, stats.NProbe)
	t.Logf("  Config source: %s", stats.ConfigSource)
	logger.Success("Integration test completed successfully")
	logger.SectionEnd("Compute and Log Stats")
}
