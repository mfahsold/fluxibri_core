// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus"
)

// Prometheus metrics for session operations
var (
	// sessionOperationsTotal counts session operations by type and status
	//
	// Labels:
	//   - operation: get, put, append, delete
	//   - status: success, error
	//
	// Research: BanaServe (arXiv:2510.13223) - Operation-level metrics for cache migration decisions
	sessionOperationsTotal = metrics.RegisterCounter(
		"session", "operations_total",
		"Total session operations by type and status",
		[]string{metrics.LabelOperation, metrics.LabelStatus},
	)

	// sessionSizeBytes tracks session data sizes
	//
	// Labels:
	//   - operation: get, put, append
	//
	// Buckets: 1KB, 2KB, 4KB, 8KB, 16KB, 32KB, 64KB, 128KB, 256KB, 512KB
	// (Covers typical Warp-Core compressed session sizes)
	sessionSizeBytes = metrics.RegisterHistogram(
		"session", "size_bytes",
		"Session data size distribution by operation",
		[]string{metrics.LabelOperation},
	)

	// sessionDurationSeconds tracks session operation latencies
	//
	// Labels:
	//   - operation: get, put, append, delete
	//
	// Buckets: 1ms-512ms (standard LLM latency buckets from pkg/metrics)
	sessionDurationSeconds = metrics.RegisterHistogram(
		"session", "duration_seconds",
		"Session operation duration by type",
		[]string{metrics.LabelOperation},
	)

	// sessionDistribution shows current session count per Redis node
	//
	// Labels:
	//   - node: redis-master, redis-replica-1, redis-replica-2
	//
	// Research: Dodoor (arXiv:2510.12889) - Load distribution metrics for cache-aware scheduling
	sessionDistribution = metrics.RegisterGauge(
		"session", "distribution",
		"Current session count per Redis node",
		[]string{metrics.LabelNode},
	)

	// sessionShardHits counts consistent hash shard hits
	//
	// Labels:
	//   - node: redis-master, redis-replica-1, redis-replica-2
	//
	// Use case: Validate consistent hashing distribution
	sessionShardHits = metrics.RegisterCounter(
		"session", "shard_hits_total",
		"Consistent hash shard assignments by node",
		[]string{metrics.LabelNode},
	)
)

// InstrumentOperation wraps a session operation with Prometheus metrics.
//
// Automatically tracks:
//   - Operation count (success/error)
//   - Operation duration
//   - Data size (if provided)
//
// Parameters:
//   - ctx: Context for cancellation
//   - operation: Operation name (get, put, append, delete)
//   - dataSize: Size of session data in bytes (0 if not applicable)
//   - fn: Function to execute (return error on failure)
//
// Returns:
//   - error: Operation error (if any)
//
// Example:
//
//	err := InstrumentOperation(ctx, "get", len(data), func() error {
//	    // Actual session Get logic
//	    return redisClient.Get(ctx, key).Err()
//	})
func InstrumentOperation(ctx context.Context, operation string, dataSize int, fn func() error) error {
	// Start timer
	timer := prometheus.NewTimer(sessionDurationSeconds.WithLabelValues(operation))
	defer timer.ObserveDuration()

	// Execute operation
	err := fn()

	// Record result
	status := "success"
	if err != nil {
		status = "error"
	}
	sessionOperationsTotal.WithLabelValues(operation, status).Inc()

	// Record size (if applicable and successful)
	if err == nil && dataSize > 0 {
		sessionSizeBytes.WithLabelValues(operation).Observe(float64(dataSize))
	}

	return err
}

// RecordShardAssignment records a consistent hash shard assignment.
//
// Call this when a session is assigned to a Redis node via consistent hashing.
//
// Parameters:
//   - node: Redis node name (e.g., "redis-master", "redis-replica-1")
//
// Example:
//
//	node := s.consistentHash.Get(sessionID)
//	RecordShardAssignment(node)
func RecordShardAssignment(node string) {
	sessionShardHits.WithLabelValues(node).Inc()
}

// UpdateSessionDistribution updates the session count gauge for a Redis node.
//
// Call this periodically (e.g., every 30s) to track session distribution.
//
// Parameters:
//   - node: Redis node name (e.g., "redis-master")
//   - count: Current number of sessions on this node
//
// Example:
//
//	// In background goroutine
//	for {
//	    count, _ := redisClient.DBSize(ctx).Result()
//	    UpdateSessionDistribution("redis-master", count)
//	    time.Sleep(30 * time.Second)
//	}
func UpdateSessionDistribution(node string, count int64) {
	sessionDistribution.WithLabelValues(node).Set(float64(count))
}

// InstrumentedGet wraps ShardedStore.Get with metrics.
//
// This is a convenience wrapper for existing code.
//
// Example:
//
//	session, err := InstrumentedGet(ctx, store, sessionID)
func InstrumentedGet(ctx context.Context, store *ShardedStore, sessionID string) (*Session, error) {
	var session *Session
	var dataSize int

	err := InstrumentOperation(ctx, "get", 0, func() error {
		var getErr error
		session, getErr = store.Get(ctx, sessionID)
		if getErr == nil && session != nil {
			// Estimate data size (session ID + messages)
			dataSize = len(sessionID) + estimateSessionSize(session)
		}
		return getErr
	})

	// Update data size after successful retrieval
	if err == nil && dataSize > 0 {
		sessionSizeBytes.WithLabelValues("get").Observe(float64(dataSize))
	}

	return session, err
}

// InstrumentedPut wraps ShardedStore.Put with metrics.
//
// Example:
//
//	err := InstrumentedPut(ctx, store, session)
func InstrumentedPut(ctx context.Context, store *ShardedStore, session *Session) error {
	// Estimate data size
	dataSize := len(session.ID) + estimateSessionSize(session)

	return InstrumentOperation(ctx, "put", dataSize, func() error {
		return store.Put(ctx, session)
	})
}

// InstrumentedAppend wraps ShardedStore.Append with metrics.
//
// Example:
//
//	msg := Message{Role: "user", Content: "Hello"}
//	err := InstrumentedAppend(ctx, store, sessionID, msg)
func InstrumentedAppend(ctx context.Context, store *ShardedStore, sessionID string, msg Message) error {
	dataSize := len(msg.Content) + len(msg.Role)

	return InstrumentOperation(ctx, "append", dataSize, func() error {
		return store.Append(ctx, sessionID, msg)
	})
}

// InstrumentedDelete wraps ShardedStore.Delete with metrics.
//
// Example:
//
//	err := InstrumentedDelete(ctx, store, sessionID)
func InstrumentedDelete(ctx context.Context, store *ShardedStore, sessionID string) error {
	return InstrumentOperation(ctx, "delete", 0, func() error {
		return store.Delete(ctx, sessionID)
	})
}

// estimateSessionSize estimates the uncompressed size of a session.
//
// Calculation: sum of all message contents + metadata overhead
func estimateSessionSize(session *Session) int {
	if session == nil {
		return 0
	}

	size := len(session.ID) + len(session.UserID)
	for _, msg := range session.Messages {
		size += len(msg.Role) + len(msg.Content)
	}
	return size
}

// StartSessionDistributionMonitor starts a background goroutine to update session distribution metrics.
//
// Call this once at service startup.
//
// Parameters:
//   - ctx: Context for cancellation
//   - store: ShardedStore instance
//   - interval: Update interval (e.g., 30 * time.Second)
//
// Example:
//
//	// In cmd/orchestrator/main.go
//	go session.StartSessionDistributionMonitor(ctx, shardedStore, 30*time.Second)
func StartSessionDistributionMonitor(ctx context.Context, store *ShardedStore, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Get session counts per node using Redis DBSIZE
			// This is an approximation - actual implementation would need
			// access to store internals or a new CountSessions() method
			// For now, skip actual counting (placeholder for future enhancement)
			//
			// TODO: Add ShardedStore.GetNodeStats() method to return per-node counts
		}
	}
}
