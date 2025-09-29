// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteLocalEnv(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("HOME", dir)
	t.Cleanup(func() { os.Unsetenv("HOME") })
	t.Setenv("FLUXIBRI_REPO_ROOT", dir)

	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	writeONNXEnv = func() error {
		os.MkdirAll("local_env", 0o755)
		os.WriteFile("local_env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { llamaFlags = LlamaFlags; writeONNXEnv = WriteONNXEnv })

	cwd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })

	if err := WriteLocalEnv(); err != nil {
		t.Fatalf("write env: %v", err)
	}
	if _, err := os.Stat("local_env/llama_env.sh"); err != nil {
		t.Fatalf("missing llama_env: %v", err)
	}
	if _, err := os.Stat("local_env/onnx_env.sh"); err != nil {
		t.Fatalf("missing onnx_env: %v", err)
	}
}

func TestWriteLlamaEnvTrimColon(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PKG_CONFIG_PATH", "")
	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	t.Cleanup(func() { llamaFlags = LlamaFlags })

	arch := runtime.GOARCH
	pcDir := filepath.Join(dir, "third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	if err := os.MkdirAll(pcDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })
	t.Setenv("FLUXIBRI_REPO_ROOT", dir)

	if err := WriteLlamaEnv(); err != nil {
		t.Fatalf("write llama env: %v", err)
	}
	b, err := os.ReadFile("local_env/llama_env.sh")
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	absPC, _ := filepath.Abs(pcDir)
	line := fmt.Sprintf("PKG_CONFIG_PATH=\"%s", absPC)
	if !strings.Contains(string(b), "PKG_CONFIG_PATH=") {
		t.Fatalf("missing PKG_CONFIG_PATH line")
	}
	if strings.Contains(string(b), line+":") {
		t.Fatalf("trailing colon in PKG_CONFIG_PATH line: %s", b)
	}
}

func TestWriteLlamaEnvNoDir(t *testing.T) {
	dir := t.TempDir()
	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	t.Cleanup(func() { llamaFlags = LlamaFlags })

	cwd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })
	t.Setenv("FLUXIBRI_REPO_ROOT", dir)

	if err := WriteLlamaEnv(); err != nil {
		t.Fatalf("write llama env: %v", err)
	}
	b, err := os.ReadFile("local_env/llama_env.sh")
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if strings.Contains(string(b), "PKG_CONFIG_PATH") {
		t.Fatalf("unexpected PKG_CONFIG_PATH line: %s", b)
	}
}
