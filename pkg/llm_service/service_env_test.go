package llmservice

import (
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
}
