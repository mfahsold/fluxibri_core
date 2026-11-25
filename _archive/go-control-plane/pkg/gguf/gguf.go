// Package gguf provides minimal GGUF file parsing functionality
package gguf

import (
	"fmt"
	"os"
)

// Architecture reads the architecture from a GGUF file
func Architecture(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("failed to open GGUF file: %w", err)
	}
	defer file.Close()

	// Read GGUF magic bytes
	magic := make([]byte, 4)
	if _, err := file.Read(magic); err != nil {
		return "", fmt.Errorf("failed to read GGUF magic: %w", err)
	}

	if string(magic) != "GGUF" {
		return "", fmt.Errorf("invalid GGUF magic: %s", string(magic))
	}

	// For now, return a generic architecture
	// In a full implementation, this would parse the GGUF format properly
	return "llama", nil
}

// ValidateArchitecture validates that the architecture is supported
func ValidateArchitecture(arch string) error {
	supported := []string{"llama", "mistral", "phi", "qwen"}
	for _, s := range supported {
		if arch == s {
			return nil
		}
	}
	return fmt.Errorf("unsupported architecture: %s", arch)
}
