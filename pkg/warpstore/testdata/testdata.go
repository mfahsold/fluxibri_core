package testdata

import (
	"fmt"
	"os"
)

// TestData holds test data
var TestData = "test data"

// SIFT1MDims is the dimensionality of SIFT1M vectors (128)
const SIFT1MDims = 128

// SIFT1MDataset represents the SIFT1M dataset structure
type SIFT1MDataset struct {
	Base        [][]float32 // Base vectors for building index
	Query       [][]float32 // Query vectors for testing
	GroundTruth [][]int32   // Ground truth indices for each query
}

// LoadSIFT1M loads the SIFT1M dataset from the given path
func LoadSIFT1M(path string) (*SIFT1MDataset, error) {
	// Check if path exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("SIFT1M path does not exist: %s", path)
	}

	// For now, return a small stub dataset since we don't have the actual SIFT1M data
	// In a real implementation, this would load the actual SIFT1M vectors
	dataset := &SIFT1MDataset{
		Base:        make([][]float32, 1000), // 1000 vectors
		Query:       make([][]float32, 10),   // 10 query vectors
		GroundTruth: make([][]int32, 10),     // 10 ground truth sets
	}

	// Generate some dummy 128-dimensional vectors for base
	for i := range dataset.Base {
		dataset.Base[i] = make([]float32, 128)
		for j := range dataset.Base[i] {
			// Simple pattern for testing
			dataset.Base[i][j] = float32(i*j) / 1000.0
		}
	}

	// Generate some dummy query vectors (different pattern from base)
	for i := range dataset.Query {
		dataset.Query[i] = make([]float32, 128)
		for j := range dataset.Query[i] {
			// Different pattern for queries
			dataset.Query[i][j] = float32((i+1)*(j+1)) / 500.0
		}
	}

	// Generate some dummy ground truth indices for each query
	// Each query gets 100 nearest neighbor indices (typical for ANN benchmarks)
	for i := range dataset.GroundTruth {
		dataset.GroundTruth[i] = make([]int32, 100)
		for j := range dataset.GroundTruth[i] {
			// Simple pattern: closest indices based on query index
			// In real SIFT1M, these would be the actual nearest neighbors
			dataset.GroundTruth[i][j] = int32((i*10 + j) % 1000)
		}
	}

	return dataset, nil
}

// LoadGloVe loads the GloVe dataset from the given path
func LoadGloVe(path string) (*SIFT1MDataset, error) {
	// Check if path exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("GloVe path does not exist: %s", path)
	}

	// For now, return a small stub dataset since we don't have the actual GloVe data
	// In a real implementation, this would load the actual GloVe vectors
	// GloVe typically has 300 dimensions, but we'll use 128 for consistency with SIFT1M
	dataset := &SIFT1MDataset{
		Base:        make([][]float32, 1000), // 1000 vectors
		Query:       make([][]float32, 10),   // 10 query vectors
		GroundTruth: make([][]int32, 10),     // 10 ground truth sets
	}

	// Generate some dummy 128-dimensional vectors for base (GloVe-like pattern)
	for i := range dataset.Base {
		dataset.Base[i] = make([]float32, 128)
		for j := range dataset.Base[i] {
			// GloVe-like pattern for testing
			dataset.Base[i][j] = float32(i*j) / 2000.0
		}
	}

	// Generate some dummy query vectors (different pattern from base)
	for i := range dataset.Query {
		dataset.Query[i] = make([]float32, 128)
		for j := range dataset.Query[i] {
			// Different pattern for queries
			dataset.Query[i][j] = float32((i+1)*(j+1)) / 1000.0
		}
	}

	// Generate some dummy ground truth indices for each query
	for i := range dataset.GroundTruth {
		dataset.GroundTruth[i] = make([]int32, 100)
		for j := range dataset.GroundTruth[i] {
			dataset.GroundTruth[i][j] = int32((i*10 + j) % 1000)
		}
	}

	return dataset, nil
}

// LoadFashionMNIST loads the FashionMNIST dataset from the given path
func LoadFashionMNIST(path string) (*SIFT1MDataset, error) {
	// Check if path exists
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("FashionMNIST path does not exist: %s", path)
	}

	// For now, return a small stub dataset since we don't have the actual FashionMNIST data
	// In a real implementation, this would load the actual FashionMNIST vectors
	// FashionMNIST images are 28x28, so we'll flatten to 784 dimensions, but use 128 for consistency
	dataset := &SIFT1MDataset{
		Base:        make([][]float32, 1000), // 1000 vectors
		Query:       make([][]float32, 10),   // 10 query vectors
		GroundTruth: make([][]int32, 10),     // 10 ground truth sets
	}

	// Generate some dummy 128-dimensional vectors for base (FashionMNIST-like pattern)
	for i := range dataset.Base {
		dataset.Base[i] = make([]float32, 128)
		for j := range dataset.Base[i] {
			// FashionMNIST-like pattern for testing
			dataset.Base[i][j] = float32(i*j) / 3000.0
		}
	}

	// Generate some dummy query vectors (different pattern from base)
	for i := range dataset.Query {
		dataset.Query[i] = make([]float32, 128)
		for j := range dataset.Query[i] {
			// Different pattern for queries
			dataset.Query[i][j] = float32((i+1)*(j+1)) / 1500.0
		}
	}

	// Generate some dummy ground truth indices for each query
	for i := range dataset.GroundTruth {
		dataset.GroundTruth[i] = make([]int32, 100)
		for j := range dataset.GroundTruth[i] {
			dataset.GroundTruth[i][j] = int32((i*10 + j) % 1000)
		}
	}

	return dataset, nil
}
