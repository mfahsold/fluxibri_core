package llmservice

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGenerate_SSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatalf("no flusher")
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"text\":\"h\"}]}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: {\"choices\":[{\"text\":\"i\"}]}\n\n")
		flusher.Flush()
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	s := NewVLLM(srv.URL)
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
