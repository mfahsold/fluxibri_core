// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_nvml

package memvid

import "fmt"

// buildNVMLSampler is available when built with -tags memvid_nvml.
func buildNVMLSampler() (energySampler, string, uint64, error) {
    return nil, "", 0, fmt.Errorf("memvid: NVML sampler not built (enable -tags memvid_nvml)")
}

