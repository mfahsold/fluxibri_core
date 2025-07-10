package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvInfoCommand(t *testing.T) {
	var buf bytes.Buffer
	old := os.Stdout
	os.Stdout = &buf
	t.Cleanup(func() { os.Stdout = old })

	tmp := t.TempDir()
	os.Setenv("LOG_FILE", filepath.Join(tmp, "fluxi.log"))
	t.Cleanup(func() { os.Unsetenv("LOG_FILE") })

	origArgs := os.Args
	os.Args = []string{"fluxibri", "env-info"}
	t.Cleanup(func() { os.Args = origArgs })

	if err := RunE(); err != nil {
		t.Fatalf("RunE failed: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "go version") {
		t.Fatalf("missing go version: %q", out)
	}
	if !strings.Contains(out, "os release") {
		t.Fatalf("missing os release: %q", out)
	}
}
