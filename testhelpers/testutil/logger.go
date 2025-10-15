// Package testutil provides simple test utilities for common operations.
package testutil

import (
	"os"
	"strings"
	"testing"
)

// Simple logger replacement for tests that used the complex logger
// Just use t.Log() directly for simple logging needs

// NewLogger creates a simple logger replacement (no-op for KISS)
func NewLogger(t *testing.T) *SimpleLogger {
	t.Helper()
	return &SimpleLogger{t: t}
}

// SimpleLogger provides minimal logging functionality
type SimpleLogger struct {
	t *testing.T
}

// Log logs a simple message
func (l *SimpleLogger) Log(format string, args ...interface{}) {
	l.t.Helper()
	l.t.Logf(format, args...)
}

// Step logs a test step (simplified)
func (l *SimpleLogger) Step(format string, args ...interface{}) {
	l.t.Helper()
	l.t.Logf("▶ "+format, args...)
}

// Debug logs debug information
func (l *SimpleLogger) Debug(format string, args ...interface{}) {
	l.t.Helper()
	l.t.Logf("🔍 "+format, args...)
}

// Success logs success information
func (l *SimpleLogger) Success(format string, args ...interface{}) {
	l.t.Helper()
	l.t.Logf("✅ "+format, args...)
}

// Warning logs warning information
func (l *SimpleLogger) Warning(format string, args ...interface{}) {
	l.t.Helper()
	l.t.Logf("⚠️  "+format, args...)
}

// Metric logs a metric (simplified - just logs the value)
func (l *SimpleLogger) Metric(name string, value interface{}, unit string) {
	l.t.Helper()
	l.t.Logf("📊 %s: %v %s", name, value, unit)
}

// SectionStart logs section start
func (l *SimpleLogger) SectionStart(name string) {
	l.t.Helper()
	l.t.Logf("📂 %s", name)
}

// SectionEnd logs section end
func (l *SimpleLogger) SectionEnd(name string) {
	l.t.Helper()
	l.t.Logf("✓ %s completed", name)
}

// Summary logs test summary
func (l *SimpleLogger) Summary() {
	l.t.Helper()
	l.t.Log("Test completed")
}

// TableRow logs table-driven test parameters
func TableRow(t *testing.T, name string, params map[string]interface{}) {
	t.Helper()
	t.Logf("🧪 %s", name)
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

// NewPerformanceTracker creates a simple performance tracker replacement
func NewPerformanceTracker(t *testing.T) *SimplePerformanceTracker {
	t.Helper()
	return &SimplePerformanceTracker{t: t}
}

// SimplePerformanceTracker provides minimal performance tracking
type SimplePerformanceTracker struct {
	t *testing.T
}

// Report logs simple performance info
func (p *SimplePerformanceTracker) Report() {
	p.t.Helper()
	// No-op for KISS - remove performance tracking complexity
}

// RecordMetric records a metric (no-op for KISS)
func (p *SimplePerformanceTracker) RecordMetric(name string, value interface{}, unit string) {
	p.t.Helper()
	// No-op for KISS
}
