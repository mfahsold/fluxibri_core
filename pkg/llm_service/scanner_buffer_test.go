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
)

type sseRoundTripper func(*http.Request) (*http.Response, error)

func (f sseRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestVLLMScannerLongLine(t *testing.T) {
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
		if tok != longText {
			t.Errorf("unexpected token length %d", len(tok))
		}
		return true
	}); err != nil {
		t.Fatalf("generate error: %v", err)
	}
	if !called {
		t.Fatalf("callback not invoked")
	}
}
