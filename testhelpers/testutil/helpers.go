package testutil

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// PerformanceTracker tracks test performance metrics.
type PerformanceTracker struct {
	t               *testing.T
	startTime       time.Time
	startGoroutines int
	startMem        uint64
	metrics         map[string]string
}

// NewPerformanceTracker creates a new performance tracker.
func NewPerformanceTracker(t *testing.T) *PerformanceTracker {
	t.Helper()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return &PerformanceTracker{
		t:               t,
		startTime:       time.Now(),
		startGoroutines: runtime.NumGoroutine(),
		startMem:        m.Alloc,
		metrics:         make(map[string]string),
	}
}

// RecordMetric records a custom metric.
func (p *PerformanceTracker) RecordMetric(name string, value interface{}, unit string) {
	p.t.Helper()
	p.metrics[name] = fmt.Sprintf("%v %s", value, unit)
}

// RecordDuration records a duration metric.
func (p *PerformanceTracker) RecordDuration(name string, duration time.Duration) {
	p.t.Helper()
	p.metrics[name] = duration.String()
}

// Report prints a performance report.
func (p *PerformanceTracker) Report() {
	p.t.Helper()
	elapsed := time.Since(p.startTime)
	endGoroutines := runtime.NumGoroutine()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	endMem := m.Alloc

	goroutineDelta := endGoroutines - p.startGoroutines
	memDelta := int64(endMem) - int64(p.startMem)

	p.t.Logf("\n📊 Performance Report")
	p.t.Logf("═══════════════════════════════════════════════════════════")
	p.t.Logf("  Test duration:        %.3f seconds", elapsed.Seconds())
	p.t.Logf("  Goroutines:           %d (Δ %+d)", endGoroutines, goroutineDelta)
	p.t.Logf("  Memory allocated:     %.2f MB (Δ %+.2f MB)",
		float64(endMem)/1024/1024, float64(memDelta)/1024/1024)

	if len(p.metrics) > 0 {
		p.t.Logf("  Custom metrics:")
		for name, value := range p.metrics {
			p.t.Logf("    %s: %s", name, value)
		}
	}

	p.t.Logf("═══════════════════════════════════════════════════════════\n")
}

// CleanupCoordinator manages test cleanup in LIFO order.
type CleanupCoordinator struct {
	t      *testing.T
	logger *TestLogger
	funcs  []cleanupFunc
}

type cleanupFunc struct {
	fn   func() error
	name string
}

// NewCleanupCoordinator creates a new cleanup coordinator.
func NewCleanupCoordinator(t *testing.T, logger *TestLogger) *CleanupCoordinator {
	t.Helper()
	c := &CleanupCoordinator{
		t:      t,
		logger: logger,
		funcs:  make([]cleanupFunc, 0),
	}
	t.Cleanup(c.RunAll)
	return c
}

// Add registers a cleanup function with a name.
func (c *CleanupCoordinator) Add(fn func() error, name string) {
	c.t.Helper()
	c.funcs = append(c.funcs, cleanupFunc{fn: fn, name: name})
}

// AddSimple registers a simple cleanup function (no error return).
func (c *CleanupCoordinator) AddSimple(fn func(), name string) {
	c.t.Helper()
	c.funcs = append(c.funcs, cleanupFunc{
		fn: func() error {
			fn()
			return nil
		},
		name: name,
	})
}

// RunAll executes all cleanup functions in LIFO order.
func (c *CleanupCoordinator) RunAll() {
	c.t.Helper()
	// Execute in reverse order (LIFO)
	for i := len(c.funcs) - 1; i >= 0; i-- {
		cf := c.funcs[i]
		if err := cf.fn(); err != nil {
			if c.logger != nil {
				c.logger.Warning("Cleanup failed for %s: %v", cf.name, err)
			} else {
				c.t.Logf("⚠️  Cleanup failed for %s: %v", cf.name, err)
			}
		} else {
			if c.logger != nil {
				c.logger.Debug("Cleanup completed: %s", cf.name)
			}
		}
	}
}

// WaitWithTimeout waits for a condition with timeout.
func WaitWithTimeout(t *testing.T, timeout time.Duration, condition func() bool, description string) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("⚠️  Timeout waiting for: %s", description)
	return false
}

// Eventually retries a function until it succeeds or times out.
func Eventually(t *testing.T, timeout time.Duration, fn func() error, description string) error {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error

	for time.Now().Before(deadline) {
		if err := fn(); err == nil {
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(10 * time.Millisecond)
	}

	return fmt.Errorf("%s: timeout after %v, last error: %w", description, timeout, lastErr)
}

// ParallelHelper helps organize parallel test execution.
type ParallelHelper struct {
	t *testing.T
}

// NewParallelHelper creates a parallel test helper.
func NewParallelHelper(t *testing.T) *ParallelHelper {
	t.Helper()
	t.Parallel()
	return &ParallelHelper{t: t}
}

// Run executes a subtest in parallel.
func (p *ParallelHelper) Run(name string, fn func(t *testing.T)) {
	p.t.Helper()
	p.t.Run(name, func(t *testing.T) {
		t.Parallel()
		fn(t)
	})
}

// RequireCondition fails fast if a precondition isn't met.
func RequireCondition(t *testing.T, condition bool, format string, args ...interface{}) {
	t.Helper()
	if !condition {
		t.Fatalf("Precondition failed: "+format, args...)
	}
}

// CurrentTestProfile returns the normalized test profile name from TEST_PROFILE.
func CurrentTestProfile() string {
	profile := strings.TrimSpace(os.Getenv("TEST_PROFILE"))
	if profile == "" {
		return "default"
	}
	return profile
}

// SkipIfProfile skips the test when the active profile matches any of the provided names.
func SkipIfProfile(t *testing.T, profiles ...string) {
	t.Helper()
	if len(profiles) == 0 {
		return
	}
	active := CurrentTestProfile()
	for _, p := range profiles {
		if active == strings.TrimSpace(p) {
			t.Skipf("skipping for test profile %q", active)
		}
	}
}

// SkipUnlessProfile skips the test unless the active profile matches one of the provided names.
func SkipUnlessProfile(t *testing.T, profiles ...string) {
	t.Helper()
	if len(profiles) == 0 {
		return
	}
	active := CurrentTestProfile()
	for _, p := range profiles {
		if active == strings.TrimSpace(p) {
			return
		}
	}
	t.Skipf("skipping for test profile %q", active)
}
