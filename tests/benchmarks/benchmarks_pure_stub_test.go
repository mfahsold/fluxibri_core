//go:build !integration

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package benchmarks_test

import "testing"

func TestBenchmarksIntegrationOnly(t *testing.T) {
	t.Skip("benchmark regression guard runs with the integration build tag")
}
