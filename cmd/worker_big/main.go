// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_big implements a heavyweight-model worker in Fluxibri's multi-tier inference system.
//
// This worker handles the "big" tier operations (13B+ models) for complex inference tasks
// that require larger models to produce high-quality responses. It serves as the final
// escalation tier in cascade routing.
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
	runner, err := runner.NewRunner("big")
	if err != nil {
		log.Fatalf("Failed to create big runner: %v", err)
	}

	if err := runner.Run(context.Background()); err != nil {
		log.Fatalf("Big worker failed: %v", err)
	}
}
