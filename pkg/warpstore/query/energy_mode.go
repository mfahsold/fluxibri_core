// SPDX-FileCopyrightText: 2025 The Fluxibri_Core Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package query

import "strings"

// normalizeEnergyMode trims whitespace and lowercases energy-mode labels so that
// downstream switches can rely on a canonical value.
func normalizeEnergyMode(mode string) string {
	return strings.ToLower(strings.TrimSpace(mode))
}
