// Package core provides the fundamental interfaces for Warp-Core's modular architecture.
//
// This package defines the contracts that all Warp-Core components must implement,
// enabling swappable implementations and testability.
package core

import (
	"context"
)

// VectorStore is the main Warp-Core interface for vector storage and retrieval.
//
// Implementations must handle concurrent inserts and queries safely.
type VectorStore interface {
	// Insert adds one or more embeddings to the store.
	// Returns the assigned document IDs for each embedding.
	Insert(ctx context.Context, embeddings [][]float32) ([]int64, error)

	// Query finds the k nearest neighbors to the given query vector.
	Query(ctx context.Context, query []float32, k int) ([]Result, error)

	// Stats returns current store statistics.
	Stats() StoreStats

	// Close releases all resources associated with the store.
	Close() error
}

// YIndex manages 1D Y-channel indexing for coarse filtering.
//
// The Y-channel is the first principal component from PCA, enabling
// O(log N) search instead of O(N).
type YIndex interface {
	// Insert adds a Y-value with associated document ID.
	Insert(yValue float32, docID int) error

	// Search finds document IDs within radius of yQuery.
	// Returns candidates for refinement.
	Search(yQuery float32, radius float32) ([]int, error)

	// Batch flushes any pending inserts (for batch-optimized indexes).
	Batch() error

	// Size returns the number of indexed documents.
	Size() int

	// Stats returns index-specific statistics.
	Stats() YIndexStats
}

// PCAProjector handles dimensionality reduction via Principal Component Analysis.
//
// Implementations must support both streaming (Oja) and batch PCA.
type PCAProjector interface {
	// Update incorporates a new vector into the PCA model (streaming only).
	// For batch PCA, this should buffer the vector until Refit().
	Update(vector []float32) error

	// Transform projects a vector onto the principal components.
	// Returns [y, cb, cr] where y is the first PC, cb/cr are residuals.
	Transform(vector []float32) ([]float32, error)

	// Components returns the current principal component vectors.
	// Returns [mean, u1, u2, u3, ...] where u_i are eigenvectors.
	Components() [][]float32

	// Refit recomputes the PCA from buffered vectors (batch only).
	Refit() error

	// Stats returns PCA statistics (drift, update count, etc.)
	Stats() PCAStats
}

// Coder handles vector encoding and decoding.
type Coder interface {
	// Encode compresses a vector into quantized codes.
	Encode(vector []float32) ([]byte, error)

	// Decode reconstructs an approximate vector from codes.
	Decode(codes []byte) ([]float32, error)
}

// DistanceComputer computes distances for quantized codes.
type DistanceComputer interface {
	// AsymmetricDistance computes distance between query (unquantized) and codes.
	// This is faster than Decode + EuclideanDistance.
	AsymmetricDistance(query []float32, codes []byte) (float32, error)
}

// QuantizerOps combines learnable and compression operations.
type QuantizerOps interface {
	// Update incorporates a new vector into the codebooks (online learning).
	Update(vector []float32) error

	// CompressionRatio returns the compression factor (input_size / output_size).
	CompressionRatio() float64

	// Stats returns quantizer statistics (codebook size, distortion, etc.)
	Stats() QuantizerStats
}

// Learnable supports updating with new data.
type Learnable interface {
	// Update incorporates a new vector into the codebooks (online learning).
	Update(vector []float32) error
}

// Compressor provides compression metrics.
type Compressor interface {
	// CompressionRatio returns the compression factor (input_size / output_size).
	CompressionRatio() float64

	// Stats returns quantizer statistics (codebook size, distortion, etc.)
	Stats() QuantizerStats
}

// BaseQuantizer provides fundamental quantization operations.
type BaseQuantizer interface {
	Coder
	QuantizerOps
}

// DistanceQuantizer adds distance computation capabilities.
type DistanceQuantizer interface {
	BaseQuantizer
	DistanceComputer
}

// Quantizer compresses high-dimensional vectors into compact codes.
//
// Implementations include Product Quantization (PQ), Anisotropic Vector
// Quantization (AVQ), Scalar Quantization (SQ), and Residual Quantization (RQ).
type Quantizer interface {
	DistanceQuantizer
}

// Refiner performs final distance computations on candidate vectors.
//
// Implementations include CPU-based (PQ/AVQ), GPU-based (cuFFT decode),
// and hybrid strategies that switch based on batch size or energy mode.
type Refiner interface {
	// Refine computes exact distances for candidates and returns top-k results.
	Refine(query []float32, candidates []Candidate) ([]Result, error)

	// Mode returns the current refinement strategy (CPU/GPU/Hybrid).
	Mode() RefinementMode

	// Stats returns refinement statistics (GPU decodes, energy, etc.)
	Stats() RefinerStats
}

// StorageBackend handles persistence of vector data and metadata.
//
// Implementations include delta storage (LSM-style fMP4), memory-mapped files,
// and tiered storage (hot/cold separation).
type StorageBackend interface {
	// Write persists data at the given offset.
	// Returns the number of bytes written.
	Write(offset int64, data []byte) (int, error)

	// Read retrieves data from the given offset.
	Read(offset int64, length int) ([]byte, error)

	// Compact merges delta segments into base storage.
	Compact() error

	// Size returns the total storage size in bytes.
	Size() int64

	// Stats returns storage statistics (segments, compression ratio, etc.)
	Stats() StorageStats
}

// DistanceMetric computes vector distances.
//
// Implementations include Euclidean (L2), Cosine, and Dot Product,
// with SIMD-optimized variants (AVX2, AVX-512, NEON).
type DistanceMetric interface {
	// Distance computes the distance between two vectors.
	Distance(a, b []float32) float32

	// BatchDistance computes distances from query to all corpus vectors.
	// Returns a slice of distances (one per corpus vector).
	BatchDistance(query []float32, corpus [][]float32) []float32

	// Name returns the metric name ("euclidean", "cosine", "dot").
	Name() string

	// IsSIMD returns true if the implementation uses SIMD instructions.
	IsSIMD() bool
}

// CachePolicy manages memory caching for CbCr values or other data.
//
// Implementations include LRU (Least Recently Used) and ARC (Adaptive Replacement Cache).
type CachePolicy interface {
	// Get retrieves a value from the cache.
	// Returns (value, true) if present, (nil, false) if not.
	Get(key int) (any, bool)

	// Put adds or updates a value in the cache.
	Put(key int, value any)

	// Evict removes the least important items from the cache.
	// The exact eviction strategy depends on the policy.
	Evict(count int)

	// Size returns the current number of cached items.
	Size() int

	// Stats returns cache statistics (hit rate, evictions, etc.)
	Stats() CacheStats
}

// ContextTreeNavigator handles hierarchical context traversal.
//
// This interface is a placeholder for future modularization of the context tree.
type ContextTreeNavigator interface {
	// Traverse finds the best context path for the given vector.
	Traverse(vector []float32) ([]int, error)

	// Insert adds a vector to the context tree.
	Insert(vector []float32, docID int) error

	// Stats returns tree statistics (depth, nodes, etc.)
	Stats() TreeStats
}

// ----------------------------
// Result Types
// ----------------------------

// Result represents a single query result.
type Result struct {
	DocID    int     // Document ID
	Distance float32 // Distance to query
	Score    float32 // Similarity score (optional)
}

// Candidate represents a candidate vector for refinement.
type Candidate struct {
	DocID     int     // Document ID
	YDistance float32 // Distance in Y-channel space
	Offset    int64   // Storage offset for retrieval
}

// StoreStats contains overall Warp-Core statistics.
type StoreStats struct {
	TotalVectors     int64   // Total number of vectors
	TotalInserts     int64   // Total insert operations
	TotalQueries     int64   // Total query operations
	AvgInsertLatency float64 // Average insert latency (ms)
	AvgQueryLatency  float64 // Average query latency (ms)
	MemoryUsageBytes int64   // Total memory usage
	StorageSizeBytes int64   // Total storage size
	CompressionRatio float64 // Overall compression ratio
	YIndexBackend    string  // Y-index backend name
	YIndexMaxError   int     // Learned index positional error bound (if applicable)
	YIndexWindow     int     // Learned index base window size (if applicable)
	PCAMode          string  // PCA mode name
	QuantizerBackend string  // Quantizer backend name
	RefinerMode      string  // Refiner mode name
	StorageBackend   string  // Storage backend name
	DistanceMetric   string  // Distance metric name
	CachePolicy      string  // Cache policy name
	EnergyMode       string  // Current energy profile label
	Tau              float64 // Latest adaptive refinement threshold
}

// YIndexStats contains Y-index statistics.
type YIndexStats struct {
	TotalInserts     int64   // Total insert operations
	TotalSearches    int64   // Total search operations
	AvgInsertLatency float64 // Average insert latency (ms)
	AvgSearchLatency float64 // Average search latency (ms)
	IndexSize        int     // Number of indexed documents
	IndexType        string  // Index type (ivf, pgm, btree)
}

// PCAStats contains PCA statistics.
type PCAStats struct {
	TotalUpdates        int64   // Total update operations
	TotalTransforms     int64   // Total transform operations
	AvgUpdateLatency    float64 // Average update latency (ms)
	AvgTransformLatency float64 // Average transform latency (ms)
	DriftEvents         int64   // Number of drift events (refit triggers)
	Allocations         int64   // Total allocations (should be 0 with pooling)
	PCAMode             string  // PCA mode (streaming, batch)
	Algorithm           string  // Algorithm (oja, oja_fd, batch)
}

// QuantizerStats contains quantization statistics.
type QuantizerStats struct {
	TotalEncodes      int64   // Total encode operations
	TotalDecodes      int64   // Total decode operations
	AvgEncodeLatency  float64 // Average encode latency (ms)
	AvgDecodeLatency  float64 // Average decode latency (ms)
	CompressionRatio  float64 // Compression ratio
	QuantizerType     string  // Quantizer type (pq, avq, sq, rq)
	CodebookSize      int     // Total codebook size (bytes)
	AverageDistortion float64 // Average quantization distortion
}

// RefinerStats contains refinement statistics.
type RefinerStats struct {
	TotalRefinements      int64   // Total refinement operations
	AvgRefinementLatency  float64 // Average refinement latency (ms)
	TotalCandidates       int64   // Total candidates evaluated
	AvgCandidatesPerQuery int     // Average candidates per query
	GPUDecodes            int64   // Total GPU decodes (if applicable)
	EnergyConsumed        float64 // Total energy consumed (Joules)
	RefinerMode           string  // Refiner mode (cpu, gpu, hybrid)
}

// StorageStats contains storage backend statistics.
type StorageStats struct {
	TotalWrites          int64   // Total write operations
	TotalReads           int64   // Total read operations
	AvgWriteLatency      float64 // Average write latency (ms)
	AvgReadLatency       float64 // Average read latency (ms)
	TotalCompactions     int64   // Total compaction operations
	AvgCompactionLatency float64 // Average compaction latency (ms)
	StorageSize          int64   // Total storage size (bytes)
	CompressionRatio     float64 // Compression ratio
	StorageType          string  // Storage type (delta, mmap, tiered)
	SegmentCount         int     // Number of segments
	HotTierHitRate       float64 // Hot tier hit rate (tiered only)
}

// CacheStats contains cache statistics.
type CacheStats struct {
	TotalGets   int64   // Total get operations
	TotalPuts   int64   // Total put operations
	TotalHits   int64   // Total cache hits
	TotalMisses int64   // Total cache misses
	HitRate     float64 // Hit rate (hits / (hits + misses))
	Size        int     // Current cache size
	Evictions   int64   // Total evictions
	CachePolicy string  // Cache policy (lru, arc)
}

// TreeStats contains context tree statistics.
type TreeStats struct {
	TotalTraversals     int64   // Total traversal operations
	TotalInserts        int64   // Total insert operations
	AvgTraversalLatency float64 // Average traversal latency (ms)
	AvgInsertLatency    float64 // Average insert latency (ms)
	TreeDepth           int     // Tree depth
	TotalNodes          int     // Total number of nodes
}

// ----------------------------
// Enums
// ----------------------------

// RefinementMode specifies the refinement strategy.
type RefinementMode int

const (
	// RefinementCPU uses CPU-based distance computation (PQ/AVQ).
	RefinementCPU RefinementMode = iota

	// RefinementGPU uses GPU-based decoding + distance computation.
	RefinementGPU

	// RefinementHybrid adaptively switches between CPU and GPU.
	RefinementHybrid
)

func (r RefinementMode) String() string {
	switch r {
	case RefinementCPU:
		return "cpu"
	case RefinementGPU:
		return "gpu"
	case RefinementHybrid:
		return "hybrid"
	default:
		return "unknown"
	}
}
