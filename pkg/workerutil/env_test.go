package workerutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnvDuration(t *testing.T) {
	const key = "TEST_INTERVAL_SEC"
	os.Setenv(key, "2")
	defer os.Unsetenv(key)
	if d := EnvDuration(key, 5*time.Second); d != 2*time.Second {
		t.Fatalf("expected 2s, got %v", d)
	}
	os.Setenv(key, "bad")
	if d := EnvDuration(key, 5*time.Second); d != 5*time.Second {
		t.Fatalf("expected fallback, got %v", d)
	}
}

func writeScript(dir, name, content string) error {
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+content), 0755); err != nil {
		return err
	}
	return nil
}

func TestGPUNames(t *testing.T) {
	t.Run("nvidia", func(t *testing.T) {
		dir := t.TempDir()
		if err := writeScript(dir, "nvidia-smi", "echo 'A100'"); err != nil {
			t.Fatal(err)
		}
		oldPath := os.Getenv("PATH")
		os.Setenv("PATH", dir)
		defer os.Setenv("PATH", oldPath)
		names := GPUNames()
		if len(names) != 1 || names[0] != "A100" {
			t.Fatalf("unexpected result: %v", names)
		}
	})

	t.Run("rocm", func(t *testing.T) {
		dir := t.TempDir()
		if err := writeScript(dir, "rocm-smi", "echo 'GPU[0]: Radeon 7900'"); err != nil {
			t.Fatal(err)
		}
		oldPath := os.Getenv("PATH")
		os.Setenv("PATH", dir)
		defer os.Setenv("PATH", oldPath)
		names := GPUNames()
		if len(names) != 1 || names[0] != "Radeon 7900" {
			t.Fatalf("unexpected result: %v", names)
		}
	})

	t.Run("lspci", func(t *testing.T) {
		dir := t.TempDir()
		if err := writeScript(dir, "lspci", "echo '01:00.0 VGA compatible controller: NVIDIA T4 (rev a1)'"); err != nil {
			t.Fatal(err)
		}
		oldPath := os.Getenv("PATH")
		os.Setenv("PATH", dir)
		defer os.Setenv("PATH", oldPath)
		names := GPUNames()
		if len(names) != 1 || names[0] != "NVIDIA T4" {
			t.Fatalf("unexpected result: %v", names)
		}
	})

	t.Run("none", func(t *testing.T) {
		dir := t.TempDir()
		oldPath := os.Getenv("PATH")
		os.Setenv("PATH", dir)
		defer os.Setenv("PATH", oldPath)
		if names := GPUNames(); names != nil {
			t.Fatalf("expected nil, got %v", names)
		}
	})
}
