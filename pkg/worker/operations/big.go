// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package operations provides big worker operations for large model inference.
// This implements high-quality inference using large models (13B+) for complex
// tasks that require maximum quality and capability.
package operations

import (
	"context"
	"fmt"
	"time"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// BigOperations implements WorkerOperations for large model inference.
// This handles complex tasks using large models (13B+) with maximum quality settings.
type BigOperations struct {
	// Core LLM service
	llmService llmservice.Service

	// Configuration
	config WorkerConfig
}

// NewBigOperations creates a new big operations handler.
func NewBigOperations() *BigOperations {
	return &BigOperations{}
}

// Setup initializes the big operations with large model service.
func (b *BigOperations) Setup(ctx context.Context, cfg WorkerConfig) error {
	b.config = cfg

	// Load large model service with high-quality settings
	modelPath := b.getModelPath()
	if modelPath == "" {
		return fmt.Errorf("no model path configured for %s tier", cfg.Tier)
	}

	service, err := llmservice.NewFromEnv(modelPath)
	if err != nil {
		return fmt.Errorf("failed to load large model service: %w", err)
	}

	b.llmService = service

	logging.Logger.Sugar().Infow("BigOperations setup complete",
		"tier", cfg.Tier,
		"model_path", modelPath,
		"service_type", fmt.Sprintf("%T", service),
	)

	return nil
}

// ProcessJob handles a big model job request for high-quality inference.
func (b *BigOperations) ProcessJob(ctx context.Context, job Job) (*Result, error) {
	start := time.Now()

	// Validate job
	if err := ValidateJob(job); err != nil {
		return &Result{
			Success:   false,
			Error:     err.Error(),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	// Check if LLM service is available
	if b.llmService == nil {
		return &Result{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     "Large model service not initialized",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, ErrSetupFailed
	}

	// Configure high-quality generation options
	opts := llmservice.GenerateOptions{
		MaxTokens:   job.MaxTokens,
		Temperature: job.Temperature,
		Role:        job.Role,
	}

	// Set high-quality defaults for big models
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = 2048 // Large context for complex tasks
	}
	if opts.Temperature <= 0 {
		opts.Temperature = 0.7 // Balanced creativity for quality
	}

	// Get prompt from payload
	prompt, ok := job.Payload["prompt"].(string)
	if !ok {
		return &Result{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     "prompt must be a string",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, ErrProcessingFailed
	}

	// Generate high-quality response
	var output string
	err := b.llmService.Generate(ctx, prompt, opts, func(token string) bool {
		output += token
		return true // Continue processing
	})
	if err != nil {
		return &Result{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     err.Error(),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, fmt.Errorf("high-quality generation failed: %w", err)
	}

	logging.Logger.Sugar().Infow("BigOperations high-quality generation complete",
		"job_id", job.JobID,
		"operation", job.Operation,
		"output_length", len(output),
		"duration_ms", time.Since(start).Milliseconds(),
		"model_tier", "big",
	)

	return &Result{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"text":          output,
			"output_length": len(output),
			"max_tokens":    opts.MaxTokens,
			"temperature":   opts.Temperature,
			"role":          opts.Role,
			"model_tier":    "big",
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: 0.95, // High confidence for large models
		Timestamp:  time.Now(),
	}, nil
}

// Shutdown cleans up big operations resources.
func (b *BigOperations) Shutdown(ctx context.Context) error {
	if b.llmService != nil {
		if err := b.llmService.Close(); err != nil {
			logging.Logger.Sugar().Warnf("Error closing large model service: %v", err)
		} else {
			logging.Logger.Sugar().Debug("BigOperations large model service closed")
		}
	}
	return nil
}

// Helper methods

// getModelPath retrieves the model path from configuration.
func (b *BigOperations) getModelPath() string {
	// This would typically use the workerinit.GetModelPath function
	// but for now we'll implement a simple version
	if b.config.ModelEnv != "" {
		// In a real implementation, this would check environment variables
		// For now, return a placeholder
		return "/models/large"
	}
	return ""
}
