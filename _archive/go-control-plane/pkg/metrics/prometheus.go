// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package metrics provides a unified Prometheus metrics registry for all Fluxibri services.
//
// Design Principles (KISS + DRY):
//   - Single global registry (avoid fragmentation)
//   - Standard helper functions (DRY - reuse across services)
//   - Minimal label cardinality (prevent metrics explosion)
//   - Standard buckets for LLM latencies (1ms-512ms)
//
// Research Foundation:
//   - Prometheus Best Practices 2025: Cardinality limits, label naming
//   - Service-Level Energy Modeling (arXiv:2510.13447): Per-service metrics patterns
//   - BanaServe (arXiv:2510.13223): Cache-aware metrics for LLM serving
//
// Usage Example:
//
//	// Register a counter
//	requestsTotal := metrics.RegisterCounter(
//	    "orchestrator", "requests_total",
//	    "Total requests by worker tier",
//	    []string{"tier", metrics.LabelStatus},
//	)
//
//	// Increment counter
//	requestsTotal.WithLabelValues("pico", "success").Inc()
//
//	// Start metrics HTTP server
//	go metrics.ServeMetrics("9090")
package metrics

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry is the global Prometheus registry for all Fluxibri metrics.
// All services should register metrics to this registry.
var Registry = prometheus.NewRegistry()

// Namespace for all Fluxibri metrics (prefix: fluxibri_)
const Namespace = "fluxibri"

// Common label names (DRY - reused across all metrics)
const (
	LabelService   = "service"   // Service name (e.g., "orchestrator", "retriever")
	LabelNode      = "node"      // Node ID (e.g., "orchestrator-1", "redis-master")
	LabelOperation = "operation" // Operation type (e.g., "get", "put", "append")
	LabelStatus    = "status"    // Operation status (e.g., "success", "error")
	LabelTier      = "tier"      // Worker tier (e.g., "pico", "micro", "small")
	LabelMethod    = "method"    // gRPC method name (e.g., "/orchestrator.v1/Query")
)

// RegisterCounter creates a Prometheus counter with standard labels.
//
// Parameters:
//   - subsystem: Metric subsystem (e.g., "orchestrator", "session", "discovery")
//   - name: Metric name (e.g., "requests_total", "operations_total")
//   - help: Human-readable description
//   - labels: Label names (use Label* constants for consistency)
//
// Returns:
//   - *prometheus.CounterVec: Counter metric with labels
//
// Example:
//
//	requestsTotal := metrics.RegisterCounter(
//	    "orchestrator", "requests_total",
//	    "Total requests by worker tier",
//	    []string{metrics.LabelTier, metrics.LabelStatus},
//	)
//	requestsTotal.WithLabelValues("pico", "success").Inc()
func RegisterCounter(subsystem, name, help string, labels []string) *prometheus.CounterVec {
	return promauto.With(Registry).NewCounterVec(
		prometheus.CounterOpts{
			Namespace: Namespace,
			Subsystem: subsystem,
			Name:      name,
			Help:      help,
		},
		labels,
	)
}

// RegisterHistogram creates a Prometheus histogram with exponential buckets optimized for LLM latencies.
//
// Buckets: 1ms, 2ms, 4ms, 8ms, 16ms, 32ms, 64ms, 128ms, 256ms, 512ms
// (Covers typical LLM inference times from cache hits to full generation)
//
// Parameters:
//   - subsystem: Metric subsystem (e.g., "orchestrator", "session")
//   - name: Metric name (e.g., "request_duration_seconds", "size_bytes")
//   - help: Human-readable description
//   - labels: Label names (use Label* constants)
//
// Returns:
//   - *prometheus.HistogramVec: Histogram metric with labels
//
// Example:
//
//	duration := metrics.RegisterHistogram(
//	    "orchestrator", "request_duration_seconds",
//	    "Request duration by worker tier",
//	    []string{metrics.LabelTier},
//	)
//	timer := prometheus.NewTimer(duration.WithLabelValues("pico"))
//	defer timer.ObserveDuration()
func RegisterHistogram(subsystem, name, help string, labels []string) *prometheus.HistogramVec {
	return promauto.With(Registry).NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: Namespace,
			Subsystem: subsystem,
			Name:      name,
			Help:      help,
			// Exponential buckets: 1ms to 512ms (optimized for LLM latencies)
			// Research: BanaServe (arXiv:2510.13223) shows 29-69% latency reduction targets
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 10),
		},
		labels,
	)
}

// RegisterGauge creates a Prometheus gauge with standard labels.
//
// Gauges are used for values that can go up and down (e.g., active connections, queue depth).
//
// Parameters:
//   - subsystem: Metric subsystem (e.g., "session", "discovery")
//   - name: Metric name (e.g., "distribution", "instances")
//   - help: Human-readable description
//   - labels: Label names (use Label* constants)
//
// Returns:
//   - *prometheus.GaugeVec: Gauge metric with labels
//
// Example:
//
//	sessionDist := metrics.RegisterGauge(
//	    "session", "distribution",
//	    "Current session count per Redis node",
//	    []string{metrics.LabelNode},
//	)
//	sessionDist.WithLabelValues("redis-master").Set(42)
func RegisterGauge(subsystem, name, help string, labels []string) *prometheus.GaugeVec {
	return promauto.With(Registry).NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: Namespace,
			Subsystem: subsystem,
			Name:      name,
			Help:      help,
		},
		labels,
	)
}

// ServeMetrics starts an HTTP server on the specified port, exposing Prometheus metrics at /metrics.
//
// This is a blocking call and should be run in a goroutine.
//
// Parameters:
//   - port: HTTP port (e.g., "9090")
//
// Returns:
//   - error: HTTP server error (only on failure)
//
// Example:
//
//	// In cmd/orchestrator/main.go
//	go func() {
//	    if err := metrics.ServeMetrics("9090"); err != nil {
//	        log.Fatalf("Metrics server failed: %v", err)
//	    }
//	}()
//
// Prometheus scrape config:
//
//	scrape_configs:
//	  - job_name: 'fluxibri'
//	    static_configs:
//	      - targets: ['orchestrator-1:9090', 'orchestrator-2:9090']
func ServeMetrics(port string) error {
	http.Handle("/metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{}))
	return http.ListenAndServe(":"+port, nil)
}

// MustServeMetrics starts the metrics HTTP server and panics on error.
//
// Use this in main() to ensure metrics are always available.
//
// Parameters:
//   - port: HTTP port (e.g., "9090")
//
// Example:
//
//	// In cmd/orchestrator/main.go
//	go metrics.MustServeMetrics("9090")
func MustServeMetrics(port string) {
	if err := ServeMetrics(port); err != nil {
		panic("Metrics server failed: " + err.Error())
	}
}

// GetCardinality returns the current total number of time series across all metrics.
//
// Use this for monitoring and testing to prevent cardinality explosion.
// Target: <10,000 time series per service (Prometheus best practice 2025)
//
// Returns:
//   - int: Total number of time series
//
// Example:
//
//	cardinality := metrics.GetCardinality()
//	if cardinality > 10000 {
//	    log.Warnf("High cardinality: %d time series", cardinality)
//	}
func GetCardinality() int {
	families, err := Registry.Gather()
	if err != nil {
		return -1
	}

	totalSeries := 0
	for _, family := range families {
		totalSeries += len(family.Metric)
	}
	return totalSeries
}

// -----------------------------------------------------------------------------
// Legacy API Support (Start/Stop) - Restored for backward compatibility
// -----------------------------------------------------------------------------

var (
	legacySrv   *http.Server
	legacySrvMu sync.Mutex
)

// Start starts the metrics server non-blocking. Returns the bound address.
//
// Deprecated: Use ServeMetrics for new code. This exists for compatibility
// with existing tests and services expecting a non-blocking Start that returns the address.
func Start(addr string, _ *prometheus.Registry) (string, error) {
	legacySrvMu.Lock()
	defer legacySrvMu.Unlock()

	if legacySrv != nil {
		return "", fmt.Errorf("metrics server already running")
	}

	// Handle ":port" or "host:port" or just ":0"
	if addr == "" {
		addr = ":9090"
	} else if len(addr) > 0 && addr[0] == ':' {
		// keep as is
	}

	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return "", fmt.Errorf("listen: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{}))

	legacySrv = &http.Server{Handler: mux}

	go func() {
		if err := legacySrv.Serve(lis); err != nil && err != http.ErrServerClosed {
			// In production, we might want to log this
		}
	}()

	return lis.Addr().String(), nil
}

// Stop shuts down the metrics server.
func Stop(ctx context.Context) error {
	legacySrvMu.Lock()
	defer legacySrvMu.Unlock()

	if legacySrv == nil {
		return nil
	}

	err := legacySrv.Shutdown(ctx)
	legacySrv = nil
	return err
}
