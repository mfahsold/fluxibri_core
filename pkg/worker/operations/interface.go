// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package operations provides worker-specific job processing implementations.
// This extracts specialized logic from individual worker binaries into
// focused, testable operations that implement the WorkerOperations interface.
package operations

import (
	"context"
	"fmt"
	"time"
)

// WorkerConfig holds the minimal configuration needed for worker initialization.
// This is duplicated from pkg/worker/init to avoid circular imports during development.
type WorkerConfig struct {
	Tier       string // micro|small|big|pico
	ModelEnv   string // e.g. "MICRO_MODEL_PATH"
	Queue      string
	HealthPort int
	Backends   []string
}

// WorkerOperations defines the minimal interface for worker-specific job processing.
// This follows KISS principles: just setup, process, and shutdown.
type WorkerOperations interface {
	Setup(ctx context.Context, cfg WorkerConfig) error
	ProcessJob(ctx context.Context, job Job) (*Result, error)
	Shutdown(ctx context.Context) error
}

// Job represents a worker job with flexible payload for different operation types.
type Job struct {
	JobID     string                 `json:"job_id"`
	SessionID string                 `json:"session_id"`
	Operation string                 `json:"operation"`
	Payload   map[string]interface{} `json:"payload"` // Flexible for different operation types
	// Common fields
	MaxTokens     int       `json:"max_tokens,omitempty"`
	Temperature   float32   `json:"temperature,omitempty"`
	Role          string    `json:"role,omitempty"`
	PreferBackend string    `json:"prefer_backend,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
}

// Result represents a job processing result.
type Result struct {
	JobID      string                 `json:"job_id"`
	SessionID  string                 `json:"session_id"`
	Operation  string                 `json:"operation"`
	Success    bool                   `json:"success"`
	Output     interface{}            `json:"output,omitempty"`
	Error      string                 `json:"error,omitempty"`
	Duration   int64                  `json:"duration_ns"`
	Confidence float32                `json:"confidence,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
	Timestamp  time.Time              `json:"timestamp"`
}

// Helper functions for type conversion and validation

// ValidateJob performs basic validation on a job.
func ValidateJob(job Job) error {
	if job.JobID == "" {
		return ErrMissingJobID
	}
	if job.Operation == "" {
		return ErrMissingOperation
	}
	return nil
}

// NewJob creates a new job with default values.
func NewJob(jobID, sessionID, operation string) Job {
	return Job{
		JobID:     jobID,
		SessionID: sessionID,
		Operation: operation,
		Payload:   make(map[string]interface{}),
		Timestamp: time.Now(),
	}
}

// WithPayload adds a key-value pair to the job payload.
func (j Job) WithPayload(key string, value interface{}) Job {
	if j.Payload == nil {
		j.Payload = make(map[string]interface{})
	}
	j.Payload[key] = value
	return j
}

// WithMaxTokens sets the maximum tokens for the job.
func (j Job) WithMaxTokens(maxTokens int) Job {
	j.MaxTokens = maxTokens
	return j
}

// WithTemperature sets the temperature for the job.
func (j Job) WithTemperature(temperature float32) Job {
	j.Temperature = temperature
	return j
}

// WithRole sets the role for the job.
func (j Job) WithRole(role string) Job {
	j.Role = role
	return j
}

// WithPreferBackend sets the preferred backend for the job.
func (j Job) WithPreferBackend(backend string) Job {
	j.PreferBackend = backend
	return j
}

// GetPayloadString safely retrieves a string value from payload.
func (j Job) GetPayloadString(key string) string {
	if j.Payload == nil {
		return ""
	}
	if val, ok := j.Payload[key].(string); ok {
		return val
	}
	return ""
}

// GetPayloadInt safely retrieves an int value from payload.
func (j Job) GetPayloadInt(key string) int {
	if j.Payload == nil {
		return 0
	}
	if val, ok := j.Payload[key].(int); ok {
		return val
	}
	return 0
}

// GetPayloadFloat32 safely retrieves a float32 value from payload.
func (j Job) GetPayloadFloat32(key string) float32 {
	if j.Payload == nil {
		return 0.0
	}
	if val, ok := j.Payload[key].(float32); ok {
		return val
	}
	return 0.0
}

// Error definitions
var (
	ErrMissingJobID     = &JobError{Code: "MISSING_JOB_ID", Message: "job ID is required"}
	ErrMissingOperation = &JobError{Code: "MISSING_OPERATION", Message: "operation is required"}
	ErrUnknownOperation = &JobError{Code: "UNKNOWN_OPERATION", Message: "unknown operation"}
	ErrSetupFailed      = &JobError{Code: "SETUP_FAILED", Message: "worker setup failed"}
	ErrProcessingFailed = &JobError{Code: "PROCESSING_FAILED", Message: "job processing failed"}
)

// JobError represents an operation-specific error.
type JobError struct {
	Code    string
	Message string
	Cause   error
}

func (e *JobError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (caused by: %v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *JobError) Unwrap() error {
	return e.Cause
}
