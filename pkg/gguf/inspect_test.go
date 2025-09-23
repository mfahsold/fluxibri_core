// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package gguf

import (
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeMinimalGGUF(t *testing.T) string {
	t.Helper()
	b64, err := os.ReadFile(filepath.Join("testdata", "minimal.gguf.b64"))
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b64)))
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "minimal.gguf")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write gguf: %v", err)
	}
	return path
}

func TestArchitectureValid(t *testing.T) {
	path := writeMinimalGGUF(t)
	arch, err := Architecture(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if arch != "unit-test-arch" {
		t.Fatalf("expected unit-test-arch, got %s", arch)
	}
}

func TestArchitectureInvalidMagic(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "minimal.gguf.b64"))
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	raw[0] = 'B'
	path := filepath.Join(t.TempDir(), "bad.gguf")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write bad gguf: %v", err)
	}
	if _, err := Architecture(path); err == nil {
		t.Fatalf("expected error")
	}
}

func TestArchitectureMissingKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "noarch.gguf")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	defer f.Close()
	f.Write([]byte("GGUF"))
	_ = binary.Write(f, binary.LittleEndian, uint32(3))
	_ = binary.Write(f, binary.LittleEndian, int64(0))
	_ = binary.Write(f, binary.LittleEndian, int64(0))
	f.Close()

	if _, err := Architecture(path); err == nil {
		t.Fatalf("expected error")
	}
}

func TestValidateArchitectureKnown(t *testing.T) {
	if err := ValidateArchitecture("llama"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateArchitectureGemma(t *testing.T) {
	if err := ValidateArchitecture("gemma"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateArchitectureGemma3n(t *testing.T) {
	if err := ValidateArchitecture("gemma3n"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateArchitectureUnknown(t *testing.T) {
	if err := ValidateArchitecture("unknown-arch"); err == nil {
		t.Fatalf("expected error")
	}
}
