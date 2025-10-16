// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package discovery

import (
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// Prometheus metrics for service discovery operations
var (
	// discoveryEventsTotal counts service discovery lifecycle events
	//
	// Labels:
	//   - service: orchestrator, retriever, worker-pico, worker-micro, etc.
	//   - event_type: register, deregister, heartbeat, resolve
	//
	// Research: FlexPipe (arXiv:2510.11938) - Dynamic service instance tracking
	discoveryEventsTotal = metrics.RegisterCounter(
		"discovery", "events_total",
		"Service discovery lifecycle events",
		[]string{metrics.LabelService, "event_type"},
	)

	// discoveryInstances tracks the current number of registered instances per service
	//
	// Labels:
	//   - service: orchestrator, retriever, worker-pico, etc.
	//
	// Research: Dodoor (arXiv:2510.12889) - Instance count for load distribution
	discoveryInstances = metrics.RegisterGauge(
		"discovery", "instances",
		"Current number of registered service instances",
		[]string{metrics.LabelService},
	)

	// discoveryResolveDuration tracks address resolution latency
	//
	// Labels:
	//   - service: orchestrator, retriever, etc.
	//   - strategy: round_robin, random, least_connections, prefer_freshest
	//
	// Buckets: 1ms-512ms (standard LLM latency buckets)
	// Research: Service resolution should be <5ms for minimal overhead
	discoveryResolveDuration = metrics.RegisterHistogram(
		"discovery", "resolve_duration_seconds",
		"Service address resolution duration",
		[]string{metrics.LabelService, "strategy"},
	)

	// discoveryRegistrationErrors counts failed registrations
	//
	// Labels:
	//   - service: orchestrator, retriever, etc.
	//
	// Use case: Monitor registration failures for debugging
	discoveryRegistrationErrors = metrics.RegisterCounter(
		"discovery", "registration_errors_total",
		"Failed service registrations",
		[]string{metrics.LabelService},
	)

	// discoveryHeartbeatMissed counts missed heartbeats
	//
	// Labels:
	//   - service: orchestrator, retriever, etc.
	//
	// Use case: Detect unhealthy instances before they're deregistered
	discoveryHeartbeatMissed = metrics.RegisterCounter(
		"discovery", "heartbeat_missed_total",
		"Missed service heartbeats",
		[]string{metrics.LabelService},
	)
)

// RecordEvent records a service discovery lifecycle event.
//
// Parameters:
//   - service: Service name (orchestrator, retriever, worker-pico, etc.)
//   - eventType: Event type (register, deregister, heartbeat, resolve)
//
// Example:
//
//	RecordEvent("orchestrator", "register")
func RecordEvent(service, eventType string) {
	discoveryEventsTotal.WithLabelValues(service, eventType).Inc()
}

// UpdateInstanceCount updates the instance count gauge for a service.
//
// Call this after Register/Deregister operations to keep the gauge accurate.
//
// Parameters:
//   - service: Service name
//   - count: Current number of registered instances
//
// Example:
//
//	instances, _ := registry.Instances(ctx, "orchestrator")
//	UpdateInstanceCount("orchestrator", len(instances))
func UpdateInstanceCount(service string, count int) {
	discoveryInstances.WithLabelValues(service).Set(float64(count))
}

// RecordResolve records an address resolution attempt.
//
// Parameters:
//   - service: Service name
//   - strategy: Load balancing strategy (round_robin, random, etc.)
//   - duration: Resolution duration
//
// Example:
//
//	start := time.Now()
//	addr, err := client.GetAddress(ctx)
//	RecordResolve("orchestrator", "round_robin", time.Since(start))
func RecordResolve(service, strategy string, duration time.Duration) {
	discoveryResolveDuration.WithLabelValues(service, strategy).Observe(duration.Seconds())
}

// RecordRegistrationError records a failed registration attempt.
//
// Parameters:
//   - service: Service name
//
// Example:
//
//	if err := registry.Register(ctx, inst); err != nil {
//	    RecordRegistrationError("orchestrator")
//	    return err
//	}
func RecordRegistrationError(service string) {
	discoveryRegistrationErrors.WithLabelValues(service).Inc()
}

// RecordHeartbeatMissed records a missed heartbeat.
//
// Call this when a heartbeat refresh fails (e.g., instance TTL expired).
//
// Parameters:
//   - service: Service name
//
// Example:
//
//	if err := registry.Heartbeat(ctx, "orchestrator", instanceID); err != nil {
//	    RecordHeartbeatMissed("orchestrator")
//	    return err
//	}
func RecordHeartbeatMissed(service string) {
	discoveryHeartbeatMissed.WithLabelValues(service).Inc()
}

// StrategyName converts LoadBalanceStrategy to a string for metrics labels.
//
// Parameters:
//   - strategy: LoadBalanceStrategy enum
//
// Returns:
//   - string: Strategy name (round_robin, random, least_connections, prefer_freshest)
func StrategyName(strategy LoadBalanceStrategy) string {
	switch strategy {
	case RoundRobin:
		return "round_robin"
	case Random:
		return "random"
	case LeastConnections:
		return "least_connections"
	case PreferFreshest:
		return "prefer_freshest"
	default:
		return "unknown"
	}
}
