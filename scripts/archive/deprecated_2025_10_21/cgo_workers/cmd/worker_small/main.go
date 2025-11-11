//go:build ignore
//go:build ignore
//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_small implements a small-model worker in Fluxibri's multi-tier inference system.
//
// This worker handles the "small" tier operations (7B-13B models) with configurable
// backend selection via FLUXIBRI_BACKEND and supports tier-based cascade routing
// within the orchestrated system.
//
// CRITICAL: This worker uses pkg/simpleworker (proven Redis XREADGROUP implementation)
// until pkg/worker/runner migration is complete. See AGENTS.md for details.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/spf13/viper"
)

func RunE() error {
	// Load configuration
	if err := config.LoadAll(); err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	// Initialize logging
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("failed to initialize logging: %w", err)
	}

	// Load TLS credentials
	creds, err := grpcutil.ClientTransportCredentials("orchestrator:9000")
	if err != nil {
		return fmt.Errorf("failed to load TLS credentials: %w", err)
	}

	// Run worker
	opts := simpleworker.Options{
		Name:            "worker_small",
		ModelEnv:        "SMALL_MODEL_PATH",
		AltModelEnv:     "WORKER_SMALL_PATH",
		QueueEnv:        "JOB_QUEUE_SMALL",
		DefaultQueue:    "jobs.small",
		Creds:           creds,
		Tier:            "small",
		EnableStreaming: viper.GetBool("ENABLE_STREAMING"),
	}

	ctx := context.Background()
	return simpleworker.Run(ctx, opts, nil)
}

func main() {
	// Load configuration
	if err := config.LoadAll(); err != nil {
		log.Fatalf("❌ [WORKER_SMALL_CONFIG_ERROR] Failed to load configuration: %v", err)
	}

	// Initialize logging BEFORE any Logger.Sugar() calls
	if err := logging.InitFromEnv("info"); err != nil {
		log.Fatalf("❌ [WORKER_SMALL_LOGGING_ERROR] Failed to initialize logging: %v", err)
	}

	logging.Logger.Sugar().Infow("🚀 [WORKER_SMALL_START] Starting small worker",
		"tier", "small",
		"queue_env", "JOB_QUEUE_SMALL",
		"default_queue", "jobs.small",
		"model_env", "SMALL_MODEL_PATH",
		"backend", viper.GetString("FLUXIBRI_BACKEND"),
	)

	// Load TLS credentials from environment (GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE)
	// grpcutil.ClientTransportCredentials() honors WORKER_INSECURE, GRPC_INSECURE, and TLS cert paths
	creds, err := grpcutil.ClientTransportCredentials("orchestrator:9000")
	if err != nil {
		logging.Logger.Sugar().Fatalw("❌ [WORKER_SMALL_TLS_ERROR] Failed to load TLS credentials",
			"error", err.Error(),
		)
	}

	// Use proven simpleworker implementation until pkg/worker/runner migration complete
	// See pkg/worker/runner/runner.go:129 for migration status
	opts := simpleworker.Options{
		Name:            "worker_small",
		ModelEnv:        "SMALL_MODEL_PATH",
		AltModelEnv:     "WORKER_SMALL_PATH",
		QueueEnv:        "JOB_QUEUE_SMALL",
		DefaultQueue:    "jobs.small",
		Creds:           creds, // TLS credentials from environment
		Tier:            "small",
		EnableStreaming: viper.GetBool("ENABLE_STREAMING"),
	}

	logging.Logger.Sugar().Infow("🔧 [WORKER_SMALL_CONFIG] Worker configuration ready",
		"name", opts.Name,
		"queue", opts.DefaultQueue,
		"model_env", opts.ModelEnv,
		"alt_model_env", opts.AltModelEnv,
		"streaming", opts.EnableStreaming,
	)

	// Run the worker (blocks until context done)
	ctx := context.Background()
	logging.Logger.Sugar().Infow("🔄 [WORKER_SMALL_LOOP_START] Starting job processing loop")

	if err := simpleworker.Run(ctx, opts, nil); err != nil && !errors.Is(err, context.Canceled) {
		logging.Logger.Sugar().Fatalw("❌ [WORKER_SMALL_FATAL] Worker loop failed",
			"error", err.Error(),
			"error_type", fmt.Sprintf("%T", err),
			"tier", "small",
		)
	}

	logging.Logger.Sugar().Infow("✅ [WORKER_SMALL_STOP] Small worker shutting down gracefully")
}
