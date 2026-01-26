// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package multinode provides Prometheus metrics for multinode deployments.
//
// Implementation Focus:
//   - Service registry metrics (discovery, registration)
//   - Load balancer metrics (request routing, failover)
//   - Cluster health metrics (node availability, latency)
//   - Scalability metrics (horizontal scaling, resource distribution)
//
// Research Foundation:
//   - Kubernetes Metrics Patterns: service availability, pod distribution
//   - Redis Cluster Monitoring: shard distribution, sentinel failover
//   - HAProxy Operational Visibility: backend status, request distribution
//
// Usage:
//
//	// Register multinode metrics
//	metrics.InitMultinodeMetrics()
//
//	// Record service discovery events
//	metrics.RecordDiscoveryEvent("orchestrator", true, 15*time.Millisecond)
//
//	// Update node counts
//	metrics.UpdateNodeCount("orchestrator", 3)
//	metrics.UpdateNodeCount("worker_small", 2)
//
// Multinode Dashboard Queries:
//
//	Sum of healthy nodes: sum(metrics_nodes_healthy{status="up"}) by (service)
//	Request distribution: rate(metrics_loadbalancer_requests_total[5m]) by (backend)
//	Discovery latency: histogram_quantile(0.95, rate(metrics_discovery_duration_seconds[5m]))
package metrics

import (
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/prometheus/client_golang/prometheus"
)

// InitMultinodeMetrics registers all multinode-related Prometheus metrics.
//
// Should be called during service initialization, after global registry setup.
// Safe to call multiple times (idempotent).
func InitMultinodeMetrics() {
	// Service registry metrics
	discoveryEventsTotal = RegisterCounter(
		"discovery", "events_total",
		"Total service discovery events",
		[]string{LabelService, LabelStatus},
	)

	discoveryErrorsTotal = RegisterCounter(
		"discovery", "errors_total",
		"Total service discovery errors",
		[]string{LabelService, "error_type"},
	)

	discoveryDurationSeconds = RegisterHistogram(
		"discovery", "duration_seconds",
		"Service discovery duration",
		[]string{LabelService, LabelStatus},
	)

	nodesTotal = RegisterGauge(
		"nodes", "total",
		"Total number of registered nodes",
		[]string{LabelService},
	)

	nodesHealthy = RegisterGauge(
		"nodes", "healthy",
		"Number of healthy registered nodes",
		[]string{LabelService},
	)

	// Load balancer metrics
	loadbalancerRequestsTotal = RegisterCounter(
		"loadbalancer", "requests_total",
		"Total load balancer requests",
		[]string{"backend", "frontend", LabelStatus},
	)

	loadbalancerLatencySeconds = RegisterHistogram(
		"loadbalancer", "latency_seconds",
		"Load balancer request latency",
		[]string{"backend", "frontend"},
	)

	loadbalancerBackendUp = RegisterGauge(
		"loadbalancer", "backend_up",
		"Backend server health status (1=up, 0=down)",
		[]string{"backend", "server"},
	)

	loadbalancerActiveConnections = RegisterGauge(
		"loadbalancer", "active_connections",
		"Current active connections per backend",
		[]string{"backend"},
	)

	// Heartbeat metrics
	heartbeatsTotal = RegisterCounter(
		"heartbeat", "total",
		"Total heartbeat operations",
		[]string{LabelService, LabelStatus},
	)

	heartbeatLatencySeconds = RegisterHistogram(
		"heartbeat", "latency_seconds",
		"Heartbeat operation latency",
		[]string{LabelService},
	)

	heartbeatMissesTotal = RegisterCounter(
		"heartbeat", "misses_total",
		"Total missed heartbeats (service deregistration indicators)",
		[]string{LabelService},
	)

	// Node lifecycle metrics
	nodeRegistrationsTotal = RegisterCounter(
		"node", "registrations_total",
		"Total node registrations",
		[]string{LabelService, LabelTier},
	)

	nodeDeregistrationsTotal = RegisterCounter(
		"node", "deregistrations_total",
		"Total node deregistrations",
		[]string{LabelService, LabelTier},
	)

	nodeFailoversTotal = RegisterCounter(
		"node", "failovers_total",
		"Total automatic failovers",
		[]string{LabelService},
	)

	// Cluster topology metrics
	clusterNodesTotal = RegisterGauge(
		"cluster", "nodes_total",
		"Total nodes in cluster",
		[]string{"cluster_type"}, // "redis", "orchestrator", etc
	)

	clusterSlotCoverage = RegisterGauge(
		"cluster", "slot_coverage",
		"Cluster key slot coverage percentage (0-100)",
		[]string{"cluster_type"},
	)

	clusterPartitionEventsTotal = RegisterCounter(
		"cluster", "partition_events_total",
		"Total cluster partition/network split events",
		[]string{"cluster_type", "resolution_type"}, // manual, automatic
	)

	// Service health metrics (newly added for health endpoints)
	healthRequestsTotal = RegisterCounter(
		"health", "requests_total",
		"Total health endpoint requests",
		[]string{LabelService, LabelTier, "endpoint"}, // endpoint: "health", "ready"
	)

	healthRequestsDurationSeconds = RegisterHistogram(
		"health", "requests_duration_seconds",
		"Health endpoint request duration",
		[]string{LabelService, LabelTier, "endpoint"},
	)

	healthChecksFailedTotal = RegisterCounter(
		"health", "checks_failed_total",
		"Total failed health checks",
		[]string{LabelService, LabelTier, "endpoint"},
	)

	serviceHealthStatus = RegisterGauge(
		"service", "health_status",
		"Current health status of service (0=unhealthy, 1=healthy)",
		[]string{LabelService, LabelNode},
	)

	// Job progress metrics (event-based timeout system)
	jobProgressEventsTotal = RegisterCounter(
		"job", "progress_events_total",
		"Total job progress events (tokens + status updates)",
		[]string{LabelTier, "event_type"}, // event_type: "token", "status"
	)

	jobTimeoutReasonsTotal = RegisterCounter(
		"job", "timeout_reasons_total",
		"Reasons for job timeouts (inactivity vs absolute)",
		[]string{LabelTier, "reason"}, // reason: "inactivity", "absolute"
	)

	jobInactivityDurationSeconds = RegisterHistogram(
		"job", "inactivity_duration_seconds",
		"Duration of inactivity before timeout",
		[]string{LabelTier},
	)
}

// Multinode metric variables (initialized by InitMultinodeMetrics)
var (
	discoveryEventsTotal          *prometheus.CounterVec
	discoveryErrorsTotal          *prometheus.CounterVec
	discoveryDurationSeconds      *prometheus.HistogramVec
	nodesTotal                    *prometheus.GaugeVec
	nodesHealthy                  *prometheus.GaugeVec
	loadbalancerRequestsTotal     *prometheus.CounterVec
	loadbalancerLatencySeconds    *prometheus.HistogramVec
	jobProgressEventsTotal        *prometheus.CounterVec
	jobTimeoutReasonsTotal        *prometheus.CounterVec
	jobInactivityDurationSeconds  *prometheus.HistogramVec
	loadbalancerBackendUp         *prometheus.GaugeVec
	loadbalancerActiveConnections *prometheus.GaugeVec
	heartbeatsTotal               *prometheus.CounterVec
	heartbeatLatencySeconds       *prometheus.HistogramVec
	heartbeatMissesTotal          *prometheus.CounterVec
	nodeRegistrationsTotal        *prometheus.CounterVec
	nodeDeregistrationsTotal      *prometheus.CounterVec
	nodeFailoversTotal            *prometheus.CounterVec
	clusterNodesTotal             *prometheus.GaugeVec
	clusterSlotCoverage           *prometheus.GaugeVec
	clusterPartitionEventsTotal   *prometheus.CounterVec
	// Health endpoint metrics
	healthRequestsTotal           *prometheus.CounterVec
	healthRequestsDurationSeconds *prometheus.HistogramVec
	healthChecksFailedTotal       *prometheus.CounterVec
	serviceHealthStatus           *prometheus.GaugeVec
)

// RecordDiscoveryEvent records a service discovery event.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator", "retriever")
//   - success: Whether discovery was successful
//   - duration: Time taken for discovery operation
//
// Example:
//
//	timer := prometheus.NewTimer(prometheus.ObserverFunc(func(v float64) {
//	    metrics.RecordDiscoveryEvent("orchestrator", true, time.Duration(v*float64(time.Second)))
//	}))
//	defer timer.ObserveDuration()
//	// ... discovery logic ...
func RecordDiscoveryEvent(service string, success bool, duration time.Duration) {
	status := "success"
	if !success {
		status = "failure"
	}
	discoveryEventsTotal.WithLabelValues(service, status).Inc()
	discoveryDurationSeconds.WithLabelValues(service, status).Observe(duration.Seconds())
}

// RecordDiscoveryError records a service discovery error.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - errorType: Error type (e.g., "timeout", "network", "not_found")
//
// Example:
//
//	metrics.RecordDiscoveryError("orchestrator", "timeout")
func RecordDiscoveryError(service, errorType string) {
	discoveryErrorsTotal.WithLabelValues(service, errorType).Inc()
}

// UpdateNodeCount updates the total node count for a service.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - count: Current total number of nodes
//
// Example:
//
//	metrics.UpdateNodeCount("orchestrator", 3)
func UpdateNodeCount(service string, count int) {
	nodesTotal.WithLabelValues(service).Set(float64(count))
}

// UpdateHealthyNodeCount updates the healthy node count for a service.
//
// Use this after health checks to track operational capacity.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - count: Current number of healthy nodes
//
// Example:
//
//	metrics.UpdateHealthyNodeCount("worker_small", 2)
func UpdateHealthyNodeCount(service string, count int) {
	nodesHealthy.WithLabelValues(service).Set(float64(count))
}

// RecordLoadBalancerRequest records a load balancer request.
//
// Parameters:
//   - backend: Backend service (e.g., "orchestrator-pool")
//   - frontend: Frontend interface (e.g., "api-http")
//   - success: Whether request was successful
//   - duration: Request processing time
//
// Example:
//
//	timer := prometheus.NewTimer(prometheus.ObserverFunc(func(v float64) {
//	    metrics.RecordLoadBalancerRequest("orchestrator-1", "grpc", true, time.Duration(v*float64(time.Second)))
//	}))
//	defer timer.ObserveDuration()
//	// ... request processing ...
func RecordLoadBalancerRequest(backend, frontend string, success bool, duration time.Duration) {
	status := "success"
	if !success {
		status = "failure"
	}
	loadbalancerRequestsTotal.WithLabelValues(backend, frontend, status).Inc()
	loadbalancerLatencySeconds.WithLabelValues(backend, frontend).Observe(duration.Seconds())
}

// UpdateBackendHealth updates the health status of a load balancer backend.
//
// Parameters:
//   - backend: Backend name (e.g., "orchestrator-pool")
//   - server: Server name (e.g., "orchestrator-1")
//   - healthy: Whether server is healthy
//
// Example:
//
//	metrics.UpdateBackendHealth("orchestrator-pool", "orchestrator-1", true)
func UpdateBackendHealth(backend, server string, healthy bool) {
	value := float64(0)
	if healthy {
		value = 1
	}
	loadbalancerBackendUp.WithLabelValues(backend, server).Set(value)
}

// UpdateActiveConnections updates the active connection count for a backend.
//
// Parameters:
//   - backend: Backend name (e.g., "orchestrator-pool")
//   - connections: Current active connection count
//
// Example:
//
//	metrics.UpdateActiveConnections("orchestrator-pool", 42)
func UpdateActiveConnections(backend string, connections int) {
	loadbalancerActiveConnections.WithLabelValues(backend).Set(float64(connections))
}

// RecordHeartbeat records a heartbeat operation.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - success: Whether heartbeat was successful
//   - duration: Time taken for heartbeat
//
// Example:
//
//	timer := prometheus.NewTimer(prometheus.ObserverFunc(func(v float64) {
//	    metrics.RecordHeartbeat("orchestrator", true, time.Duration(v*float64(time.Second)))
//	}))
//	defer timer.ObserveDuration()
//	// ... heartbeat logic ...
func RecordHeartbeat(service string, success bool, duration time.Duration) {
	status := "success"
	if !success {
		status = "failure"
	}
	heartbeatsTotal.WithLabelValues(service, status).Inc()
	heartbeatLatencySeconds.WithLabelValues(service).Observe(duration.Seconds())
}

// RecordHeartbeatMiss records a missed heartbeat.
//
// Use this when a service fails to heartbeat within expected interval.
// This is a strong indicator of node failure or network issues.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//
// Example:
//
//	metrics.RecordHeartbeatMiss("worker_small")
func RecordHeartbeatMiss(service string) {
	heartbeatMissesTotal.WithLabelValues(service).Inc()
}

// RecordNodeRegistration records a node registration event.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - tier: Node tier (empty string for non-tiered services)
//
// Example:
//
//	metrics.RecordNodeRegistration("orchestrator", "")
//	metrics.RecordNodeRegistration("worker", "small")
func RecordNodeRegistration(service, tier string) {
	nodeRegistrationsTotal.WithLabelValues(service, tier).Inc()
}

// RecordNodeDeregistration records a node deregistration event.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - tier: Node tier (empty string for non-tiered services)
//
// Example:
//
//	metrics.RecordNodeDeregistration("orchestrator", "")
//	metrics.RecordNodeDeregistration("worker", "small")
func RecordNodeDeregistration(service, tier string) {
	nodeDeregistrationsTotal.WithLabelValues(service, tier).Inc()
}

// RecordNodeFailover records an automatic failover event.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//
// Example:
//
//	metrics.RecordNodeFailover("orchestrator")
func RecordNodeFailover(service string) {
	nodeFailoversTotal.WithLabelValues(service).Inc()
}

// UpdateClusterNodes updates the total node count for a cluster.
//
// Parameters:
//   - clusterType: Cluster type (e.g., "redis", "orchestrator")
//   - count: Total number of nodes in cluster
//
// Example:
//
//	metrics.UpdateClusterNodes("redis", 3)
func UpdateClusterNodes(clusterType string, count int) {
	clusterNodesTotal.WithLabelValues(clusterType).Set(float64(count))
}

// UpdateSlotCoverage updates the key slot coverage percentage for sharded clusters.
//
// Parameters:
//   - clusterType: Cluster type (e.g., "redis")
//   - coverage: Coverage percentage (0-100)
//
// Example:
//
//	metrics.UpdateSlotCoverage("redis", 85.5)
func UpdateSlotCoverage(clusterType string, coverage float64) {
	clusterSlotCoverage.WithLabelValues(clusterType).Set(coverage)
}

// RecordClusterPartition records a cluster partition/network split event.
//
// Parameters:
//   - clusterType: Cluster type (e.g., "redis")
//   - resolutionType: How partition was resolved ("manual", "automatic")
//
// Example:
//
//	metrics.RecordClusterPartition("redis", "automatic")
func RecordClusterPartition(clusterType, resolutionType string) {
	clusterPartitionEventsTotal.WithLabelValues(clusterType, resolutionType).Inc()
}

// RecordHealthRequest records a health endpoint request.
//
// Parameters:
//   - service: Service name (e.g., "worker_big")
//   - tier: Service tier (e.g., "big", empty for non-tiered services)
//   - endpoint: Endpoint name ("health" or "ready")
//   - success: Whether request was successful
//   - duration: Request processing time
//
// Example:
//
//	timer := prometheus.NewTimer(prometheus.ObserverFunc(func(v float64) {
//	    metrics.RecordHealthRequest("worker_small", "small", "health", true, time.Duration(v*float64(time.Second)))
//	}))
//	defer timer.ObserveDuration()
//	// ... health check logic ...
func RecordHealthRequest(service, tier, endpoint string, success bool, duration time.Duration) {
	status := "success"
	if !success {
		status = "failure"
	}
	healthRequestsTotal.WithLabelValues(service, tier, endpoint, status).Inc()
	healthRequestsDurationSeconds.WithLabelValues(service, tier, endpoint).Observe(duration.Seconds())
}

// RecordHealthCheckFailure records a failed health check.
//
// Use this when a health check returns an unhealthy status.
//
// Parameters:
//   - service: Service name (e.g., "worker_small")
//   - tier: Service tier (e.g., "small")
//   - endpoint: Endpoint name ("health" or "ready")
//
// Example:
//
//	metrics.RecordHealthCheckFailure("orchestrator", "", "ready")
func RecordHealthCheckFailure(service, tier, endpoint string) {
	healthChecksFailedTotal.WithLabelValues(service, tier, endpoint).Inc()
}

// UpdateServiceHealthStatus updates the current health status of a service instance.
//
// Parameters:
//   - service: Service name (e.g., "orchestrator")
//   - node: Node/instance name (e.g., "orchestrator-1")
//   - healthy: Current health status
//
// Example:
//
//	metrics.UpdateServiceHealthStatus("worker_small", "worker-001", true)
func UpdateServiceHealthStatus(service, node string, healthy bool) {
	value := float64(0)
	if healthy {
		value = 1
	}
	serviceHealthStatus.WithLabelValues(service, node).Set(value)
}

// RecordJobProgressEvent records a job progress event (token or status update).
// Used by event-based timeout system to track job activity.
//
// Parameters:
//   - tier: Worker tier (micro/small/big)
//   - eventType: "token" or "status"
//
// Example:
//
//	metrics.RecordJobProgressEvent("micro", "token")
func RecordJobProgressEvent(tier, eventType string) {
	if jobProgressEventsTotal == nil {
		logging.Logger.Sugar().Warnw("jobProgressEventsTotal metric not initialized - skipping",
			"tier", tier,
			"event_type", eventType,
		)
		return
	}
	jobProgressEventsTotal.WithLabelValues(tier, eventType).Inc()
}

// RecordJobTimeout records a job timeout event.
// Used by event-based timeout system to track timeout reasons.
//
// Parameters:
//   - tier: Worker tier (micro/small/big)
//   - reason: "inactivity" or "absolute"
//
// Example:
//
//	metrics.RecordJobTimeout("small", "inactivity")
func RecordJobTimeout(tier, reason string) {
	jobTimeoutReasonsTotal.WithLabelValues(tier, reason).Inc()
}

// RecordJobInactivityDuration records the duration of inactivity before timeout.
// Used by event-based timeout system for tuning inactivity thresholds.
//
// Parameters:
//   - tier: Worker tier (micro/small/big)
//   - seconds: Inactivity duration in seconds
//
// Example:
//
//	metrics.RecordJobInactivityDuration("big", 215.3)
func RecordJobInactivityDuration(tier string, seconds float64) {
	jobInactivityDurationSeconds.WithLabelValues(tier).Observe(seconds)
}
