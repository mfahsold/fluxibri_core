package testhelpers

import (
	"os/exec"
	"testing"
)

// EnsureTool verifies that the given tool is available in PATH.
// If not found, the test is skipped.
func EnsureTool(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not in PATH", name)
	}
	return p
}
