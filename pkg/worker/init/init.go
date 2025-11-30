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
	"strings"
	"syscall"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
)

// init ensures Viper is initialized with config precedence before any config access.
// This guarantees .env.local overrides work for all workers.
func init() {
	// Ensure config is loaded (ENV vars > .env.local > .env > defaults)
	if err := config.LoadAll(); err != nil {
		// Log warning but don't fail - ENV vars still available as fallback
		logging.Logger.Sugar().Warnw("Failed to load config hierarchy", "error", err)
	}
}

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

// LoadConfig creates a WorkerConfig from Viper configuration.
// Uses Viper precedence hierarchy: ENV vars > .env.local > config.toml > .env > defaults
// This replaces os.Getenv() to respect configuration hierarchy (AGENTS.md Rule CF-001).
func LoadConfig(tier string) WorkerConfig {
	cfg := WorkerConfig{Tier: tier}

	// Set Viper defaults for all tiers (AGENTS.md Rule CF-001: config hierarchy)
	viper.SetDefault("JOB_QUEUE_MICRO", "jobs.micro")
	viper.SetDefault("JOB_QUEUE_SMALL", "jobs.small")
	viper.SetDefault("JOB_QUEUE_BIG", "jobs.big")
	viper.SetDefault("JOB_QUEUE_PICO", "jobs.pico")
	viper.SetDefault("WORKER_HEALTH_PORT_MICRO", 8083)
	viper.SetDefault("WORKER_HEALTH_PORT_SMALL", 8082)
	viper.SetDefault("WORKER_HEALTH_PORT_BIG", 8081)
	viper.SetDefault("WORKER_HEALTH_PORT_PICO", 8084)

	// Latent reasoner and micro operations defaults (extracted from hardcoded values - WRK-CF-004)
	viper.SetDefault("LATENT_REASONER_HOST", "localhost")
	viper.SetDefault("LATENT_REASONER_PORT", "5001")
	viper.SetDefault("LATENT_MODEL_SIZE", 32)          // micro.go hardcoded default
	viper.SetDefault("LATENT_MODEL_VECTOR_DIM", 256)   // micro.go hardcoded default
	viper.SetDefault("VOICE_DEFAULT_LANGUAGE", "en")   // voice.go hardcoded default
	viper.SetDefault("VOICE_DEFAULT_VOICE", "default") // voice.go hardcoded default
	viper.SetDefault("VOICE_VAD_THRESHOLD", 0.5)       // voice.go hardcoded default

	// Map tier to standard environment variables (backward compatible, but via Viper)
	switch tier {
	case "micro":
		cfg.ModelEnv = "MICRO_MODEL_PATH"
		cfg.Queue = viper.GetString("JOB_QUEUE_MICRO")
		cfg.HealthPort = viper.GetInt("WORKER_HEALTH_PORT_MICRO")
		cfg.Backends = []string{"llama.cpp"}

	case "small":
		cfg.ModelEnv = "SMALL_MODEL_PATH"
		cfg.Queue = viper.GetString("JOB_QUEUE_SMALL")
		cfg.HealthPort = viper.GetInt("WORKER_HEALTH_PORT_SMALL")
		cfg.Backends = []string{"llama.cpp", "onnx"}

	case "big":
		cfg.ModelEnv = "BIG_MODEL_PATH"
		cfg.Queue = viper.GetString("JOB_QUEUE_BIG")
		cfg.HealthPort = viper.GetInt("WORKER_HEALTH_PORT_BIG")
		cfg.Backends = []string{"llama.cpp", "onnx"}

	case "pico":
		cfg.ModelEnv = "PICO_MODEL_PATH"
		cfg.Queue = viper.GetString("JOB_QUEUE_PICO")
		cfg.HealthPort = viper.GetInt("WORKER_HEALTH_PORT_PICO")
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

// ValidateEnvironment performs environment-specific validations using Viper.
// This extracts common environment validation patterns and respects config hierarchy.
// Uses AGENTS.md Rule CF-001: Viper-only config access for app config.
func ValidateEnvironment() error {
	var errors []string

	// Set defaults for Redis configuration
	viper.SetDefault("REDIS_HOST", "localhost")
	viper.SetDefault("REDIS_PORT", 6379)

	// Set defaults for orchestrator configuration
	viper.SetDefault("ORCHESTRATOR_HOST", "localhost")
	viper.SetDefault("ORCHESTRATOR_GRPC_PORT", 9000)

	// Check for required Redis configuration (via Viper precedence)
	redisHost := viper.GetString("REDIS_HOST")
	redisPort := viper.GetInt("REDIS_PORT")

	// Validate Redis port range
	if redisPort < 1 || redisPort > 65535 {
		errors = append(errors, fmt.Sprintf("invalid REDIS_PORT %d, must be between 1-65535", redisPort))
	}

	// Check for orchestrator configuration (via Viper precedence)
	orchHost := viper.GetString("ORCHESTRATOR_HOST")
	orchPort := viper.GetInt("ORCHESTRATOR_GRPC_PORT")

	// Validate orchestrator port range
	if orchPort < 1 || orchPort > 65535 {
		errors = append(errors, fmt.Sprintf("invalid ORCHESTRATOR_GRPC_PORT %d, must be between 1-65535", orchPort))
	}

	// Ensure values were obtained (non-empty)
	if redisHost == "" {
		errors = append(errors, "REDIS_HOST is empty after Viper resolution")
	}
	if orchHost == "" {
		errors = append(errors, "ORCHESTRATOR_HOST is empty after Viper resolution")
	}

	if len(errors) > 0 {
		return fmt.Errorf("environment validation failed:\n%s", strings.Join(errors, "\n"))
	}

	return nil
}
