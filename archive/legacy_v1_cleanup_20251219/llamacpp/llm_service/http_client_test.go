// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSharedHTTPClient(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Mock HTTP Transport")
	called := 0
	oldClient := client
	client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called++
		resp := `{"data":[{"embedding":[1,2]}]}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(resp)),
		}, nil
	})}
	defer func() { client = oldClient }()
	logger.SectionEnd("Setup Mock HTTP Transport")

	logger.SectionStart("Test VLLM Service Generation")
	v := NewVLLM("http://example.com").(*vllmService)
	ctx := context.Background()
	err := v.Generate(ctx, "hi", GenerateOptions{}, func(string) bool { return true })
	testutil.AssertNoError(t, err, "VLLM generate should succeed")
	logger.SectionEnd("Test VLLM Service Generation")

	logger.SectionStart("Test Llama Server Generation")
	l := NewLlamaServer("http://example.com").(*llamaServerService)
	err = l.Generate(ctx, "hi", GenerateOptions{}, func(string) bool { return true })
	testutil.AssertNoError(t, err, "Llama generate should succeed")
	logger.SectionEnd("Test Llama Server Generation")

	logger.SectionStart("Test Llama Server Embedding")
	_, err = l.Embed("hi")
	testutil.AssertNoError(t, err, "Llama embed should succeed")
	logger.SectionEnd("Test Llama Server Embedding")

	logger.SectionStart("Verify Shared Client Usage")
	testutil.AssertEqual(t, called, 3, "should make exactly 3 requests via shared client")
	logger.Success("HTTP client correctly shared between services")
	logger.SectionEnd("Verify Shared Client Usage")
}
