// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_small implements a small-model worker in Fluxibri's multi-tier inference system.
//
// This worker handles the "small" tier operations (7B-13B models) with configurable
// backend selection via FLUXIBRI_BACKEND and supports tier-based cascade routing
// within the orchestrated system.
package main

import (
	"context"

	"github.com/mfahsold/fluxibri_core/pkg/workerbase"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
)

// Custom setup for worker_small to handle backend override - now handled by BaseWorker
// This function is kept for API compatibility but can be simplified
func SmallWorkerSetup(ctx context.Context, creds credentials.TransportCredentials) error {
	// Backend override is now handled centrally in BaseWorker.Run()
	return nil
}

func main() {
	// Create the base worker with small tier configuration
	worker := workerbase.New("small").
		WithModelEnv("SMALL_MODEL_PATH").
		WithAltModelEnv("MICRO_MODEL_PATH").
		WithQueueEnv("JOB_QUEUE_SMALL").
		WithDefaultQueue("jobs.small").
		WithModels([]string{viper.GetString("SMALL_MODEL_REPO")}).
		WithCustomSetup(SmallWorkerSetup)

	// Run the worker with the base implementation
	if err := worker.Run(context.Background(), ""); err != nil {
		panic(err) // Simplified since BaseWorker handles logging already
	}
}
