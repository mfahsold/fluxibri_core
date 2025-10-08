// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// This smoke test exercises the RefineGPU interface shape without requiring
// CUDA at build time. On non-CUDA builds we expect an unavailable error.
func TestSmokeWarpRefineGPUUnavailable(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Warp GPU Refine Smoke Test Setup")
	// Build a minimal valid store with multiple embeddings
	embeds := [][]float32{
		{0, 0, 0, 0},
		{1, 0, 0, 0},
		{0, 1, 0, 0},
		{0, 0, 1, 0},
		{0, 0, 0, 1},
	}
	logger.Metric("embeddings_count", len(embeds), "count")
	logger.Metric("embedding_dimensions", len(embeds[0]), "dimensions")

	s, err := warpstore.Build("", embeds)
	testutil.AssertNoError(t, err, "building warpstore")
	logger.Success("Warpstore built successfully")

	logger.SectionEnd("Warp GPU Refine Smoke Test Setup")

	logger.SectionStart("Warp GPU Refine Execution")
	_, used, err := s.RefineGPU([]float32{0, 0, 0, 0}, []int{0}, 1)
	if err == nil && !used {
		// Fallback path returned OK (e.g., stub maps to CPU). Acceptable.
		logger.Success("GPU refine fell back to CPU successfully")
		logger.SectionEnd("Warp GPU Refine Execution")
		return
	}
	testutil.AssertError(t, err, "expected RefineGPU to report unavailability")
	logger.Success("GPU refine correctly reported unavailability")

	logger.SectionEnd("Warp GPU Refine Execution")
}
