//go:build cgo

// pkg/llm_service/service_env_test.go
package llm_service

import (
	"os"
	"testing"

	tests "github.com/mfahsold/llm_local/tests"
)

// TestNewFromEnv_LlamaServer verifies that setting FLUXIBRI_BACKEND to
// "llama-server" picks the network backend.
func TestNewFromEnv_LlamaServer(t *testing.T) {
	tests.RequireLlamaLib(t)
	t.Setenv("FLUXIBRI_BACKEND", "llama-server")
	t.Setenv("LLAMA_SERVER_ENDPOINT", "http://example.com")
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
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

// Ohne ONNX-Buildtag muss das Backend einen Fehler zurückgeben.
func TestNewFromEnv_ONNX(t *testing.T) {
	tests.RequireLlamaLib(t)
	t.Setenv("FLUXIBRI_BACKEND", "onnx")
	t.Setenv("ONNX_MODEL_PATH", "/tmp/model.onnx")
	_, err := NewFromEnv("")
	if err == nil {
		t.Fatalf("expected error for ONNX backend without build tag")
	}
}

// Standard-Backend ist llama.cpp, wenn keine Variable gesetzt.
func TestNewFromEnv_Default(t *testing.T) {
	tests.RequireLlamaLib(t)
	os.WriteFile("/tmp/model", []byte("stub"), 0o644)
	t.Cleanup(func() { os.Remove("/tmp/model") })
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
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
	tests.RequireLlamaLib(t)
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
