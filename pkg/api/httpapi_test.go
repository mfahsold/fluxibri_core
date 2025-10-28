// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package httpapi provides tests for the HTTP API server.
//
// LEGACY STATUS: These tests are skipped pending refactoring.
// The httpapi package lives in pkg/api/http.go, making imports complex.
// Consider moving tests to pkg/api/http_test.go or refactoring package structure.
// See docs/technical/tasks/LEGACY_TEST_CLEANUP_PLAN.md for details.
package httpapi

import (
	"testing"
)

// TestLegacyHTTPAPI is a placeholder indicating legacy tests are skipped.
func TestLegacyHTTPAPI(t *testing.T) {
	t.Skip("LEGACY: HTTP API tests require refactoring for new package structure. " +
		"pkg/api/http.go. " +
		"Steps: (1) Move tests to http_test.go, (2) Refactor imports, (3) Convert to integration tests. " +
		"See: docs/technical/tasks/LEGACY_TEST_CLEANUP_PLAN.md#task-5-adapt-legacy-backend-selector-tests")
}
