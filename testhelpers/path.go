package testhelpers

import (
	"os/exec"
	"testing"
)

// EnsureTool locates the given executable or skips the test when unavailable.
func EnsureTool(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not available: %v", name, err)
	}
	return path
}
