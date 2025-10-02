// Copyright 2025 Fluxibri Contributors
// SPDX-License-Identifier: Apache-2.0

// Package testdata provides utilities for loading ANN benchmark datasets.
// Implements loaders for SIFT1M, GloVe, and other standard corpora with
// ground truth k-NN for Recall@K measurement.
package testdata

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SIFT1M dataset structure (http://corpus-texmex.irisa.fr/)
// - Base: 1M vectors, 128D float32
// - Query: 10k vectors, 128D float32
// - Ground Truth: 10k × 100 int32 (nearest neighbor IDs)
const (
	SIFT1MBaseURL      = "ftp://ftp.irisa.fr/local/texmex/corpus/sift.tar.gz"
	SIFT1MDims         = 128
	SIFT1MBaseCount    = 1000000
	SIFT1MQueryCount   = 10000
	SIFT1MGroundTruthK = 100
)

// SIFT1MDataset contains SIFT1M corpus and ground truth.
type SIFT1MDataset struct {
	Base        [][]float32 // 1M base vectors (1000000 × 128)
	Query       [][]float32 // 10k query vectors (10000 × 128)
	GroundTruth [][]int32   // 10k × 100 ground truth nearest neighbor IDs
}

// LoadSIFT1M loads the SIFT1M dataset from disk.
// Expected directory structure:
//
//	dataDir/
//	  sift_base.fvecs    (1M × 128D base vectors)
//	  sift_query.fvecs   (10k × 128D query vectors)
//	  sift_groundtruth.ivecs (10k × 100 ground truth)
//
// Download from: http://corpus-texmex.irisa.fr/
func LoadSIFT1M(dataDir string) (*SIFT1MDataset, error) {
	ds := &SIFT1MDataset{}

	// Load base vectors
	baseVecs, err := loadFVecs(filepath.Join(dataDir, "sift_base.fvecs"))
	if err != nil {
		return nil, fmt.Errorf("load base: %w", err)
	}
	ds.Base = baseVecs

	// Load query vectors
	queryVecs, err := loadFVecs(filepath.Join(dataDir, "sift_query.fvecs"))
	if err != nil {
		return nil, fmt.Errorf("load query: %w", err)
	}
	ds.Query = queryVecs

	// Load ground truth
	gt, err := loadIVecs(filepath.Join(dataDir, "sift_groundtruth.ivecs"))
	if err != nil {
		return nil, fmt.Errorf("load ground truth: %w", err)
	}
	ds.GroundTruth = gt

	// Validate dimensions
	if len(ds.Base) == 0 || len(ds.Base[0]) != SIFT1MDims {
		return nil, fmt.Errorf("invalid base dimensions: got %d vectors with %d dims, expected %d dims",
			len(ds.Base), len(ds.Base[0]), SIFT1MDims)
	}
	if len(ds.Query) != SIFT1MQueryCount || len(ds.Query[0]) != SIFT1MDims {
		return nil, fmt.Errorf("invalid query dimensions: got %d vectors with %d dims, expected %d × %d",
			len(ds.Query), len(ds.Query[0]), SIFT1MQueryCount, SIFT1MDims)
	}
	if len(ds.GroundTruth) != SIFT1MQueryCount || len(ds.GroundTruth[0]) != SIFT1MGroundTruthK {
		return nil, fmt.Errorf("invalid ground truth: got %d queries with k=%d, expected %d × %d",
			len(ds.GroundTruth), len(ds.GroundTruth[0]), SIFT1MQueryCount, SIFT1MGroundTruthK)
	}

	return ds, nil
}

// loadFVecs loads float32 vectors from .fvecs format.
// Format: [dim:int32][vec:dim×float32] repeated for each vector
func loadFVecs(path string) ([][]float32, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var vecs [][]float32
	for {
		// Read dimension
		var dim int32
		if err := binary.Read(f, binary.LittleEndian, &dim); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("read dim: %w", err)
		}

		// Read vector
		vec := make([]float32, dim)
		if err := binary.Read(f, binary.LittleEndian, vec); err != nil {
			return nil, fmt.Errorf("read vec: %w", err)
		}

		vecs = append(vecs, vec)
	}

	return vecs, nil
}

// loadIVecs loads int32 vectors from .ivecs format.
// Format: [dim:int32][vec:dim×int32] repeated for each vector
func loadIVecs(path string) ([][]int32, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var vecs [][]int32
	for {
		// Read dimension
		var dim int32
		if err := binary.Read(f, binary.LittleEndian, &dim); err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("read dim: %w", err)
		}

		// Read vector
		vec := make([]int32, dim)
		if err := binary.Read(f, binary.LittleEndian, vec); err != nil {
			return nil, fmt.Errorf("read vec: %w", err)
		}

		vecs = append(vecs, vec)
	}

	return vecs, nil
}

// DownloadInstructions returns instructions for downloading SIFT1M.
func DownloadInstructions() string {
	return `
SIFT1M Dataset Download Instructions:

1. Download from: http://corpus-texmex.irisa.fr/
   Direct link: ftp://ftp.irisa.fr/local/texmex/corpus/sift.tar.gz

2. Extract archive:
   $ tar -xzvf sift.tar.gz

3. Expected files:
   - sift/sift_base.fvecs       (1M × 128D base vectors, ~512 MB)
   - sift/sift_query.fvecs      (10k × 128D query vectors, ~5 MB)
   - sift/sift_groundtruth.ivecs (10k × 100 ground truth, ~4 MB)

4. Usage:
   dataset, err := testdata.LoadSIFT1M("./sift")

Alternative: Use script to auto-download:
   $ bash scripts/download_sift1m.sh
`
}
