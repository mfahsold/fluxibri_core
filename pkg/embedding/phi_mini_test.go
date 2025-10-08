// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package embedding

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/spf13/viper"
)

func TestEncode(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test server")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testutil.AssertEqual(t, "/embed", r.URL.Path, "request path")
		json.NewEncoder(w).Encode(map[string][]float32{"vector": {1.0, 2.0}})
	}))
	t.Cleanup(ts.Close)
	logger.Success("Test server configured")
	logger.SectionEnd("Setup test server")

	logger.SectionStart("Test encoding")
	svc := NewPhiMini(ts.URL)
	vec, err := svc.Encode("hello")
	testutil.AssertNoError(t, err, "encode operation")
	testutil.AssertEqual(t, 2, len(vec), "vector length")
	testutil.AssertTrue(t, vec[0] == 1.0, "first vector element should be 1.0")
	testutil.AssertTrue(t, vec[1] == 2.0, "second vector element should be 2.0")
	logger.Metric("vector_length", len(vec), "dimensions")
	logger.Success("Encoding test completed")
	logger.SectionEnd("Test encoding")
}

func TestNewFromEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test server")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string][]float32{"vector": {1}})
	}))
	t.Cleanup(ts.Close)
	logger.Success("Test server configured")
	logger.SectionEnd("Setup test server")

	logger.SectionStart("Configure environment")
	// Save original viper value and restore after test
	origVal := viper.GetString("PHI_MINI_ENDPOINT")
	t.Cleanup(func() { viper.Set("PHI_MINI_ENDPOINT", origVal) })

	// Set viper value directly (not just os env) since NewFromEnv uses viper.GetString
	viper.Set("PHI_MINI_ENDPOINT", ts.URL)
	logger.Success("Environment configured")
	logger.SectionEnd("Configure environment")

	logger.SectionStart("Test environment-based service")
	svc := NewFromEnv()
	vec, err := svc.Encode("x")
	testutil.AssertNoError(t, err, "encode operation")
	testutil.AssertEqual(t, 1, len(vec), "vector length")
	testutil.AssertTrue(t, vec[0] == 1.0, "vector element should be 1.0")

	emb, err := svc.Embed("x")
	testutil.AssertNoError(t, err, "embed operation")
	testutil.AssertEqual(t, 1, len(emb), "embedding length")
	testutil.AssertTrue(t, emb[0] == 1.0, "embedding element should be 1.0")
	logger.Success("Environment-based service working correctly")
	logger.SectionEnd("Test environment-based service")
}

func TestNewFromEnvDefault(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Configure default environment")
	// Save original viper value and restore after test
	origVal := viper.GetString("PHI_MINI_ENDPOINT")
	t.Cleanup(func() { viper.Set("PHI_MINI_ENDPOINT", origVal) })

	// Clear viper value to test default behavior
	viper.Set("PHI_MINI_ENDPOINT", "")
	logger.SectionEnd("Configure default environment")

	logger.SectionStart("Test default endpoint")
	svc := NewFromEnv()
	testutil.AssertEqual(t, DefaultEndpoint, svc.endpoint, "default endpoint")
	logger.Success("Default endpoint correctly used")
	logger.SectionEnd("Test default endpoint")
}

func TestSelectEnvEmbedder(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup test server")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string][]float32{"vector": {3, 4}})
	}))
	t.Cleanup(ts.Close)
	logger.Success("Test server configured")
	logger.SectionEnd("Setup test server")

	logger.SectionStart("Configure environment")
	// Save original viper values and restore after test
	origWarp := viper.GetString("WARP_EMBED_ENDPOINT")
	origPhi := viper.GetString("PHI_MINI_ENDPOINT")
	t.Cleanup(func() {
		viper.Set("WARP_EMBED_ENDPOINT", origWarp)
		viper.Set("PHI_MINI_ENDPOINT", origPhi)
	})

	// Set viper values directly since SelectEnvEmbedder uses viper.GetString
	viper.Set("WARP_EMBED_ENDPOINT", ts.URL)
	viper.Set("PHI_MINI_ENDPOINT", "")
	logger.Success("Environment configured for WARP_EMBED_ENDPOINT")
	logger.SectionEnd("Configure environment")

	logger.SectionStart("Test embedder selection")
	embedder, err := SelectEnvEmbedder()
	testutil.AssertNoError(t, err, "embedder selection")
	testutil.AssertNotNil(t, embedder, "embedder instance")
	testutil.AssertEqual(t, "WARP_EMBED_ENDPOINT", embedder.Source, "embedder source")

	vec, err := embedder.Embed("hi")
	testutil.AssertNoError(t, err, "embed operation")
	testutil.AssertEqual(t, 2, len(vec), "vector length")
	testutil.AssertTrue(t, vec[0] == 3.0, "first vector element should be 3.0")
	testutil.AssertTrue(t, vec[1] == 4.0, "second vector element should be 4.0")
	logger.Metric("selected_embedder", embedder.Source, "source")
	logger.Success("Embedder selection and operation working correctly")
	logger.SectionEnd("Test embedder selection")
}

func TestSelectEnvEmbedderMissing(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Configure missing endpoints")
	// Save original viper values and restore after test
	origWarp := viper.GetString("WARP_EMBED_ENDPOINT")
	origPhi := viper.GetString("PHI_MINI_ENDPOINT")
	t.Cleanup(func() {
		viper.Set("WARP_EMBED_ENDPOINT", origWarp)
		viper.Set("PHI_MINI_ENDPOINT", origPhi)
	})

	// Set viper values directly to empty strings
	viper.Set("WARP_EMBED_ENDPOINT", "")
	viper.Set("PHI_MINI_ENDPOINT", "")
	logger.SectionEnd("Configure missing endpoints")

	logger.SectionStart("Test missing endpoints error")
	embedder, err := SelectEnvEmbedder()
	testutil.AssertError(t, err, "expected error for missing endpoints")
	testutil.AssertNil(t, embedder, "expected nil embedder")
	testutil.AssertEqual(t, ErrEnvEmbedderUnavailable, err, "expected unavailable error")
	logger.Success("Missing endpoints correctly handled")
	logger.SectionEnd("Test missing endpoints error")
}

func TestEncodeError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup error server")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(ts.Close)
	logger.Success("Error server configured")
	logger.SectionEnd("Setup error server")

	logger.SectionStart("Test error handling")
	svc := NewPhiMini(ts.URL)
	_, err := svc.Encode("x")
	testutil.AssertError(t, err, "expected error from server")
	logger.Success("Error handling working correctly")
	logger.SectionEnd("Test error handling")
}
