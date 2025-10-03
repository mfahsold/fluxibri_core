// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package testdata

import (
	"os"
	"testing"
)

// TestLoadGloVe tests GloVe dataset loading.
func TestLoadGloVe(t *testing.T) {
	glovePath := os.Getenv("GLOVE_PATH")
	if glovePath == "" {
		t.Skip("GLOVE_PATH not set")
	}

	ds, err := LoadGloVe(glovePath)
	if err != nil {
		t.Fatalf("LoadGloVe failed: %v", err)
	}

	if len(ds.Base) == 0 {
		t.Fatal("No base vectors loaded")
	}

	if len(ds.Base[0]) != 100 {
		t.Errorf("Expected 100D vectors, got %dD", len(ds.Base[0]))
	}

	t.Logf("Loaded GloVe: %d base vectors, %d queries", len(ds.Base), len(ds.Query))
}

// TestLoadFashionMNIST tests Fashion-MNIST dataset loading.
func TestLoadFashionMNIST(t *testing.T) {
	mnistPath := os.Getenv("FASHION_MNIST_PATH")
	if mnistPath == "" {
		t.Skip("FASHION_MNIST_PATH not set")
	}

	ds, err := LoadFashionMNIST(mnistPath)
	if err != nil {
		t.Fatalf("LoadFashionMNIST failed: %v", err)
	}

	if len(ds.Base) != 60000 {
		t.Errorf("Expected 60k training images, got %d", len(ds.Base))
	}

	if len(ds.Base[0]) != 784 {
		t.Errorf("Expected 784D vectors (28×28), got %dD", len(ds.Base[0]))
	}

	if len(ds.Query) != 10000 {
		t.Errorf("Expected 10k test images, got %d", len(ds.Query))
	}

	// Check normalization [0,1]
	for i := 0; i < min(10, len(ds.Base)); i++ {
		for j := 0; j < len(ds.Base[i]); j++ {
			val := ds.Base[i][j]
			if val < 0 || val > 1 {
				t.Errorf("Pixel value out of range [0,1]: %f at image %d, pixel %d", val, i, j)
				break
			}
		}
	}

	t.Logf("Loaded Fashion-MNIST: %d base, %d query", len(ds.Base), len(ds.Query))
}

// min returns the smaller of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
