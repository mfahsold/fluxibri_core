// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// streamable constrains the generic type parameter for StreamReader
//
// Only pointer types are allowed to avoid copying large structs during unmarshaling.
type streamable interface {
	*CompletionStreamChunk
}

// StreamReader reads Server-Sent Events (SSE) chunks from a streaming HTTP response.
//
// Generic type parameter T must be a pointer to a streamable type (e.g., *CompletionStreamChunk).
//
// The reader handles SSE format:
//
//	data: {"id":"123","choices":[{"text":"Hello"}]}
//	data: {"id":"123","choices":[{"text":" world"}]}
//	data: [DONE]
//
// Example:
//
//	stream, err := client.CompletionsStream(ctx, req)
//	if err != nil { return err }
//	defer stream.Close()
//
//	for {
//	    chunk, err := stream.Recv()
//	    if err == io.EOF { break }
//	    if err != nil { return err }
//	    fmt.Print(chunk.Choices[0].Text)
//	}
type StreamReader[T streamable] struct {
	reader             *bufio.Reader
	response           io.ReadCloser
	emptyMessagesLimit uint
	emptyMessagesCount uint
	isFinished         bool
}

// NewStreamReader creates a new SSE stream reader
//
// Parameters:
//   - body: HTTP response body reader
//   - emptyMessagesLimit: Maximum number of consecutive empty lines before erroring (default: 300)
//
// Returns:
//   - *StreamReader[T]: Configured stream reader
func NewStreamReader[T streamable](body io.ReadCloser, emptyMessagesLimit uint) *StreamReader[T] {
	if emptyMessagesLimit == 0 {
		emptyMessagesLimit = 300
	}

	return &StreamReader[T]{
		reader:             bufio.NewReader(body),
		response:           body,
		emptyMessagesLimit: emptyMessagesLimit,
		emptyMessagesCount: 0,
		isFinished:         false,
	}
}

// Recv reads the next chunk from the SSE stream
//
// Returns:
//   - T: The decoded chunk (e.g., *CompletionStreamChunk)
//   - error: io.EOF when stream finished, or parsing/network errors
//
// Errors:
//   - io.EOF: Stream finished normally (received "data: [DONE]")
//   - ErrTooManyEmptyStreamMessages: >300 consecutive empty lines (malformed stream)
//   - JSON unmarshal errors: Malformed chunk data
//   - Network errors: Connection issues
func (s *StreamReader[T]) Recv() (T, error) {
	var zero T

	if s.isFinished {
		return zero, io.EOF
	}

	for {
		rawLine, err := s.reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				s.isFinished = true
			}
			return zero, err
		}

		// Trim whitespace (SSE lines end with \n)
		line := bytes.TrimSpace(rawLine)

		// Empty line between events (SSE spec allows blank lines as separators)
		if len(line) == 0 {
			s.emptyMessagesCount++
			if s.emptyMessagesCount > s.emptyMessagesLimit {
				return zero, ErrTooManyEmptyStreamMessages
			}
			continue
		}

		// Reset empty message counter on data line
		s.emptyMessagesCount = 0

		// SSE format: "data: <JSON>"
		if !bytes.HasPrefix(line, []byte("data: ")) {
			// Ignore non-data lines (e.g., "event: ping", comments)
			continue
		}

		// Extract JSON payload
		payload := bytes.TrimPrefix(line, []byte("data: "))

		// Check for stream termination marker
		if string(payload) == "[DONE]" {
			s.isFinished = true
			return zero, io.EOF
		}

		// Unmarshal JSON chunk
		var chunk CompletionStreamChunk
		if err := json.Unmarshal(payload, &chunk); err != nil {
			return zero, fmt.Errorf("unmarshal chunk: %w (payload: %s)", err, string(payload))
		}

		// Cast to generic type T (*CompletionStreamChunk)
		return T(&chunk), nil
	}
}

// Close releases the underlying HTTP response body
//
// Always call Close() when done with the stream to avoid resource leaks.
//
// Example:
//
//	stream, err := client.CompletionsStream(ctx, req)
//	if err != nil { return err }
//	defer stream.Close()
func (s *StreamReader[T]) Close() error {
	if s.response != nil {
		return s.response.Close()
	}
	return nil
}
