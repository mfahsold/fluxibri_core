package orchestrator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/spf13/viper"
)

func TestEmbeddingRouterRoundRobin(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		resp := llmd.EmbeddingResponse{
			Object: "list",
			Data: []llmd.EmbeddingVector{{
				Object:    "embedding",
				Index:     0,
				Embedding: []float64{0.5, 0.25, -0.1},
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})
	server := httptest.NewServer(handler)
	defer server.Close()

	prevMicroEndpoint := viper.GetString("LLMD_EMBEDDING_MICRO_ENDPOINT")
	prevSmallEndpoint := viper.GetString("LLMD_EMBEDDING_SMALL_ENDPOINT")
	prevMicroModel := viper.GetString("LLMD_EMBEDDING_MICRO_MODEL")
	prevSmallModel := viper.GetString("LLMD_EMBEDDING_SMALL_MODEL")
	prevStrategy := viper.GetString("LLMD_EMBEDDING_LB_STRATEGY")
	t.Cleanup(func() {
		viper.Set("LLMD_EMBEDDING_MICRO_ENDPOINT", prevMicroEndpoint)
		viper.Set("LLMD_EMBEDDING_SMALL_ENDPOINT", prevSmallEndpoint)
		viper.Set("LLMD_EMBEDDING_MICRO_MODEL", prevMicroModel)
		viper.Set("LLMD_EMBEDDING_SMALL_MODEL", prevSmallModel)
		viper.Set("LLMD_EMBEDDING_LB_STRATEGY", prevStrategy)
	})

	viper.Set("LLMD_EMBEDDING_MICRO_ENDPOINT", server.URL+"/v1/embeddings")
	viper.Set("LLMD_EMBEDDING_SMALL_ENDPOINT", server.URL+"/v1/embeddings")
	viper.Set("LLMD_EMBEDDING_MICRO_MODEL", "micro-model")
	viper.Set("LLMD_EMBEDDING_SMALL_MODEL", "small-model")
	viper.Set("LLMD_EMBEDDING_LB_STRATEGY", "round-robin")

	router, err := NewEmbeddingRouter()
	if err != nil {
		t.Fatalf("NewEmbeddingRouter() error: %v", err)
	}

	vec1, route1, err := router.Embed(context.Background(), "hello world")
	if err != nil {
		t.Fatalf("Embed() error: %v", err)
	}
	if route1.Worker != "embedding_micro" {
		t.Fatalf("expected first worker embedding_micro, got %s", route1.Worker)
	}
	if len(vec1) != 3 || vec1[0] != 0.5 {
		t.Fatalf("unexpected embedding vector: %v", vec1)
	}

	vec2, route2, err := router.Embed(context.Background(), "hello again")
	if err != nil {
		t.Fatalf("Embed() second call error: %v", err)
	}
	if route2.Worker != "embedding_small" {
		t.Fatalf("expected second worker embedding_small, got %s", route2.Worker)
	}
	if len(vec2) != 3 {
		t.Fatalf("unexpected embedding length: %d", len(vec2))
	}
}
