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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSharedHTTPClient(t *testing.T) {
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

	v := NewVLLM("http://example.com").(*vllmService)
	ctx := context.Background()
	if err := v.Generate(ctx, "hi", GenerateOptions{}, func(string) bool { return true }); err != nil {
		t.Fatalf("vllm generate: %v", err)
	}

	l := NewLlamaServer("http://example.com").(*llamaServerService)
	if err := l.Generate(ctx, "hi", GenerateOptions{}, func(string) bool { return true }); err != nil {
		t.Fatalf("llama generate: %v", err)
	}
	if _, err := l.Embed("hi"); err != nil {
		t.Fatalf("llama embed: %v", err)
	}

	if called != 3 {
		t.Fatalf("expected 3 requests via shared client, got %d", called)
	}
}
