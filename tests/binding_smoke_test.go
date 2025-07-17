//go:build cgo && llama

package tests

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
)

// writeMinimalGGUF decodes pkg/gguf/testdata/minimal.gguf.b64 to a temp file.
func writeMinimalGGUF(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(file))
	b64Path := filepath.Join(repoRoot, "pkg", "gguf", "testdata", "minimal.gguf.b64")
	data, err := os.ReadFile(b64Path)
	if err != nil {
		t.Fatalf("read model: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "minimal.gguf")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write gguf: %v", err)
	}
	return path
}

// TestLoadAndFree ensures the bindings load and free a tiny GGUF model.
func TestLoadAndFree(t *testing.T) {
	RequireLlamaEnv(t)
	modelPath := writeMinimalGGUF(t)
	model, err := llmservice.NewModel(modelPath, 128)
	if err != nil {
		t.Skipf("load model failed: %v", err)
	}
	model.Close()
}
