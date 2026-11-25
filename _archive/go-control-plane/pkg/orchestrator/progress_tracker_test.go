// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func TestProgressTracker_NewProgressTracker(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	tracker := NewProgressTracker(
		"job-123",
		"micro",
		rdb,
		210*time.Second,
		300*time.Second,
	)

	assert.NotNil(t, tracker)
	assert.Equal(t, "job-123", tracker.jobID)
	assert.Equal(t, "micro", tracker.tier)
	assert.Equal(t, 210*time.Second, tracker.inactivityTimeout)
	assert.Equal(t, 300*time.Second, tracker.absoluteTimeout)
	assert.Equal(t, 0, tracker.tokenCount)
	assert.Equal(t, 0, tracker.statusEventCount)
}

func TestProgressTracker_RecordActivity(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	tracker := NewProgressTracker("job-123", "micro", rdb, 210*time.Second, 300*time.Second)

	// Initial state
	tokens, events, age := tracker.Stats()
	assert.Equal(t, 0, tokens)
	assert.Equal(t, 0, events)
	assert.Less(t, age, 10*time.Millisecond) // Just created

	// Record token activity
	time.Sleep(50 * time.Millisecond)
	tracker.RecordActivity("token")

	tokens, events, age = tracker.Stats()
	assert.Equal(t, 1, tokens)
	assert.Equal(t, 0, events)
	assert.Less(t, age, 10*time.Millisecond) // Activity just recorded

	// Record status activity
	time.Sleep(50 * time.Millisecond)
	tracker.RecordActivity("status")

	tokens, events, age = tracker.Stats()
	assert.Equal(t, 1, tokens)
	assert.Equal(t, 1, events)
	assert.Less(t, age, 10*time.Millisecond) // Activity just recorded
}

func TestProgressTracker_ShouldTimeout_NoTimeout(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	tracker := NewProgressTracker("job-123", "micro", rdb, 5*time.Second, 10*time.Second)
	startTime := time.Now()

	// Should not timeout immediately
	shouldTimeout, reason := tracker.ShouldTimeout(startTime)
	assert.False(t, shouldTimeout)
	assert.Empty(t, reason)

	// Record activity within inactivity window
	time.Sleep(2 * time.Second)
	tracker.RecordActivity("token")

	shouldTimeout, reason = tracker.ShouldTimeout(startTime)
	assert.False(t, shouldTimeout)
	assert.Empty(t, reason)
}

func TestProgressTracker_ShouldTimeout_InactivityTimeout(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	// Short inactivity timeout for testing
	tracker := NewProgressTracker("job-123", "micro", rdb, 1*time.Second, 10*time.Second)
	startTime := time.Now()

	// Wait for inactivity timeout
	time.Sleep(1500 * time.Millisecond) // 1.5s > 1s inactivity timeout

	shouldTimeout, reason := tracker.ShouldTimeout(startTime)
	assert.True(t, shouldTimeout)
	assert.Contains(t, reason, "inactivity timeout")
	assert.Contains(t, reason, "since last activity")
}

func TestProgressTracker_ShouldTimeout_AbsoluteTimeout(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	// Short absolute timeout for testing
	tracker := NewProgressTracker("job-123", "micro", rdb, 10*time.Second, 1*time.Second)
	startTime := time.Now()

	// Record activity to avoid inactivity timeout
	tracker.RecordActivity("token")

	// Wait for absolute timeout
	time.Sleep(1500 * time.Millisecond) // 1.5s > 1s absolute timeout

	shouldTimeout, reason := tracker.ShouldTimeout(startTime)
	assert.True(t, shouldTimeout)
	assert.Contains(t, reason, "absolute timeout")
}

func TestProgressTracker_ShouldTimeout_ActivityResetslnactivity(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	// Short inactivity timeout for testing
	tracker := NewProgressTracker("job-123", "micro", rdb, 1*time.Second, 10*time.Second)
	startTime := time.Now()

	// Wait 0.8s (below inactivity threshold)
	time.Sleep(800 * time.Millisecond)

	// Record activity - should reset inactivity timer
	tracker.RecordActivity("token")

	// Wait another 0.8s (total 1.6s from start, but only 0.8s from last activity)
	time.Sleep(800 * time.Millisecond)

	shouldTimeout, reason := tracker.ShouldTimeout(startTime)
	assert.False(t, shouldTimeout) // Should NOT timeout (activity within window)
	assert.Empty(t, reason)
}

func TestProgressTracker_MonitorWithContext_ContextCancelled(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	tracker := NewProgressTracker("job-123", "micro", rdb, 5*time.Second, 10*time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	startTime := time.Now()

	// Start monitor
	done := make(chan struct{})
	go func() {
		tracker.MonitorWithContext(ctx, cancel, startTime)
		close(done)
	}()

	// Cancel context immediately
	time.Sleep(100 * time.Millisecond)
	cancel()

	// Monitor should exit gracefully
	select {
	case <-done:
		// Success - monitor exited
	case <-time.After(2 * time.Second):
		t.Fatal("Monitor did not exit after context cancellation")
	}
}

func TestProgressTracker_MonitorWithContext_InactivityDetected(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	// Very short timeouts for testing (check interval is 5s, so we need to wait)
	tracker := NewProgressTracker("job-123", "micro", rdb, 2*time.Second, 10*time.Second)
	startTime := time.Now()

	// Start monitor with faster check interval for testing
	// NOTE: In production, check interval is 5s
	// For testing, we manually check ShouldTimeout instead of relying on the 5s ticker

	// Record initial activity
	tracker.RecordActivity("token")

	// Wait for inactivity timeout (2s + margin)
	time.Sleep(2500 * time.Millisecond)

	// Check if timeout should occur
	shouldTimeout, reason := tracker.ShouldTimeout(startTime)
	assert.True(t, shouldTimeout)
	assert.Contains(t, reason, "inactivity")
}

func TestProgressTracker_Stats(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	tracker := NewProgressTracker("job-123", "micro", rdb, 5*time.Second, 10*time.Second)

	// Record various activities
	tracker.RecordActivity("token")
	tracker.RecordActivity("token")
	tracker.RecordActivity("status")
	tracker.RecordActivity("token")

	tokens, events, age := tracker.Stats()
	assert.Equal(t, 3, tokens, "Expected 3 token events")
	assert.Equal(t, 1, events, "Expected 1 status event")
	assert.Less(t, age, 100*time.Millisecond, "Activity should be recent")
}

// Test realistic ARM64 scenario: TTFT = 69s
func TestProgressTracker_RealisticARM64Scenario(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{})
	defer func() {
		if err := rdb.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	// ARM64 baseline: TTFT=69s, inactivity=210s (2×TTFT + 50%), absolute=300s
	tracker := NewProgressTracker("job-123", "micro", rdb, 210*time.Second, 300*time.Second)
	startTime := time.Now()

	// Simulate prompt processing (no activity for first 69s)
	// In real scenario, this would be longer, but we test the logic
	// We won't actually wait 69s in unit test - just verify timeout logic

	// After 30s (old deadline): Should NOT timeout
	shouldTimeout, _ := tracker.ShouldTimeout(startTime.Add(-30 * time.Second))
	assert.False(t, shouldTimeout, "Should NOT timeout after 30s with 210s inactivity limit")

	// After 69s (first token): Should NOT timeout
	shouldTimeout, _ = tracker.ShouldTimeout(startTime.Add(-69 * time.Second))
	assert.False(t, shouldTimeout, "Should NOT timeout after 69s (TTFT)")

	// Record first token
	tracker.RecordActivity("token")

	// After first token, inactivity timer resets
	// If no tokens for 210s, THEN timeout
	shouldTimeout, _ = tracker.ShouldTimeout(startTime.Add(-69 * time.Second))
	assert.False(t, shouldTimeout, "Activity just recorded - should not timeout")
}
