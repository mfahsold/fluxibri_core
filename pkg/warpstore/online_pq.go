// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package warpstore implements Online Product Quantization for incremental
// codebook updates without expensive full retraining.
//
// Based on Xu et al. (CVPR 2017) and online OPQ variants, this enables
// dynamic codebook adaptation as new vectors arrive, with budget-constrained
// updates to avoid full retrain costs.
//
// Research foundation:
//   - Online Product Quantization (Xu et al., CVPR 2017)
//     https://arxiv.org/abs/1711.10775
//   - Online Optimized Product Quantization (ACM MM 2021)
//     https://dl.acm.org/doi/10.1145/3474085.3475654
//   - SVD-Updating for dynamic rotation matrices (Brand, 2006)
//     https://www.merl.com/publications/docs/TR2006-059.pdf
package warpstore

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
	"gonum.org/v1/gonum/mat"
)

// OnlinePQ maintains product quantization codebooks with incremental updates.
// PQ decomposes D-dimensional vectors into M subvectors of D/M dims,
// quantizing each with a separate codebook of K centroids.
type OnlinePQ struct {
	mu sync.RWMutex

	// Core parameters
	dims      int           // Vector dimensionality D
	m         int           // Number of subquantizers
	k         int           // Codebook size per subquantizer (typically 256)
	subDims   int           // Dimensions per subquantizer: D/M
	codebooks [][][]float32 // M × K × (D/M) codebooks

	// OPQ rotation matrix (optional, for optimized PQ)
	rotation    [][]float32 // D × D rotation matrix
	useRotation bool
	// rotationBuffer stores recent raw vectors so rotation refreshes can operate on
	// representative data without reaching back into the caller's memory.
	rotationBuffer      [][]float32
	rotationBufferLimit int

	// Online update state
	updateBudget    int                // Max codebook updates per insert
	learningRate    float32            // Learning rate for centroid updates
	assignmentCache map[uint64][]uint8 // Cache recent assignments

	// Statistics
	updatesTotal    int64
	codebookUpdates int64
	rotationUpdates int64
	lastUpdateTime  time.Time
}

const (
	defaultRotationBufferLimit = 4096
)

// PQSnapshot captures the state of an OnlinePQ codebook for persistence.
type PQSnapshot struct {
	Dims        int
	M           int
	K           int
	SubDims     int
	UseRotation bool
	Codebooks   [][][]float32
	Rotation    [][]float32
}

// NewOnlinePQ creates an online product quantizer.
// Typical values: m=8, k=256, updateBudget=1 (only update nearest centroid)
func NewOnlinePQ(dims, m, k int, useRotation bool) (*OnlinePQ, error) {
	if dims%m != 0 {
		return nil, fmt.Errorf("dims=%d must be divisible by m=%d", dims, m)
	}

	opq := &OnlinePQ{
		dims:            dims,
		m:               m,
		k:               k,
		subDims:         dims / m,
		codebooks:       make([][][]float32, m),
		useRotation:     useRotation,
		updateBudget:    1, // Conservative: only update closest centroid
		learningRate:    0.01,
		assignmentCache: make(map[uint64][]uint8),
	}
	if useRotation {
		opq.rotationBufferLimit = defaultRotationBufferLimit
	}

	// Initialize codebooks with random centroids
	opq.initializeCodebooks()

	// Initialize rotation matrix (identity if not using OPQ)
	if useRotation {
		opq.initializeRotation()
	}

	return opq, nil
}

// initializeCodebooks creates random initial centroids
func (opq *OnlinePQ) initializeCodebooks() {
	for i := 0; i < opq.m; i++ {
		opq.codebooks[i] = make([][]float32, opq.k)
		for j := 0; j < opq.k; j++ {
			opq.codebooks[i][j] = make([]float32, opq.subDims)
			for d := 0; d < opq.subDims; d++ {
				opq.codebooks[i][j][d] = float32(rand.NormFloat64() * 0.1)
			}
		}
	}
}

// initializeRotation creates identity rotation matrix
func (opq *OnlinePQ) initializeRotation() {
	opq.rotation = make([][]float32, opq.dims)
	for i := 0; i < opq.dims; i++ {
		opq.rotation[i] = make([]float32, opq.dims)
		opq.rotation[i][i] = 1.0 // Identity
	}
}

// Encode quantizes a vector into M subquantizer codes.
// Returns: codes (M bytes), one per subquantizer.
// Complexity: O(M·K·(D/M)) = O(D·K)
func (opq *OnlinePQ) Encode(x []float32) ([]uint8, error) {
	if len(x) != opq.dims {
		return nil, fmt.Errorf("dimension mismatch: got %d, expected %d", len(x), opq.dims)
	}

	opq.mu.RLock()
	defer opq.mu.RUnlock()

	start := time.Now()
	defer func() {
		metrics.WarpPQEncodeDuration.Observe(time.Since(start).Seconds())
	}()

	if opq.useRotation {
		opq.trackRotationSample(x)
	}

	// Apply rotation if OPQ
	vec := x
	if opq.useRotation {
		vec = opq.applyRotation(x)
	}

	// Quantize each subvector
	codes := make([]uint8, opq.m)
	for i := 0; i < opq.m; i++ {
		subvec := vec[i*opq.subDims : (i+1)*opq.subDims]
		codes[i] = opq.nearestCentroid(i, subvec)
	}

	return codes, nil
}

// nearestCentroid finds closest centroid in subquantizer i
func (opq *OnlinePQ) nearestCentroid(subqIdx int, subvec []float32) uint8 {
	minDist := float32(math.MaxFloat32)
	nearest := uint8(0)

	for j := 0; j < opq.k; j++ {
		dist := l2DistanceSquared(subvec, opq.codebooks[subqIdx][j])
		if dist < minDist {
			minDist = dist
			nearest = uint8(j)
		}
	}

	return nearest
}

// Update performs online codebook update with the given vector.
// Uses gradient descent: centroid ← centroid + η·(x - centroid)
// Budget-constrained: only updates nearest centroids to save computation.
func (opq *OnlinePQ) Update(x []float32) error {
	if len(x) != opq.dims {
		return fmt.Errorf("dimension mismatch: got %d, expected %d", len(x), opq.dims)
	}

	opq.mu.Lock()
	defer opq.mu.Unlock()

	start := time.Now()
	defer func() {
		metrics.WarpPQUpdateDuration.Observe(time.Since(start).Seconds())
		metrics.WarpPQUpdatesTotal.Inc()
		opq.updatesTotal++
	}()

	// Apply rotation if OPQ
	vec := x
	if opq.useRotation {
		vec = opq.applyRotation(x)
	}

	// Update codebooks (budget-constrained)
	for i := 0; i < opq.m; i++ {
		subvec := vec[i*opq.subDims : (i+1)*opq.subDims]
		nearest := opq.nearestCentroid(i, subvec)

		// Online update: centroid ← centroid + η·(x - centroid)
		for d := 0; d < opq.subDims; d++ {
			delta := subvec[d] - opq.codebooks[i][nearest][d]
			opq.codebooks[i][nearest][d] += opq.learningRate * delta
		}

		opq.codebookUpdates++
	}

	// Periodically update rotation (expensive, low frequency)
	if opq.useRotation && opq.updatesTotal%1000 == 0 {
		opq.updateRotationSVD()
	}

	opq.lastUpdateTime = time.Now()

	return nil
}

// applyRotation multiplies vector by rotation matrix
func (opq *OnlinePQ) applyRotation(x []float32) []float32 {
	rotated := make([]float32, opq.dims)
	for i := 0; i < opq.dims; i++ {
		for j := 0; j < opq.dims; j++ {
			rotated[i] += opq.rotation[i][j] * x[j]
		}
	}
	return rotated
}

func (opq *OnlinePQ) trackRotationSample(vec []float32) {
	if opq.rotationBufferLimit == 0 {
		return
	}
	sample := append([]float32(nil), vec...)
	if len(opq.rotationBuffer) < opq.rotationBufferLimit {
		opq.rotationBuffer = append(opq.rotationBuffer, sample)
		return
	}
	copy(opq.rotationBuffer[0:], opq.rotationBuffer[1:])
	opq.rotationBuffer[len(opq.rotationBuffer)-1] = sample
}

// updateRotationSVD updates rotation matrix using SVD-updating.
// For production: use incremental SVD (Brand 2006) to avoid full recomputation.
// Here: simplified low-rank update via recent vectors.
func (opq *OnlinePQ) updateRotationSVD() {
	if len(opq.rotationBuffer) == 0 || !opq.useRotation {
		return
	}
	rotation, err := computeSVDRotation(opq.rotationBuffer)
	if err != nil {
		return
	}
	_ = opq.setRotationLocked(rotation)
}

// Decode reconstructs approximate vector from codes.
// Returns: reconstructed D-dimensional vector.
func (opq *OnlinePQ) Decode(codes []uint8) ([]float32, error) {
	if len(codes) != opq.m {
		return nil, fmt.Errorf("code length mismatch: got %d, expected %d", len(codes), opq.m)
	}

	opq.mu.RLock()
	defer opq.mu.RUnlock()

	// Concatenate centroids
	reconstructed := make([]float32, opq.dims)
	for i := 0; i < opq.m; i++ {
		centroid := opq.codebooks[i][codes[i]]
		copy(reconstructed[i*opq.subDims:(i+1)*opq.subDims], centroid)
	}

	// Inverse rotation if OPQ
	if opq.useRotation {
		reconstructed = opq.applyInverseRotation(reconstructed)
	}

	return reconstructed, nil
}

// applyInverseRotation multiplies by Rᵀ (rotation is orthogonal)
func (opq *OnlinePQ) applyInverseRotation(x []float32) []float32 {
	invRotated := make([]float32, opq.dims)
	for i := 0; i < opq.dims; i++ {
		for j := 0; j < opq.dims; j++ {
			invRotated[i] += opq.rotation[j][i] * x[j] // Transpose
		}
	}
	return invRotated
}

// AsymmetricDistance computes asymmetric distance (ADC) between query and codes.
// This is the key operation for fast k-NN without full decoding.
// Complexity: O(M·K) precompute + O(M) lookup = O(M·K) total
func (opq *OnlinePQ) AsymmetricDistance(query []float32, codes []uint8) (float32, error) {
	if len(query) != opq.dims || len(codes) != opq.m {
		return 0, fmt.Errorf("dimension mismatch")
	}

	opq.mu.RLock()
	defer opq.mu.RUnlock()

	start := time.Now()
	defer func() {
		metrics.WarpPQADCDuration.Observe(time.Since(start).Seconds())
	}()

	// Apply rotation to query if OPQ
	vec := query
	if opq.useRotation {
		vec = opq.applyRotation(query)
	}

	// Compute distance sum over subquantizers
	var distSum float32
	for i := 0; i < opq.m; i++ {
		subvec := vec[i*opq.subDims : (i+1)*opq.subDims]
		centroid := opq.codebooks[i][codes[i]]
		distSum += l2DistanceSquared(subvec, centroid)
	}

	return float32(math.Sqrt(float64(distSum))), nil
}

// Snapshot returns a deep copy of the PQ codebooks for persistence.
func (opq *OnlinePQ) Snapshot() PQSnapshot {
	opq.mu.RLock()
	defer opq.mu.RUnlock()

	snap := PQSnapshot{
		Dims:        opq.dims,
		M:           opq.m,
		K:           opq.k,
		SubDims:     opq.subDims,
		UseRotation: opq.useRotation,
	}

	snap.Codebooks = make([][][]float32, opq.m)
	for i := 0; i < opq.m; i++ {
		if len(opq.codebooks[i]) == 0 {
			continue
		}
		snap.Codebooks[i] = make([][]float32, opq.k)
		for j := 0; j < opq.k; j++ {
			if len(opq.codebooks[i][j]) == 0 {
				continue
			}
			snap.Codebooks[i][j] = append([]float32(nil), opq.codebooks[i][j]...)
		}
	}

	if opq.useRotation {
		snap.Rotation = make([][]float32, len(opq.rotation))
		for i := range opq.rotation {
			if len(opq.rotation[i]) == 0 {
				continue
			}
			snap.Rotation[i] = append([]float32(nil), opq.rotation[i]...)
		}
	}

	return snap
}

// SetRotation installs a caller-supplied rotation matrix. The matrix must be
// D×D; orthonormality is left to the caller.
func (opq *OnlinePQ) SetRotation(rotation [][]float32) error {
	if !opq.useRotation {
		return fmt.Errorf("warpstore: OPQ rotation disabled")
	}
	if err := validateRotation(rotation, opq.dims); err != nil {
		return err
	}
	opq.mu.Lock()
	defer opq.mu.Unlock()
	return opq.setRotationLocked(rotation)
}

func (opq *OnlinePQ) setRotationLocked(rotation [][]float32) error {
	if err := validateRotation(rotation, opq.dims); err != nil {
		return err
	}
	copyRotation := make([][]float32, len(rotation))
	for i := range rotation {
		copyRotation[i] = append([]float32(nil), rotation[i]...)
	}
	opq.rotation = copyRotation
	opq.rotationUpdates++
	metrics.WarpPQRotationUpdatesTotal.Inc()
	return nil
}

func validateRotation(rotation [][]float32, dims int) error {
	if len(rotation) != dims {
		return fmt.Errorf("warpstore: rotation rows %d != dims %d", len(rotation), dims)
	}
	for i := range rotation {
		if len(rotation[i]) != dims {
			return fmt.Errorf("warpstore: rotation row %d length %d != dims %d", i, len(rotation[i]), dims)
		}
	}
	return nil
}

// TrainOPQRotation derives an OPQ rotation via SVD on the sample covariance
// matrix, producing an orthonormal transform that redistributes variance across
// sub-quantisers without requiring external LAPACK bindings.
func TrainOPQRotation(vectors [][]float32, maxSamples int) ([][]float32, error) {
	if len(vectors) == 0 {
		return nil, fmt.Errorf("warpstore: cannot train rotation without vectors")
	}
	if maxSamples <= 0 || maxSamples > len(vectors) {
		maxSamples = len(vectors)
	}
	samples := sampleVectors(vectors, maxSamples)
	return computeSVDRotation(samples)
}

func sampleVectors(vectors [][]float32, limit int) [][]float32 {
	if len(vectors) <= limit {
		return vectors
	}
	stride := len(vectors) / limit
	if stride < 1 {
		stride = 1
	}
	sampled := make([][]float32, 0, limit)
	for i := 0; i < len(vectors) && len(sampled) < limit; i += stride {
		sampled = append(sampled, vectors[i])
	}
	return sampled
}

func computeSVDRotation(vectors [][]float32) ([][]float32, error) {
	if len(vectors) == 0 {
		return nil, fmt.Errorf("warpstore: empty vectors set")
	}
	dims := len(vectors[0])
	if dims == 0 {
		return nil, fmt.Errorf("warpstore: zero-dimensional vectors")
	}
	rows := len(vectors)
	data := make([]float64, rows*dims)
	means := make([]float64, dims)
	for i := 0; i < rows; i++ {
		if len(vectors[i]) != dims {
			return nil, fmt.Errorf("warpstore: inconsistent vector dimensionality")
		}
		offset := i * dims
		for j := 0; j < dims; j++ {
			val := float64(vectors[i][j])
			data[offset+j] = val
			means[j] += val
		}
	}
	invRows := 1.0 / float64(rows)
	for j := range means {
		means[j] *= invRows
	}
	for i := 0; i < rows; i++ {
		offset := i * dims
		for j := 0; j < dims; j++ {
			data[offset+j] -= means[j]
		}
	}
	X := mat.NewDense(rows, dims, data)
	var cov mat.Dense
	cov.Mul(X.T(), X)
	cov.Scale(invRows, &cov)
	var svd mat.SVD
	if ok := svd.Factorize(&cov, mat.SVDFull); !ok {
		return nil, fmt.Errorf("warpstore: svd factorization failed")
	}
	var u mat.Dense
	svd.UTo(&u)
	var v mat.Dense
	svd.VTo(&v)
	var rotation mat.Dense
	rotation.Mul(&u, v.T())
	rot := make([][]float32, dims)
	for i := 0; i < dims; i++ {
		row := make([]float32, dims)
		for j := 0; j < dims; j++ {
			row[j] = float32(rotation.At(i, j))
		}
		rot[i] = row
	}
	return rot, nil
}

// Stats returns online PQ statistics
func (opq *OnlinePQ) Stats() OnlinePQStats {
	opq.mu.RLock()
	defer opq.mu.RUnlock()

	return OnlinePQStats{
		Dims:            opq.dims,
		M:               opq.m,
		K:               opq.k,
		UseRotation:     opq.useRotation,
		UpdatesTotal:    opq.updatesTotal,
		CodebookUpdates: opq.codebookUpdates,
		RotationUpdates: opq.rotationUpdates,
		LastUpdateTime:  opq.lastUpdateTime,
	}
}

// OnlinePQStats holds monitoring data
type OnlinePQStats struct {
	Dims            int
	M               int
	K               int
	UseRotation     bool
	UpdatesTotal    int64
	CodebookUpdates int64
	RotationUpdates int64
	LastUpdateTime  time.Time
	CacheEnabled    bool
	CacheCapacity   int
	CacheSize       int
	CacheHitRate    float64
	CacheHits       int64
	CacheMisses     int64
	CacheEvictions  int64
}

// EstimateCompressionRatio returns the PQ compression ratio (original/compressed).
// Correct formula accounts for codebook overhead:
//
//	Original: N × D × 4 bytes (float32)
//	Compressed: N × M bytes (PQ codes) + M × K × subDims × 4 bytes (codebooks)
//
// For large N, codebook overhead amortizes:
//
//	Ratio ≈ (N × D × 4) / (N × M) = D × 4 / M = (D/M) × 4
//
// Example: D=128, M=8 → Ratio = 16 × 4 = 64×
//
// Real-world systems (with metadata):
//   - Weaviate: ~24× (128D → 8 bytes PQ + metadata)
//   - Pinecone: ~33× (768D → 32 bytes PQ + overhead)
//
// This returns asymptotic ratio for large N (N >> codebook size).
func (opq *OnlinePQ) EstimateCompressionRatio() float32 {
	// Asymptotic compression: (D × 4 bytes) / (M × 1 byte)
	return float32(opq.dims*4) / float32(opq.m)
}

// EstimateCompressionRatioWithCodebook returns exact compression including codebook.
// Use this for small corpora where codebook overhead matters.
//
// Formula:
//
//	Original: N × D × 4 bytes
//	Compressed: N × M bytes + M × K × subDims × 4 bytes
//	Ratio = (N × D × 4) / (N × M + M × K × subDims × 4)
//
// Example: N=10k, D=128, M=8, K=256
//
//	Original: 10k × 128 × 4 = 5.12 MB
//	Compressed: 10k × 8 + 8 × 256 × 16 × 4 = 80 KB + 128 KB = 208 KB
//	Ratio = 5.12 MB / 208 KB = 25.2×
func (opq *OnlinePQ) EstimateCompressionRatioWithCodebook(corpusSize int) float32 {
	if corpusSize <= 0 {
		corpusSize = 1000000 // Default to 1M for estimate
	}

	originalBytes := float32(corpusSize * opq.dims * 4)
	compressedBytes := float32(corpusSize*opq.m + opq.m*opq.k*opq.subDims*4)

	if compressedBytes == 0 {
		return 0
	}

	return originalBytes / compressedBytes
}

// Helper functions

// l2DistanceSquared computes squared Euclidean distance using SIMD.
// Delegates to pkg/warpstore/distance/simd for automatic vectorization.
func l2DistanceSquared(a, b []float32) float32 {
	return simd.EuclideanDistance(a, b)
}
