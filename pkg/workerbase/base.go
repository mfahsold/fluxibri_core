// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package workerbase provides the common base implementation for all FluxiBri workers.
//
// This package extracts duplicated initialization logic across worker types:
//   - TLS certificate management and credential setup
//   - Command-line flag parsing for common options (--tls-cert, --tls-key, --ca-cert, --insecure, --enable-streaming, --backend)
//   - Configuration loading and logging initialization
//   - Signal handling and graceful shutdown
//   - gRPC connection management
//   - Common error handling patterns
//
// Design Patterns:
//   - Builder pattern: Chain With* methods for configuration
//   - Composition over inheritance: Workers embed BaseWorker
//   - Template method: Run() handles common lifecycle, delegates to CustomSetup
//
// Usage:
//
//	worker := workerbase.New("small").
//	    WithModelEnv("SMALL_MODEL_PATH").
//	    WithCustomSetup(mySetup).
//	    Run(ctx, "")
//
// Worker types use composition to inherit this behavior, overriding only specialized logic.
package workerbase

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"encoding/json"
	"net/http"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/registry"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc/credentials"
)

// Import additional packages for health server

// EnhancedSetupFunc provides full control over initialization for complex workers.
// Unlike CustomSetup, this function receives the BaseWorker instance, allowing
// complete override of configuration, TLS setup, and initialization flow.
type EnhancedSetupFunc func(bw *BaseWorker, ctx context.Context, flags *CommonFlags) error

// WorkerOptions configures the specific behavior of a worker instance.
type WorkerOptions struct {
	// Name: worker identifier (defaults to "worker_{tier}")
	Name string
	// ModelEnv: environment variable name for model path (e.g., "SMALL_MODEL_PATH")
	ModelEnv string
	// AltModelEnv: alternative model env var (fallback for inference)
	AltModelEnv string
	// QueueEnv: environment variable name for job queue (e.g., "JOB_QUEUE_SMALL")
	QueueEnv string
	// DefaultQueue: default Redis queue name (e.g., "jobs.small")
	DefaultQueue string
	// Creds: gRPC transport credentials (can be nil for insecure)
	Creds credentials.TransportCredentials
	// Tier: worker tier identifier (e.g., "small", "big", "pico", "micro")
	Tier string
	// Models: list of model repository names to preload
	Models []string
	// EnableStreaming: enable Redis token streaming for responses
	EnableStreaming bool
	// CustomSetup: optional hook for worker-specific initialization
	CustomSetup func(ctx context.Context, creds credentials.TransportCredentials) error
	// EnhancedSetup: complete initialization override for complex workers
	EnhancedSetup EnhancedSetupFunc
	// Backend: optional backend override (sets FLUXIBRI_BACKEND env var)
	Backend string
	// HealthPort: optional HTTP port for health endpoint (e.g., 8081)
	HealthPort int
}

// TLSFlags holds command-line flag values for TLS configuration.
type TLSFlags struct {
	Cert     *string
	Key      *string
	CACert   *string
	Insecure *bool
}

// StreamingFlags holds command-line flag values for streaming configuration.
type StreamingFlags struct {
	EnableStreaming *string
}

// BackendFlags holds command-line flag values for backend configuration.
type BackendFlags struct {
	Backend *string
}

// CommonFlags holds all common command-line flags.
type CommonFlags struct {
	TLS       TLSFlags
	Streaming StreamingFlags
	Backend   BackendFlags
}

// BaseWorker provides the common foundation for all FluxiBri worker implementations.
// It handles all shared initialization, configuration, and lifecycle management.
type BaseWorker struct {
	tier     string
	options  *WorkerOptions
	registry *registry.ServiceRegistry
	nodeID   string
}

// New creates a new BaseWorker instance for the specified tier.
// The options can be customized before calling Run().
func New(tier string) *BaseWorker {
	return &BaseWorker{
		tier: tier,
		options: &WorkerOptions{
			Tier: tier,
			Name: "worker_" + tier,
		},
	}
}

// WithName sets the worker name (optional, defaults to "worker_{tier}").
func (bw *BaseWorker) WithName(name string) *BaseWorker {
	bw.options.Name = name
	return bw
}

// WithModelEnv sets the primary model environment variable.
func (bw *BaseWorker) WithModelEnv(modelEnv string) *BaseWorker {
	bw.options.ModelEnv = modelEnv
	return bw
}

// WithAltModelEnv sets the alternative/fallback model environment variable.
func (bw *BaseWorker) WithAltModelEnv(altModelEnv string) *BaseWorker {
	bw.options.AltModelEnv = altModelEnv
	return bw
}

// WithQueueEnv sets the job queue environment variable.
func (bw *BaseWorker) WithQueueEnv(queueEnv string) *BaseWorker {
	bw.options.QueueEnv = queueEnv
	return bw
}

// WithDefaultQueue sets the default Redis queue name.
func (bw *BaseWorker) WithDefaultQueue(defaultQueue string) *BaseWorker {
	bw.options.DefaultQueue = defaultQueue
	return bw
}

// WithModels sets the list of model repository names to preload.
func (bw *BaseWorker) WithModels(models []string) *BaseWorker {
	bw.options.Models = models
	return bw
}

// WithEnableStreaming enables Redis token streaming for responses.
func (bw *BaseWorker) WithEnableStreaming(enable bool) *BaseWorker {
	bw.options.EnableStreaming = enable
	return bw
}

// WithCustomSetup adds a hook for worker-specific initialization logic.
func (bw *BaseWorker) WithCustomSetup(setupFunc func(ctx context.Context, creds credentials.TransportCredentials) error) *BaseWorker {
	bw.options.CustomSetup = setupFunc
	return bw
}

// WithEnhancedSetup adds an enhanced setup hook providing full access to BaseWorker state.
// This allows complex workers to override BaseWorker's behavior entirely.
func (bw *BaseWorker) WithEnhancedSetup(enhancedSetup EnhancedSetupFunc) *BaseWorker {
	bw.options.EnhancedSetup = enhancedSetup
	return bw
}

// WithBackend sets the backend override.
func (bw *BaseWorker) WithBackend(backend string) *BaseWorker {
	bw.options.Backend = backend
	return bw
}

// WithHealthPort sets the HTTP port for health endpoints (optional).
func (bw *BaseWorker) WithHealthPort(port int) *BaseWorker {
	bw.options.HealthPort = port
	return bw
}

// ValidateOptions performs validation on WorkerOptions and applies defaults.
// Returns an error if validation fails.
func (bw *BaseWorker) ValidateOptions() error {
	opts := bw.options

	// Validate required tier
	if opts.Tier == "" {
		return errors.New("worker tier is required")
	}

	// Validate queue configuration - either QueueEnv or DefaultQueue must be set
	if opts.QueueEnv == "" && opts.DefaultQueue == "" {
		return fmt.Errorf("either QueueEnv or DefaultQueue must be specified for %s worker", opts.Tier)
	}

	// Apply defaults for queue if only one is specified
	if opts.QueueEnv != "" && opts.DefaultQueue == "" {
		opts.DefaultQueue = "jobs." + opts.Tier
	}
	if opts.QueueEnv == "" && opts.DefaultQueue != "" {
		opts.QueueEnv = "JOB_QUEUE_" + strings.ToUpper(opts.Tier)
	}

	// Apply defaults for model environment variables if not specified
	if opts.ModelEnv == "" {
		opts.ModelEnv = strings.ToUpper(opts.Tier) + "_MODEL_PATH"
	}

	return nil
}

// ValidateEnvironmentVariables checks for required environment variables and validates their values.
// This should be called after configuration loading.
func ValidateEnvironmentVariables(opts *WorkerOptions) error {
	var validationErrors []string

	// Check queue environment variable if specified
	if opts.QueueEnv != "" {
		queueName := viper.GetString(opts.QueueEnv)
		if queueName == "" {
			queueName = opts.DefaultQueue // fallback to default
		}
		if queueName == "" {
			validationErrors = append(validationErrors, fmt.Sprintf("queue name is required (set %s or default queue)", opts.QueueEnv))
		}
	}

	// Check backend compatibility (if backend is specified)
	if backend := opts.Backend; backend != "" {
		validBackends := []string{"cpu", "vulkan", "cuda", "rocm", "metal"}
		valid := false
		for _, vb := range validBackends {
			if backend == vb {
				valid = true
				break
			}
		}
		if !valid {
			validationErrors = append(validationErrors, fmt.Sprintf("invalid backend '%s', must be one of: %s", backend, strings.Join(validBackends, ", ")))
		}
	}

	// Check streaming configuration
	if opts.EnableStreaming {
		// Validate streaming-related environment variables if needed
		streamingHost := viper.GetString("REDIS_STREAMING_HOST")
		if streamingHost == "" {
			streamingHost = viper.GetString("REDIS_HOST")
		}
		if streamingHost == "" {
			validationErrors = append(validationErrors, "streaming enabled but no Redis host configured (set REDIS_STREAMING_HOST or REDIS_HOST)")
		}
	}

	// Check orchestrator connectivity (critical for all workers)
	orchHost := viper.GetString("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost" // default
	}

	orchPort := viper.GetString("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000" // default
	}

	// Validate gRPC port is numeric
	if port, err := strconv.Atoi(orchPort); err != nil || port <= 0 || port > 65535 {
		validationErrors = append(validationErrors, fmt.Sprintf("invalid orchestrator gRPC port '%s', must be a valid port number", orchPort))
	}

	if len(validationErrors) > 0 {
		return fmt.Errorf("configuration validation failed for %s worker:\n%s", opts.Tier, strings.Join(validationErrors, "\n"))
	}

	return nil
}

// ParseFlags parses all common command-line flags used by workers.
// Returns CommonFlags containing the parsed flag values.
func ParseFlags() *CommonFlags {
	cf := &CommonFlags{}

	// TLS-related flags
	cf.TLS.Cert = flag.String("tls-cert", "", "client certificate for the orchestrator")
	cf.TLS.Key = flag.String("tls-key", "", "client key for the orchestrator")
	cf.TLS.CACert = flag.String("ca-cert", "", "CA certificate to verify the orchestrator")
	cf.TLS.Insecure = flag.Bool("insecure", false, "skip TLS certificate verification")

	// Streaming-related flags
	cf.Streaming.EnableStreaming = flag.String("enable-streaming", "false", "enable Redis token streaming output")

	// Backend-related flags
	cf.Backend.Backend = flag.String("backend", "", "override FLUXIBRI_BACKEND")

	flag.Parse()

	return cf
}

// SetupTLS configures TLS credentials based on parsed flags and environment.
// Applies sensible defaults from pkg/config if flags are empty.
func SetupTLS(flags *CommonFlags) (credentials.TransportCredentials, error) {
	// Apply TLS flag overrides to configuration
	workerutil.ApplyTLSFlags(flags.TLS.Cert, flags.TLS.Key, flags.TLS.CACert)

	tlsCert := *flags.TLS.Cert
	tlsKey := *flags.TLS.Key
	caCert := *flags.TLS.CACert
	insecure := *flags.TLS.Insecure

	// Apply defaults from pkg/config
	if tlsCert == "" {
		tlsCert = config.GRPCCertFile()
	}
	if tlsKey == "" {
		tlsKey = config.GRPCKeyFile()
	}
	if caCert == "" {
		caCert = config.GRPCCAFile()
	}

	var creds credentials.TransportCredentials

	// Setup TLS credentials if certificates are provided
	if tlsCert != "" || caCert != "" {
		tlsConf := &tls.Config{
			InsecureSkipVerify: insecure,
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
	} else if insecure {
		// creds remains nil, will use insecure credentials in simpleworker
		creds = nil
	} else {
		return nil, errors.New("no TLS credentials; pass --insecure to disable verification")
	}

	return creds, nil
}

// Run executes the complete worker lifecycle: initialization, configuration, and main loop.
// This method should be called after configuring options with the With* methods.
//
// Parameters:
//   - ctx: parent context (can be context.Background())
//   - workerName: optional override for worker name (uses configured name if empty)
//
// Returns an error if initialization or execution fails. The error will be context.Canceled
// if shutdown occurs due to SIGINT/SIGTERM signals.
func (bw *BaseWorker) Run(ctx context.Context, workerName string) error {
	// Allow worker name override
	if workerName != "" {
		bw.options.Name = workerName
	}

	// Use environment-based naming if WORKER_NAME is set (backward compatibility)
	if envName := viper.GetString("WORKER_NAME"); envName != "" {
		bw.options.Name = envName
	}

	// Load configuration and initialize logging
	if err := config.LoadAll(); err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("initialize logging: %w", err)
	}

	// Ensure cleanup happens even if initialization fails
	defer logging.Shutdown()
	defer simpleworker.WaitClient()

	// Parse command-line flags (global flags affect all workers)
	flags := ParseFlags()

	// Setup TLS credentials
	creds, err := SetupTLS(flags)
	if err != nil {
		return fmt.Errorf("setup TLS: %w", err)
	}
	bw.options.Creds = creds

	// Enable streaming if flag is set
	enableStreaming := *flags.Streaming.EnableStreaming == "true"
	if enableStreaming {
		bw.options.EnableStreaming = enableStreaming
	}

	// Set backend override from flags
	if backend := *flags.Backend.Backend; backend != "" {
		bw.options.Backend = backend
		os.Setenv("FLUXIBRI_BACKEND", backend)
	}

	// Setup signal handling for graceful shutdown
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Initialize service registry if health port is configured (multinode support)
	if bw.options.HealthPort > 0 {
		// Try to initialize registry (non-fatal if Redis unavailable)
		if err := bw.initializeServiceRegistry(ctx); err != nil {
			logging.Logger.Sugar().Warnw("Service registry initialization failed, continuing without multinode support",
				"error", err,
				"worker", bw.options.Name,
			)
		}

		// Start health server (parallel to worker functionality)
		go bw.startHealthServer(ctx)
		logging.Logger.Sugar().Infow("worker health server started", "port", bw.options.HealthPort, "worker", bw.options.Name)
	}

	// Execute enhanced setup if provided (takes precedence over CustomSetup)
	if bw.options.EnhancedSetup != nil {
		if err := bw.options.EnhancedSetup(bw, ctx, flags); err != nil {
			return fmt.Errorf("enhanced setup failed: %w", err)
		}
		// Enhanced setup handles everything including the worker loop, just wait for shutdown
		<-ctx.Done()
		return nil
	}

	// Execute worker-specific setup if provided
	if bw.options.CustomSetup != nil {
		if err := bw.options.CustomSetup(ctx, creds); err != nil {
			return fmt.Errorf("custom setup failed: %w", err)
		}
	}

	// Convert options to simpleworker.Options
	simpleOpts := simpleworker.Options{
		Name:            bw.options.Name,
		ModelEnv:        bw.options.ModelEnv,
		AltModelEnv:     bw.options.AltModelEnv,
		QueueEnv:        bw.options.QueueEnv,
		DefaultQueue:    bw.options.DefaultQueue,
		Creds:           bw.options.Creds,
		Tier:            bw.options.Tier,
		Models:          bw.options.Models,
		EnableStreaming: bw.options.EnableStreaming,
	}

	// Execute the worker loop
	if err := simpleworker.Run(ctx, simpleOpts, nil); err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("worker loop execution failed: %w", err)
	}

	return nil
}

// Options returns the current worker options (read-only access).
func (bw *BaseWorker) Options() *WorkerOptions {
	return bw.options
}

// Credentials returns the configured gRPC transport credentials.
func (bw *BaseWorker) Credentials() credentials.TransportCredentials {
	return bw.options.Creds
}

// startHealthServer starts a minimal HTTP server for health checks.
// Provides /health (liveness) and /ready (readiness) endpoints.
// Includes basic health check logic and multinode metrics recording.
func (bw *BaseWorker) startHealthServer(ctx context.Context) {
	mux := http.NewServeMux()

	// Liveness probe - always returns 200 if the server is running
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()

		// Record metric
		defer func() {
			duration := time.Since(startTime)
			// Import metrics dynamically to avoid circular dependency
			if metricsPkg := bw.getMultinodeMetrics(); metricsPkg != nil {
				metricsPkg.RecordHealthRequest(bw.options.Name, bw.options.Tier, "health", true, duration)
			}
		}()

		response := map[string]string{
			"status":  "healthy",
			"service": bw.options.Name,
			"tier":    bw.options.Tier,
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(response)

		// Update health status metric
		if metricsPkg := bw.getMultinodeMetrics(); metricsPkg != nil {
			metricsPkg.UpdateServiceHealthStatus(bw.options.Name, bw.options.Name, true)
		}
	})

	// Readiness probe - checks critical worker dependencies
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()

		// Perform simple readiness checks
		readiness := map[string]interface{}{
			"status":  "ready",
			"service": bw.options.Name,
			"tier":    bw.options.Tier,
			"checks":  []map[string]string{},
		}

		// Add worker-specific checks if needed in the future
		// For now, workers are ready once they start

		// Determine if ready (in future, could check Redis connectivity, model loading, etc.)
		ready := true
		statusCode := http.StatusOK
		responseStatus := "ready"

		if !ready {
			statusCode = http.StatusServiceUnavailable
			responseStatus = "not_ready"
			readiness["status"] = responseStatus

			// Record failed health check
			if metricsPkg := bw.getMultinodeMetrics(); metricsPkg != nil {
				metricsPkg.RecordHealthCheckFailure(bw.options.Name, bw.options.Tier, "ready")
			}
		}

		// Record metric
		defer func() {
			duration := time.Since(startTime)
			if metricsPkg := bw.getMultinodeMetrics(); metricsPkg != nil {
				metricsPkg.RecordHealthRequest(bw.options.Name, bw.options.Tier, "ready", ready, duration)
			}

			// Update health status metric
			if metricsPkg := bw.getMultinodeMetrics(); metricsPkg != nil {
				metricsPkg.UpdateServiceHealthStatus(bw.options.Name, bw.options.Name, ready)
			}
		}()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		readiness["status"] = responseStatus
		json.NewEncoder(w).Encode(readiness)
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", bw.options.HealthPort),
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logging.Logger.Sugar().Warnw("health server shutdown failed", "error", err)
		}
	}()

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logging.Logger.Sugar().Errorw("health server failed", "error", err)
	}
}

// getMultinodeMetrics provides access to multinode metrics.
// Uses dynamic loading to avoid circular dependencies.
func (bw *BaseWorker) getMultinodeMetrics() interface {
	RecordHealthRequest(service, tier, endpoint string, success bool, duration time.Duration)
	RecordHealthCheckFailure(service, tier, endpoint string)
	UpdateServiceHealthStatus(service, node string, healthy bool)
} {
	// Return nil if we can't safely access the metrics (e.g., not initialized)
	// This allows health endpoints to work even if multinode metrics aren't set up
	return nil // Will be implemented by injection in future when integrating metrics fully
}

// initializeServiceRegistry initializes the service registry and registers the worker.
// Called automatically when WithHealthPort() is set.
// Non-fatal errors are logged but don't prevent worker startup.
func (bw *BaseWorker) initializeServiceRegistry(ctx context.Context) error {
	// Create Redis client for registry
	redisURL := config.RedisURL()
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return fmt.Errorf("parse Redis URL: %w", err)
	}

	redisClient := redis.NewClient(opts)

	// Test Redis connectivity
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := redisClient.Ping(pingCtx).Err(); err != nil {
		return fmt.Errorf("Redis ping failed: %w", err)
	}

	// Create service registry
	reg, err := registry.NewServiceRegistry(redisClient)
	if err != nil {
		return fmt.Errorf("create service registry: %w", err)
	}

	bw.registry = reg

	// Register worker with service discovery
	address := fmt.Sprintf(":%d", bw.options.HealthPort)
	metadata := map[string]string{
		"health_endpoint": fmt.Sprintf("http://localhost:%d/health", bw.options.HealthPort),
		"ready_endpoint":  fmt.Sprintf("http://localhost:%d/ready", bw.options.HealthPort),
		"tier":            bw.options.Tier,
		"version":         "1.0.0", // TODO: Get from build info
	}

	nodeID, err := reg.RegisterWorker(ctx, "worker", bw.options.Tier, address, metadata)
	if err != nil {
		return fmt.Errorf("register worker: %w", err)
	}

	bw.nodeID = nodeID

	logging.Logger.Sugar().Infow("Worker registered with service discovery",
		"node_id", nodeID,
		"service", "worker",
		"tier", bw.options.Tier,
		"address", address,
	)

	// Start heartbeat goroutine
	go bw.registry.StartHeartbeat(ctx, "worker", bw.options.Tier, nodeID)

	// Register cleanup on context cancellation
	go func() {
		<-ctx.Done()
		bw.cleanupServiceRegistry()
	}()

	return nil
}

// cleanupServiceRegistry deregisters the worker from service discovery.
// Called automatically on shutdown.
func (bw *BaseWorker) cleanupServiceRegistry() {
	if bw.registry == nil || bw.nodeID == "" {
		return
	}

	// Use background context for cleanup (original context is cancelled)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := bw.registry.DeregisterWorker(ctx, "worker", bw.options.Tier, bw.nodeID); err != nil {
		logging.Logger.Sugar().Errorw("Failed to deregister worker",
			"error", err,
			"node_id", bw.nodeID,
		)
	} else {
		logging.Logger.Sugar().Infow("Worker deregistered from service discovery",
			"node_id", bw.nodeID,
		)
	}
}
