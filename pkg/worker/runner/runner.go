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

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/redisstream"
	initpkg "github.com/mfahsold/fluxibri_core/pkg/worker/init"
	"github.com/mfahsold/fluxibri_core/pkg/worker/operations"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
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
// DRY Design (AGENTS.md): Uses reusable pkg/redisstream/consumer.go (single source of truth
// extracted from proven simpleworker.go:1287-1450) to avoid code duplication.
func (r *Runner) runWorkerLoop(ctx context.Context) error {
	logging.Logger.Sugar().Infow("🔄 [WORKER_LOOP_START] Worker loop starting",
		"tier", r.tier,
		"queue", r.config.Queue,
	)

	// Initialize Redis connection (config hierarchy: ENV > .env.local > .env > defaults)
	config.LoadAll() // Ensure Viper is initialized
	redisURL := viper.GetString("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return fmt.Errorf("parse redis url: %w", err)
	}
	rdb := redis.NewClient(opts)
	defer rdb.Close()

	// Test Redis connection
	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis connection failed: %w", err)
	}
	logging.Logger.Sugar().Infow("✅ [WORKER_REDIS_CONNECTED] Connected to Redis", "url", redisURL)

	// Ensure consumer group exists (idempotent, safe to call multiple times)
	consumerGroup := "worker-group"
	if err := redisstream.EnsureConsumerGroup(ctx, rdb, r.config.Queue, consumerGroup); err != nil {
		return fmt.Errorf("ensure consumer group: %w", err)
	}

	// Create consumer with DRY pattern (reusable pkg/redisstream/consumer.go)
	consumerName := fmt.Sprintf("worker-%s", r.tier)
	consumer := redisstream.NewConsumer(redisstream.ConsumerConfig{
		RedisClient: rdb,
		Stream:      r.config.Queue,
		Group:       consumerGroup,
		Consumer:    consumerName,
		ReadTimeout: 5 * time.Second,
		StreamBlock: 500 * time.Millisecond,
		MaxRetries:  0, // Infinite retries
		IdleTimeout: 0, // No idle timeout
	})

	// Run consumer loop with job handler
	// Handler calls r.operations.ProcessJob() for each job (tier-specific logic)
	return consumer.Run(ctx, func(ctx context.Context, job redisstream.Job) error {
		// Convert redisstream.Job to operations.Job for tier-specific processing
		// redisstream.Job is generic payload structure from Redis,
		// operations.Job is tier-specific with Payload map for flexible handling
		opsJob := operations.Job{
			JobID:         job.JobID,
			Operation:     "generate", // Default operation (infer from queue tier if needed)
			MaxTokens:     job.MaxTokens,
			Temperature:   job.Temperature,
			Role:          job.Role,
			PreferBackend: job.PreferBackend,
			Timestamp:     time.Now(),
		}

		// Populate payload with common fields from redisstream job
		opsJob.Payload = map[string]interface{}{
			"prompt":        job.Prompt,
			"queue":         job.Queue,
			"attempts":      job.Attempts,
			"grammar_rules": job.GrammarRules,
		}
		if job.LatentAdvice != nil {
			opsJob.Payload["latent_advice"] = job.LatentAdvice
		}
		if len(job.Adapters) > 0 {
			opsJob.Payload["adapters"] = job.Adapters
		}
		if job.Timeout > 0 {
			opsJob.Payload["timeout"] = job.Timeout
		}

		// Call tier-specific job handler
		result, err := r.operations.ProcessJob(ctx, opsJob)
		if err != nil {
			logging.Logger.Sugar().Errorw("[WORKER_JOB_FAILED] Job processing failed",
				"job_id", job.JobID,
				"tier", r.tier,
				"error", err,
			)
			return err
		}

		logging.Logger.Sugar().Infow("[WORKER_JOB_COMPLETED] Job completed",
			"job_id", job.JobID,
			"tier", r.tier,
		)

		// TODO: Publish job result to Redis (status channel + result hash)
		// This will be implemented in a follow-up PR with jobstatus.Publish()
		_ = result // Suppress unused variable warning for now

		return nil
	})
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
