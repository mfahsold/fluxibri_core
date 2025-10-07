// Package testutil provides enhanced test utilities for structured logging,
// rich assertions, cleanup coordination, and performance tracking.
package testutil

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestLogger provides structured test logging with timestamps and step tracking.
type TestLogger struct {
	t                 *testing.T
	mu                sync.Mutex
	startTime         time.Time
	steps             []string
	sectionStartTimes map[string]time.Time
}

// NewLogger creates a new test logger.
func NewLogger(t *testing.T) *TestLogger {
	t.Helper()
	return &TestLogger{
		t:                 t,
		startTime:         time.Now(),
		steps:             make([]string, 0),
		sectionStartTimes: make(map[string]time.Time),
	}
}

// Step logs a test step with timestamp.
func (l *TestLogger) Step(format string, args ...interface{}) {
	l.Helper()
	elapsed := time.Since(l.startTime)
	msg := fmt.Sprintf(format, args...)
	l.mu.Lock()
	l.steps = append(l.steps, msg)
	l.mu.Unlock()
	l.t.Logf("[ %.3fs] ▶ %s", elapsed.Seconds(), msg)
}

// Success logs a successful operation with timestamp.
func (l *TestLogger) Success(format string, args ...interface{}) {
	l.Helper()
	elapsed := time.Since(l.startTime)
	msg := fmt.Sprintf(format, args...)
	l.t.Logf("[ %.3fs] ✅ %s", elapsed.Seconds(), msg)
}

// Warning logs a warning with timestamp.
func (l *TestLogger) Warning(format string, args ...interface{}) {
	l.Helper()
	elapsed := time.Since(l.startTime)
	msg := fmt.Sprintf(format, args...)
	l.t.Logf("[ %.3fs] ⚠️  %s", elapsed.Seconds(), msg)
}

// Debug logs debug information with timestamp.
func (l *TestLogger) Debug(format string, args ...interface{}) {
	l.Helper()
	elapsed := time.Since(l.startTime)
	msg := fmt.Sprintf(format, args...)
	l.t.Logf("[ %.3fs] 🔍 %s", elapsed.Seconds(), msg)
}

// Metric logs a metric value.
func (l *TestLogger) Metric(name string, value interface{}, unit string) {
	l.Helper()
	l.t.Logf("📊 Metric: %s = %v %s", name, value, unit)
}

// SectionStart marks the beginning of a logical section.
func (l *TestLogger) SectionStart(name string) {
	l.Helper()
	l.mu.Lock()
	l.sectionStartTimes[name] = time.Now()
	l.mu.Unlock()
	l.t.Logf("\n────────────────────────────────────────────────────────────────────────────────")
	l.t.Logf("📂 Section: %s", name)
	l.t.Logf("────────────────────────────────────────────────────────────────────────────────")
}

// SectionEnd marks the end of a logical section with elapsed time.
func (l *TestLogger) SectionEnd(name string) {
	l.Helper()
	l.mu.Lock()
	startTime, ok := l.sectionStartTimes[name]
	l.mu.Unlock()

	if !ok {
		l.t.Logf("⚠️  Warning: SectionEnd called for '%s' without SectionStart", name)
		return
	}

	elapsed := time.Since(startTime)
	l.t.Logf("────────────────────────────────────────────────────────────────────────────────")
	l.t.Logf("✓ Section '%s' completed in %.3fs", name, elapsed.Seconds())
	l.t.Logf("────────────────────────────────────────────────────────────────────────────────\n")
}

// Summary prints a comprehensive test summary.
func (l *TestLogger) Summary() {
	l.Helper()
	elapsed := time.Since(l.startTime)
	goroutines := runtime.NumGoroutine()

	l.t.Logf("\n================================================================================")
	l.t.Logf("📋 Test Summary")
	l.t.Logf("================================================================================")

	l.mu.Lock()
	for i, step := range l.steps {
		l.t.Logf("   %d. %s", i+1, step)
	}
	l.mu.Unlock()

	l.t.Logf("--------------------------------------------------------------------------------")
	l.t.Logf("  Total time: %.3fs", elapsed.Seconds())
	l.t.Logf("  Goroutines at end: %d", goroutines)
	l.t.Logf("================================================================================")
}

// LogGoroutines logs current goroutine count for leak detection.
func (l *TestLogger) LogGoroutines() {
	l.Helper()
	count := runtime.NumGoroutine()
	l.t.Logf("🔍 Goroutines: %d", count)
}

// TableRow logs table-driven test parameters (call from t.Run).
func TableRow(t *testing.T, name string, params map[string]interface{}) {
	t.Helper()
	var parts []string
	for k, v := range params {
		parts = append(parts, fmt.Sprintf("%s=%v", k, v))
	}
	t.Logf("🧪 Running: %s [%s]", name, strings.Join(parts, ", "))
}

// Helper marks the function as a test helper.
func (l *TestLogger) Helper() {
	l.t.Helper()
}
