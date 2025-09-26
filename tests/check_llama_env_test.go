// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func TestCheckLlamaEnv(t *testing.T) {
	RequireLlamaEnv(t)
	if err := config.CheckLlamaEnv(context.Background()); err != nil {
		t.Fatal(err)
	}
}
