// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_vaapi

package memvid

import "fmt"

func ProbeVAAPIZeroCopy(string, int) (*CUDAHWProbe, error) {
    return nil, fmt.Errorf("memvid: VAAPI HW decode PoC not built (enable -tags memvid_vaapi)")
}

