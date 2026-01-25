package testutil

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// RunOnly skips the test if it doesn't match the TEST_CATEGORY environment variable.
// Example: testutil.RunOnly(t, "unit", "integration")
func RunOnly(t *testing.T, categories ...string) {
	t.Helper()

	if category := os.Getenv("TEST_CATEGORY"); category != "" {
		for _, c := range categories {
			if c == category {
				return // Category matches, run the test
			}
		}
		t.Skipf("Skipping test as it's not in category %s", category)
	}
	// When TEST_CATEGORY is not set, run all tests
}

// RequiresCGO skips the test when CGO is not enabled
func RequiresCGO(t *testing.T) {
	t.Helper()

	if os.Getenv("CGO_ENABLED") == "0" {
		t.Skip("Test requires CGO_ENABLED=1")
	}
}

// RequiresLlama skips the test when llama.cpp is not available
func RequiresLlama(t *testing.T) {
	t.Helper()

	_, haveLlama := os.LookupEnv("LLAMA_CPP_PATH")
	if !haveLlama {
		t.Skip("Test requires llama.cpp (LLAMA_CPP_PATH not set)")
	}
}

// RequiresEnv skips the test when the specified environment variable is not set
func RequiresEnv(t *testing.T, key string) {
	t.Helper()

	if _, exists := os.LookupEnv(key); !exists {
		t.Skipf("Test requires %s environment variable", key)
	}
}

// Timer provides a simple way to track and report test execution times
type Timer struct {
	start time.Time
	t     *testing.T
	name  string
}

// NewTimer creates a new timer for the given test
func NewTimer(t *testing.T, name string) *Timer {
	t.Helper()
	timer := &Timer{
		start: time.Now(),
		t:     t,
		name:  name,
	}
	return timer
}

// Stop the timer and log the elapsed time
// For unit tests, enforces <1s limit when ENFORCE_TIMING=1
func (timer *Timer) Stop() time.Duration {
	elapsed := time.Since(timer.start)

	// Check timing enforcement for unit tests
	category := os.Getenv("TEST_CATEGORY")
	enforceStr := os.Getenv("ENFORCE_TIMING")
	enforce := enforceStr == "1" || enforceStr == "true"

	if category == "unit" && enforce && elapsed > time.Second {
		timer.t.Errorf("UNIT TEST TOO SLOW [%s]: %v (limit: 1s)", timer.name, elapsed)
	} else if elapsed > 5*time.Second {
		timer.t.Logf("SLOW TEST [%s]: %v", timer.name, elapsed)
	}

	return elapsed
}

// Checkpoint logs the time elapsed since start or the last checkpoint
func (timer *Timer) Checkpoint(name string) {
	elapsed := time.Since(timer.start)
	timer.t.Logf("CHECKPOINT [%s - %s]: %v", timer.name, name, elapsed)
}

// TrackTime is a helper to easily time a function
func TrackTime(t *testing.T, name string, fn func()) {
	t.Helper()
	timer := NewTimer(t, name)
	defer timer.Stop()
	fn()
}

// TestingTimeReporter wraps a testing.T to provide timing information
type TestingTimeReporter struct {
	testing.TB
	testName string
}

// Run wraps t.Run to track execution time
func (t *TestingTimeReporter) Run(name string, fn func(t *testing.T)) bool {
	runner, ok := any(t.TB).(interface {
		Run(string, func(*testing.T)) bool
	})
	if !ok {
		t.TB.Helper()
		t.TB.Fatalf("TestingTimeReporter requires *testing.T with Run support, got %T", t.TB)
	}
	return runner.Run(name, func(tt *testing.T) {
		timer := NewTimer(tt, fmt.Sprintf("%s/%s", t.testName, name))
		defer timer.Stop()
		fn(tt)
	})
}

// NewTestingTimeReporter creates a new TestingTimeReporter
func NewTestingTimeReporter(t testing.TB, testName string) *TestingTimeReporter {
	return &TestingTimeReporter{
		TB:       t,
		testName: testName,
	}
}
