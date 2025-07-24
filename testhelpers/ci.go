package testhelpers

import "os"
import "testing"

// SkipIfCI skips the test when running in a CI environment.
func SkipIfCI(t *testing.T) {
	t.Helper()
	if os.Getenv("CI") != "" {
		t.Skip("CI environment")
	}
}
