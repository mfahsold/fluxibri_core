// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerutil

import (
	"net"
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

func TestDetectIP(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		os.Setenv("IP_DETECT_HOST", "0")
		defer os.Unsetenv("IP_DETECT_HOST")
		if ip := DetectIP(); ip != "127.0.0.1" {
			t.Fatalf("expected loopback, got %q", ip)
		}
	})

	t.Run("custom host", func(t *testing.T) {
		l, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		os.Setenv("IP_DETECT_HOST", l.LocalAddr().String())
		defer os.Unsetenv("IP_DETECT_HOST")
		if ip := DetectIP(); ip != "127.0.0.1" {
			t.Fatalf("expected 127.0.0.1, got %q", ip)
		}
	})

	t.Run("bad host", func(t *testing.T) {
		os.Setenv("IP_DETECT_HOST", "nohost.invalid:1234")
		defer os.Unsetenv("IP_DETECT_HOST")
		if ip := DetectIP(); ip != "127.0.0.1" {
			t.Fatalf("expected fallback, got %q", ip)
		}
	})
}

func TestCollectHardwareInfo(t *testing.T) {
	info := CollectHardwareInfo()
	if info == nil {
		t.Fatal("nil info")
	}
	if info.Cores <= 0 {
		t.Fatalf("invalid cores %d", info.Cores)
	}
	if info.MemoryGb < 0 {
		t.Fatalf("invalid memory %d", info.MemoryGb)
	}
}

func TestApplyTLSFlags(t *testing.T) {
	t.Setenv("TLS_CERT", "c.crt")
	t.Setenv("TLS_KEY", "k.key")
	t.Setenv("CA_CERT", "ca.crt")

	cert, key, ca := "", "", ""
	ApplyTLSFlags(&cert, &key, &ca)
	if cert != "c.crt" || key != "k.key" || ca != "ca.crt" {
		t.Fatalf("unexpected %q %q %q", cert, key, ca)
	}

	cert = "fixed"
	ApplyTLSFlags(&cert, &key, &ca)
	if cert != "fixed" {
		t.Fatalf("flag should not be overwritten")
	}
}
