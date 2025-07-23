//go:build cgo && llama

// pkg/llm_service/service_env_test.go
package llm_service

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tests "github.com/mfahsold/llm_local/tests"
)

func writeMiniPhi(t *testing.T, dst string) {
	t.Helper()
	repoRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, "tests", "phi_data", "phi2_dummy.gguf.b64"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestNewFromEnv_LlamaServer verifies that setting FLUXIBRI_BACKEND to
// "llama-server" picks the network backend.
func TestNewFromEnv_LlamaServer(t *testing.T) {
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "llama-server")
	t.Setenv("LLAMA_SERVER_ENDPOINT", "http://example.com")
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
<<<<<<< HEAD
		if strings.Contains(err.Error(), "llama_model_load_from_file") ||
			strings.Contains(err.Error(), "context_length") ||
			strings.Contains(err.Error(), "unknown model architecture") ||
			strings.Contains(err.Error(), "embedding_length") {
			t.Skip("Skipping due to minimal model incompatibility with llama.cpp")
		}
=======
>>>>>>> da96ce49 (rebase)
		t.Fatalf("NewFromEnv error: %v", err)
	}
	// Typ muss llamaServerService sein
	if _, ok := s.(*llamaServerService); !ok {
		t.Fatalf("expected llama-server service, got %T", s)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}

// Without the ONNX build tag the backend should return an error.
func TestNewFromEnv_ONNX(t *testing.T) {
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "onnx")
	t.Setenv("ONNX_MODEL_PATH", "/tmp/model.onnx")
	_, err := NewFromEnv("")
	if err == nil {
		t.Fatalf("expected error for ONNX backend without build tag")
	}
}

// The default backend is llama.cpp when no variable is set.
func TestNewFromEnv_Default(t *testing.T) {
	tests.RequireLlamaEnv(t)
	t.Setenv("SMALL_MODEL_REPO", "")
	t.Setenv("SMALL_MODEL_PATH", "/tmp/model")
	writeMiniPhi(t, "/tmp/model")
	t.Cleanup(func() { os.Remove("/tmp/model") })
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
<<<<<<< HEAD
		if strings.Contains(err.Error(), "llama_model_load_from_file") ||
			strings.Contains(err.Error(), "context_length") ||
			strings.Contains(err.Error(), "unknown model architecture") ||
			strings.Contains(err.Error(), "embedding_length") {
			t.Skip("Skipping due to minimal model incompatibility with llama.cpp")
		}
=======
>>>>>>> da96ce49 (rebase)
		t.Fatalf("NewFromEnv error: %v", err)
	}
	if _, ok := s.(*llamaService); !ok {
		t.Fatalf("expected llama.cpp service, got %T", s)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}
func TestNewFromEnv_VLLM(t *testing.T) {
	tests.RequireLlamaEnv(t)
	t.Setenv("FLUXIBRI_BACKEND", "vllm")
	t.Setenv("VLLM_ENDPOINT", "http://vllm.example.com")
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
		t.Fatalf("NewFromEnv error: %v", err)
	}
	vs, ok := s.(*vllmService)
	if !ok {
		t.Fatalf("expected vllm service, got %T", s)
	}
	if vs.endpoint != "http://vllm.example.com" {
		t.Fatalf("unexpected endpoint %s", vs.endpoint)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}

// TestNewFromEnv_ContextLen verifies LLAMA_CONTEXT_LEN is read when starting
// the llama.cpp backend.
func TestNewFromEnv_ContextLen(t *testing.T) {
	tests.RequireLlamaEnv(t)
	t.Setenv("SMALL_MODEL_REPO", "")
	t.Setenv("SMALL_MODEL_PATH", "/tmp/model_ctx")
	t.Setenv("LLAMA_CONTEXT_LEN", "32")

	writeMiniPhi(t, "/tmp/model_ctx")
	t.Cleanup(func() { os.Remove("/tmp/model_ctx") })

	s, err := NewFromEnv("/tmp/model_ctx")
	if err != nil {
<<<<<<< HEAD
		if strings.Contains(err.Error(), "llama_model_load_from_file") ||
			strings.Contains(err.Error(), "context_length") ||
			strings.Contains(err.Error(), "unknown model architecture") ||
			strings.Contains(err.Error(), "embedding_length") {
			t.Skip("Skipping due to minimal model incompatibility with llama.cpp")
		}
=======
>>>>>>> da96ce49 (rebase)
		t.Fatalf("NewFromEnv error: %v", err)
	}
	if _, ok := s.(*llamaService); !ok {
		t.Fatalf("expected llama.cpp service, got %T", s)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}
