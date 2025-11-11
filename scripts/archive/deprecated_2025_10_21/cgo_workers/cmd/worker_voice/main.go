//go:build ignore
//go:build ignore
//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_voice implements voice processing for Fluxibri's multi-tier inference system.
//
// This worker handles voice input processing and transcription using configurable
// backend support. It serves as a specialized tier in the cascade routing system
// for voice-to-text operations.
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
	runner, err := runner.NewRunner("voice")
	if err != nil {
		log.Fatalf("Failed to create voice runner: %v", err)
	}

	if err := runner.Run(context.Background()); err != nil {
		log.Fatalf("Voice worker failed: %v", err)
	}
}
