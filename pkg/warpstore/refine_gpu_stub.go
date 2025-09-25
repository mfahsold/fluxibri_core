// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_cuda

package warpstore

import "fmt"

// RefineGPU attempts a GPU-backed refinement (Cb/Cr decode + re-rank).
// On builds without memvid_cuda, it reports unavailability and does nothing.
// Returns (ids, usedGPU, error).
func (s *Store) RefineGPU(query []float32, ids []int, k int) ([]int, bool, error) {
    return nil, false, fmt.Errorf("warpstore: gpu refine unavailable (build without memvid_cuda)")
}

