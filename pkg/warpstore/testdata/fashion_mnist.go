// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package testdata
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package testdata

import (
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// FashionMNISTDataset represents Fashion-MNIST images as 784D vectors.
// Standard dataset: Fashion-MNIST-784-Euclidean (60k training, 10k test)
// Download: https://github.com/zalandoresearch/fashion-mnist
type FashionMNISTDataset struct {
	Base        [][]float32 // Training images (60,000 × 784D)
	Query       [][]float32 // Test images (10,000 × 784D)
	GroundTruth [][]int32   // Ground truth neighbors (optional)
}

// LoadFashionMNIST loads Fashion-MNIST dataset from IDX files.
//
// Expected directory structure:
//   fashion_mnist_path/
//     train-images-idx3-ubyte.gz  # 60k training images (28×28 = 784D)
//     t10k-images-idx3-ubyte.gz   # 10k test images
//
// File format: IDX (same as MNIST)
//   - Magic number: 0x00000803 (images)
//   - Dimensions: [num_images, rows=28, cols=28]
//   - Data: uint8 pixels [0-255]
//
// To download:
//   wget https://github.com/zalandoresearch/fashion-mnist/raw/master/data/fashion/train-images-idx3-ubyte.gz
//   wget https://github.com/zalandoresearch/fashion-mnist/raw/master/data/fashion/t10k-images-idx3-ubyte.gz
//
// Vectors are normalized to [0,1] float32 range.
func LoadFashionMNIST(basePath string) (*FashionMNISTDataset, error) {
	basePath = filepath.Clean(basePath)
	trainFile := filepath.Join(basePath, "train-images-idx3-ubyte.gz")
	testFile := filepath.Join(basePath, "t10k-images-idx3-ubyte.gz")

	// Check if files exist
	if _, err := os.Stat(trainFile); os.IsNotExist(err) {
		return nil, fmt.Errorf("fashion-mnist: train file not found: %s (download from https://github.com/zalandoresearch/fashion-mnist)", trainFile)
	}

	// Load training images
	base, err := loadIDXImages(trainFile)
	if err != nil {
		return nil, fmt.Errorf("fashion-mnist: failed to load training images: %w", err)
	}

	// Load test images (queries)
	var query [][]float32
	if _, err := os.Stat(testFile); err == nil {
		query, err = loadIDXImages(testFile)
		if err != nil {
			return nil, fmt.Errorf("fashion-mnist: failed to load test images: %w", err)
		}
	}

	return &FashionMNISTDataset{
		Base:  base,
		Query: query,
	}, nil
}

// loadIDXImages loads images from IDX format (gzipped).
// Returns vectors normalized to [0,1] float32 range.
func loadIDXImages(path string) ([][]float32, error) {
	// Open gzipped file
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	gzReader, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	defer gzReader.Close()

	// Read IDX header
	// Magic number (4 bytes): 0x00000803 for images
	var magic uint32
	if err := binary.Read(gzReader, binary.BigEndian, &magic); err != nil {
		return nil, fmt.Errorf("read magic: %w", err)
	}
	if magic != 0x00000803 {
		return nil, fmt.Errorf("invalid magic number: 0x%08x (expected 0x00000803)", magic)
	}

	// Number of images (4 bytes)
	var numImages uint32
	if err := binary.Read(gzReader, binary.BigEndian, &numImages); err != nil {
		return nil, fmt.Errorf("read num_images: %w", err)
	}

	// Rows (4 bytes) - should be 28
	var rows uint32
	if err := binary.Read(gzReader, binary.BigEndian, &rows); err != nil {
		return nil, fmt.Errorf("read rows: %w", err)
	}
	if rows != 28 {
		return nil, fmt.Errorf("unexpected rows: %d (expected 28)", rows)
	}

	// Columns (4 bytes) - should be 28
	var cols uint32
	if err := binary.Read(gzReader, binary.BigEndian, &cols); err != nil {
		return nil, fmt.Errorf("read cols: %w", err)
	}
	if cols != 28 {
		return nil, fmt.Errorf("unexpected cols: %d (expected 28)", cols)
	}

	dims := int(rows * cols) // 784
	vectors := make([][]float32, numImages)

	// Read pixel data
	pixelBuf := make([]byte, dims)
	for i := uint32(0); i < numImages; i++ {
		if _, err := io.ReadFull(gzReader, pixelBuf); err != nil {
			return nil, fmt.Errorf("read image %d: %w", i, err)
		}

		// Convert uint8 [0-255] to float32 [0-1]
		vec := make([]float32, dims)
		for j := 0; j < dims; j++ {
			vec[j] = float32(pixelBuf[j]) / 255.0
		}
		vectors[i] = vec

		// Progress for large datasets
		if (i+1)%10000 == 0 {
			fmt.Printf("Loaded %d Fashion-MNIST images...\n", i+1)
		}
	}

	fmt.Printf("Loaded %d Fashion-MNIST images (%dD)\n", numImages, dims)
	return vectors, nil
}
