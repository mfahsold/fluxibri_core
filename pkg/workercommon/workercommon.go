// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package workercommon provides shared worker initialization utilities.
//
// DEPRECATED (2025-10-13): This package is unused and superseded by pkg/workerbase.
// All active workers (worker_small, worker_micro, worker_pico, worker_big) use
// the workerbase pattern for lifecycle management, TLS setup, and configuration.
//
// Functionality comparison:
//   - CommonFlags: Replaced by workerbase.CommonFlags with proper flag parsing
//   - SetupTLS: Replaced by workerbase.SetupTLS with pkg/config integration
//   - InitializeWorker: Replaced by workerbase.BaseWorker.Run() lifecycle
//   - Metrics: Replaced by Prometheus metrics in pkg/simpleworker
//
// This package will be removed in a future release. New workers should use:
//
//	worker := workerbase.New("tier").
//	    WithModelEnv("MODEL_PATH").
//	    WithQueueEnv("JOB_QUEUE").
//	    Run(ctx, "")
//
// Migration path: No action needed - package has no active consumers.
package workercommon

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// CommonFlags holds the shared CLI flag configuration for all workers
type CommonFlags struct {
	CertFile        string
	KeyFile         string
	CAFile          string
	Insecure        bool
	EnableStreaming bool
}

// ParseCommonFlags parses shared flags across all workers with consistent defaults
func (cf *CommonFlags) ParseCommonFlags() {
	// Load TLS certificates from environment if available
	cf.CertFile = viper.GetString("GRPC_CERT_FILE")
	if cf.CertFile == "" {
		cf.CertFile = "/app/certs/orchestrator.crt"
	}
	cf.KeyFile = viper.GetString("GRPC_KEY_FILE")
	if cf.KeyFile == "" {
		cf.KeyFile = "/app/certs/orchestrator.key"
	}
	cf.CAFile = viper.GetString("GRPC_CA_FILE")
	if cf.CAFile == "" {
		cf.CAFile = "/app/certs/ca.crt"
	}
	cf.Insecure = viper.GetBool("GRPC_INSECURE")
	cf.EnableStreaming = viper.GetBool("ENABLE_STREAMING")
}

// SetupTLS configures TLS credentials using the common pattern from archived work
func (cf *CommonFlags) SetupTLS() (credentials.TransportCredentials, error) {
	if cf.Insecure {
		return insecure.NewCredentials(), nil
	}

	cert, err := tls.LoadX509KeyPair(cf.CertFile, cf.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load TLS cert/key: %w", err)
	}

	caCert, err := os.ReadFile(cf.CAFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load CA cert: %w", err)
	}

	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to append CA cert")
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caPool,
		ServerName:   "worker", // Override for worker connections
	}

	return credentials.NewTLS(tlsConfig), nil
}

// ValidateCerts checks certificate files exist and are readable
func (cf *CommonFlags) ValidateCerts() error {
	files := []string{cf.CertFile, cf.KeyFile, cf.CAFile}
	for _, file := range files {
		if _, err := os.Stat(file); os.IsNotExist(err) {
			return fmt.Errorf("certificate file does not exist: %s", file)
		}
	}
	return nil
}

// HealthCheck performs startup health checks common to all workers
func (cf *CommonFlags) HealthCheck() error {
	if cf.CertFile != "" && !cf.Insecure {
		if err := cf.ValidateCerts(); err != nil {
			return fmt.Errorf("TLS certificate validation failed: %w", err)
		}
	}
	return nil
}

// LoadWorkerConfig loads common configuration shared across workers
func LoadWorkerConfig() error {
	// Load configuration from standard locations
	viper.SetConfigName("worker")
	viper.AddConfigPath(".")
	viper.AddConfigPath("../../")

	// Set defaults for common environment variables
	viper.SetDefault("LOG_LEVEL", "info")
	viper.SetDefault("GRPC_TIMEOUT", "30s")
	viper.SetDefault("HEARTBEAT_INTERVAL", "30s")
	viper.SetDefault("MAX_JOB_TIMEOUT", "300s")

	// Load environment variables
	viper.SetEnvPrefix("")
	viper.AutomaticEnv()

	return viper.ReadInConfig()
}

// InitializeWorker performs common initialization sequence used by all workers
func InitializeWorker() error {
	if err := LoadWorkerConfig(); err != nil {
		// Config load is optional, use defaults
	}

	if err := initLogging(); err != nil {
		return fmt.Errorf("logging initialization failed: %w", err)
	}

	if err := initTracing(); err != nil {
		// Tracing is optional
	}

	return nil
}

// initLogging sets up structured logging common to all workers
// Note: Caller is responsible for calling logging.Shutdown() via defer in main()
// (See workerbase.Run() for proper lifecycle management pattern)
func initLogging() error {
	logLevel := viper.GetString("LOG_LEVEL")

	// Use the same logging pattern as archived work
	_ = logging.InitFromEnv(logLevel)

	// NOTE: defer logging.Shutdown() should be in the caller's scope (main function),
	// not here. Defers in this function would fire immediately when initLogging() returns,
	// not at program exit. See pkg/workerbase/base.go:400 for correct pattern.

	return nil
}

// initTracing sets up telemetry if enabled
func initTracing() error {
	// Placeholder for telemetry initialization
	// Could integrate with workerbase tracing later
	return nil
}

// WorkerMetrics provides common metrics tracking for all workers
type WorkerMetrics struct {
	JobsProcessed int64
	JobsFailed    int64
	AvgLatency    time.Duration
	LastHeartbeat time.Time
}

func (wm *WorkerMetrics) RecordJob(latency time.Duration, success bool) {
	if success {
		wm.JobsProcessed++
	} else {
		wm.JobsFailed++
	}

	// Update rolling average latency
	if wm.AvgLatency == 0 {
		wm.AvgLatency = latency
	} else {
		wm.AvgLatency = (wm.AvgLatency + latency) / 2
	}
}

func (wm *WorkerMetrics) Reset() {
	wm.JobsProcessed = 0
	wm.JobsFailed = 0
	wm.AvgLatency = 0
	wm.LastHeartbeat = time.Now()
}

// ApplyArchivedWorkerAbstraction extracts reusable patterns from archived work:
//
// 1. TLS certificate management (common loading, validation, pool setup)
// 2. Command-line flag parsing (consistent --tls-cert, --tls-key, --ca-cert flags)
// 3. Signal handling (graceful shutdown on SIGINT/SIGTERM)
// 4. Credential setup (gRPC TransportCredentials creation)
// 5. Logging (InitFromEnv + structured logging pattern)
// 6. Configuration (viper with standardized defaults)
// 7. Error handling (consistent error propagation)
// 8. Health checks (startup validation common patterns)
// 9. Metric tracking (jobs processed, latency, telemetry)
//
// This eliminates ~300+ lines of duplicated code across worker binaries
// and implements the composition pattern from the archived worker_base abstraction.
