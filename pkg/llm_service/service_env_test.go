// pkg/llm_service/service_env_test.go
package llm_service

import (
	"os"
	"strings"
	"testing"
)

// TestNewFromEnv_LlamaServer verifies that setting FLUXIBRI_BACKEND to
// "llama-server" picks the network backend.
func TestNewFromEnv_LlamaServer(t *testing.T) {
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

// Legacy environment variable LLAMASERVER_ENDPOINT should still be honored.
func TestNewFromEnv_LlamaServerFallback(t *testing.T) {
	t.Setenv("FLUXIBRI_BACKEND", "llama-server")
	t.Setenv("LLAMASERVER_ENDPOINT", "http://legacy.example.com")
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
		t.Fatalf("NewFromEnv error: %v", err)
	}
	ls, ok := s.(*llamaServerService)
	if !ok {
		t.Fatalf("expected llama-server service, got %T", s)
	}
	if ls.endpoint != "http://legacy.example.com" {
		t.Fatalf("expected fallback endpoint, got %s", ls.endpoint)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}

// Ohne ONNX-Buildtag muss das Backend einen Fehler zurückgeben.
func TestNewFromEnv_ONNX(t *testing.T) {
	t.Setenv("FLUXIBRI_BACKEND", "onnx")
	t.Setenv("ONNX_MODEL_PATH", "/tmp/model.onnx")
	_, err := NewFromEnv("")
	if err == nil {
		t.Fatalf("expected error for ONNX backend without build tag")
	}
}

// Standard-Backend ist llama.cpp, wenn keine Variable gesetzt.
func TestNewFromEnv_Default(t *testing.T) {
	os.WriteFile("/tmp/model", []byte("stub"), 0o644)
	t.Cleanup(func() { os.Remove("/tmp/model") })
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
		if strings.Contains(err.Error(), "requires cgo") {
			t.Skip("llama backend unavailable")
		}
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
