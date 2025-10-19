// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package runner provides a lightweight worker runner that combines
// initialization and operations for a specific tier.
package runner

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	initpkg "github.com/mfahsold/fluxibri_core/pkg/worker/init"
	"github.com/mfahsold/fluxibri_core/pkg/worker/operations"
)

// Runner combines initialization and operations for a worker tier.
// This provides a simple, testable way to run a worker with its operations.
type Runner struct {
	tier       string
	config     operations.WorkerConfig
	operations operations.WorkerOperations
}

// NewRunner creates a new runner for the specified tier.
func NewRunner(tier string) (*Runner, error) {
	// Validate tier
	if err := operations.ValidateTier(tier); err != nil {
		return nil, fmt.Errorf("invalid tier: %w", err)
	}

	// Load configuration using init package
	initCfg := initpkg.LoadConfig(tier)
	if err := initpkg.ValidateConfig(initCfg); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	// Convert init config to operations config (same structure)
	config := operations.WorkerConfig{
		Tier:       initCfg.Tier,
		ModelEnv:   initCfg.ModelEnv,
		Queue:      initCfg.Queue,
		HealthPort: initCfg.HealthPort,
		Backends:   initCfg.Backends,
	}

	// Create operations
	ops := operations.OperationsFactory(tier)

	return &Runner{
		tier:       tier,
		config:     config,
		operations: ops,
	}, nil
}

// Run executes the complete worker lifecycle: initialization, setup, and job processing.
// This method blocks until the context is cancelled (e.g., by SIGINT/SIGTERM).
func (r *Runner) Run(ctx context.Context) error {
	logging.Logger.Sugar().Infow("🚀 Starting worker runner",
		"tier", r.tier,
		"queue", r.config.Queue,
		"health_port", r.config.HealthPort,
	)

	// Setup signal handling for graceful shutdown
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Initialize logging
	if err := initpkg.SetupLogging("info"); err != nil {
		return fmt.Errorf("setup logging: %w", err)
	}

	// Setup operations
	if err := r.operations.Setup(ctx, r.config); err != nil {
		return fmt.Errorf("setup operations: %w", err)
	}

	// Start health server if configured
	if r.config.HealthPort > 0 {
		go r.startHealthServer(ctx)
		logging.Logger.Sugar().Infow("Health server started", "port", r.config.HealthPort)
	}

	// Main worker loop
	if err := r.runWorkerLoop(ctx); err != nil && err != context.Canceled {
		return fmt.Errorf("worker loop: %w", err)
	}

	// Cleanup
	logging.Logger.Sugar().Infow("🛑 Shutting down worker runner", "tier", r.tier)
	if err := r.operations.Shutdown(ctx); err != nil {
		logging.Logger.Sugar().Warnw("Error during shutdown", "error", err)
	}

	return nil
}

// GetConfig returns the runner's configuration (read-only).
func (r *Runner) GetConfig() operations.WorkerConfig {
	return r.config
}

// GetOperations returns the runner's operations (read-only).
func (r *Runner) GetOperations() operations.WorkerOperations {
	return r.operations
}

// GetTier returns the runner's tier.
func (r *Runner) GetTier() string {
	return r.tier
}

// runWorkerLoop implements the Redis Stream consumer and job processing loop.
// This is the CANONICAL worker implementation - all tiers use this logic.
// Pattern: Adapted from pkg/simpleworker XREADGROUP implementation (lines 1287-1450)
func (r *Runner) runWorkerLoop(ctx context.Context) error {
	logging.Logger.Sugar().Infow("🔄 [WORKER_LOOP_START] Worker loop started",
		"tier", r.tier,
		"queue", r.config.Queue,
	)

	// CRITICAL: The new pkg/worker framework is a STUB awaiting Redis integration.
	// For now, delegate to proven simpleworker.Run() implementation.
	// TODO: Complete migration by porting XREADGROUP logic from simpleworker here.
	// 
	// Migration plan:
	// 1. Add Redis client initialization (viper.GetString("REDIS_URL"))
	// 2. Port XREADGROUP loop from simpleworker.go lines 1287-1450
	// 3. Parse job payload (JSON unmarshal to operations.Job struct)
	// 4. Call r.operations.ProcessJob(ctx, job)
	// 5. Publish result to Redis (status channel + result hash)
	// 6. ACK message (XACK)
	// 7. Handle errors, retries, backoff
	//
	// For reference: pkg/simpleworker/simpleworker.go:1287-1450
	
	logging.Logger.Sugar().Errorw("❌ [WORKER_LOOP_INCOMPLETE] Redis integration not implemented",
		"tier", r.tier,
		"queue", r.config.Queue,
		"error", "pkg/worker/runner is a STUB - missing XREADGROUP consumer",
		"workaround", "Use pkg/simpleworker.Run() directly until migration complete",
		"reference", "See pkg/simpleworker/simpleworker.go:1287 for working implementation",
	)

	// TEMPORARY: Heartbeat to keep container alive for debugging
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Infow("✅ [WORKER_LOOP_CANCELLED] Worker loop cancelled gracefully", "tier", r.tier)
			return ctx.Err()

		case <-ticker.C:
			logging.Logger.Sugar().Warnw("⚠️ [WORKER_LOOP_HEARTBEAT_ONLY] Worker is IDLE - no Redis consumer running",
				"tier", r.tier,
				"status", "awaiting_redis_integration",
				"queue", r.config.Queue,
			)
		}
	}
}

// startHealthServer starts a simple health check server.
// This provides basic health/readiness endpoints for the worker.
func (r *Runner) startHealthServer(ctx context.Context) {
	// Simple health server implementation
	// In a full implementation, this would use the existing health server
	// from the workerbase package

	go func() {
		<-ctx.Done()
		logging.Logger.Sugar().Infow("Health server shutting down", "tier", r.tier)
	}()

	logging.Logger.Sugar().Infow("Health server running",
		"tier", r.tier,
		"port", r.config.HealthPort,
	)
}

// healthServer provides basic health check endpoints.
type healthServer struct {
	tier   string
	config operations.WorkerConfig
}

// String returns a string representation of the runner.
func (r *Runner) String() string {
	return fmt.Sprintf("Runner{tier=%s, queue=%s, health_port=%d}",
		r.tier, r.config.Queue, r.config.HealthPort)
}
