// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"strings"
	"testing"
	"time"
)

func TestFluxibriConfigValidation(t *testing.T) {
	tests := []struct {
		name      string
		config    FluxibriConfig
		wantValid bool
	}{
		{
			name: "valid configuration",
			config: FluxibriConfig{
				Core: CoreConfig{
					Environment:  "development",
					LogLevel:     "info",
					DocRoot:      "/docs",
					ContextStore: "warp",
				},
				Redis: RedisConfig{
					Host:     "localhost",
					Port:     6379,
					PoolSize: 10,
				},
				Workers: WorkerConfig{
					Threads: 4,
					JobQueues: JobQueueConfig{
						Micro: "jobs.micro",
						Small: "jobs.small",
						Big:   "jobs.big",
						Voice: "jobs.voice",
					},
					Timeouts: TimeoutConfig{
						Default: 30 * time.Second,
					},
				},
				Models: ModelConfig{
					Cache: ModelCacheConfig{
						Directory: "/models",
					},
				},
				WebResearch: WebResearchConfig{
					MaxParallelFetches: 3,
					MaxSnippets:        6,
					UserAgent:          "TestAgent/1.0",
				},
			},
			wantValid: true,
		},
		{
			name: "invalid environment",
			config: FluxibriConfig{
				Core: CoreConfig{
					Environment:  "invalid",
					LogLevel:     "info",
					DocRoot:      "/docs",
					ContextStore: "warp",
				},
			},
			wantValid: false,
		},
		{
			name: "invalid log level",
			config: FluxibriConfig{
				Core: CoreConfig{
					Environment:  "development",
					LogLevel:     "invalid",
					DocRoot:      "/docs",
					ContextStore: "warp",
				},
			},
			wantValid: false,
		},
		{
			name: "invalid redis port",
			config: FluxibriConfig{
				Core: CoreConfig{
					Environment:  "development",
					LogLevel:     "info",
					DocRoot:      "/docs",
					ContextStore: "warp",
				},
				Redis: RedisConfig{
					Host:     "localhost",
					Port:     99999, // Invalid port
					PoolSize: 10,
				},
			},
			wantValid: false,
		},
		{
			name: "missing required fields",
			config: FluxibriConfig{
				Core: CoreConfig{
					// Missing required fields
				},
			},
			wantValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ValidateConfiguration(&tt.config)
			if result.Valid != tt.wantValid {
				t.Errorf("ValidateConfiguration() valid = %v, want %v\nErrors: %v\nWarnings: %v",
					result.Valid, tt.wantValid, result.Errors, result.Warnings)
			}
		})
	}
}

func TestWorkerConfigTimeouts(t *testing.T) {
	config := WorkerConfig{
		Timeouts: TimeoutConfig{
			Default: 30 * time.Second,
			Micro:   10 * time.Second,
			Small:   20 * time.Second,
			Big:     60 * time.Second,
		},
	}

	tests := []struct {
		tier     string
		expected time.Duration
	}{
		{"micro", 10 * time.Second},
		{"small", 20 * time.Second},
		{"big", 60 * time.Second},
		{"unknown", 30 * time.Second}, // Should return default
	}

	for _, tt := range tests {
		t.Run(tt.tier, func(t *testing.T) {
			got := config.GetTimeout(tt.tier)
			if got != tt.expected {
				t.Errorf("GetTimeout(%s) = %v, want %v", tt.tier, got, tt.expected)
			}
		})
	}
}

func TestWorkerConfigJobQueues(t *testing.T) {
	config := WorkerConfig{
		JobQueues: JobQueueConfig{
			Micro: "micro.queue",
			Small: "small.queue",
			Big:   "big.queue",
			Voice: "voice.queue",
		},
	}

	tests := []struct {
		tier     string
		expected string
	}{
		{"micro", "micro.queue"},
		{"small", "small.queue"},
		{"big", "big.queue"},
		{"voice", "voice.queue"},
		{"unknown", ""}, // Should return empty string
	}

	for _, tt := range tests {
		t.Run(tt.tier, func(t *testing.T) {
			got := config.GetJobQueue(tt.tier)
			if got != tt.expected {
				t.Errorf("GetJobQueue(%s) = %q, want %q", tt.tier, got, tt.expected)
			}
		})
	}
}

func TestFeatureFlagMethods(t *testing.T) {
	tests := []struct {
		flag    FeatureFlag
		string  string
		enabled bool
	}{
		{FeatureFlag{Enabled: true}, "enabled", true},
		{FeatureFlag{Enabled: false}, "disabled", false},
	}

	for _, tt := range tests {
		t.Run(tt.string, func(t *testing.T) {
			if got := tt.flag.String(); got != tt.string {
				t.Errorf("FeatureFlag.String() = %q, want %q", got, tt.string)
			}
			if got := tt.flag.IsEnabled(); got != tt.enabled {
				t.Errorf("FeatureFlag.IsEnabled() = %v, want %v", got, tt.enabled)
			}
		})
	}
}

func TestValidationResultFormatting(t *testing.T) {
	// Test with errors and warnings
	result := &ValidationResult{
		Valid: false,
		Errors: []ValidationError{
			{
				Field:      "test.field",
				Value:      "invalid_value",
				Message:    "test error message",
				Suggestion: "test suggestion",
			},
		},
		Warnings: []ValidationError{
			{
				Field:      "test.warning",
				Value:      "warning_value",
				Message:    "test warning message",
				Suggestion: "test warning suggestion",
			},
		},
	}

	output := PrintValidationResult(result)

	// Check that output contains expected content
	expectedStrings := []string{
		"❌ Configuration has errors:",
		"test.field: test error message",
		"Suggestion: test suggestion",
		"⚠️  Warnings:",
		"test.warning: test warning message",
		"Suggestion: test warning suggestion",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, but got:\n%s", expected, output)
		}
	}
}

func TestValidationResultValid(t *testing.T) {
	// Test valid result
	validResult := &ValidationResult{
		Valid:    true,
		Errors:   []ValidationError{},
		Warnings: []ValidationError{},
	}

	output := PrintValidationResult(validResult)
	if !strings.Contains(output, "✅ Configuration is valid") {
		t.Errorf("Expected valid output to contain success message, got: %s", output)
	}
}
