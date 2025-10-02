// Package simd provides SIMD-optimized distance computation with runtime CPU feature detection.
//
// This package automatically selects the best available implementation:
// - AVX-512 (Intel Skylake-X+, AMD Zen4+): 16-wide float32 operations
// - AVX2 (Intel Haswell+, AMD Excavator+): 8-wide float32 operations
// - NEON (ARM v8+): 4-wide float32 operations
// - Generic (fallback): Scalar operations
//
// Usage:
//
//	import "github.com/fluxibri/fluxibri_core/pkg/warpstore/distance/simd"
//
//	dist := simd.EuclideanDistance(a, b)
//	dists := simd.BatchEuclideanDistance(query, corpus)
package simd

import (
	"fmt"
	"math"

	"golang.org/x/sys/cpu"
)

// distanceFunc is the function signature for distance computation.
type distanceFunc func(a, b []float32) float32

// batchDistanceFunc is the function signature for batch distance computation.
type batchDistanceFunc func(query []float32, corpus [][]float32) []float32

var (
	// euclideanDistance is the active implementation (set during init()).
	euclideanDistance distanceFunc

	// batchEuclideanDistance is the active batch implementation.
	batchEuclideanDistance batchDistanceFunc

	// detectedBackend stores the detected SIMD backend name.
	detectedBackend string
)

func init() {
	// Runtime CPU feature detection
	switch {
	case cpu.X86.HasAVX512F:
		euclideanDistance = euclideanAVX512
		batchEuclideanDistance = batchEuclideanAVX512
		detectedBackend = "avx512"
	case cpu.X86.HasAVX2:
		euclideanDistance = euclideanAVX2
		batchEuclideanDistance = batchEuclideanAVX2
		detectedBackend = "avx2"
	case cpu.ARM64.HasASIMD: // ARM NEON (Advanced SIMD)
		euclideanDistance = euclideanNEON
		batchEuclideanDistance = batchEuclideanNEON
		detectedBackend = "neon"
	default:
		euclideanDistance = euclideanGeneric
		batchEuclideanDistance = batchEuclideanGeneric
		detectedBackend = "generic"
	}
}

// EuclideanDistance computes L2 distance using the best available SIMD instructions.
//
// Returns the squared Euclidean distance (avoiding sqrt for performance).
// For actual L2 distance, take math.Sqrt() of the result.
func EuclideanDistance(a, b []float32) float32 {
	if len(a) != len(b) {
		panic(fmt.Sprintf("distance: vectors must have same length (got %d and %d)", len(a), len(b)))
	}
	return euclideanDistance(a, b)
}

// EuclideanDistanceWithSqrt computes L2 distance with sqrt applied.
func EuclideanDistanceWithSqrt(a, b []float32) float32 {
	return float32(math.Sqrt(float64(EuclideanDistance(a, b))))
}

// BatchEuclideanDistance computes distances from query to all corpus vectors.
//
// Returns a slice of squared distances (one per corpus vector).
// This is faster than calling EuclideanDistance in a loop due to better cache locality.
func BatchEuclideanDistance(query []float32, corpus [][]float32) []float32 {
	if len(corpus) == 0 {
		return []float32{}
	}
	if len(query) != len(corpus[0]) {
		panic(fmt.Sprintf("distance: query dimension %d != corpus dimension %d", len(query), len(corpus[0])))
	}
	return batchEuclideanDistance(query, corpus)
}

// DetectedBackend returns the name of the detected SIMD backend.
//
// Possible values: "avx512", "avx2", "neon", "generic"
func DetectedBackend() string {
	return detectedBackend
}

// IsSIMD returns true if a SIMD backend is active (not generic).
func IsSIMD() bool {
	return detectedBackend != "generic"
}

// euclideanGeneric is a fallback implementation (no SIMD).
func euclideanGeneric(a, b []float32) float32 {
	var sum float32
	for i := range a {
		diff := a[i] - b[i]
		sum += diff * diff
	}
	return sum
}

// batchEuclideanGeneric is a fallback batch implementation.
func batchEuclideanGeneric(query []float32, corpus [][]float32) []float32 {
	distances := make([]float32, len(corpus))
	for i, vec := range corpus {
		distances[i] = euclideanGeneric(query, vec)
	}
	return distances
}

// CosineDistance computes cosine distance: 1 - cosine_similarity.
//
// Returns a value in [0, 2] where 0 means identical direction, 2 means opposite.
// This is equivalent to: 1 - (a·b / (||a|| ||b||))
func CosineDistance(a, b []float32) float32 {
	if len(a) != len(b) {
		panic(fmt.Sprintf("distance: vectors must have same length (got %d and %d)", len(a), len(b)))
	}

	var dotProduct, normA, normB float32
	for i := range a {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 2.0 // Maximum distance for zero vectors
	}

	similarity := dotProduct / float32(math.Sqrt(float64(normA*normB)))
	return 1.0 - similarity
}

// DotProduct computes the dot product of two vectors.
//
// This can be used for inner product search (higher is better).
func DotProduct(a, b []float32) float32 {
	if len(a) != len(b) {
		panic(fmt.Sprintf("distance: vectors must have same length (got %d and %d)", len(a), len(b)))
	}

	var sum float32
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}
