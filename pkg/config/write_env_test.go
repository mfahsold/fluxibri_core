package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteLocalEnv(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("HOME", dir)
	t.Cleanup(func() { os.Unsetenv("HOME") })

	// prepare directories expected by WriteLlamaEnv
	arch := runtime.GOARCH
	llamaBuild := filepath.Join(dir, "third_party", "llama.cpp", "build", arch)
	if err := os.MkdirAll(llamaBuild, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	llamaSrc := filepath.Join(dir, "third_party", "llama.cpp")
	if err := os.MkdirAll(llamaSrc, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	onnxLib := filepath.Join(dir, ".local", "lib")
	if err := os.MkdirAll(onnxLib, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	os.WriteFile(filepath.Join(onnxLib, "libonnxruntime.so"), []byte(""), 0o644)

	cwd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(cwd)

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
