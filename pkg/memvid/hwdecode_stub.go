// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_cuda

package memvid

import "fmt"

// CUDAHWProbe is returned by the CUDA probe when built with memvid_cuda.
type CUDAHWProbe struct {
    Frames int
    Width  int
    Height int
}

// ProbeCUDAZeroCopy is unavailable in default builds. Enable with -tags memvid_cuda.
func ProbeCUDAZeroCopy(string, int) (*CUDAHWProbe, error) {
    return nil, fmt.Errorf("memvid: CUDA HW decode PoC not built (enable -tags memvid_cuda)")
}

