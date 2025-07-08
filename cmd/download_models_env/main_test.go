package main

import (
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestEnvPathExpand(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	t.Setenv("FOO", "$HOME/bar")
	if got := envPath("FOO"); got != "/home/test/bar" {
		t.Fatalf("envPath expand failed: %s", got)
	}
}

func TestTargetPathDefault(t *testing.T) {
	t.Setenv("MODEL_CACHE", "/tmp/cache")
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	want := filepath.Join("/tmp/cache", "m.gguf")
	if got != want {
		t.Fatalf("targetPath=%s want %s", got, want)
	}
}

func TestTargetPathHome(t *testing.T) {
	t.Setenv("MODEL_CACHE", "")
	t.Setenv("HOME", "/home/test")
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	want := filepath.Join("/home/test/fluxibri-models", "m.gguf")
	if got != want {
		t.Fatalf("targetPath=%s want %s", got, want)
	}
}

func TestTargetPathAlias(t *testing.T) {
	t.Setenv("PHI3_PATH", "/opt/phi3.gguf")
	got := targetPath("SMALL_MODEL_PATH", "repo/m.gguf")
	if got != "/opt/phi3.gguf" {
		t.Fatalf("alias not used: %s", got)
	}
}

func TestRunMissingRepo(t *testing.T) {
	cmd := &cobra.Command{}
	noDotenv = true
	err := run(cmd, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
