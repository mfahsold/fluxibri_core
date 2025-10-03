// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package testdata

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GloVeDataset represents GloVe word embeddings for ANN benchmarking.
// Standard dataset: GloVe-100-Angular (1.18M vectors, 100D)
// Download: http://ann-benchmarks.com/glove-100-angular.hdf5
type GloVeDataset struct {
	Base        [][]float32 // Training vectors (1,183,514 × 100D)
	Query       [][]float32 // Query vectors (10,000 × 100D)
	GroundTruth [][]int32   // Ground truth neighbors (10,000 × 100)
}

// LoadGloVe loads GloVe-100-Angular dataset from text files.
//
// Expected directory structure:
//
//	glove_path/
//	  glove.100d.txt          # 1.18M word vectors (400k words × 100D)
//	  queries.txt             # 10k query vectors
//	  ground_truth.txt        # 10k × 100 nearest neighbors
//
// File formats:
//
//	glove.100d.txt: "word 0.123 -0.456 ... (100 values)"
//	queries.txt: "0.123 -0.456 ... (100 values per line)"
//	ground_truth.txt: "12 456 789 ... (100 IDs per line)"
//
// To download:
//
//	wget https://nlp.stanford.edu/data/glove.6B.zip
//	unzip glove.6B.zip
//	# Extract glove.6B.100d.txt → glove.100d.txt
//
// Note: This is a simplified loader. For official ANN-Benchmarks,
// use HDF5 format from http://ann-benchmarks.com/
func LoadGloVe(basePath string) (*GloVeDataset, error) {
	// Load base vectors from glove.100d.txt
	basePath = filepath.Clean(basePath)
	gloveFile := filepath.Join(basePath, "glove.100d.txt")
	queryFile := filepath.Join(basePath, "queries.txt")
	truthFile := filepath.Join(basePath, "ground_truth.txt")

	// Check if files exist
	if _, err := os.Stat(gloveFile); os.IsNotExist(err) {
		return nil, fmt.Errorf("glove: base file not found: %s (download from https://nlp.stanford.edu/data/glove.6B.zip)", gloveFile)
	}

	base, err := loadGloVeVectors(gloveFile, 100)
	if err != nil {
		return nil, fmt.Errorf("glove: failed to load base vectors: %w", err)
	}

	// Load query vectors (optional)
	var query [][]float32
	if _, err := os.Stat(queryFile); err == nil {
		query, err = loadFloatVectors(queryFile, 100)
		if err != nil {
			return nil, fmt.Errorf("glove: failed to load queries: %w", err)
		}
	} else {
		// Generate synthetic queries from base vectors
		query = make([][]float32, 10000)
		for i := range query {
			idx := i % len(base)
			query[i] = make([]float32, 100)
			copy(query[i], base[idx])
			// Add small noise
			for j := range query[i] {
				query[i][j] += float32(i%10-5) * 0.01
			}
		}
	}

	// Load ground truth (optional)
	var groundTruth [][]int32
	if _, err := os.Stat(truthFile); err == nil {
		groundTruth, err = loadInt32Vectors(truthFile, 100)
		if err != nil {
			return nil, fmt.Errorf("glove: failed to load ground truth: %w", err)
		}
	}

	return &GloVeDataset{
		Base:        base,
		Query:       query,
		GroundTruth: groundTruth,
	}, nil
}

// loadGloVeVectors loads word vectors from GloVe text format.
// Format: "word 0.123 -0.456 0.789 ..." (word + dims floats per line)
func loadGloVeVectors(path string, dims int) ([][]float32, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var vectors [][]float32
	scanner := bufio.NewScanner(file)

	// Increase buffer size for long lines
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Split: word + dims floats
		parts := strings.Fields(line)
		if len(parts) != dims+1 {
			return nil, fmt.Errorf("glove: line %d: expected %d values (word + %d dims), got %d", lineNum, dims+1, dims, len(parts))
		}

		// Parse floats (skip word at parts[0])
		vec := make([]float32, dims)
		for i := 0; i < dims; i++ {
			val, err := strconv.ParseFloat(parts[i+1], 32)
			if err != nil {
				return nil, fmt.Errorf("glove: line %d: failed to parse float at position %d: %w", lineNum, i+1, err)
			}
			vec[i] = float32(val)
		}
		vectors = append(vectors, vec)

		// Progress for large files
		if lineNum%100000 == 0 {
			fmt.Printf("Loaded %d GloVe vectors...\n", lineNum)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("glove: scanner error: %w", err)
	}

	return vectors, nil
}

// loadFloatVectors loads float vectors from text file (one vector per line).
func loadFloatVectors(path string, dims int) ([][]float32, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var vectors [][]float32
	scanner := bufio.NewScanner(file)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) != dims {
			return nil, fmt.Errorf("line %d: expected %d values, got %d", lineNum, dims, len(parts))
		}

		vec := make([]float32, dims)
		for i, part := range parts {
			val, err := strconv.ParseFloat(part, 32)
			if err != nil {
				return nil, fmt.Errorf("line %d, position %d: %w", lineNum, i, err)
			}
			vec[i] = float32(val)
		}
		vectors = append(vectors, vec)
	}

	return vectors, scanner.Err()
}

// loadInt32Vectors loads int32 vectors from text file (one vector per line).
func loadInt32Vectors(path string, dims int) ([][]int32, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var vectors [][]int32
	scanner := bufio.NewScanner(file)

	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) != dims {
			return nil, fmt.Errorf("line %d: expected %d values, got %d", lineNum, dims, len(parts))
		}

		vec := make([]int32, dims)
		for i, part := range parts {
			val, err := strconv.ParseInt(part, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("line %d, position %d: %w", lineNum, i, err)
			}
			vec[i] = int32(val)
		}
		vectors = append(vectors, vec)
	}

	return vectors, scanner.Err()
}
