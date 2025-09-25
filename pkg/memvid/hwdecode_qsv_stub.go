// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_qsv

package memvid

import "fmt"

func ProbeQSVZeroCopy(string, int) (*CUDAHWProbe, error) {
    return nil, fmt.Errorf("memvid: QSV HW decode PoC not built (enable -tags memvid_qsv)")
}

