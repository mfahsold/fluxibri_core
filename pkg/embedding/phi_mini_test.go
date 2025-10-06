// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/viper"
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

	// Save original viper value and restore after test
	origVal := viper.GetString("PHI_MINI_ENDPOINT")
	defer viper.Set("PHI_MINI_ENDPOINT", origVal)

	// Set viper value directly (not just os env) since NewFromEnv uses viper.GetString
	viper.Set("PHI_MINI_ENDPOINT", ts.URL)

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
	// Save original viper value and restore after test
	origVal := viper.GetString("PHI_MINI_ENDPOINT")
	defer viper.Set("PHI_MINI_ENDPOINT", origVal)

	// Clear viper value to test default behavior
	viper.Set("PHI_MINI_ENDPOINT", "")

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

	// Save original viper values and restore after test
	origWarp := viper.GetString("WARP_EMBED_ENDPOINT")
	origPhi := viper.GetString("PHI_MINI_ENDPOINT")
	defer func() {
		viper.Set("WARP_EMBED_ENDPOINT", origWarp)
		viper.Set("PHI_MINI_ENDPOINT", origPhi)
	}()

	// Set viper values directly since SelectEnvEmbedder uses viper.GetString
	viper.Set("WARP_EMBED_ENDPOINT", ts.URL)
	viper.Set("PHI_MINI_ENDPOINT", "")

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
	// Save original viper values and restore after test
	origWarp := viper.GetString("WARP_EMBED_ENDPOINT")
	origPhi := viper.GetString("PHI_MINI_ENDPOINT")
	defer func() {
		viper.Set("WARP_EMBED_ENDPOINT", origWarp)
		viper.Set("PHI_MINI_ENDPOINT", origPhi)
	}()

	// Set viper values directly to empty strings
	viper.Set("WARP_EMBED_ENDPOINT", "")
	viper.Set("PHI_MINI_ENDPOINT", "")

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
