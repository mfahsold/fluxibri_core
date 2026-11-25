package testutil

import (
	"testing"

	"go.uber.org/goleak"
)

// VerifyNoGoroutineLeaks checks for leaked goroutines at test completion.
func VerifyNoGoroutineLeaks(t *testing.T, options ...goleak.Option) {
	t.Helper()

	defaults := []goleak.Option{
		goleak.IgnoreTopFunction("internal/poll.runtime_pollWait"),
	}

	goleak.VerifyNone(t, append(defaults, options...)...)
}
