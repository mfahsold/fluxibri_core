// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package init provides common initialization logic for all Fluxibri workers.
// This extracts duplicated setup code (TLS, logging, signal handling, gRPC clients)
// into small, well-tested helpers following DRY and KISS principles.
package init

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"google.golang.org/grpc/credentials"
)

// WorkerConfig holds the minimal configuration needed for worker initialization.
// This is intentionally small and explicit - no large ambient maps.
type WorkerConfig struct {
	Tier       string // micro|small|big|pico
	ModelEnv   string // e.g. "MICRO_MODEL_PATH"
	Queue      string
	HealthPort int
	Backends   []string
}

// WorkerOperations defines the minimal interface for worker-specific job processing.
// This is intentionally small: just setup, process, and shutdown.
type WorkerOperations interface {
	Setup(ctx context.Context, cfg WorkerConfig) error
	ProcessJob(ctx context.Context, job Job) (*Result, error)
	Shutdown(ctx context.Context) error
}

// Job represents a worker job (minimal fields for interface).
type Job struct {
	JobID         string
	Prompt        string
	MaxTokens     int
	Temperature   float32
	Role          string
	PreferBackend string
	// Add other fields as needed by operations
}

// Result represents a job processing result.
type Result struct {
	Output string
	Error  error
	// Add other fields as needed
}

// LoadConfig creates a WorkerConfig from environment variables.
// This preserves existing env var names for backward compatibility.
func LoadConfig(tier string) WorkerConfig {
	cfg := WorkerConfig{Tier: tier}

	// Map tier to standard environment variables (backward compatible)
	switch tier {
	case "micro":
		cfg.ModelEnv = "MICRO_MODEL_PATH"
		cfg.Queue = os.Getenv("JOB_QUEUE_MICRO")
		if cfg.Queue == "" {
			cfg.Queue = "jobs.micro"
		}
		cfg.HealthPort = 8083
		cfg.Backends = []string{"llama.cpp"}

	case "small":
		cfg.ModelEnv = "SMALL_MODEL_PATH"
		cfg.Queue = os.Getenv("JOB_QUEUE_SMALL")
		if cfg.Queue == "" {
			cfg.Queue = "jobs.small"
		}
		cfg.HealthPort = 8082
		cfg.Backends = []string{"llama.cpp", "onnx"}

	case "big":
		cfg.ModelEnv = "BIG_MODEL_PATH"
		cfg.Queue = os.Getenv("JOB_QUEUE_BIG")
		if cfg.Queue == "" {
			cfg.Queue = "jobs.big"
		}
		cfg.HealthPort = 8081
		cfg.Backends = []string{"llama.cpp", "onnx"}

	case "pico":
		cfg.ModelEnv = "PICO_MODEL_PATH"
		cfg.Queue = os.Getenv("JOB_QUEUE_PICO")
		if cfg.Queue == "" {
			cfg.Queue = "jobs.pico"
		}
		cfg.HealthPort = 8084
		cfg.Backends = []string{"llama.cpp"}
	}

	return cfg
}

// SetupTLS configures TLS credentials using existing workerutil patterns.
// This extracts the duplicated TLS setup logic from all workers.
func SetupTLS() (credentials.TransportCredentials, error) {
	tlsCert := config.GRPCCertFile()
	tlsKey := config.GRPCKeyFile()
	caCert := config.GRPCCAFile()

	var creds credentials.TransportCredentials

	if tlsCert != "" || caCert != "" {
		tlsConf := &tls.Config{
			InsecureSkipVerify: false,
		}

		// Load CA certificate if provided
		if caCert != "" {
			caPEM, err := os.ReadFile(caCert)
			if err != nil {
				return nil, fmt.Errorf("read CA certificate %s: %w", caCert, err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return nil, fmt.Errorf("parse CA certificate %s", caCert)
			}
			tlsConf.RootCAs = pool
		}

		// Load client certificate if provided
		if tlsCert != "" && tlsKey != "" {
			cert, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
			if err != nil {
				return nil, fmt.Errorf("load client certificate %s/%s: %w", tlsCert, tlsKey, err)
			}
			tlsConf.Certificates = []tls.Certificate{cert}
		}

		creds = credentials.NewTLS(tlsConf)
	} else {
		return nil, fmt.Errorf("no TLS credentials configured")
	}

	return creds, nil
}

// SetupLogging initializes logging using existing patterns.
// This extracts the duplicated logging setup from all workers.
func SetupLogging(level string) error {
	return logging.InitFromEnv(level)
}

// SetupSignalHandling sets up graceful shutdown signal handling.
// Returns a context that cancels on SIGINT/SIGTERM.
func SetupSignalHandling() context.Context {
	ctx, cancel := context.WithCancel(context.Background())

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigCh
		logging.Logger.Sugar().Info("Received shutdown signal")
		cancel()
	}()

	return ctx
}

// ValidateConfig performs basic validation on WorkerConfig.
// Fails fast with clear error messages for missing critical config.
func ValidateConfig(cfg WorkerConfig) error {
	var errors []string

	if cfg.Tier == "" {
		errors = append(errors, "tier is required")
	}

	if cfg.Queue == "" {
		errors = append(errors, "queue is required")
	}

	if cfg.ModelEnv == "" {
		errors = append(errors, "ModelEnv is required")
	}

	// Validate health port if specified
	if cfg.HealthPort > 0 {
		if cfg.HealthPort < 1024 || cfg.HealthPort > 65535 {
			errors = append(errors, fmt.Sprintf("invalid health port %d", cfg.HealthPort))
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("configuration validation failed for %s tier:\n%s",
			cfg.Tier, strings.Join(errors, "\n"))
	}

	return nil
}

// GetModelPath retrieves the model path from environment.
// This preserves existing environment variable patterns.
func GetModelPath(modelEnv string) string {
	if modelEnv == "" {
		return ""
	}
	return os.Getenv(modelEnv)
}

// GetThreadCount returns the appropriate thread count for the worker.
// This preserves existing thread configuration logic.
func GetThreadCount() int {
	threads, _ := workerutil.WorkerThreadCount("WORKER_THREADS")
	return threads
}

// ValidateEnvironment performs environment-specific validations.
// This extracts common environment validation patterns.
func ValidateEnvironment() error {
	var errors []string

	// Check for required Redis configuration
	redisHost := os.Getenv("REDIS_HOST")
	if redisHost == "" {
		redisHost = "localhost" // default
	}

	redisPort := os.Getenv("REDIS_PORT")
	if redisPort == "" {
		redisPort = "6379" // default
	}

	// Validate Redis port is numeric
	if _, err := strconv.Atoi(redisPort); err != nil {
		errors = append(errors, fmt.Sprintf("invalid REDIS_PORT '%s', must be numeric", redisPort))
	}

	// Check for orchestrator configuration
	orchHost := os.Getenv("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost" // default
	}

	orchPort := os.Getenv("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000" // default
	}

	// Validate orchestrator port is numeric
	if _, err := strconv.Atoi(orchPort); err != nil {
		errors = append(errors, fmt.Sprintf("invalid ORCHESTRATOR_GRPC_PORT '%s', must be numeric", orchPort))
	}

	if len(errors) > 0 {
		return fmt.Errorf("environment validation failed:\n%s", strings.Join(errors, "\n"))
	}

	return nil
}
