// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompletionsStream(t *testing.T) {
	// Create mock SSE server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify streaming request
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("expected Accept: text/event-stream")
		}

		// Send SSE chunks
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("expected http.Flusher")
		}

		// Chunk 1
		fmt.Fprint(w, "data: {\"id\":\"test-1\",\"object\":\"text_completion\",\"created\":1234567890,\"model\":\"test\",\"choices\":[{\"text\":\"Hello\",\"index\":0}]}\n\n")
		flusher.Flush()

		// Chunk 2
		fmt.Fprint(w, "data: {\"id\":\"test-1\",\"object\":\"text_completion\",\"created\":1234567890,\"model\":\"test\",\"choices\":[{\"text\":\" world\",\"index\":0}]}\n\n")
		flusher.Flush()

		// Chunk 3 (final)
		finishReason := "stop"
		fmt.Fprintf(w, "data: {\"id\":\"test-1\",\"object\":\"text_completion\",\"created\":1234567890,\"model\":\"test\",\"choices\":[{\"text\":\"!\",\"index\":0,\"finish_reason\":%q}]}\n\n", finishReason)
		flusher.Flush()

		// Stream termination
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}
	defer stream.Close()

	// Collect chunks
	var texts []string
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("stream.Recv() error: %v", err)
		}

		if len(chunk.Choices) == 0 {
			t.Fatal("expected choices in chunk")
		}
		texts = append(texts, chunk.Choices[0].Text)
	}

	// Verify chunks
	if len(texts) != 3 {
		t.Fatalf("expected 3 chunks, got %d", len(texts))
	}
	if texts[0] != "Hello" {
		t.Errorf("chunk 1: expected 'Hello', got %q", texts[0])
	}
	if texts[1] != " world" {
		t.Errorf("chunk 2: expected ' world', got %q", texts[1])
	}
	if texts[2] != "!" {
		t.Errorf("chunk 3: expected '!', got %q", texts[2])
	}

	// Verify full text
	fullText := strings.Join(texts, "")
	if fullText != "Hello world!" {
		t.Errorf("expected 'Hello world!', got %q", fullText)
	}
}

func TestStreamReaderEmptyLines(t *testing.T) {
	// Create server with many empty lines (within limit)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		// Send chunk with empty lines as separators (SSE spec allows this)
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"text_completion\",\"created\":1,\"model\":\"test\",\"choices\":[{\"text\":\"test\",\"index\":0}]}\n\n")
		fmt.Fprint(w, "\n\n\n") // Extra empty lines
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}
	defer stream.Close()

	// Should handle empty lines gracefully
	chunk, err := stream.Recv()
	if err != nil {
		t.Fatalf("expected successful recv, got error: %v", err)
	}
	if chunk.Choices[0].Text != "test" {
		t.Errorf("expected text='test', got %q", chunk.Choices[0].Text)
	}

	// Next recv should return EOF
	_, err = stream.Recv()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got: %v", err)
	}
}

func TestStreamReaderTooManyEmptyLines(t *testing.T) {
	// Create server that sends too many empty lines
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		// Send >300 empty lines (should trigger error)
		for i := 0; i < 350; i++ {
			fmt.Fprint(w, "\n")
		}
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}
	defer stream.Close()

	// Should error on too many empty messages
	_, err = stream.Recv()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err != ErrTooManyEmptyStreamMessages {
		t.Errorf("expected ErrTooManyEmptyStreamMessages, got: %v", err)
	}
}

func TestStreamReaderMalformedJSON(t *testing.T) {
	// Create server that sends invalid JSON
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"invalid json\n\n")
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}
	defer stream.Close()

	// Should error on malformed JSON
	_, err = stream.Recv()
	if err == nil {
		t.Fatal("expected JSON unmarshal error, got nil")
	}
	if !strings.Contains(err.Error(), "unmarshal") {
		t.Errorf("expected unmarshal error, got: %v", err)
	}
}

func TestStreamReaderContextCancellation(t *testing.T) {
	// Create server with slow streaming
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)

		// Send first chunk
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"text_completion\",\"created\":1,\"model\":\"test\",\"choices\":[{\"text\":\"chunk1\",\"index\":0}]}\n\n")
		flusher.Flush()

		// Delay before second chunk (to trigger context cancellation)
		time.Sleep(200 * time.Millisecond)
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}
	defer stream.Close()

	// First chunk should succeed
	_, err = stream.Recv()
	if err != nil {
		t.Fatalf("first recv error: %v", err)
	}

	// Second recv should fail with context deadline
	// Note: This may also return EOF if the stream closes gracefully
	_, err = stream.Recv()
	if err == nil {
		t.Fatal("expected context deadline or EOF, got nil")
	}
}

func TestStreamReaderClose(t *testing.T) {
	// Create minimal server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}

	// Close immediately
	err = stream.Close()
	if err != nil {
		t.Errorf("Close() error: %v", err)
	}

	// Recv after close should return error (either EOF or "read on closed response body")
	_, err = stream.Recv()
	if err == nil {
		t.Error("expected error after close, got nil")
	}
}

func TestStreamReaderNonDataLines(t *testing.T) {
	// Create server that sends non-data SSE lines (comments, events)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")

		// SSE comment (should be ignored)
		fmt.Fprint(w, ": this is a comment\n")
		// SSE event type (should be ignored)
		fmt.Fprint(w, "event: ping\n")
		// Actual data
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"text_completion\",\"created\":1,\"model\":\"test\",\"choices\":[{\"text\":\"test\",\"index\":0}]}\n\n")
		// Another comment
		fmt.Fprint(w, ": another comment\n")
		// Done
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewClient(server.URL)
	ctx := context.Background()

	stream, err := client.CompletionsStream(ctx, &CompletionRequest{
		Model:  "test",
		Prompt: "test",
	})
	if err != nil {
		t.Fatalf("CompletionsStream() error: %v", err)
	}
	defer stream.Close()

	// Should skip non-data lines and read the data line
	chunk, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv() error: %v", err)
	}
	if chunk.Choices[0].Text != "test" {
		t.Errorf("expected text='test', got %q", chunk.Choices[0].Text)
	}

	// Next should be EOF
	_, err = stream.Recv()
	if err != io.EOF {
		t.Errorf("expected io.EOF, got: %v", err)
	}
}
