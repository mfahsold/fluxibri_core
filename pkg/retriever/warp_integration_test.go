// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build integration

package retriever

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

// TestWarpBackendCreation tests Warp-Core backend creation and functionality
func TestWarpBackendCreation(t *testing.T) {
	// Set up test environment
	originalPath := os.Getenv("WARP_STORE_PATH")
	defer os.Setenv("WARP_STORE_PATH", originalPath)

	dir := t.TempDir()
	storePath := filepath.Join(dir, "test_warp.gob")
	os.Setenv("WARP_STORE_PATH", storePath)

	// Create test embeddings
	embeds := [][]float32{
		{1.0, 0.0, 0.0},
		{0.0, 1.0, 0.0},
		{0.0, 0.0, 1.0},
		{0.5, 0.5, 0.0},
	}

	// Build Warp-Core store
	opts := warpstore.DefaultBuildOptions(storePath)
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("failed to build warp store: %v", err)
	}

	if err := store.Save(); err != nil {
		t.Fatalf("failed to save warp store: %v", err)
	}

	// Test backend creation
	backend := newWarpBackend()
	if backend == nil {
		t.Fatal("expected warp backend to be created")
	}

	if backend.Name() != "warp-core" {
		t.Fatalf("expected backend name 'warp-core', got '%s'", backend.Name())
	}

	// Test search functionality
	result, err := backend.Search("test query", 3)
	if err != nil {
		t.Fatalf("warp backend search failed: %v", err)
	}

	if len(result.Documents) == 0 {
		t.Fatal("expected search results, got none")
	}

	// Verify document structure
	for _, doc := range result.Documents {
		if doc.DocId == "" {
			t.Fatal("expected document to have ID")
		}
	}
}

// TestWarpBackendFallback tests graceful fallback when Warp-Core unavailable
func TestWarpBackendFallback(t *testing.T) {
	// Set up invalid path to trigger fallback
	originalPath := os.Getenv("WARP_STORE_PATH")
	defer os.Setenv("WARP_STORE_PATH", originalPath)

	os.Setenv("WARP_STORE_PATH", "/nonexistent/path/warp.gob")

	// This should not panic and should return nil backend
	backend := newWarpBackend()
	if backend != nil {
		t.Logf("backend created despite invalid path: %s", backend.Name())
	}
}

// TestWarpCoreBackendSelection tests that Warp-Core is selected by default
func TestWarpCoreBackendSelection(t *testing.T) {
	// Clear any existing CTX_STORE setting
	originalCTX := os.Getenv("CTX_STORE")
	defer os.Setenv("CTX_STORE", originalCTX)
	os.Unsetenv("CTX_STORE")

	// Create a service - this should try Warp-Core first
	service := NewService()

	if service == nil {
		t.Fatal("expected service to be created")
	}

	if len(service.backends) == 0 {
		t.Fatal("expected backend to be selected")
	}

	// The backend should be one of the available backends
	backendName := service.backends[0].Name()
	validBackends := []string{"warp-core", "memvid", "redissearch"}

	found := false
	for _, valid := range validBackends {
		if backendName == valid {
			found = true
			break
		}
	}

	if !found {
		t.Fatalf("unexpected backend selected: %s", backendName)
	}

	t.Logf("backend selected: %s", backendName)
}

// TestWarpCoreExplicitSelection tests explicit Warp-Core selection
func TestWarpCoreExplicitSelection(t *testing.T) {
	// Set CTX_STORE to explicitly select Warp-Core
	originalCTX := os.Getenv("CTX_STORE")
	defer os.Setenv("CTX_STORE", originalCTX)
	os.Setenv("CTX_STORE", "warp")

	// Create test store first
	dir := t.TempDir()
	storePath := filepath.Join(dir, "explicit_warp.gob")
	os.Setenv("WARP_STORE_PATH", storePath)

	embeds := [][]float32{
		{1.0, 0.0},
		{0.0, 1.0},
		{0.5, 0.5},
	}

	opts := warpstore.DefaultBuildOptions(storePath)
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("failed to build test store: %v", err)
	}

	if err := store.Save(); err != nil {
		t.Fatalf("failed to save test store: %v", err)
	}

	// Now create service - should select Warp-Core
	service := NewService()
	if service == nil || len(service.backends) == 0 {
		t.Fatal("expected service with backend")
	}

	if service.backends[0].Name() != "warp-core" {
		t.Fatalf("expected warp-core backend, got %s", service.backends[0].Name())
	}
}

// TestWarpCoreDisableOption tests disabling Warp-Core explicitly
func TestWarpCoreDisableOption(t *testing.T) {
	// Explicitly disable Warp-Core
	originalCTX := os.Getenv("CTX_STORE")
	defer os.Setenv("CTX_STORE", originalCTX)
	os.Setenv("CTX_STORE", "disable_warp")

	service := NewService()
	if service == nil || len(service.backends) == 0 {
		t.Fatal("expected service with fallback backend")
	}

	// Should not be warp-core when explicitly disabled
	if service.backends[0].Name() == "warp-core" {
		t.Fatal("warp-core should be disabled")
	}

	t.Logf("fallback backend selected: %s", service.backends[0].Name())
}

// TestWarpCoreRetrieveIntegration tests full retrieval pipeline
func TestWarpCoreRetrieveIntegration(t *testing.T) {
	// Set up test environment
	originalCTX := os.Getenv("CTX_STORE")
	originalPath := os.Getenv("WARP_STORE_PATH")
	defer func() {
		os.Setenv("CTX_STORE", originalCTX)
		os.Setenv("WARP_STORE_PATH", originalPath)
	}()

	dir := t.TempDir()
	storePath := filepath.Join(dir, "integration_warp.gob")
	os.Setenv("CTX_STORE", "warp")
	os.Setenv("WARP_STORE_PATH", storePath)

	// Create test embeddings
	embeds := [][]float32{
		{1.0, 0.0, 0.0},
		{0.0, 1.0, 0.0},
		{0.0, 0.0, 1.0},
		{0.7, 0.3, 0.0},
		{0.2, 0.8, 0.1},
	}

	// Build and save test store
	opts := warpstore.DefaultBuildOptions(storePath)
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("failed to build test store: %v", err)
	}

	if err := store.Save(); err != nil {
		t.Fatalf("failed to save test store: %v", err)
	}

	// Test service creation and retrieval
	service := NewService()
	if service == nil {
		t.Fatal("expected service to be created")
	}

	// Test retrieval request
	req := &mockRetrievalRequest{
		queryText: "test query",
		topK:      3,
	}

	resp, err := service.Retrieve(context.Background(), req)
	if err != nil {
		t.Fatalf("retrieve failed: %v", err)
	}

	if resp == nil {
		t.Fatal("expected response")
	}

	if len(resp.Results) == 0 {
		t.Fatal("expected results")
	}

	t.Logf("retrieval successful: got %d results", len(resp.Results))
}

// mockRetrievalRequest implements the RetrievalRequest interface for testing
type mockRetrievalRequest struct {
	queryText string
	topK      int32
}

func (m *mockRetrievalRequest) GetQueryText() string {
	return m.queryText
}

func (m *mockRetrievalRequest) GetTopK() int32 {
	return m.topK
}

// TestWarpCoreEnergyModes tests energy mode integration
func TestWarpCoreEnergyModes(t *testing.T) {
	// Set up test environment
	originalEnergy, energySet := os.LookupEnv("ENERGY_MODE")
	originalProfile := energy.Current()
	originalCTX := os.Getenv("CTX_STORE")
	defer func() {
		if energySet {
			os.Setenv("ENERGY_MODE", originalEnergy)
		} else {
			os.Unsetenv("ENERGY_MODE")
		}
		energy.SetCurrent(originalProfile)
		os.Setenv("CTX_STORE", originalCTX)
	}()

	dir := t.TempDir()
	storePath := filepath.Join(dir, "energy_warp.gob")
	os.Setenv("CTX_STORE", "warp")
	os.Setenv("WARP_STORE_PATH", storePath)

	// Create test store
	embeds := [][]float32{{1.0, 0.0}, {0.0, 1.0}}
	opts := warpstore.DefaultBuildOptions(storePath)
	opts.EnableMemvid = false
	store, err := warpstore.BuildWithOptions(opts, embeds)
	if err != nil {
		t.Fatalf("failed to build test store: %v", err)
	}

	if err := store.Save(); err != nil {
		t.Fatalf("failed to save test store: %v", err)
	}

	// Test different energy modes
	energyModes := []string{"performance", "balanced", "eco"}

	for _, mode := range energyModes {
		profile := energy.ParseProfile(mode)
		energy.SetCurrent(profile)

		service := NewService()
		if service == nil {
			t.Fatalf("failed to create service in %s mode", mode)
		}

		// Test that service works in this mode
		req := &mockRetrievalRequest{
			queryText: "test query",
			topK:      2,
		}

		resp, err := service.Retrieve(context.Background(), req)
		if err != nil {
			t.Fatalf("retrieve failed in %s mode: %v", mode, err)
		}

		if resp == nil {
			t.Fatalf("expected response in %s mode", mode)
		}

		t.Logf("energy mode %s: got %d results", mode, len(resp.Results))
	}
}
