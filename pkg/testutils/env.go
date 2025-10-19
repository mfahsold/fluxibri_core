// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package testutils provides utilities for writing clear, maintainable tests.
//
// This package offers helper functions and patterns that eliminate DRY violations
// in testing code, particularly around environment variable management, test setup,
// and common assertion patterns.
//
// # Key Benefits
//
//   - Eliminates repeated ENV setup code across tests
//   - Provides consistent test environment patterns
//   - Reduces flaky test scenarios through controlled setup
//   - Supports optional configurations with sensible defaults
//
// # Usage Patterns
//
//	// Standard Redis-based test setup
//	testutils.SetupRedisEnv(t)
//
//	// Setup with custom host/port
//	testutils.SetupRedisEnvWithAddr(t, "localhost:6379")
//
//	// Extend for additional env vars
//	testutils.SetupRedisEnv(t)
//	testutils.SetModelPaths(t, "/custom/models", "/custom/embedders")
//
// # Environment Layering
//
// The helpers respect the following precedence order:
//  1. Explicit test-set values (t.Setenv)
//  2. Helper-set defaults
//  3. System environment variables (rare in tests)
//  4. Viper-based configuration (production)
package testutils

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// SetupRedisEnv configures Redis environment variables for tests.
//
// This helper sets up the standard Redis configuration used by most
// Fluxibri components in testing scenarios. It provides consistency
// across integration tests that require Redis connectivity.
//
// Environment variables set:
//   - REDIS_HOST=localhost
//   - REDIS_PORT=6379
//   - REDIS_URL=redis://localhost:6379
//
// Use when testing components that require Redis connectivity.
//
// Example:
//
//	func TestComponent(t *testing.T) {
//	    SetupRedisEnv(t)
//	    // ... test code ...
//	}
func SetupRedisEnv(t *testing.T) {
	t.Helper()
	t.Setenv("REDIS_HOST", "localhost")
	t.Setenv("REDIS_PORT", "6379")
	t.Setenv("REDIS_URL", "redis://localhost:6379")
}

// SetupRedisEnvWithAddr configures Redis with custom address.
//
// Overrides the standard Redis setup with a specific host:port address.
// Useful when tests need Redis connections to different endpoints
// (test Redis instances, external services, etc.).
//
// Parameters:
//   - t: Test context
//   - addr: Redis address in "host:port" format
//
// Environment variables set:
//   - REDIS_HOST=<host>
//   - REDIS_PORT=<port>
//   - REDIS_URL=redis://<host>:<port>
//
// Example:
//
//	func TestExternalRedis(t *testing.T) {
//	    SetupRedisEnvWithAddr(t, "test-redis:6380")
//	    // ... test code using external Redis ...
//	}
func SetupRedisEnvWithAddr(t *testing.T, addr string) {
	t.Helper()
	host, port, ok := strings.Cut(addr, ":")
	if !ok {
		t.Fatalf("invalid Redis address format: %s (expected host:port)", addr)
	}
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	t.Setenv("REDIS_URL", fmt.Sprintf("redis://%s:%s", host, port))
}

// SetModelPaths configures model and embedder paths for tests.
//
// Sets common model-related environment variables with optional customization.
// Provides meaningful defaults while allowing test-specific overrides.
//
// Parameters:
//   - t: Test context
//   - modelDir: Base directory containing model files (default: "/tmp/test-models")
//   - embedderDir: Directory for embedder configurations (default: modelDir)
//
// Environment variables set:
//   - SMALL_MODEL_PATH=<modelDir>/small.gguf
//   - MICRO_MODEL_PATH=<modelDir>/micro.gguf
//   - BIG_MODEL_PATH=<modelDir>/big.gguf
//   - LATENT_WARP_STORE_PATH=<modelDir>/latent.gob
//   - WARP_STORE_PATH=<modelDir>/warp.gob
//
// Use empty strings to skip setting directories and provide empty defaults.
//
// Example:
//
//	func TestModelLoading(t *testing.T) {
//	    SetModelPaths(t, "/test/models", "")
//	    // ... test model loading ...
//	}
func SetModelPaths(t *testing.T, modelDir, embedderDir string) {
	t.Helper()

	// Set defaults if no modelDir provided
	if modelDir == "" {
		modelDir = "/tmp/test-models"
	}
	if embedderDir == "" {
		embedderDir = modelDir
	}

	// Model paths
	t.Setenv("SMALL_MODEL_PATH", fmt.Sprintf("%s/small.gguf", modelDir))
	t.Setenv("MICRO_MODEL_PATH", fmt.Sprintf("%s/micro.gguf", modelDir))
	t.Setenv("BIG_MODEL_PATH", fmt.Sprintf("%s/big.gguf", modelDir))

	// Warp paths
	t.Setenv("LATENT_WARP_STORE_PATH", fmt.Sprintf("%s/latent.gob", modelDir))
	t.Setenv("WARP_STORE_PATH", fmt.Sprintf("%s/warp.gob", modelDir))
	t.Setenv("WARP_MEMVID_PATH", fmt.Sprintf("%s/warp.mp4", modelDir))
}

// SetWarpPaths configures Warp-related paths and settings.
//
// Specialized for tests requiring Warp store functionality.
// Sets paths for store file, artifacts, and configuration.
//
// Parameters:
//   - t: Test context
//   - baseDir: Base directory for warp files (default: "/tmp/test-warp")
//
// Environment variables set:
//   - WARP_STORE_PATH=<baseDir>/warp.gob
//   - LATENT_WARP_STORE_PATH=<baseDir>/latent.gob
//   - WARP_SEGMENT_DIR=<baseDir>/segments
//   - WARP_MEMVID_PATH=<baseDir>/warp.mp4
//   - MODEL_CACHE=<baseDir>/cache
//
// Example:
//
//	func TestWarpIntegration(t *testing.T) {
//	    SetWarpPaths(t, "/test-warp-data")
//	    // ... test warp store functionality ...
//	}
func SetWarpPaths(t *testing.T, baseDir string) {
	t.Helper()

	if baseDir == "" {
		baseDir = "/tmp/test-warp"
	}

	t.Setenv("WARP_STORE_PATH", fmt.Sprintf("%s/warp.gob", baseDir))
	t.Setenv("LATENT_WARP_STORE_PATH", fmt.Sprintf("%s/latent.gob", baseDir))
	t.Setenv("WARP_SEGMENT_DIR", fmt.Sprintf("%s/segments", baseDir))
	t.Setenv("WARP_MEMVID_PATH", fmt.Sprintf("%s/warp.mp4", baseDir))
	t.Setenv("MODEL_CACHE", fmt.Sprintf("%s/cache", baseDir))
}

// SetDocumentPaths configures document and retrieval paths.
//
// Used for tests involving document storage and retrieval components
// (memvid, warp, context builders).

// Parameters:
//   - t: Test context
//   - docDir: Document storage directory (default: "/tmp/test-docs")
//   - ctxDir: Context builder output directory (default: docDir)
//
// Environment variables set:
//   - CTX_DOC_DIR=<docDir>
//   - CONTEXT_DOC_DIR=<docDir> (legacy)
//   - FLUXIBRI_REPO_ROOT=<docDir>
//
// Example:
//
//	func TestDocumentRetrieval(t *testing.T) {
//	    SetDocumentPaths(t, "/test-docs", "")
//	    // ... test retrieval with custom docs ...
//	}
func SetDocumentPaths(t *testing.T, docDir, ctxDir string) {
	t.Helper()

	if docDir == "" {
		docDir = "/tmp/test-docs"
	}
	if ctxDir == "" {
		ctxDir = docDir
	}

	t.Setenv("CTX_DOC_DIR", docDir)
	t.Setenv("CONTEXT_DOC_DIR", docDir)
	t.Setenv("FLUXIBRI_REPO_ROOT", ctxDir)
}

// SetServicePorts configures common service ports for integration tests.
//
// Sets standard ports used by Fluxibri services in container/docker environments.
// Avoids port conflicts and provides predictable service discovery.
//
// Parameters:
//   - t: Test context
//   - basePort: Base port for services (default: 9000)
//
// Environment variables set:
//   - ORCHESTRATOR_PORT=<basePort> (orchestrator metrics)
//   - ORCHESTRATOR_GRPC_PORT=<basePort> (orchestrator gRPC)
//   - RETRIEVER_PORT=<basePort+1>
//   - EMBED_SERVER_PORT=<basePort+2>
//   - PROM_PORT=<basePort+3>
//
// Example:
//
//	func TestMultiServiceIntegration(t *testing.T) {
//	    SetServicePorts(t, 9500)  // Uses 9500, 9501, 9502, 9503
//	    // ... test multi-service interactions ...
//	}
func SetServicePorts(t *testing.T, basePort int) {
	t.Helper()

	if basePort == 0 {
		basePort = 9000
	}

	t.Setenv("ORCHESTRATOR_PORT", fmt.Sprintf("%d", basePort))
	t.Setenv("ORCHESTRATOR_GRPC_PORT", fmt.Sprintf("%d", basePort))
	t.Setenv("RETRIEVER_PORT", fmt.Sprintf("%d", basePort+1))
	t.Setenv("EMBED_SERVER_PORT", fmt.Sprintf("%d", basePort+2))
	t.Setenv("PROM_PORT", fmt.Sprintf("%d", basePort+3))
}

// SetupDefaultEnv provides a complete standard test environment.
//
// Combines common environment variable patterns used across Fluxibri tests.
// Suitable for most integration tests that don't require custom configurations.
//
// This is equivalent to calling:
//   - SetupRedisEnv(t)
//   - SetModelPaths(t, "", "")
//   - SetDocumentPaths(t, "", "")
//
// Environment variables set (see individual functions for details):
//   - Redis configuration (host, port, URL)
//   - Standard model paths (small, micro, big models)
//   - Warp storage paths
//   - Document directories
//
// Example:
//
//	func TestStandardScenario(t *testing.T) {
//	    SetupDefaultEnv(t)  // Ready to test standard workflows
//	    // ... test code without env setup ...
//	}
func SetupDefaultEnv(t *testing.T) {
	t.Helper()
	SetupRedisEnv(t)
	SetModelPaths(t, "", "")
	SetDocumentPaths(t, "", "")
}

// RedisAddrFromEnv builds Redis address from environment variables.
//
// Returns the Redis connection address constructed from REDIS_HOST and REDIS_PORT
// environment variables. Provides fallback defaults for local development.
//
// Returns:
//   - addr: Redis address in "host:port" format (default: "localhost:6379")
//
// Example:
//
//	addr := RedisAddrFromEnv()
//	client := redis.NewClient(&redis.Options{Addr: addr})
func RedisAddrFromEnv() string {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	return fmt.Sprintf("%s:%s", host, port)
}

// AssertEnvCleared verifies that environment variables are properly cleaned up.
//
// Useful for testing that functions properly restore environment state.
// INTERNAL USE ONLY - prefer explicit t.Setenv() calls in tests.
//
// Parameters:
//   - t: Test context
//   - keys: Environment variable names to check
//
// This function will fail the test if any of the specified keys remain set.
func AssertEnvCleared(t *testing.T, keys ...string) {
	t.Helper()

	var uncleared []string
	for _, key := range keys {
		if val := os.Getenv(key); val != "" {
			uncleared = append(uncleared, fmt.Sprintf("%s=%s", key, val))
		}
	}

	if len(uncleared) > 0 {
		t.Errorf("environment variables not properly cleaned up: %s", strings.Join(uncleared, ", "))
	}
}
