package logging

import (
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

// TestLogger sets the global Logger to a zaptest logger and returns its SugaredLogger.
// The logger is automatically synced when the test ends.
func TestLogger(t testing.TB) *zap.SugaredLogger {
	l := zaptest.NewLogger(t)
	Logger = l
	if tb, ok := t.(interface{ Cleanup(func()) }); ok {
		tb.Cleanup(func() { _ = l.Sync() })
	}
	return l.Sugar()
}
