// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// LocalAI Middleware - HTTP reverse proxy for routing LocalAI requests through Fluxibri
//
// This service intercepts OpenAI-compatible API requests and routes them through
// Fluxibri's orchestration layer, enabling:
//   - Energy-aware worker tier selection
//   - Metrics collection (compute time, tokens, energy)
//   - Circuit breaker protection
//   - Retry logic with intelligent error classification
//
// Usage:
//
//	localai-middleware --port 8081 --backend localai --localai-url http://localai:8080
//
// Environment Variables:
//
//	MIDDLEWARE_PORT=8081          # HTTP listen port
//	FLUXIBRI_BACKEND=localai      # Backend type (localai or ollama)
//	LOCALAI_URL=http://localai:8080
//	LOCALAI_MODEL=qwen3-0.6b
//	OLLAMA_URL=http://ollama:11434
//	OLLAMA_MODEL=qwen2.5:0.5b
//	METRICS_ENABLED=true
//	DEBUG=false

package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/localaimiddleware"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/orchestrator"
)

var (
	port           = flag.Int("port", getEnvInt("MIDDLEWARE_PORT", 8081), "HTTP listen port")
	backendType    = flag.String("backend", getEnv("FLUXIBRI_BACKEND", "localai"), "Backend type (localai or ollama)")
	localaiURL     = flag.String("localai-url", getEnv("LOCALAI_URL", "http://localai:8080"), "LocalAI base URL")
	localaiModel   = flag.String("localai-model", getEnv("LOCALAI_MODEL", "qwen3-0.6b"), "LocalAI model name")
	ollamaURL      = flag.String("ollama-url", getEnv("OLLAMA_URL", "http://ollama:11434"), "Ollama base URL")
	ollamaModel    = flag.String("ollama-model", getEnv("OLLAMA_MODEL", "qwen2.5:0.5b"), "Ollama model name")
	metricsEnabled = flag.Bool("metrics", getEnvBool("METRICS_ENABLED", true), "Enable metrics collection")
	debug          = flag.Bool("debug", getEnvBool("DEBUG", false), "Enable debug logging")
	timeout        = flag.Duration("timeout", 5*time.Minute, "Request timeout")
)

func main() {
	flag.Parse()

	// Initialize logging
	logLevel := "info"
	if *debug {
		logLevel = "debug"
	}
	if err := logging.Init(logLevel); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logging: %v\n", err)
		os.Exit(1)
	}

	logger := logging.Logger.Sugar()
	logger.Infow("Starting LocalAI middleware",
		"port", *port,
		"backend", *backendType,
		"metrics_enabled", *metricsEnabled,
		"debug", *debug,
	)

	// Create backend based on type
	var backend orchestrator.InferenceBackend
	var err error

	switch *backendType {
	case "localai":
		backend, err = orchestrator.NewLocalAIClient(*localaiURL, *localaiModel, *timeout)
		if err != nil {
			logger.Fatalw("Failed to create LocalAI client", "error", err)
		}
		logger.Infow("Using LocalAI backend",
			"url", *localaiURL,
			"model", *localaiModel,
		)

	case "ollama":
		backend, err = orchestrator.NewOllamaClient(*ollamaURL, *ollamaModel, *timeout)
		if err != nil {
			logger.Fatalw("Failed to create Ollama client", "error", err)
		}
		logger.Infow("Using Ollama backend",
			"url", *ollamaURL,
			"model", *ollamaModel,
		)

	default:
		logger.Fatalw("Unknown backend type", "backend", *backendType)
	}

	// Create middleware
	middleware, err := localaimiddleware.NewMiddleware(&localaimiddleware.Config{
		Backend:        backend,
		MetricsEnabled: *metricsEnabled,
		Debug:          *debug,
		RequestTimeout: *timeout,
	})
	if err != nil {
		logger.Fatalw("Failed to create middleware", "error", err)
	}

	// Create HTTP server
	addr := fmt.Sprintf(":%d", *port)
	server := &http.Server{
		Addr:         addr,
		Handler:      middleware,
		ReadTimeout:  1 * time.Minute,
		WriteTimeout: *timeout + 1*time.Minute, // Longer for streaming
		IdleTimeout:  2 * time.Minute,
	}

	// Start server in goroutine
	go func() {
		logger.Infow("Middleware listening",
			"addr", addr,
			"openai_compatible", fmt.Sprintf("http://localhost:%d/v1/chat/completions", *port),
		)

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalw("Server error", "error", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	<-sigChan
	logger.Info("Shutting down gracefully...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Errorw("Shutdown error", "error", err)
	}

	logger.Info("Middleware stopped")
}

// Helper functions for environment variables

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var intValue int
		if _, err := fmt.Sscanf(value, "%d", &intValue); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		return value == "true" || value == "1" || value == "yes"
	}
	return defaultValue
}
