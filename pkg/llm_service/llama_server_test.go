// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLlamaServerGenerate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"text\":\"hi\"}]}\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	s := NewLlamaServer(srv.URL).(*llamaServerService)
	var out string
	err := s.Generate(context.Background(), "hi", GenerateOptions{}, func(tok string) bool { out += tok; return true })
	if err != nil {
		t.Fatalf("generate error: %v", err)
	}
	if out != "hi" {
		t.Fatalf("unexpected output %q", out)
	}
}

func TestLlamaServerEmbed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		resp := map[string]any{"data": []map[string]any{{"embedding": []float64{1, 2}}}}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	s := NewLlamaServer(srv.URL).(*llamaServerService)
	vec, err := s.Embed("hi")
	if err != nil {
		t.Fatalf("embed error: %v", err)
	}
	if len(vec) != 2 || vec[0] != 1 || vec[1] != 2 {
		t.Fatalf("unexpected embedding %v", vec)
	}
}
