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

type sseRoundTripper func(*http.Request) (*http.Response, error)

func (f sseRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestVLLMScannerLongLine(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	longText := strings.Repeat("x", 70*1024)
	body := "data: {\"choices\":[{\"text\":\"" + longText + "\"}]}\n" +
		"data: [DONE]\n"

	oldClient := client
	client = &http.Client{Transport: sseRoundTripper(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}
	defer func() { client = oldClient }()

	v := NewVLLM("http://example.com").(*vllmService)
	called := false
	if err := v.Generate(context.Background(), "hi", GenerateOptions{}, func(tok string) bool {
		called = true
		testutil.AssertEqual(t, len(tok), len(longText), "unexpected token length")
		return true
	}); err != nil {
		testutil.AssertNoError(t, err, "generate error")
	}
	testutil.AssertTrue(t, called, "callback not invoked")
}
