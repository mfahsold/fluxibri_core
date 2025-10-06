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
	t.Setenv("NO_DOTENV", "")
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

func TestLoadEnvPrefersExistingEnv(t *testing.T) {
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_URL=redis://localhost:6379/0\n"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)
	viper.Reset()
	t.Setenv("REDIS_URL", "redis://localhost:45791")

	if err := LoadAll(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := os.Getenv("REDIS_URL"); got != "redis://localhost:45791" {
		t.Fatalf("env override lost: %s", got)
	}
	if configURL := RedisURL(); configURL != "redis://localhost:45791" {
		t.Fatalf("viper override lost: %s", configURL)
	}
}

func TestLoadAllWritesEnv(t *testing.T) {
	t.Setenv("NO_DOTENV", "")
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

func TestLoadAllSetsLatentWarpStorePath(t *testing.T) {
	t.Setenv("NO_DOTENV", "")
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte(""), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)
	viper.Reset()
	t.Setenv("LATENT_WARP_STORE_PATH", "")
	warpPath := filepath.Join(dir, "snapshots", "warp.gob")
	t.Setenv("WARP_STORE_PATH", warpPath)

	if err := LoadAll(); err != nil {
		t.Fatalf("load: %v", err)
	}
	expected := warpPath
	if got := os.Getenv("LATENT_WARP_STORE_PATH"); got != expected {
		t.Fatalf("latent warp env mismatch: got %q want %q", got, expected)
	}
	if got := viper.GetString("LATENT_WARP_STORE_PATH"); got != expected {
		t.Fatalf("latent warp viper mismatch: got %q want %q", got, expected)
	}
}
