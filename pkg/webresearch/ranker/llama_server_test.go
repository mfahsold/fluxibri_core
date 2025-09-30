package ranker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

func TestLlamaServerRerankerSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/rerank" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var payload struct {
			Query     string   `json:"query"`
			Documents []string `json:"documents"`
			TopN      int      `json:"top_n"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload.Query != "Fluxibri" {
			t.Fatalf("unexpected query: %s", payload.Query)
		}
		resp := struct {
			Results []struct {
				Index          int     `json:"index"`
				RelevanceScore float64 `json:"relevance_score"`
			} `json:"results"`
		}{}
		resp.Results = append(resp.Results, struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		}{Index: 1, RelevanceScore: 0.9})
		resp.Results = append(resp.Results, struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		}{Index: 0, RelevanceScore: 0.4})
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer srv.Close()

	reranker := LlamaServerReranker{Endpoint: srv.URL}
	docs := []webresearch.Document{
		{Content: "alpha"},
		{Content: "beta"},
	}
	scored, err := reranker.Rerank(context.Background(), "Fluxibri", docs, 2)
	if err != nil {
		t.Fatalf("rerank error: %v", err)
	}
	if len(scored) != 2 {
		t.Fatalf("expected 2 results, got %d", len(scored))
	}
	if scored[0].Doc.Content != "beta" {
		t.Fatalf("expected 'beta' first, got %s", scored[0].Doc.Content)
	}
}

func TestLlamaServerRerankerError(t *testing.T) {
	reranker := LlamaServerReranker{Endpoint: ""}
	if _, err := reranker.Rerank(context.Background(), "", nil, 0); err == nil {
		t.Fatalf("expected error for missing endpoint")
	}
}
