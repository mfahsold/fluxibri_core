// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package operations provides standard worker operations for basic LLM tasks.
// This implements the WorkerOperations interface for standard text generation
// tasks that don't require specialized latent reasoning.
package operations

import (
	"context"
	"fmt"
	"time"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// StandardOperations implements WorkerOperations for basic LLM text generation.
// This handles standard inference tasks without latent reasoning complexity.
type StandardOperations struct {
	// Core LLM service
	llmService llmservice.Service

	// Configuration
	config WorkerConfig
}

// NewStandardOperations creates a new standard operations handler.
func NewStandardOperations() *StandardOperations {
	return &StandardOperations{}
}

// Setup initializes the standard operations with LLM service.
func (s *StandardOperations) Setup(ctx context.Context, cfg WorkerConfig) error {
	s.config = cfg

	// Load LLM service based on configuration
	modelPath := s.getModelPath()
	if modelPath == "" {
		return fmt.Errorf("no model path configured for %s tier", cfg.Tier)
	}

	service, err := llmservice.NewFromEnv(modelPath)
	if err != nil {
		return fmt.Errorf("failed to load LLM service: %w", err)
	}

	s.llmService = service

	logging.Logger.Sugar().Infow("StandardOperations setup complete",
		"tier", cfg.Tier,
		"model_path", modelPath,
		"service_type", fmt.Sprintf("%T", service),
	)

	return nil
}

// ProcessJob handles a standard LLM job request.
func (s *StandardOperations) ProcessJob(ctx context.Context, job Job) (*Result, error) {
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
	if s.llmService == nil {
		return &Result{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     "LLM service not initialized",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, ErrSetupFailed
	}

	// Configure generation options
	opts := llmservice.GenerateOptions{
		MaxTokens:   job.MaxTokens,
		Temperature: job.Temperature,
		Role:        job.Role,
	}

	if opts.MaxTokens <= 0 {
		opts.MaxTokens = 512 // default
	}
	if opts.Temperature <= 0 {
		opts.Temperature = 0.7 // default
	}

	// Generate response with streaming
	var output string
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

	err := s.llmService.Generate(ctx, prompt, opts, func(token string) bool {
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
		}, fmt.Errorf("generation failed: %w", err)
	}

	logging.Logger.Sugar().Infow("StandardOperations generation complete",
		"job_id", job.JobID,
		"operation", job.Operation,
		"output_length", len(output),
		"duration_ms", time.Since(start).Milliseconds(),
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
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: 0.9, // Standard operations have high confidence
		Timestamp:  time.Now(),
	}, nil
}

// Shutdown cleans up standard operations resources.
func (s *StandardOperations) Shutdown(ctx context.Context) error {
	if s.llmService != nil {
		if err := s.llmService.Close(); err != nil {
			logging.Logger.Sugar().Warnf("Error closing LLM service: %v", err)
		} else {
			logging.Logger.Sugar().Debug("StandardOperations LLM service closed")
		}
	}
	return nil
}

// Helper methods

// getModelPath retrieves the model path from configuration.
func (s *StandardOperations) getModelPath() string {
	// This would typically use the workerinit.GetModelPath function
	// but for now we'll implement a simple version
	if s.config.ModelEnv != "" {
		// In a real implementation, this would check environment variables
		// For now, return a placeholder
		return "/models/default"
	}
	return ""
}
