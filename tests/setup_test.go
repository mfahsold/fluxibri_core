// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"os"
	"testing"
)

// RequireLlamaLib ensures `libllama.a` exists or offers to build it on demand.
// When the archive is missing and the user declines, the test is skipped.

// TestCGOEnabled warns when CGO is disabled for the test suite.
func TestCGOEnabled(t *testing.T) {
	if os.Getenv("CGO_ENABLED") == "0" {
		t.Log("CGO is disabled; enable it with 'export CGO_ENABLED=1' to avoid build issues")
	}
}
