// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
    "testing"
    "github.com/mfahsold/llm_local/pkg/warpstore"
)

// This smoke test exercises the RefineGPU interface shape without requiring
// CUDA at build time. On non-CUDA builds we expect an unavailable error.
func TestSmokeWarpRefineGPUUnavailable(t *testing.T) {
    // Build a minimal valid store with multiple embeddings
    embeds := [][]float32{
        {0, 0, 0, 0},
        {1, 0, 0, 0},
        {0, 1, 0, 0},
        {0, 0, 1, 0},
        {0, 0, 0, 1},
    }
    s, err := warpstore.Build("", embeds)
    if err != nil { t.Fatalf("build store: %v", err) }
    _, used, err := s.RefineGPU([]float32{0,0,0,0}, []int{0}, 1)
    if err == nil && !used {
        // Fallback path returned OK (e.g., stub maps to CPU). Acceptable.
        return
    }
    if err == nil {
        t.Fatalf("expected RefineGPU to report unavailability")
    }
}
