// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build memvid_cuda

package warpstore

// NOTE: This is a placeholder to prepare the GPU path interface. The initial
// implementation will reconstruct candidates on device via memvid hwdecode and
// an in-GPU (I)DCT, then re-rank K'->K. For now it simply falls back to the
// CPU refine while reporting usedGPU=false so callers know this is not active.

func (s *Store) RefineGPU(query []float32, ids []int, k int) ([]int, bool, error) {
    out, err := s.Refine(query, ids, k)
    return out, false, err
}

