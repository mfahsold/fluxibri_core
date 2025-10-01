// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestEncode(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embed" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string][]float32{"vector": {1.0, 2.0}})
	}))
	defer ts.Close()

	svc := NewPhiMini(ts.URL)
	vec, err := svc.Encode("hello")
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	if len(vec) != 2 || vec[0] != 1.0 || vec[1] != 2.0 {
		t.Fatalf("unexpected vector %v", vec)
	}
}

func TestNewFromEnv(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string][]float32{"vector": {1}})
	}))
	defer ts.Close()

	os.Setenv("PHI_MINI_ENDPOINT", ts.URL)
	defer os.Unsetenv("PHI_MINI_ENDPOINT")

	svc := NewFromEnv()
	vec, err := svc.Encode("x")
	if err != nil || len(vec) != 1 || vec[0] != 1 {
		t.Fatalf("env encode failed: %v %v", vec, err)
	}

	emb, err := svc.Embed("x")
	if err != nil || len(emb) != 1 || emb[0] != 1 {
		t.Fatalf("embed failed: %v %v", emb, err)
	}
}

func TestNewFromEnvDefault(t *testing.T) {
	os.Unsetenv("PHI_MINI_ENDPOINT")
	svc := NewFromEnv()
	if svc.endpoint != DefaultEndpoint {
		t.Fatalf("expected default %s, got %s", DefaultEndpoint, svc.endpoint)
	}
}

func TestSelectEnvEmbedder(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string][]float32{"vector": {3, 4}})
	}))
	defer ts.Close()

	t.Setenv("WARP_EMBED_ENDPOINT", ts.URL)
	t.Setenv("PHI_MINI_ENDPOINT", "")

	embedder, err := SelectEnvEmbedder()
	if err != nil {
		t.Fatalf("expected embedder, got error: %v", err)
	}
	if embedder == nil {
		t.Fatal("expected non-nil embedder")
	}
	if embedder.Source != "WARP_EMBED_ENDPOINT" {
		t.Fatalf("unexpected source %s", embedder.Source)
	}
	vec, err := embedder.Embed("hi")
	if err != nil {
		t.Fatalf("embed failed: %v", err)
	}
	if len(vec) != 2 || vec[0] != 3 || vec[1] != 4 {
		t.Fatalf("unexpected vector %#v", vec)
	}
}

func TestSelectEnvEmbedderMissing(t *testing.T) {
	t.Setenv("WARP_EMBED_ENDPOINT", "")
	t.Setenv("PHI_MINI_ENDPOINT", "")

	embedder, err := SelectEnvEmbedder()
	if err == nil {
		t.Fatal("expected error for missing endpoints")
	}
	if embedder != nil {
		t.Fatalf("expected nil embedder, got %#v", embedder)
	}
	if err != ErrEnvEmbedderUnavailable {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestEncodeError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer ts.Close()

	svc := NewPhiMini(ts.URL)
	_, err := svc.Encode("x")
	if err == nil {
		t.Fatal("expected error")
	}
}
