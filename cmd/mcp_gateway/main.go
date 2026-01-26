// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package main provides a minimal MCP Gateway stub.
//
// NOTE: Web research capabilities have been moved to external Docker services:
// - Firecrawl: Powerful web scraping and crawling
// - SearxNG: Privacy-respecting metasearch engine
//
// See deploy/compose/docker-compose.yml for service configuration.
// For MCP tool integration, use the external services directly or via n8n.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

const (
	defaultPort        = "8200"
	defaultMetricsPort = "9606"
)

func main() {
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logging: %v\n", err)
		os.Exit(1)
	}

	logger := logging.Logger.Sugar().With("component", "mcp-gateway")

	port := os.Getenv("MCP_GATEWAY_PORT")
	if port == "" {
		port = defaultPort
	}

	metricsPort := strings.TrimSpace(os.Getenv("PROM_PORT"))
	if metricsPort == "" {
		metricsPort = defaultMetricsPort
	}
	if addr, err := metrics.Start(":"+metricsPort, nil); err != nil {
		logger.Warnw("metrics exporter failed to start", "error", err)
	} else {
		logger.Infow("metrics exporter started", "addr", addr)
		defer func() {
			if stopErr := metrics.Stop(context.Background()); stopErr != nil {
				logger.Warnw("metrics exporter shutdown error", "error", stopErr)
			}
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", handleHealth)
	mux.HandleFunc("/", handleInfo)

	httpServer := &http.Server{
		Addr:         ":" + port,
		Handler:      corsMiddleware(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		logger.Infow("🚀 MCP Gateway listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalw("HTTP server error", "error", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down MCP Gateway...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Errorw("HTTP server shutdown error", "error", err)
	}
	logger.Info("MCP Gateway stopped")
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "healthy",
		"service":   "mcp-gateway",
		"timestamp": time.Now().Unix(),
	})
}

func handleInfo(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"service": "mcp-gateway",
		"version": "2.0.0",
		"note":    "Web research capabilities moved to external Docker services (Firecrawl, SearxNG)",
		"docs":    "See deploy/compose/docker-compose.yml",
	})
}
