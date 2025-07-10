package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvDefaults(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".env"), []byte("REDIS_HOST=1.2.3.4"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

	os.Unsetenv("REDIS_PORT")
	os.Unsetenv("REDIS_HOST")
	if err := LoadEnv(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if os.Getenv("REDIS_HOST") != "1.2.3.4" {
		t.Fatalf("host not set")
	}
	if os.Getenv("REDIS_PORT") != "6379" {
		t.Fatalf("default missing")
	}
	if _, err := os.Stat("local_env/llama_env.sh"); err != nil {
		t.Fatalf("llama_env not written: %v", err)
	}
	if _, err := os.Stat("local_env/onnx_env.sh"); err != nil {
		t.Fatalf("onnx_env not written: %v", err)
	}
}
