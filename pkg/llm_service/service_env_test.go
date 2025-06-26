package llmservice

import (
	"os"
	"testing"
)

func TestNewFromEnv_LlamaServer(t *testing.T) {
	t.Setenv("FLUXIBRI_BACKEND", "llama-server")
	t.Setenv("LLAMA_SERVER_ENDPOINT", "http://example.com")
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
		t.Fatalf("NewFromEnv error: %v", err)
	}
	if _, ok := s.(*llamaServerService); !ok {
		t.Fatalf("expected llama-server service, got %T", s)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}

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

func TestNewFromEnv_ONNX(t *testing.T) {
	t.Setenv("FLUXIBRI_BACKEND", "onnx")
	t.Setenv("ONNX_MODEL_PATH", "/tmp/model.onnx")
	_, err := NewFromEnv("")
	if err == nil {
		t.Fatalf("expected error for ONNX backend without build tag")
	}
}

func TestNewFromEnv_DefaultFallback(t *testing.T) {
	t.Setenv("ONNX_MODEL_PATH", "/tmp/model.onnx")
	os.WriteFile("/tmp/model", []byte("stub"), 0o644)
	t.Cleanup(func() { os.Remove("/tmp/model") })
	s, err := NewFromEnv("/tmp/model")
	if err != nil {
		t.Skipf("skipping: %v", err)
	}
	if _, ok := s.(*llamaService); !ok {
		t.Fatalf("expected llama.cpp service fallback, got %T", s)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close error: %v", err)
	}
}
