// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// StreamChunk represents a single token/chunk in a streaming response.
// This follows the OpenAI SSE format used by LocalAI, Ollama, and vLLM.
type StreamChunk struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"` // "chat.completion.chunk"
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []StreamChoiceChunk    `json:"choices"`
	Usage   *TokenUsage            `json:"usage,omitempty"` // Only in final chunk
}

// StreamChoiceChunk represents a single choice in a streaming chunk.
type StreamChoiceChunk struct {
	Index        int          `json:"index"`
	Delta        StreamDelta  `json:"delta"`
	FinishReason *string      `json:"finish_reason,omitempty"` // null except final chunk
}

// StreamDelta contains the incremental content.
type StreamDelta struct {
	Role    string `json:"role,omitempty"`    // Only in first chunk
	Content string `json:"content,omitempty"` // Token content
}

// TokenUsage tracks token counts (only in final chunk).
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ParseSSEStream reads an SSE (Server-Sent Events) stream and calls the callback for each token.
//
// This parser handles the OpenAI-compatible streaming format:
//   data: {"id":"123","object":"chat.completion.chunk","choices":[{"delta":{"content":"Hello"}}]}
//   data: {"id":"123","object":"chat.completion.chunk","choices":[{"delta":{"content":" world"}}]}
//   data: [DONE]
//
// Parameters:
//   - ctx: Context for cancellation
//   - reader: Stream reader (typically http.Response.Body)
//   - callback: Function called for each token; return false to abort early
//
// Returns:
//   - error: Parse errors, I/O errors, or callback abort
//
// Example:
//   resp, _ := http.Post(url, "application/json", body)
//   defer resp.Body.Close()
//   err := ParseSSEStream(ctx, resp.Body, func(token string) bool {
//       fmt.Print(token)
//       return true // continue
//   })
func ParseSSEStream(ctx context.Context, reader io.Reader, callback func(token string) bool) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024) // 64KB buffer, 1MB max line

	for scanner.Scan() {
		// Check for context cancellation
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := scanner.Text()

		// Skip empty lines (SSE heartbeats)
		if line == "" {
			continue
		}

		// Skip non-data lines
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		// Extract JSON data
		data := strings.TrimPrefix(line, "data: ")

		// Check for stream termination
		if data == "[DONE]" {
			return nil
		}

		// Parse JSON chunk
		var chunk StreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			// Tolerate parse errors (some backends send malformed JSON)
			continue
		}

		// Extract content from first choice
		if len(chunk.Choices) == 0 {
			continue
		}

		content := chunk.Choices[0].Delta.Content
		if content == "" {
			continue
		}

		// Call callback with token
		if !callback(content) {
			// Callback requested abort
			return nil
		}
	}

	// Check for scanner errors
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("SSE stream read error: %w", err)
	}

	return nil
}

// ParseNDJSONStream reads an NDJSON (Newline-Delimited JSON) stream.
//
// This parser handles the simpler NDJSON format used by some backends:
//   {"content":"Hello"}
//   {"content":" world"}
//   {"done":true}
//
// Parameters:
//   - ctx: Context for cancellation
//   - reader: Stream reader
//   - callback: Function called for each token
//
// Returns:
//   - error: Parse errors or I/O errors
func ParseNDJSONStream(ctx context.Context, reader io.Reader, callback func(token string) bool) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := scanner.Text()
		if line == "" {
			continue
		}

		// Parse generic JSON object
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			continue
		}

		// Check for completion
		if done, ok := obj["done"].(bool); ok && done {
			return nil
		}

		// Extract content (try multiple field names)
		var content string
		if c, ok := obj["content"].(string); ok {
			content = c
		} else if c, ok := obj["token"].(string); ok {
			content = c
		} else if c, ok := obj["text"].(string); ok {
			content = c
		}

		if content == "" {
			continue
		}

		if !callback(content) {
			return nil
		}
	}

	return scanner.Err()
}

// StreamBufferedCallback creates a callback that buffers tokens and flushes on newlines.
//
// This is useful for line-by-line output instead of character-by-character:
//   callback := StreamBufferedCallback(func(line string) bool {
//       fmt.Println(line)
//       return true
//   })
//   ParseSSEStream(ctx, reader, callback)
func StreamBufferedCallback(lineCallback func(line string) bool) func(token string) bool {
	var buffer strings.Builder

	return func(token string) bool {
		buffer.WriteString(token)

		// Flush on newlines
		if strings.Contains(token, "\n") {
			lines := strings.Split(buffer.String(), "\n")
			buffer.Reset()

			// Keep last incomplete line in buffer
			if !strings.HasSuffix(token, "\n") {
				buffer.WriteString(lines[len(lines)-1])
				lines = lines[:len(lines)-1]
			}

			// Call line callback for each complete line
			for _, line := range lines {
				if !lineCallback(line) {
					return false
				}
			}
		}

		return true
	}
}

// StreamCollector collects all tokens into a single string.
//
// Useful for testing or when you need the complete response:
//   collector := &StreamCollector{}
//   ParseSSEStream(ctx, reader, collector.Callback())
//   fullText := collector.Text()
type StreamCollector struct {
	builder strings.Builder
}

// Callback returns a function that appends tokens to the collector.
func (c *StreamCollector) Callback() func(token string) bool {
	return func(token string) bool {
		c.builder.WriteString(token)
		return true
	}
}

// Text returns the collected text.
func (c *StreamCollector) Text() string {
	return c.builder.String()
}

// Reset clears the collector for reuse.
func (c *StreamCollector) Reset() {
	c.builder.Reset()
}
