// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package testhelpers

import "os"
import "testing"

// SkipIfCI skips the test when running in a CI environment.
func SkipIfCI(t *testing.T) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Skip("CI environment")
	}
}
