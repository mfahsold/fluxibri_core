// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import "github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"

// normalizeEnergyMode maps user-provided strings onto the canonical energy.Mode
// enum, defaulting to Balanced when the value is missing or invalid.
func normalizeEnergyMode(mode string) energy.Mode {
	if parsed := energy.Parse(mode); parsed != energy.Unknown {
		return parsed
	}
	return energy.Balanced
}
