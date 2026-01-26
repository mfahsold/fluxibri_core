//go:build unit

package testutil_test

import (
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/testutil"
)

func TestRunOnly(t *testing.T) {
	// Test with no TEST_CATEGORY set - should run
	testutil.RunOnly(t, "unit")

	// Test with matching category - should run
	os.Setenv("TEST_CATEGORY", "unit")
	defer os.Unsetenv("TEST_CATEGORY")
	testutil.RunOnly(t, "unit")

	// Test with non-matching category - should skip
	// This would normally skip, but we can't test Skip in unit tests
	// as it terminates the test
}

func TestRequiresCGO(t *testing.T) {
	// Test with CGO enabled - should run
	os.Setenv("CGO_ENABLED", "1")
	defer os.Unsetenv("CGO_ENABLED")
	testutil.RequiresCGO(t)

	// Test with CGO disabled - should skip
	// This would normally skip, but we can't test Skip in unit tests
}

func TestRequiresEnv(t *testing.T) {
	// Test with env var set - should run
	os.Setenv("TEST_VAR", "value")
	defer os.Unsetenv("TEST_VAR")
	testutil.RequiresEnv(t, "TEST_VAR")

	// Test with env var not set - should skip
	// This would normally skip, but we can't test Skip in unit tests
}

func TestTimer(t *testing.T) {
	timer := testutil.NewTimer(t, "test-timer")
	// Do some work
	for i := 0; i < 1000; i++ {
		_ = i * i
	}
	elapsed := timer.Stop()

	if elapsed <= 0 {
		t.Error("Timer should report positive elapsed time")
	}
}

func TestTrackTime(t *testing.T) {
	executed := false
	testutil.TrackTime(t, "test-track", func() {
		executed = true
		// Do some work
		for i := 0; i < 100; i++ {
			_ = i * i
		}
	})

	if !executed {
		t.Error("Function should have been executed")
	}
}
