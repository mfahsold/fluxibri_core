// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_small implements a small-model worker in Fluxibri's multi-tier inference system.
//
// This worker handles the "small" tier operations (7B-13B models) with configurable
// backend selection via FLUXIBRI_BACKEND and supports tier-based cascade routing
// within the orchestrated system.
//
// Migration: This worker now uses the new pkg/worker framework for improved DRY compliance
// while preserving all existing functionality and performance characteristics.
package main

import (
	"context"
	"log"

	"github.com/mfahsold/fluxibri_core/pkg/worker/runner"
)

func main() {
	// Use new unified worker framework
	runner, err := runner.NewRunner("small")
	if err != nil {
		log.Fatalf("Failed to create small runner: %v", err)
	}

	if err := runner.Run(context.Background()); err != nil {
		log.Fatalf("Small worker failed: %v", err)
	}
}
