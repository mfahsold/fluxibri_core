// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"strings"
	"testing"
)

func TestParseSSEStream(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
		wantErr  bool
	}{
		{
			name: "basic SSE stream",
			input: `data: {"choices":[{"delta":{"content":"Hello"}}]}
data: {"choices":[{"delta":{"content":" world"}}]}
data: {"choices":[{"delta":{"content":"!"}}]}
data: [DONE]
`,
			expected: []string{"Hello", " world", "!"},
			wantErr:  false,
		},
		{
			name: "SSE with empty lines (heartbeats)",
			input: `data: {"choices":[{"delta":{"content":"Test"}}]}

data: {"choices":[{"delta":{"content":" message"}}]}

data: [DONE]
`,
			expected: []string{"Test", " message"},
			wantErr:  false,
		},
		{
			name: "SSE with malformed JSON (should skip)",
			input: `data: {"choices":[{"delta":{"content":"Good"}}]}
data: {invalid json}
data: {"choices":[{"delta":{"content":" message"}}]}
data: [DONE]
`,
			expected: []string{"Good", " message"},
			wantErr:  false,
		},
		{
			name: "empty stream",
			input: `data: [DONE]
`,
			expected: []string{},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := strings.NewReader(tt.input)
			var tokens []string

			callback := func(token string) bool {
				tokens = append(tokens, token)
				return true // continue
			}

			err := ParseSSEStream(context.Background(), reader, callback)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseSSEStream() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if len(tokens) != len(tt.expected) {
				t.Errorf("ParseSSEStream() got %d tokens, want %d", len(tokens), len(tt.expected))
				return
			}

			for i, token := range tokens {
				if token != tt.expected[i] {
					t.Errorf("ParseSSEStream() token[%d] = %v, want %v", i, token, tt.expected[i])
				}
			}
		})
	}
}

func TestParseSSEStream_EarlyTermination(t *testing.T) {
	input := `data: {"choices":[{"delta":{"content":"Token1"}}]}
data: {"choices":[{"delta":{"content":"Token2"}}]}
data: {"choices":[{"delta":{"content":"Token3"}}]}
data: [DONE]
`

	reader := strings.NewReader(input)
	var tokens []string

	// Callback returns false after 2 tokens to test early termination
	callback := func(token string) bool {
		tokens = append(tokens, token)
		return len(tokens) < 2
	}

	err := ParseSSEStream(context.Background(), reader, callback)
	if err != nil {
		t.Errorf("ParseSSEStream() unexpected error: %v", err)
	}

	if len(tokens) != 2 {
		t.Errorf("ParseSSEStream() got %d tokens, want 2 (early termination)", len(tokens))
	}
}

func TestParseSSEStream_ContextCancellation(t *testing.T) {
	input := `data: {"choices":[{"delta":{"content":"Token1"}}]}
data: {"choices":[{"delta":{"content":"Token2"}}]}
data: {"choices":[{"delta":{"content":"Token3"}}]}
data: [DONE]
`

	reader := strings.NewReader(input)
	ctx, cancel := context.WithCancel(context.Background())

	// Cancel context after first token
	callback := func(token string) bool {
		cancel()
		return true
	}

	err := ParseSSEStream(ctx, reader, callback)
	if err != context.Canceled {
		t.Errorf("ParseSSEStream() error = %v, want context.Canceled", err)
	}
}

func TestParseNDJSONStream(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
		wantErr  bool
	}{
		{
			name: "basic NDJSON stream",
			input: `{"content":"Hello"}
{"content":" world"}
{"content":"!"}
{"done":true}
`,
			expected: []string{"Hello", " world", "!"},
			wantErr:  false,
		},
		{
			name: "NDJSON with token field",
			input: `{"token":"Test"}
{"token":" message"}
{"done":true}
`,
			expected: []string{"Test", " message"},
			wantErr:  false,
		},
		{
			name: "NDJSON with text field",
			input: `{"text":"Hello"}
{"text":" there"}
{"done":true}
`,
			expected: []string{"Hello", " there"},
			wantErr:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := strings.NewReader(tt.input)
			var tokens []string

			callback := func(token string) bool {
				tokens = append(tokens, token)
				return true
			}

			err := ParseNDJSONStream(context.Background(), reader, callback)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseNDJSONStream() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if len(tokens) != len(tt.expected) {
				t.Errorf("ParseNDJSONStream() got %d tokens, want %d", len(tokens), len(tt.expected))
				return
			}

			for i, token := range tokens {
				if token != tt.expected[i] {
					t.Errorf("ParseNDJSONStream() token[%d] = %v, want %v", i, token, tt.expected[i])
				}
			}
		})
	}
}

func TestStreamCollector(t *testing.T) {
	collector := &StreamCollector{}

	tokens := []string{"Hello", " ", "world", "!"}
	for _, token := range tokens {
		collector.Callback()(token)
	}

	expected := "Hello world!"
	if got := collector.Text(); got != expected {
		t.Errorf("StreamCollector.Text() = %v, want %v", got, expected)
	}

	collector.Reset()
	if got := collector.Text(); got != "" {
		t.Errorf("StreamCollector.Text() after Reset() = %v, want empty string", got)
	}
}

func TestStreamBufferedCallback(t *testing.T) {
	var lines []string
	callback := StreamBufferedCallback(func(line string) bool {
		lines = append(lines, line)
		return true
	})

	// Send tokens that form complete lines
	callback("Hello\n")
	callback("World\n")
	callback("Test")

	// First two should be flushed
	if len(lines) != 2 {
		t.Errorf("Expected 2 lines flushed, got %d", len(lines))
	}

	// Third token doesn't end with newline, so should be buffered
	callback("\n")

	if len(lines) != 3 {
		t.Errorf("Expected 3 lines after final newline, got %d", len(lines))
	}
}
