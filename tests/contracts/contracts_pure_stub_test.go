//go:build !integration

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contracts_test

import "testing"

func TestContractsRequireIntegration(t *testing.T) {
	t.Skip("API/LLM contracts run only with the integration build tag")
}
