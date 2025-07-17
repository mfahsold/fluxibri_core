package config

import (
	"os"
	"testing"
)

func TestWriteLocalEnv(t *testing.T) {
	dir := t.TempDir()
	os.Setenv("HOME", dir)
	t.Cleanup(func() { os.Unsetenv("HOME") })

	llamaFlags = func() (string, string, error) { return "-I.", "-L.", nil }
	writeONNXEnv = func() error {
		os.MkdirAll("local_env", 0o755)
		os.WriteFile("local_env/onnx_env.sh", []byte(""), 0o644)
		return nil
	}
	t.Cleanup(func() { llamaFlags = LlamaFlags; writeONNXEnv = WriteONNXEnv })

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
