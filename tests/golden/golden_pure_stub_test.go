//go:build !integration

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package golden_test

import "testing"

func TestGoldenRequiresIntegration(t *testing.T) {
	t.Skip("golden retrieval tests require the integration build tag")
}
