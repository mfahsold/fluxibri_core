package main

import (
	"os"
	"strings"
	"testing"
)

func TestCreateEnvFromExampleAndAppend(t *testing.T) {
	// Prepare a temporary .env.example
	example := "TEST_KEY=example_value\n"
	if err := os.WriteFile(".env.example", []byte(example), 0o644); err != nil {
		t.Fatalf("failed to write .env.example: %v", err)
	}
	// Ensure .env removed
	_ = os.Remove(".env")
	if err := createEnvFromExample(); err != nil {
		t.Fatalf("createEnvFromExample failed: %v", err)
	}
	// Validate .env exists and contains the example content
	data, err := os.ReadFile(".env")
	if err != nil {
		t.Fatalf("failed to read .env: %v", err)
	}
	if !strings.Contains(string(data), "TEST_KEY=example_value") {
		t.Fatalf(".env content unexpected: %s", string(data))
	}

	// Test appendSuggestedEnvLines
	missing := []string{"STREAM_STOP_SEQUENCES", "NODE_REGISTRY_BACKEND", "SOME_OTHER_KEY"}
	if err := appendSuggestedEnvLines(missing); err != nil {
		t.Fatalf("appendSuggestedEnvLines failed: %v", err)
	}
	data2, err := os.ReadFile(".env")
	if err != nil {
		t.Fatalf("failed to read .env after append: %v", err)
	}
	s := string(data2)
	if !strings.Contains(s, "STREAM_STOP_SEQUENCES") || !strings.Contains(s, "NODE_REGISTRY_BACKEND") {
		t.Fatalf("appended content missing expected keys: %s", s)
	}
	// Cleanup
	_ = os.Remove(".env.example")
	_ = os.Remove(".env")
}
