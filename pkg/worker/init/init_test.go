// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package init

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name     string
		tier     string
		envVars  map[string]string
		expected WorkerConfig
	}{
		{
			name: "micro tier defaults",
			tier: "micro",
			expected: WorkerConfig{
				Tier:       "micro",
				ModelEnv:   "MICRO_MODEL_PATH",
				Queue:      "jobs.micro",
				HealthPort: 8083,
				Backends:   []string{"llama.cpp"},
			},
		},
		{
			name: "small tier defaults",
			tier: "small",
			expected: WorkerConfig{
				Tier:       "small",
				ModelEnv:   "SMALL_MODEL_PATH",
				Queue:      "jobs.small",
				HealthPort: 8082,
				Backends:   []string{"llama.cpp", "onnx"},
			},
		},
		{
			name: "micro tier with env override",
			tier: "micro",
			envVars: map[string]string{
				"JOB_QUEUE_MICRO": "custom.queue",
			},
			expected: WorkerConfig{
				Tier:       "micro",
				ModelEnv:   "MICRO_MODEL_PATH",
				Queue:      "custom.queue",
				HealthPort: 8083,
				Backends:   []string{"llama.cpp"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset viper first to clear previous bindings
			viper.Reset()

			// Bind environment variables to Viper for config hierarchy support
			// This allows Viper to respect ENV vars > .env.local > config.toml > defaults
			for key := range tt.envVars {
				viper.BindEnv(key)
			}

			// Set environment variables
			for key, value := range tt.envVars {
				os.Setenv(key, value)
				defer os.Unsetenv(key)
			}

			cfg := LoadConfig(tt.tier)
			assert.Equal(t, tt.expected.Tier, cfg.Tier)
			assert.Equal(t, tt.expected.ModelEnv, cfg.ModelEnv)
			assert.Equal(t, tt.expected.Queue, cfg.Queue)
			assert.Equal(t, tt.expected.HealthPort, cfg.HealthPort)
			assert.Equal(t, tt.expected.Backends, cfg.Backends)
		})
	}
}

func TestValidateConfig(t *testing.T) {
	tests := []struct {
		name    string
		config  WorkerConfig
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: WorkerConfig{
				Tier:       "micro",
				ModelEnv:   "MICRO_MODEL_PATH",
				Queue:      "jobs.micro",
				HealthPort: 8080,
			},
			wantErr: false,
		},
		{
			name: "missing tier",
			config: WorkerConfig{
				ModelEnv:   "MICRO_MODEL_PATH",
				Queue:      "jobs.micro",
				HealthPort: 8080,
			},
			wantErr: true,
			errMsg:  "tier is required",
		},
		{
			name: "missing queue",
			config: WorkerConfig{
				Tier:       "micro",
				ModelEnv:   "MICRO_MODEL_PATH",
				HealthPort: 8080,
			},
			wantErr: true,
			errMsg:  "queue is required",
		},
		{
			name: "invalid health port",
			config: WorkerConfig{
				Tier:       "micro",
				ModelEnv:   "MICRO_MODEL_PATH",
				Queue:      "jobs.micro",
				HealthPort: 80, // Too low
			},
			wantErr: true,
			errMsg:  "invalid health port",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateConfig(tt.config)
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestSetupSignalHandling(t *testing.T) {
	ctx := SetupSignalHandling()

	// Should get a cancellable context
	require.NotNil(t, ctx)

	// Context should not be cancelled initially
	select {
	case <-ctx.Done():
		t.Fatal("context should not be cancelled initially")
	default:
		// Expected
	}

	// Test cancellation (send SIGTERM to ourselves)
	pid := os.Getpid()
	process, err := os.FindProcess(pid)
	require.NoError(t, err)

	err = process.Signal(os.Interrupt)
	require.NoError(t, err)

	// Context should be cancelled within reasonable time
	select {
	case <-ctx.Done():
		// Expected
	case <-time.After(2 * time.Second):
		t.Fatal("context should be cancelled after signal")
	}
}

func TestGetModelPath(t *testing.T) {
	tests := []struct {
		name     string
		envVar   string
		envValue string
		expected string
	}{
		{
			name:     "valid env var",
			envVar:   "TEST_MODEL_PATH",
			envValue: "/path/to/model",
			expected: "/path/to/model",
		},
		{
			name:     "empty env var",
			envVar:   "EMPTY_MODEL_PATH",
			envValue: "",
			expected: "",
		},
		{
			name:     "unset env var",
			envVar:   "UNSET_MODEL_PATH",
			envValue: "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue != "" {
				os.Setenv(tt.envVar, tt.envValue)
				defer os.Unsetenv(tt.envVar)
			}

			viper.Reset()
			result := GetModelPath(tt.envVar)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestValidateEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		envVars map[string]string
		wantErr bool
		errMsg  string
	}{
		{
			name:    "valid environment",
			envVars: map[string]string{},
			wantErr: false,
		},
		{
			name: "invalid redis port - non-numeric converts to 0, fails range check",
			envVars: map[string]string{
				"REDIS_PORT": "invalid",
			},
			wantErr: true,
			errMsg:  "invalid REDIS_PORT",
		},
		{
			name: "invalid orchestrator port - non-numeric converts to 0, fails range check",
			envVars: map[string]string{
				"ORCHESTRATOR_GRPC_PORT": "invalid",
			},
			wantErr: true,
			errMsg:  "invalid ORCHESTRATOR_GRPC_PORT",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset viper first to clear previous bindings
			viper.Reset()

			// Bind environment variables to Viper for config hierarchy support
			for key := range tt.envVars {
				viper.BindEnv(key)
			}

			// Set environment variables
			for key, value := range tt.envVars {
				os.Setenv(key, value)
				defer os.Unsetenv(key)
			}

			err := ValidateEnvironment()
			if tt.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.errMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// MockWorkerOperations implements WorkerOperations for testing
type MockWorkerOperations struct {
	setupCalled    bool
	processCalled  bool
	shutdownCalled bool
	shouldError    bool
}

func (m *MockWorkerOperations) Setup(ctx context.Context, cfg WorkerConfig) error {
	m.setupCalled = true
	if m.shouldError {
		return assert.AnError
	}
	return nil
}

func (m *MockWorkerOperations) ProcessJob(ctx context.Context, job Job) (*Result, error) {
	m.processCalled = true
	if m.shouldError {
		return nil, assert.AnError
	}
	return &Result{Output: "test output"}, nil
}

func (m *MockWorkerOperations) Shutdown(ctx context.Context) error {
	m.shutdownCalled = true
	if m.shouldError {
		return assert.AnError
	}
	return nil
}

func TestWorkerOperationsInterface(t *testing.T) {
	// This test ensures our interface is properly defined
	var _ WorkerOperations = (*MockWorkerOperations)(nil)

	mock := &MockWorkerOperations{}
	ctx := context.Background()
	cfg := WorkerConfig{Tier: "test"}
	job := Job{JobID: "test-job"}

	// Test all interface methods
	err := mock.Setup(ctx, cfg)
	assert.NoError(t, err)
	assert.True(t, mock.setupCalled)

	result, err := mock.ProcessJob(ctx, job)
	assert.NoError(t, err)
	assert.True(t, mock.processCalled)
	assert.Equal(t, "test output", result.Output)

	err = mock.Shutdown(ctx)
	assert.NoError(t, err)
	assert.True(t, mock.shutdownCalled)
}
