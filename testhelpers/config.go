// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package testhelpers

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

// LoadConfig sets test defaults and loads the configuration.
func LoadConfig(t *testing.T) {
	t.Helper()
	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	config.Load()
}
