// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !memvid_levelzero

package memvid

import "fmt"

// buildLevelZeroSampler is available when built with -tags memvid_levelzero.
func buildLevelZeroSampler() (energySampler, string, uint64, error) {
    return nil, "", 0, fmt.Errorf("memvid: Level Zero sampler not built (enable -tags memvid_levelzero)")
}

