package testutil

import "testing"

// EnableParallel marks the test for parallel execution after category filtering.
// Only unit tests are parallelized by default as they should have no shared state.
//
// Example:
//
//	func TestPureFunction(t *testing.T) {
//	    testutil.EnableParallel(t, "unit")
//	    // test body runs in parallel with other unit tests
//	}
//
// Integration and smoke tests are not parallelized automatically as they may:
//   - Share external resources (databases, Redis, file systems)
//   - Have ordering dependencies
//   - Require exclusive access to services
//
// To force parallel execution for integration tests, use t.Parallel() explicitly.
func EnableParallel(t *testing.T, categories ...string) {
	t.Helper()

	// First, apply category filtering
	RunOnly(t, categories...)

	// Only auto-parallelize unit tests (no external dependencies)
	for _, cat := range categories {
		if cat == "unit" {
			t.Parallel()
			return
		}
	}

	// Integration/smoke tests run sequentially by default
	// Call t.Parallel() explicitly in test body if needed
}
