package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvInfoCommand(t *testing.T) {
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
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
	w.Close()
	outBytes, _ := io.ReadAll(r)
	out := string(outBytes)
	if !strings.Contains(out, "go version") {
		t.Fatalf("missing go version: %q", out)
	}
	if !strings.Contains(out, "os release") {
		t.Fatalf("missing os release: %q", out)
	}
}
