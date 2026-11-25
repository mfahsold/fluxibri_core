// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/redis/go-redis/v9"
)

// ProgressTracker monitors job liveness via token stream + status events.
// It implements an event-based timeout system with two tiers:
//  1. Inactivity Timeout: Kill if no progress (tokens/status) for X seconds
//  2. Absolute Timeout: Safety net for runaway jobs (max total duration)
//
// Architecture Pattern: "Sliding Window Timeout"
//   - Traditional: Job killed at t=30s regardless of progress
//   - Event-Based: Deadline extends on each token/status event
//
// Example (ARM64 CPU-only, TTFT=69s):
//   - Job starts: t=0, deadline=210s (inactivity timeout)
//   - First token: t=69s, deadline=279s (slides forward)
//   - Token stream: t=70s-120s, deadline keeps sliding
//   - Result: ✅ No premature timeout despite 69s TTFT
type ProgressTracker struct {
	jobID             string
	tier              string
	rdb               *redis.Client
	lastActivity      time.Time
	mu                sync.RWMutex
	inactivityTimeout time.Duration // e.g., 210s (2×TTFT + 50% margin)
	absoluteTimeout   time.Duration // e.g., 300s (safety net for runaway jobs)
	tokenCount        int
	statusEventCount  int
}

// NewProgressTracker creates a tracker for a job.
//
// Parameters:
//   - jobID: Unique job identifier
//   - tier: Worker tier (micro/small/big) for metrics
//   - rdb: Redis client for pub/sub monitoring
//   - inactivityTimeout: Max duration without progress (tokens/status)
//   - absoluteTimeout: Max total job duration (safety net)
//
// Returns:
//   - *ProgressTracker: Configured tracker ready for monitoring
//
// Example:
//
//	tracker := NewProgressTracker(
//	    "job-123",
//	    "micro",
//	    redisClient,
//	    210*time.Second,  // 2×TTFT + 50% margin
//	    300*time.Second,  // 5 minutes max
//	)
func NewProgressTracker(jobID, tier string, rdb *redis.Client, inactivityTimeout, absoluteTimeout time.Duration) *ProgressTracker {
	return &ProgressTracker{
		jobID:             jobID,
		tier:              tier,
		rdb:               rdb,
		lastActivity:      time.Now(),
		inactivityTimeout: inactivityTimeout,
		absoluteTimeout:   absoluteTimeout,
	}
}

// RecordActivity updates last activity timestamp (called on token/status events).
// This resets the inactivity timer, implementing the "sliding window" pattern.
//
// Parameters:
//   - eventType: "token" or "status" for metrics tracking
//
// Thread-safe: Uses mutex to protect shared state.
//
// Example:
//
//	// In token forwarding goroutine
//	for token := range tokenCh {
//	    tracker.RecordActivity("token")
//	    // ... forward token ...
//	}
func (pt *ProgressTracker) RecordActivity(eventType string) {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	now := time.Now()
	inactivityDuration := now.Sub(pt.lastActivity)
	pt.lastActivity = now

	if eventType == "token" {
		pt.tokenCount++
	} else if eventType == "status" {
		pt.statusEventCount++
	}

	// Record progress event metric (use "unknown" if tier is empty to prevent nil pointer panics)
	tier := pt.tier
	if tier == "" {
		tier = "unknown"
	}
	metrics.RecordJobProgressEvent(tier, eventType)

	// Log significant inactivity gaps (> 10s between events)
	if inactivityDuration > 10*time.Second {
		logging.Logger.Sugar().Debugw("📊 [PROGRESS_ACTIVITY] Significant gap between events",
			"job_id", pt.jobID,
			"tier", pt.tier,
			"event_type", eventType,
			"gap_seconds", int(inactivityDuration.Seconds()),
			"tokens", pt.tokenCount,
			"status_events", pt.statusEventCount,
		)
	}
}

// ShouldTimeout checks if job should be killed due to inactivity or absolute timeout.
//
// Parameters:
//   - startTime: Job start timestamp for absolute timeout calculation
//
// Returns:
//   - shouldTimeout: true if job should be cancelled
//   - reason: Human-readable explanation for timeout (for logs/metrics)
//
// Rules:
//  1. Absolute Timeout: totalDuration > absoluteTimeout (safety net for runaway jobs)
//  2. Inactivity Timeout: inactivityDuration > inactivityTimeout (no progress)
//
// Thread-safe: Uses RLock for read-only access.
//
// Example:
//
//	if shouldTimeout, reason := tracker.ShouldTimeout(jobStartTime); shouldTimeout {
//	    log.Warnf("Job timed out: %s", reason)
//	    cancel() // Cancel context
//	}
func (pt *ProgressTracker) ShouldTimeout(startTime time.Time) (bool, string) {
	pt.mu.RLock()
	defer pt.mu.RUnlock()

	now := time.Now()
	inactivityDuration := now.Sub(pt.lastActivity)
	totalDuration := now.Sub(startTime)

	// Rule 1: Absolute timeout (safety net for runaway jobs)
	if totalDuration > pt.absoluteTimeout {
		return true, fmt.Sprintf("absolute timeout: %v > %v (tokens: %d, status_events: %d)",
			totalDuration.Round(time.Second), pt.absoluteTimeout, pt.tokenCount, pt.statusEventCount)
	}

	// Rule 2: Inactivity timeout (no progress for X seconds)
	if inactivityDuration > pt.inactivityTimeout {
		return true, fmt.Sprintf("inactivity timeout: %v since last activity (tokens: %d, status_events: %d)",
			inactivityDuration.Round(time.Second), pt.tokenCount, pt.statusEventCount)
	}

	return false, ""
}

// MonitorWithContext runs a goroutine checking for timeout conditions every 5 seconds.
// When timeout is detected, it cancels the provided context and exits.
//
// Parameters:
//   - ctx: Parent context to listen for cancellation
//   - cancel: Cancel function to call when timeout detected
//   - startTime: Job start timestamp for absolute timeout calculation
//
// Goroutine-safe: Designed to run as a background goroutine.
//
// Implementation notes:
//   - Check interval: 5s (fast enough to detect hangs, slow enough to be cheap)
//   - Metrics: Records timeout reason (inactivity vs absolute) for Prometheus
//   - Cleanup: Exits gracefully when parent context cancelled
//
// Example:
//
//	ctx, cancel := context.WithCancel(parentCtx)
//	tracker := NewProgressTracker(jobID, tier, rdb, 210*time.Second, 300*time.Second)
//	go tracker.MonitorWithContext(ctx, cancel, time.Now())
//	// ... await job result ...
//	defer cancel() // Stop monitor when job completes
func (pt *ProgressTracker) MonitorWithContext(ctx context.Context, cancel context.CancelFunc, startTime time.Time) {
	ticker := time.NewTicker(5 * time.Second) // Check every 5s
	defer ticker.Stop()

	logging.Logger.Sugar().Debugw("🎯 [PROGRESS_MONITOR_START] Starting event-based timeout monitor",
		"job_id", pt.jobID,
		"tier", pt.tier,
		"inactivity_timeout_sec", int(pt.inactivityTimeout.Seconds()),
		"absolute_timeout_sec", int(pt.absoluteTimeout.Seconds()),
	)

	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Debugw("🎯 [PROGRESS_MONITOR_STOP] Context cancelled, stopping monitor",
				"job_id", pt.jobID,
				"tier", pt.tier,
				"tokens", pt.tokenCount,
				"status_events", pt.statusEventCount,
			)
			return

		case <-ticker.C:
			if shouldTimeout, reason := pt.ShouldTimeout(startTime); shouldTimeout {
				// Determine timeout type for metrics
				timeoutType := "inactivity"
				if totalDuration := time.Since(startTime); totalDuration > pt.absoluteTimeout {
					timeoutType = "absolute"
				}

				// Record metrics
				metrics.RecordJobTimeout(pt.tier, timeoutType)

				pt.mu.RLock()
				inactivityDuration := time.Since(pt.lastActivity)
				totalDuration := time.Since(startTime)
				pt.mu.RUnlock()

				metrics.RecordJobInactivityDuration(pt.tier, inactivityDuration.Seconds())

				logging.Logger.Sugar().Warnw("⏱️ [PROGRESS_TIMEOUT] Job timed out (event-based)",
					"job_id", pt.jobID,
					"tier", pt.tier,
					"reason", reason,
					"timeout_type", timeoutType,
					"total_duration_sec", int(totalDuration.Seconds()),
					"inactivity_duration_sec", int(inactivityDuration.Seconds()),
					"tokens_received", pt.tokenCount,
					"status_events_received", pt.statusEventCount,
				)

				cancel() // Cancel context due to inactivity/absolute timeout
				return
			}
		}
	}
}

// Stats returns current progress statistics (for debugging/logging).
//
// Returns:
//   - tokenCount: Number of tokens received
//   - statusEventCount: Number of status events received
//   - lastActivityAge: Duration since last activity
//
// Thread-safe: Uses RLock for read-only access.
//
// Example:
//
//	tokens, events, age := tracker.Stats()
//	log.Infof("Job progress: %d tokens, %d events, last activity %v ago",
//	    tokens, events, age)
func (pt *ProgressTracker) Stats() (tokenCount, statusEventCount int, lastActivityAge time.Duration) {
	pt.mu.RLock()
	defer pt.mu.RUnlock()

	return pt.tokenCount, pt.statusEventCount, time.Since(pt.lastActivity)
}
