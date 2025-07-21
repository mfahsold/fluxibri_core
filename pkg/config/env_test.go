package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvDefaults(t *testing.T) {
	envLoaded = false
	writeLocalEnv = func() error {
		os.MkdirAll("local_env", 0o755)
		os.WriteFile("local_env/llama_env.sh", []byte(""), 0o644)
		os.WriteFile("local_env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=1.2.3.4"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PORT", "")
	if err := LoadEnv(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if os.Getenv("REDIS_HOST") != "1.2.3.4" {
		t.Fatalf("host not set")
	}
	if os.Getenv("REDIS_PORT") != "6379" {
		t.Fatalf("default missing")
	}
	if os.Getenv("CTX_STORE") != "redissearch" {
		t.Fatalf("ctx_store default missing")
	}
	if _, err := os.Stat("local_env/llama_env.sh"); err != nil {
		t.Fatalf("llama_env not written: %v", err)
	}
	if _, err := os.Stat("local_env/onnx_env.sh"); err != nil {
		t.Fatalf("onnx_env not written: %v", err)
	}
}

func TestLoadEnvNoFile(t *testing.T) {
	envLoaded = false
	writeLocalEnv = func() error { return nil }
	t.Cleanup(func() { writeLocalEnv = WriteLocalEnv })
	dir := t.TempDir()
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	os.Unsetenv("REDIS_HOST")
	os.Unsetenv("REDIS_PORT")
	if err := LoadEnv(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if os.Getenv("REDIS_HOST") != "localhost" {
		t.Fatalf("default host missing: %s", os.Getenv("REDIS_HOST"))
	}
	if os.Getenv("REDIS_PORT") != "6379" {
		t.Fatalf("default port missing: %s", os.Getenv("REDIS_PORT"))
	}
}

func TestCheckPrerequisitesLocalRedis(t *testing.T) {
	checkLlamaEnv = func(ctx context.Context) error { return nil }
	t.Cleanup(func() { checkLlamaEnv = CheckLlamaEnv })

	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	if err := os.Mkdir(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := func(name, content string) {
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(content), 0o755); err != nil {
			t.Fatalf("stub %s: %v", name, err)
		}
	}
	stub("ffmpeg", "#!/bin/sh\nexit 0\n")
	stub("docker", "#!/bin/sh\nexit 1\n")
	stub("redis-cli", "#!/bin/sh\necho PONG\n")
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", binDir+":"+oldPath); err != nil {
		t.Fatalf("set PATH: %v", err)
	}
	defer func() { _ = os.Setenv("PATH", oldPath) }()
	if err := os.Setenv("REDIS_HOST", "localhost"); err != nil {
		t.Fatalf("set host: %v", err)
	}
	if err := os.Setenv("REDIS_PORT", "6379"); err != nil {
		t.Fatalf("set port: %v", err)
	}
	if err := CheckPrerequisites(context.Background()); err != nil {
		t.Fatalf("check failed: %v", err)
	}
}
