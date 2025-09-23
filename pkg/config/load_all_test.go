// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadAll(t *testing.T) {
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	env := []byte("REDIS_HOST=1.2.3.4\n")
	os.WriteFile(filepath.Join(dir, ".env"), env, 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PORT", "")
	viper.Reset()

	if err := LoadAll(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if os.Getenv("REDIS_HOST") != "1.2.3.4" {
		t.Fatalf("env not applied")
	}
	if viper.GetString("REDIS_HOST") != "1.2.3.4" {
		t.Fatalf("viper missing env")
	}
	if viper.GetString("REDIS_PORT") != "6379" {
		t.Fatalf("default missing")
	}
}
func TestLoadAllWritesEnv(t *testing.T) {
	envLoaded = false
	writeLocalEnv = func() error {
		os.MkdirAll("local_env", 0o755)
		os.WriteFile("local_env/llama_env.sh", []byte(""), 0o644)
		os.WriteFile("local_env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0o644)
	os.Setenv("HOME", dir)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer func() { os.Chdir(cwd); os.Unsetenv("HOME") }()

	if err := LoadAll(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if _, err := os.Stat("local_env/llama_env.sh"); err != nil {
		t.Fatalf("llama_env missing: %v", err)
	}
	if _, err := os.Stat("local_env/onnx_env.sh"); err != nil {
		t.Fatalf("onnx_env missing: %v", err)
	}
}
