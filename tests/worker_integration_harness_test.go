// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package tests contains integration tests for worker functionality.
// This harness runs existing worker binaries and validates their behavior
// to ensure migration parity.
package tests

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	workerinit "github.com/mfahsold/fluxibri_core/pkg/worker/init"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// WorkerTestCase defines a test case for worker integration testing
type WorkerTestCase struct {
	Name           string
	Tier           string
	Environment    map[string]string
	ExpectedOutput string
	Timeout        time.Duration
	SkipIfNoBinary bool
}

// TestWorkerIntegration runs integration tests against existing worker binaries.
// This serves as the baseline for ensuring migration parity.
func TestWorkerIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration tests in short mode")
	}

	testCases := []WorkerTestCase{
		{
			Name: "worker_micro integration",
			Tier: "micro",
			Environment: map[string]string{
				"MICRO_MODEL_PATH":       "/dev/null", // Skip model loading
				"JOB_QUEUE_MICRO":        "test.micro",
				"REDIS_HOST":             "localhost",
				"REDIS_PORT":             "6379",
				"ORCHESTRATOR_HOST":      "localhost",
				"ORCHESTRATOR_GRPC_PORT": "9000",
			},
			ExpectedOutput: "worker_micro",
			Timeout:        10 * time.Second,
			SkipIfNoBinary: true,
		},
		{
			Name: "worker_small integration",
			Tier: "small",
			Environment: map[string]string{
				"SMALL_MODEL_PATH":       "/dev/null",
				"JOB_QUEUE_SMALL":        "test.small",
				"REDIS_HOST":             "localhost",
				"REDIS_PORT":             "6379",
				"ORCHESTRATOR_HOST":      "localhost",
				"ORCHESTRATOR_GRPC_PORT": "9000",
			},
			ExpectedOutput: "worker_small",
			Timeout:        10 * time.Second,
			SkipIfNoBinary: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.Name, func(t *testing.T) {
			testWorkerBinary(t, tc)
		})
	}
}

// testWorkerBinary runs a worker binary and validates its startup behavior
func testWorkerBinary(t *testing.T, tc WorkerTestCase) {
	// Find the worker binary
	binaryName := fmt.Sprintf("worker_%s", tc.Tier)
	binaryPath := findWorkerBinary(t, binaryName)

	if tc.SkipIfNoBinary && binaryPath == "" {
		t.Skipf("Worker binary %s not found, skipping test", binaryName)
		return
	}

	require.NotEmpty(t, binaryPath, "Worker binary %s not found", binaryName)

	// Set up environment
	env := os.Environ()
	for key, value := range tc.Environment {
		env = append(env, fmt.Sprintf("%s=%s", key, value))
	}

	// Run the worker binary with a timeout
	ctx, cancel := context.WithTimeout(context.Background(), tc.Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, binaryPath)
	cmd.Env = env

	// Capture stdout and stderr
	output, err := cmd.CombinedOutput()

	// We expect the command to fail or timeout during integration testing
	// since we don't have a full environment set up
	if err != nil {
		t.Logf("Worker %s output: %s", tc.Tier, string(output))
		// Look for expected strings in output to validate basic functionality
		assert.Contains(t, string(output), tc.ExpectedOutput,
			"Worker output should contain expected string")
	} else {
		t.Logf("Worker %s started successfully: %s", tc.Tier, string(output))
	}
}

// findWorkerBinary searches for a worker binary in common locations
func findWorkerBinary(t *testing.T, binaryName string) string {
	// Search in current directory
	if _, err := os.Stat(binaryName); err == nil {
		return binaryName
	}

	// Search in common binary locations
	searchPaths := []string{
		filepath.Join("..", binaryName),
		filepath.Join("cmd", binaryName, binaryName),
		filepath.Join("bin", binaryName),
	}

	for _, path := range searchPaths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	return ""
}

// TestWorkerInitPackage tests the new init package independently
func TestWorkerInitPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping init package tests in short mode")
	}

	// Test configuration loading for each tier
	tiers := []string{"micro", "small", "big", "pico"}

	for _, tier := range tiers {
		t.Run(fmt.Sprintf("config_loading_%s", tier), func(t *testing.T) {
			// Set minimal environment
			envVars := map[string]string{
				"REDIS_HOST":             "localhost",
				"REDIS_PORT":             "6379",
				"ORCHESTRATOR_HOST":      "localhost",
				"ORCHESTRATOR_GRPC_PORT": "9000",
			}

			for key, value := range envVars {
				os.Setenv(key, value)
				defer os.Unsetenv(key)
			}

			cfg := workerinit.LoadConfig(tier)

			// Validate basic configuration
			assert.Equal(t, tier, cfg.Tier)
			assert.NotEmpty(t, cfg.Queue)
			assert.NotEmpty(t, cfg.ModelEnv)
			assert.NotZero(t, cfg.HealthPort)
			assert.NotEmpty(t, cfg.Backends)

			// Validate configuration
			err := workerinit.ValidateConfig(cfg)
			assert.NoError(t, err)
		})
	}
}

// TestWorkerInitPackageIntegration tests the init package with real environment
func TestWorkerInitPackageIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration tests in short mode")
	}

	// Test environment validation
	t.Run("environment_validation", func(t *testing.T) {
		// Set valid environment
		envVars := map[string]string{
			"REDIS_HOST":             "localhost",
			"REDIS_PORT":             "6379",
			"ORCHESTRATOR_HOST":      "localhost",
			"ORCHESTRATOR_GRPC_PORT": "9000",
		}

		for key, value := range envVars {
			os.Setenv(key, value)
			defer os.Unsetenv(key)
		}

		err := workerinit.ValidateEnvironment()
		assert.NoError(t, err)
	})

	// Test signal handling
	t.Run("signal_handling", func(t *testing.T) {
		ctx := workerinit.SetupSignalHandling()
		assert.NotNil(t, ctx)

		// Context should not be cancelled initially
		select {
		case <-ctx.Done():
			t.Fatal("context should not be cancelled initially")
		default:
			// Expected
		}
	})

	// Test model path retrieval
	t.Run("model_path_retrieval", func(t *testing.T) {
		testPath := "/test/model/path"
		os.Setenv("TEST_MODEL_PATH", testPath)
		defer os.Unsetenv("TEST_MODEL_PATH")

		path := workerinit.GetModelPath("TEST_MODEL_PATH")
		assert.Equal(t, testPath, path)
	})
}

// BenchmarkWorkerInit benchmarks the initialization functions
func BenchmarkLoadConfig(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = workerinit.LoadConfig("micro")
	}
}

func BenchmarkValidateConfig(b *testing.B) {
	cfg := workerinit.WorkerConfig{
		Tier:       "micro",
		ModelEnv:   "MICRO_MODEL_PATH",
		Queue:      "jobs.micro",
		HealthPort: 8080,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = workerinit.ValidateConfig(cfg)
	}
}

// Helper function to run a simple job test (for future expansion)
func runJobTest(t *testing.T, tier string) {
	// This is a placeholder for future job-level integration testing
	// It would:
	// 1. Set up a test Redis instance
	// 2. Submit a test job to the worker
	// 3. Validate the response

	t.Logf("Job test for tier %s would go here", tier)
}

// TestWorkerParityComparison compares outputs between old and new implementations
// This is a future test that would validate migration parity
func TestWorkerParityComparison(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping parity tests in short mode")
	}

	// This test would:
	// 1. Run old worker binary with test job
	// 2. Run new worker binary with same test job
	// 3. Compare outputs, metrics, and behavior

	t.Skip("Parity comparison test - implement when new worker is ready")
}
