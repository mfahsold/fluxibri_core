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
	cfg := &Config{
		YIndexNList:  2000,
		YIndexNProbe: 256,
	}

	params := ComputeIVFParams(1000000, cfg)

	if params.NList != 2000 {
		t.Errorf("Expected overridden NList=2000, got %d", params.NList)
	}
	if params.NProbe != 256 {
		t.Errorf("Expected overridden NProbe=256, got %d", params.NProbe)
	}
}

func TestComputeIVFParams_PartialOverride(t *testing.T) {
	// User specifies NList but not NProbe → auto-compute NProbe
	cfg := &Config{
		YIndexNList:  3000,
		YIndexNProbe: 0, // Not specified
	}

	params := ComputeIVFParams(1000000, cfg)

	if params.NList != 3000 {
		t.Errorf("Expected NList=3000, got %d", params.NList)
	}

	expectedNProbe := 375 // 3000/8
	if params.NProbe != expectedNProbe {
		t.Errorf("Expected auto-computed NProbe=%d, got %d", expectedNProbe, params.NProbe)
	}
}

func TestComputeNProbe(t *testing.T) {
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

	for _, tt := range tests {
		got := computeNProbe(tt.nlist)
		if got != tt.expected {
			t.Errorf("computeNProbe(%d): expected %d, got %d", tt.nlist, tt.expected, got)
		}
	}
}

func TestShouldUseIVF(t *testing.T) {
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

	for _, tt := range tests {
		got := ShouldUseIVF(tt.n)
		if got != tt.expected {
			t.Errorf("ShouldUseIVF(%d): expected %v, got %v", tt.n, tt.expected, got)
		}
	}
}

func TestComputeIVFStats(t *testing.T) {
	cfg := DefaultConfig()
	n := 1000000
	params := ComputeIVFParams(n, cfg)

	stats := ComputeIVFStats(n, params, cfg)

	if stats.CorpusSize != n {
		t.Errorf("CorpusSize: expected %d, got %d", n, stats.CorpusSize)
	}

	if stats.SearchRatio <= 0 || stats.SearchRatio > 1 {
		t.Errorf("SearchRatio out of range: %f", stats.SearchRatio)
	}

	if stats.AvgClusterSize <= 0 {
		t.Errorf("AvgClusterSize should be positive, got %f", stats.AvgClusterSize)
	}

	if !stats.IVFEnabled {
		t.Error("IVF should be enabled for 1M corpus")
	}

	if stats.ConfigSource == "" {
		t.Error("ConfigSource should be set")
	}

	if stats.OptimizationTip == "" {
		t.Error("OptimizationTip should be set")
	}

	t.Logf("IVF Stats for %d vectors:", n)
	t.Logf("  NList: %d, NProbe: %d", stats.NList, stats.NProbe)
	t.Logf("  SearchRatio: %.1f%%", stats.SearchRatio*100)
	t.Logf("  AvgClusterSize: %.0f", stats.AvgClusterSize)
	t.Logf("  SearchSetSize: %.0f candidates", stats.SearchSetSize)
	t.Logf("  Tip: %s", stats.OptimizationTip)
}

func TestComputeIVFStats_SmallCorpus(t *testing.T) {
	cfg := DefaultConfig()
	n := 1000 // Below IVF threshold

	params := ComputeIVFParams(n, cfg)
	stats := ComputeIVFStats(n, params, cfg)

	if stats.IVFEnabled {
		t.Error("IVF should be disabled for corpus < 10k")
	}
}

func TestComputeIVFStats_WithOverride(t *testing.T) {
	cfg := &Config{
		YIndexNList:  5000,
		YIndexNProbe: 500,
	}
	n := 1000000

	params := ComputeIVFParams(n, cfg)
	stats := ComputeIVFStats(n, params, cfg)

	if stats.ConfigSource != "env override (WARP_Y_INDEX_NLIST)" {
		t.Errorf("ConfigSource should indicate env override, got %s", stats.ConfigSource)
	}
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
	viper.Reset()
	viper.Set("WARP_Y_INDEX_NLIST", "3000")
	viper.Set("WARP_CANDIDATE_MULTIPLIER", "10")
	t.Cleanup(viper.Reset)

	cfg := LoadConfig()
	params := ComputeIVFParams(1000000, cfg)

	if cfg.CandidateMultiplier != 10 {
		t.Errorf("Config loading failed: CandidateMultiplier=%d", cfg.CandidateMultiplier)
	}

	if params.NList != 3000 {
		t.Errorf("IVF params not respecting config: NList=%d", params.NList)
	}

	stats := ComputeIVFStats(1000000, params, cfg)
	t.Logf("Integration test results:")
	t.Logf("  CandidateMultiplier: %d", cfg.CandidateMultiplier)
	t.Logf("  NList: %d, NProbe: %d", stats.NList, stats.NProbe)
	t.Logf("  Config source: %s", stats.ConfigSource)
}
