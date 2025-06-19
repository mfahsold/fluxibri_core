package llmservice

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLlamaServerSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/completions" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatalf("no flusher")
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"h\"}}]}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"i\"}}]}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	s := NewLlamaServer(srv.URL)
	var parts []string
	err := s.Generate("hi", 0, func(tok string) bool {
		parts = append(parts, tok)
		return true
	})
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	out := strings.Join(parts, "")
	if out != "hi" {
		t.Fatalf("expected hi, got %q", out)
	}
}

func TestLlamaServerEmbed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[1,2,3]}`)
	}))
	defer srv.Close()

	s := NewLlamaServer(srv.URL)
	vec, err := s.Embed("hi")
	if err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if len(vec) != 3 || vec[0] != 1 || vec[1] != 2 || vec[2] != 3 {
		t.Fatalf("unexpected vector %v", vec)
	}
}

func TestLlamaServerEmbedOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data": [{"embedding": [4,5,6]}]}`)
	}))
	defer srv.Close()

	s := NewLlamaServer(srv.URL)
	vec, err := s.Embed("hi")
	if err != nil {
		t.Fatalf("Embed error: %v", err)
	}
	if len(vec) != 3 || vec[0] != 4 || vec[1] != 5 || vec[2] != 6 {
		t.Fatalf("unexpected vector %v", vec)
	}
}
