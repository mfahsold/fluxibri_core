// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package integration

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

const defaultTestTimeout = 30 * time.Second

// TestOpenWebUIStreaming validates end-to-end token streaming functionality.
// This test requires a running orchestrator instance (typically via Docker Compose).
// It ensures that:
// 1. Streaming endpoints respond with proper SSE headers
// 2. Tokens are delivered incrementally over time (not instantly)
// 3. OpenAI-compatible format is maintained
// 4. SSE "[DONE]" termination works correctly
func TestOpenWebUIStreaming(t *testing.T) {
	// Skip integration tests unless explicitly enabled
	if os.Getenv("INTEGRATION_TEST") != "1" {
		t.Skip("Set INTEGRATION_TEST=1 to run integration tests (requires running orchestrator)")
	}

	baseURL := "http://localhost:8100"

	// Test streaming request
	body := `{"model":"llmd-micro","messages":[{"role":"user","content":"Count to 5"}],"stream":true}`

	// Make streaming request
	client := &http.Client{Timeout: defaultTestTimeout}
	resp, err := client.Post(
		baseURL+"/v1/chat/completions",
		"application/json",
		strings.NewReader(body),
	)
	if err != nil {
		t.Fatalf("Failed to make streaming request: %v", err)
	}
	defer resp.Body.Close()

	// Validate response headers
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "text/event-stream") {
		t.Errorf("Expected text/event-stream Content-Type, got %q", contentType)
	}

	// Parse SSE stream
	scanner := bufio.NewScanner(resp.Body)
	chunks := []string{}
	var eosFound bool
	startTime := time.Now()

	// Read all chunks with timeout
	deadline := time.Now().Add(10 * time.Second)
	for scanner.Scan() && time.Now().Before(deadline) {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue // Skip empty lines
		}

		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				eosFound = true
				break
			}
			chunks = append(chunks, data)
		}
	}

	duration := time.Since(startTime)

	// Assertions
	if !eosFound {
		t.Error("Expected [DONE] terminator in SSE stream")
	}

	if len(chunks) < 3 {
		t.Errorf("Expected at least 3 SSE chunks, got %d", len(chunks))
	}

	// Validate chunk format (OpenAI-compatible)
	if len(chunks) > 0 {
		// Parse first chunk
		var chunk map[string]interface{}
		if err := json.Unmarshal([]byte(chunks[0]), &chunk); err != nil {
			t.Fatalf("Failed to parse SSE chunk as JSON: %v", err)
		}

		// Validate OpenAI chunk structure
		if obj, ok := chunk["object"].(string); !ok || obj != "chat.completion.chunk" {
			t.Errorf("Expected object='chat.completion.chunk', got %v", chunk["object"])
		}

		// Validate choices structure
		if choices, ok := chunk["choices"].([]interface{}); !ok || len(choices) == 0 {
			t.Errorf("Expected non-empty choices array, got %v", chunk["choices"])
		} else {
			choice := choices[0].(map[string]interface{})
			if delta, ok := choice["delta"].(map[string]interface{}); ok {
				// Delta should contain content for incremental tokens
				if _, hasContent := delta["content"]; hasContent {
					t.Log("✅ Detected incremental token streaming")
				}
			}
		}
	}

	// Duration check - should take reasonable time, not fail instantly
	minDuration := 200 * time.Millisecond
	if duration < minDuration {
		t.Errorf("Stream completed too quickly (%v), expected >= %v (indicates context cancellation bug)",
			duration, minDuration)
	}

	maxDuration := 10 * time.Second
	if duration > maxDuration {
		t.Errorf("Stream took too long (%v), expected <= %v", duration, maxDuration)
	}

	t.Logf("✅ Streaming integration test passed: %d chunks received in %v", len(chunks), duration)
}
