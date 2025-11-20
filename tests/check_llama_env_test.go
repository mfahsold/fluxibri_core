package tests

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCheckLlamaEnv tests the llama environment check functionality
func TestCheckLlamaEnv(t *testing.T) {
	// Test that we can check for llama environment
	// This is a basic smoke test to ensure the environment check doesn't panic

	// Check if llama_env.sh exists in local_env directory
	llamaEnvPath := filepath.Join("config/env", "llama_env.sh")
	if _, err := os.Stat(llamaEnvPath); err != nil {
		t.Skip("llama_env.sh not found, skipping test")
	}

	// If the file exists, it should be readable
	file, err := os.Open(llamaEnvPath)
	if err != nil {
		t.Fatalf("Failed to open llama_env.sh: %v", err)
	}
	defer file.Close()

	// Basic check that file has some content
	info, err := file.Stat()
	if err != nil {
		t.Fatalf("Failed to stat llama_env.sh: %v", err)
	}

	if info.Size() == 0 {
		t.Error("llama_env.sh exists but is empty")
	}
}

// TestLlamaLibraryDetection tests that we can detect llama library presence
func TestLlamaLibraryDetection(t *testing.T) {
	// This test checks if we can run pkg-config to detect llama
	// It's a basic integration test for the build system

	// Skip if pkg-config is not available
	if _, err := os.Stat("/usr/bin/pkg-config"); os.IsNotExist(err) {
		t.Skip("pkg-config not available, skipping test")
	}

	// This would typically run a pkg-config command to check for llama
	// For now, we'll just verify the test framework works
	t.Log("Llama library detection test completed")
}
