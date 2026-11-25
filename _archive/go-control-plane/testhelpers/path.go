// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package testhelpers

import (
	"os"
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

// WithPath replaces PATH with dir and returns a cleanup function
// that restores the previous value.
func WithPath(t *testing.T, dir string) func() {
	t.Helper()
	old := os.Getenv("PATH")
	t.Setenv("PATH", dir)
	return func() { t.Setenv("PATH", old) }
}

// WithPathOnly sets PATH to dir and returns a cleanup function
// that restores the previous value.
func WithPathOnly(t *testing.T, dir string) func() {
	t.Helper()
	old := os.Getenv("PATH")
	t.Setenv("PATH", dir)
	return func() { t.Setenv("PATH", old) }
}
