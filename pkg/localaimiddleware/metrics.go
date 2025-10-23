// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package localaimiddleware

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// MetricsCollector collects and exports middleware metrics
type MetricsCollector struct {
	enabled bool
	mu      sync.RWMutex

	// Request counts
	totalRequests   int64
	successRequests int64
	errorRequests   int64

	// By model
	requestsByModel map[string]int64
	errorsByModel   map[string]int64

	// By error type
	errorsByType map[string]int64

	// Latency tracking
	totalDuration  time.Duration
	minDuration    time.Duration
	maxDuration    time.Duration

	// Token tracking
	totalTokensGenerated int64
	totalTokensPrompt    int64

	// Compute time (rough estimation)
	totalComputeTime time.Duration // Sum of all generation durations

	startTime time.Time
}

// NewMetricsCollector creates a new metrics collector
func NewMetricsCollector(enabled bool) *MetricsCollector {
	return &MetricsCollector{
		enabled:         enabled,
		requestsByModel: make(map[string]int64),
		errorsByModel:   make(map[string]int64),
		errorsByType:    make(map[string]int64),
		startTime:       time.Now(),
	}
}

// RecordRequest records an incoming request
func (m *MetricsCollector) RecordRequest(model string, requestType string) {
	if !m.enabled {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.totalRequests++
	m.requestsByModel[model]++
}

// RecordSuccess records a successful completion
func (m *MetricsCollector) RecordSuccess(model string, duration time.Duration, tokensGenerated, tokensPrompt int) {
	if !m.enabled {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.successRequests++

	// Update duration stats
	m.totalDuration += duration
	if m.minDuration == 0 || duration < m.minDuration {
		m.minDuration = duration
	}
	if duration > m.maxDuration {
		m.maxDuration = duration
	}

	// Update token stats
	m.totalTokensGenerated += int64(tokensGenerated)
	m.totalTokensPrompt += int64(tokensPrompt)

	// Estimate compute time (generation duration is a proxy for CPU/GPU time)
	m.totalComputeTime += duration
}

// RecordError records a failed request
func (m *MetricsCollector) RecordError(model string, errorType string) {
	if !m.enabled {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.errorRequests++
	m.errorsByModel[model]++
	m.errorsByType[errorType]++
}

// Export returns Prometheus-style metrics
func (m *MetricsCollector) Export() string {
	if !m.enabled {
		return "# Metrics disabled\n"
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	var sb strings.Builder

	// Uptime
	uptime := time.Since(m.startTime)

	sb.WriteString("# HELP fluxibri_middleware_uptime_seconds Middleware uptime in seconds\n")
	sb.WriteString("# TYPE fluxibri_middleware_uptime_seconds gauge\n")
	sb.WriteString(fmt.Sprintf("fluxibri_middleware_uptime_seconds %.2f\n", uptime.Seconds()))
	sb.WriteString("\n")

	// Total requests
	sb.WriteString("# HELP fluxibri_requests_total Total number of requests\n")
	sb.WriteString("# TYPE fluxibri_requests_total counter\n")
	sb.WriteString(fmt.Sprintf("fluxibri_requests_total %d\n", m.totalRequests))
	sb.WriteString("\n")

	// Success requests
	sb.WriteString("# HELP fluxibri_requests_success Total number of successful requests\n")
	sb.WriteString("# TYPE fluxibri_requests_success counter\n")
	sb.WriteString(fmt.Sprintf("fluxibri_requests_success %d\n", m.successRequests))
	sb.WriteString("\n")

	// Error requests
	sb.WriteString("# HELP fluxibri_requests_errors Total number of failed requests\n")
	sb.WriteString("# TYPE fluxibri_requests_errors counter\n")
	sb.WriteString(fmt.Sprintf("fluxibri_requests_errors %d\n", m.errorRequests))
	sb.WriteString("\n")

	// Requests by model
	sb.WriteString("# HELP fluxibri_requests_by_model Total requests per model\n")
	sb.WriteString("# TYPE fluxibri_requests_by_model counter\n")
	for model, count := range m.requestsByModel {
		sb.WriteString(fmt.Sprintf("fluxibri_requests_by_model{model=\"%s\"} %d\n", model, count))
	}
	sb.WriteString("\n")

	// Errors by type
	sb.WriteString("# HELP fluxibri_errors_by_type Errors by classification type\n")
	sb.WriteString("# TYPE fluxibri_errors_by_type counter\n")
	for errorType, count := range m.errorsByType {
		sb.WriteString(fmt.Sprintf("fluxibri_errors_by_type{type=\"%s\"} %d\n", errorType, count))
	}
	sb.WriteString("\n")

	// Latency stats
	avgDuration := time.Duration(0)
	if m.successRequests > 0 {
		avgDuration = m.totalDuration / time.Duration(m.successRequests)
	}

	sb.WriteString("# HELP fluxibri_latency_seconds Request latency statistics\n")
	sb.WriteString("# TYPE fluxibri_latency_seconds gauge\n")
	sb.WriteString(fmt.Sprintf("fluxibri_latency_seconds{stat=\"min\"} %.3f\n", m.minDuration.Seconds()))
	sb.WriteString(fmt.Sprintf("fluxibri_latency_seconds{stat=\"max\"} %.3f\n", m.maxDuration.Seconds()))
	sb.WriteString(fmt.Sprintf("fluxibri_latency_seconds{stat=\"avg\"} %.3f\n", avgDuration.Seconds()))
	sb.WriteString("\n")

	// Token stats
	sb.WriteString("# HELP fluxibri_tokens_total Total tokens processed\n")
	sb.WriteString("# TYPE fluxibri_tokens_total counter\n")
	sb.WriteString(fmt.Sprintf("fluxibri_tokens_total{type=\"generated\"} %d\n", m.totalTokensGenerated))
	sb.WriteString(fmt.Sprintf("fluxibri_tokens_total{type=\"prompt\"} %d\n", m.totalTokensPrompt))
	sb.WriteString("\n")

	// Compute time (energy consumption proxy)
	sb.WriteString("# HELP fluxibri_compute_time_seconds Total compute time (worker generation duration)\n")
	sb.WriteString("# TYPE fluxibri_compute_time_seconds counter\n")
	sb.WriteString(fmt.Sprintf("fluxibri_compute_time_seconds %.2f\n", m.totalComputeTime.Seconds()))
	sb.WriteString("\n")

	// Compute time per request (average worker load)
	avgComputeTime := time.Duration(0)
	if m.successRequests > 0 {
		avgComputeTime = m.totalComputeTime / time.Duration(m.successRequests)
	}
	sb.WriteString("# HELP fluxibri_compute_time_per_request_seconds Average compute time per request\n")
	sb.WriteString("# TYPE fluxibri_compute_time_per_request_seconds gauge\n")
	sb.WriteString(fmt.Sprintf("fluxibri_compute_time_per_request_seconds %.3f\n", avgComputeTime.Seconds()))
	sb.WriteString("\n")

	// Energy estimation (very rough: assume 100W TDP for CPU/GPU during inference)
	// Energy (Wh) = Power (W) × Time (h)
	// Example: 100W × 1 hour = 100Wh = 0.1kWh
	const avgPowerWatts = 100.0 // Rough estimate for CPU/GPU inference
	energyWattHours := (m.totalComputeTime.Seconds() / 3600.0) * avgPowerWatts

	sb.WriteString("# HELP fluxibri_energy_consumption_wh Estimated energy consumption in watt-hours\n")
	sb.WriteString("# TYPE fluxibri_energy_consumption_wh gauge\n")
	sb.WriteString(fmt.Sprintf("fluxibri_energy_consumption_wh %.3f\n", energyWattHours))
	sb.WriteString(fmt.Sprintf("# Assumes average power draw of %.0fW during inference\n", avgPowerWatts))
	sb.WriteString("\n")

	// Tokens per second (throughput)
	tokensPerSec := float64(0)
	if m.totalDuration.Seconds() > 0 {
		tokensPerSec = float64(m.totalTokensGenerated) / m.totalDuration.Seconds()
	}
	sb.WriteString("# HELP fluxibri_throughput_tokens_per_second Token generation throughput\n")
	sb.WriteString("# TYPE fluxibri_throughput_tokens_per_second gauge\n")
	sb.WriteString(fmt.Sprintf("fluxibri_throughput_tokens_per_second %.2f\n", tokensPerSec))
	sb.WriteString("\n")

	return sb.String()
}

// GetSummary returns a human-readable summary
func (m *MetricsCollector) GetSummary() map[string]interface{} {
	if !m.enabled {
		return map[string]interface{}{
			"enabled": false,
		}
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	avgDuration := time.Duration(0)
	if m.successRequests > 0 {
		avgDuration = m.totalDuration / time.Duration(m.successRequests)
	}

	avgComputeTime := time.Duration(0)
	if m.successRequests > 0 {
		avgComputeTime = m.totalComputeTime / time.Duration(m.successRequests)
	}

	const avgPowerWatts = 100.0
	energyWattHours := (m.totalComputeTime.Seconds() / 3600.0) * avgPowerWatts

	return map[string]interface{}{
		"enabled":                true,
		"uptime":                 time.Since(m.startTime).String(),
		"total_requests":         m.totalRequests,
		"success_requests":       m.successRequests,
		"error_requests":         m.errorRequests,
		"total_tokens_generated": m.totalTokensGenerated,
		"total_tokens_prompt":    m.totalTokensPrompt,
		"avg_latency":            avgDuration.String(),
		"min_latency":            m.minDuration.String(),
		"max_latency":            m.maxDuration.String(),
		"total_compute_time":     m.totalComputeTime.String(),
		"avg_compute_time":       avgComputeTime.String(),
		"estimated_energy_wh":    fmt.Sprintf("%.2f", energyWattHours),
		"requests_by_model":      m.requestsByModel,
		"errors_by_type":         m.errorsByType,
	}
}
