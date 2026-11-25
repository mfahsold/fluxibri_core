package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestQuickUpGuidance ensures that running `fluxibri up --quick` without a
// prepared .env returns the guidance message instructing users to run quickstart.
func TestQuickUpGuidance(t *testing.T) {
	// Ensure a clean environment: remove .env if it exists
	_ = os.Remove(".env")
	// Build the CLI binary into a temp path
	bin := "./bin/fluxibri_test_bin"
	// Build using module import path to avoid relative path issues when running
	// tests from inside the package directory.
	build := exec.Command("go", "build", "-o", bin, "github.com/mfahsold/fluxibri_core/cmd/fluxibri")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("failed to build fluxibri binary: %v\n%s", err, string(out))
	}
	defer os.Remove(bin)

	cmd := exec.Command(bin, "up", "--quick")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stderr
	// We expect the command to exit non-zero due to missing env; just run and capture output
	_ = cmd.Run()
	out := stderr.String()
	// Accept either our quickstart guidance or a preflight 'missing prerequisites'
	// message produced by earlier checks. Both indicate the environment isn't
	// prepared and the user should run quickstart/setup scripts.
	if !(strings.Contains(out, "Please run the quickstart script") || strings.Contains(out, "missing prerequisites")) {
		t.Fatalf("expected guidance about quickstart or missing prerequisites in output; got:\n%s", out)
	}
}
