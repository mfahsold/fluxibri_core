// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_big implements a heavyweight-model worker in Fluxibri's multi-tier inference system.
//
// This worker handles the "big" tier operations (13B+ models) for complex inference tasks
// that require larger models to produce high-quality responses. It serves as the final
// escalation tier in cascade routing.
package main

import (
	"context"

	"github.com/mfahsold/fluxibri_core/pkg/workerbase"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
)

// Custom setup for worker_big to handle backend override - now handled by BaseWorker
// This function is kept for API compatibility but can be simplified
func BigWorkerSetup(ctx context.Context, creds credentials.TransportCredentials) error {
	// Backend override is now handled centrally in BaseWorker.Run()
	return nil
}

func main() {
	// Create the base worker with big tier configuration
	worker := workerbase.New("big").
		WithModelEnv("BIG_MODEL_PATH").
		WithQueueEnv("JOB_QUEUE_BIG").
		WithDefaultQueue("jobs.big").
		WithModels([]string{viper.GetString("BIG_MODEL_REPO")}).
		WithCustomSetup(BigWorkerSetup)

	// Run the worker with the base implementation
	if err := worker.Run(context.Background(), ""); err != nil {
		panic(err) // Simplified since BaseWorker handles logging already
	}
}
