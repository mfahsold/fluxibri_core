//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package main implements the Orchestrator Status API - a REST API wrapper around
// the Fluxibri orchestrator that exposes cascade status, worker health, and performance
// metrics for consumption by Web UIs.
//
// Architecture:
//
//	REST API (port 9002) → gRPC → Orchestrator (port 9000)
//
// Endpoints:
//
//	GET /health                  - Service health check
//	GET /api/cascade/status      - Current cascade state (active backend, tier)
//	GET /api/workers/health      - Worker health status (LocalAI, Ollama, workers)
//	GET /api/metrics             - Performance metrics (latency, tokens/sec)
//
// The Status API is designed to be lightweight and stateless - it queries the
// orchestrator on-demand rather than maintaining its own state. This ensures
// consistency with the actual orchestrator state.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

// CascadeStatus represents the current state of the worker cascade
type CascadeStatus struct {
	ActiveBackend     string    `json:"active_backend"`      // "localai", "ollama", "none"
	ActiveTier        string    `json:"active_tier"`         // "micro", "small", "big"
	ActiveNode        string    `json:"active_node"`         // Worker node name
	LastQueryTime     time.Time `json:"last_query_time"`     // Last query timestamp
	ActiveJobs        int       `json:"active_jobs"`         // Current active jobs
	TotalQueriesCount int64     `json:"total_queries_count"` // Lifetime queries
}

// WorkerHealthStatus represents health status of workers and backends
type WorkerHealthStatus struct {
	Overall   string                   `json:"overall"`  // "healthy", "degraded", "unhealthy"
	Backends  map[string]BackendHealth `json:"backends"` // LocalAI, Ollama health
	Workers   map[string]WorkerHealth  `json:"workers"`  // Individual worker health
	UpdatedAt time.Time                `json:"updated_at"`
}

// BackendHealth represents a backend's health status
type BackendHealth struct {
	Healthy      bool      `json:"healthy"`
	URL          string    `json:"url"`
	ResponseTime int64     `json:"response_time_ms"` // Health check latency
	LastError    string    `json:"last_error,omitempty"`
	CheckedAt    time.Time `json:"checked_at"`
}

// WorkerHealth represents an individual worker's health
type WorkerHealth struct {
	Healthy   bool      `json:"healthy"`
	Tier      string    `json:"tier"`      // micro, small, big
	Backend   string    `json:"backend"`   // localai, ollama
	LastSeen  time.Time `json:"last_seen"` // Last heartbeat
	JobsCount int       `json:"jobs_count"`
}

// MetricsResponse represents system performance metrics
type MetricsResponse struct {
	Orchestrator OrchestratorMetrics `json:"orchestrator"`
	Backends     BackendMetrics      `json:"backends"`
	System       SystemMetrics       `json:"system"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

// OrchestratorMetrics represents orchestrator-specific metrics
type OrchestratorMetrics struct {
	TotalQueries       int64   `json:"total_queries"`
	AverageLatencyMs   float64 `json:"average_latency_ms"`
	TokensPerSecond    float64 `json:"tokens_per_second"`
	CascadeSuccessRate float64 `json:"cascade_success_rate"` // Percentage of successful cascades
	MicroTierUsage     float64 `json:"micro_tier_usage_pct"`
	SmallTierUsage     float64 `json:"small_tier_usage_pct"`
	BigTierUsage       float64 `json:"big_tier_usage_pct"`
}

// BackendMetrics represents backend-specific metrics
type BackendMetrics struct {
	LocalAI LocalAIMetrics `json:"localai"`
	Ollama  OllamaMetrics  `json:"ollama"`
}

// LocalAIMetrics represents LocalAI backend metrics
type LocalAIMetrics struct {
	Available       bool    `json:"available"`
	QueriesHandled  int64   `json:"queries_handled"`
	AverageLatency  float64 `json:"average_latency_ms"`
	TokensPerSecond float64 `json:"tokens_per_second"`
}

// OllamaMetrics represents Ollama backend metrics
type OllamaMetrics struct {
	Available       bool    `json:"available"`
	QueriesHandled  int64   `json:"queries_handled"`
	AverageLatency  float64 `json:"average_latency_ms"`
	TokensPerSecond float64 `json:"tokens_per_second"`
}

// SystemMetrics represents system-level metrics
type SystemMetrics struct {
	RedisConnected bool    `json:"redis_connected"`
	UptimeSeconds  float64 `json:"uptime_seconds"`
}

// Server represents the Status API server
type Server struct {
	rdb         *redis.Client
	startTime   time.Time
	port        int
	corsEnabled bool
}

// NewServer creates a new Status API server
func NewServer(rdb *redis.Client, port int) *Server {
	return &Server{
		rdb:         rdb,
		startTime:   time.Now(),
		port:        port,
		corsEnabled: viper.GetBool("STATUS_API_CORS_ENABLED"),
	}
}

// corsMiddleware adds CORS headers if enabled
func (s *Server) corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.corsEnabled {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
		next(w, r)
	}
}

// handleHealth returns a simple health check response
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{
		"status":  "healthy",
		"service": "orchestrator-status-api",
		"uptime":  time.Since(s.startTime).Seconds(),
		"redis":   s.rdb != nil && s.rdb.Ping(r.Context()).Err() == nil,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleCascadeStatus returns current cascade state
func (s *Server) handleCascadeStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Query Redis for cascade state
	// The orchestrator publishes cascade events to Redis channels
	// We'll read the latest state from Redis keys

	status := CascadeStatus{
		ActiveBackend:     "none",
		ActiveTier:        "none",
		ActiveNode:        "none",
		LastQueryTime:     time.Time{},
		ActiveJobs:        0,
		TotalQueriesCount: 0,
	}

	// Get active jobs count from Redis
	if s.rdb != nil {
		// Check for active job keys (pattern: "job:*")
		keys, err := s.rdb.Keys(ctx, "job:*").Result()
		if err == nil {
			status.ActiveJobs = len(keys)
		}

		// Get total queries from a counter (if orchestrator maintains it)
		totalQueries, err := s.rdb.Get(ctx, "metrics:total_queries").Int64()
		if err == nil {
			status.TotalQueriesCount = totalQueries
		}

		// Get last active backend/tier from Redis
		lastBackend, _ := s.rdb.Get(ctx, "cascade:last_backend").Result()
		lastTier, _ := s.rdb.Get(ctx, "cascade:last_tier").Result()
		lastNode, _ := s.rdb.Get(ctx, "cascade:last_node").Result()

		if lastBackend != "" {
			status.ActiveBackend = lastBackend
		}
		if lastTier != "" {
			status.ActiveTier = lastTier
		}
		if lastNode != "" {
			status.ActiveNode = lastNode
		}

		// Get last query timestamp
		lastQueryTimeStr, err := s.rdb.Get(ctx, "cascade:last_query_time").Result()
		if err == nil {
			if t, err := time.Parse(time.RFC3339, lastQueryTimeStr); err == nil {
				status.LastQueryTime = t
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

// handleWorkersHealth returns worker and backend health status
func (s *Server) handleWorkersHealth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	health := WorkerHealthStatus{
		Overall:   "healthy",
		Backends:  make(map[string]BackendHealth),
		Workers:   make(map[string]WorkerHealth),
		UpdatedAt: time.Now(),
	}

	// Check LocalAI backend health
	localaiURL := viper.GetString("LOCALAI_URL")
	if localaiURL != "" {
		localaiHealth := s.checkBackendHealth(ctx, localaiURL+"/v1/models")
		health.Backends["localai"] = localaiHealth
		if !localaiHealth.Healthy {
			health.Overall = "degraded"
		}
	}

	// Check Ollama backend health
	ollamaURL := viper.GetString("OLLAMA_URL")
	if ollamaURL != "" {
		ollamaHealth := s.checkBackendHealth(ctx, ollamaURL+"/api/tags")
		health.Backends["ollama"] = ollamaHealth
		if !ollamaHealth.Healthy {
			health.Overall = "degraded"
		}
	}

	// Get worker status from Redis (worker registry)
	if s.rdb != nil {
		workerKeys, err := s.rdb.Keys(ctx, "worker:*:heartbeat").Result()
		if err == nil {
			for _, key := range workerKeys {
				// Extract worker name from key
				// Format: "worker:<name>:heartbeat"
				parts := parseWorkerKey(key)
				if len(parts) < 2 {
					continue
				}
				workerName := parts[1]

				// Get last heartbeat time
				lastSeenStr, err := s.rdb.Get(ctx, key).Result()
				if err != nil {
					continue
				}

				lastSeen, err := time.Parse(time.RFC3339, lastSeenStr)
				if err != nil {
					continue
				}

				// Worker is healthy if heartbeat is recent (< 60s)
				healthy := time.Since(lastSeen) < 60*time.Second

				// Get worker tier and backend from registration data
				tier, _ := s.rdb.Get(ctx, fmt.Sprintf("worker:%s:tier", workerName)).Result()
				backend, _ := s.rdb.Get(ctx, fmt.Sprintf("worker:%s:backend", workerName)).Result()

				health.Workers[workerName] = WorkerHealth{
					Healthy:   healthy,
					Tier:      tier,
					Backend:   backend,
					LastSeen:  lastSeen,
					JobsCount: 0, // TODO: Query active jobs for this worker
				}

				if !healthy {
					health.Overall = "unhealthy"
				}
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(health)
}

// handleMetrics returns performance metrics
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	metrics := MetricsResponse{
		Orchestrator: OrchestratorMetrics{},
		Backends: BackendMetrics{
			LocalAI: LocalAIMetrics{},
			Ollama:  OllamaMetrics{},
		},
		System: SystemMetrics{
			RedisConnected: s.rdb != nil && s.rdb.Ping(ctx).Err() == nil,
			UptimeSeconds:  time.Since(s.startTime).Seconds(),
		},
		UpdatedAt: time.Now(),
	}

	// Get orchestrator metrics from Redis
	if s.rdb != nil {
		// Total queries
		if total, err := s.rdb.Get(ctx, "metrics:total_queries").Int64(); err == nil {
			metrics.Orchestrator.TotalQueries = total
		}

		// Average latency
		if latency, err := s.rdb.Get(ctx, "metrics:avg_latency_ms").Float64(); err == nil {
			metrics.Orchestrator.AverageLatencyMs = latency
		}

		// Tokens per second
		if tps, err := s.rdb.Get(ctx, "metrics:tokens_per_second").Float64(); err == nil {
			metrics.Orchestrator.TokensPerSecond = tps
		}

		// Cascade success rate
		if rate, err := s.rdb.Get(ctx, "metrics:cascade_success_rate").Float64(); err == nil {
			metrics.Orchestrator.CascadeSuccessRate = rate
		}

		// Tier usage percentages
		if micro, err := s.rdb.Get(ctx, "metrics:tier_usage:micro").Float64(); err == nil {
			metrics.Orchestrator.MicroTierUsage = micro
		}
		if small, err := s.rdb.Get(ctx, "metrics:tier_usage:small").Float64(); err == nil {
			metrics.Orchestrator.SmallTierUsage = small
		}
		if big, err := s.rdb.Get(ctx, "metrics:tier_usage:big").Float64(); err == nil {
			metrics.Orchestrator.BigTierUsage = big
		}

		// LocalAI metrics
		if localaiQueries, err := s.rdb.Get(ctx, "metrics:backend:localai:queries").Int64(); err == nil {
			metrics.Backends.LocalAI.QueriesHandled = localaiQueries
		}
		if localaiLatency, err := s.rdb.Get(ctx, "metrics:backend:localai:latency").Float64(); err == nil {
			metrics.Backends.LocalAI.AverageLatency = localaiLatency
		}
		if localaiTPS, err := s.rdb.Get(ctx, "metrics:backend:localai:tps").Float64(); err == nil {
			metrics.Backends.LocalAI.TokensPerSecond = localaiTPS
		}

		// Ollama metrics
		if ollamaQueries, err := s.rdb.Get(ctx, "metrics:backend:ollama:queries").Int64(); err == nil {
			metrics.Backends.Ollama.QueriesHandled = ollamaQueries
		}
		if ollamaLatency, err := s.rdb.Get(ctx, "metrics:backend:ollama:latency").Float64(); err == nil {
			metrics.Backends.Ollama.AverageLatency = ollamaLatency
		}
		if ollamaTPS, err := s.rdb.Get(ctx, "metrics:backend:ollama:tps").Float64(); err == nil {
			metrics.Backends.Ollama.TokensPerSecond = ollamaTPS
		}
	}

	// Check backend availability
	metrics.Backends.LocalAI.Available = s.rdb != nil && s.checkBackendHealth(ctx, viper.GetString("LOCALAI_URL")+"/v1/models").Healthy
	metrics.Backends.Ollama.Available = s.rdb != nil && s.checkBackendHealth(ctx, viper.GetString("OLLAMA_URL")+"/api/tags").Healthy

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metrics)
}

// checkBackendHealth performs a health check on a backend URL
func (s *Server) checkBackendHealth(ctx context.Context, url string) BackendHealth {
	health := BackendHealth{
		Healthy:   false,
		URL:       url,
		CheckedAt: time.Now(),
	}

	if url == "" {
		health.LastError = "URL not configured"
		return health
	}

	start := time.Now()
	client := &http.Client{Timeout: 5 * time.Second}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		health.LastError = fmt.Sprintf("request creation failed: %v", err)
		return health
	}

	resp, err := client.Do(req)
	if err != nil {
		health.LastError = fmt.Sprintf("request failed: %v", err)
		return health
	}
	defer resp.Body.Close()

	health.ResponseTime = time.Since(start).Milliseconds()

	if resp.StatusCode == http.StatusOK {
		health.Healthy = true
	} else {
		health.LastError = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}

	return health
}

// parseWorkerKey extracts components from worker Redis key
// Format: "worker:<name>:<suffix>"
func parseWorkerKey(key string) []string {
	// Simple string split - you might want a more robust parser
	parts := make([]string, 0)
	current := ""
	for _, ch := range key {
		if ch == ':' {
			parts = append(parts, current)
			current = ""
		} else {
			current += string(ch)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

func main() {
	// Load configuration
	if err := config.LoadAll(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logging
	if err := logging.InitFromEnv("info"); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logging: %v\n", err)
		os.Exit(1)
	}
	defer logging.Shutdown()

	if addr, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		logging.Logger.Sugar().Warnf("metrics exporter failed to start: %v", err)
	} else {
		logging.Logger.Sugar().Infow("metrics exporter started", "addr", addr)
		defer func() {
			if stopErr := metrics.Stop(context.Background()); stopErr != nil {
				logging.Logger.Sugar().Warnf("metrics exporter shutdown error: %v", stopErr)
			}
		}()
	}

	// Get port from environment (default: 9002)
	port := viper.GetInt("STATUS_API_PORT")
	if port == 0 {
		port = 9002
	}

	// Connect to Redis
	redisAddr := config.RedisAddr()
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
		DB:   0,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		logging.Logger.Sugar().Warnf("⚠️ Redis connection failed (status API will have limited functionality): %v", err)
	} else {
		logging.Logger.Sugar().Infof("✅ Redis connected: %s", redisAddr)
	}

	// Create server
	server := NewServer(rdb, port)

	// Setup HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/health", server.corsMiddleware(server.handleHealth))
	mux.HandleFunc("/api/cascade/status", server.corsMiddleware(server.handleCascadeStatus))
	mux.HandleFunc("/api/workers/health", server.corsMiddleware(server.handleWorkersHealth))
	mux.HandleFunc("/api/metrics", server.corsMiddleware(server.handleMetrics))

	// Create HTTP server
	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		logging.Logger.Sugar().Infof("🚀 Orchestrator Status API listening on port %d", port)
		logging.Logger.Sugar().Infof("📊 Endpoints available:")
		logging.Logger.Sugar().Infof("   GET  http://localhost:%d/health", port)
		logging.Logger.Sugar().Infof("   GET  http://localhost:%d/api/cascade/status", port)
		logging.Logger.Sugar().Infof("   GET  http://localhost:%d/api/workers/health", port)
		logging.Logger.Sugar().Infof("   GET  http://localhost:%d/api/metrics", port)

		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logging.Logger.Sugar().Fatalf("HTTP server failed: %v", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	logging.Logger.Sugar().Info("⏹️ Shutdown signal received, stopping server...")

	// Graceful shutdown
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logging.Logger.Sugar().Errorf("HTTP server shutdown error: %v", err)
	}

	logging.Logger.Sugar().Info("✅ Orchestrator Status API stopped gracefully")
}
