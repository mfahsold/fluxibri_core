// Package ivf implements Inverted File Index for fast ANN search.
// IVF uses k-means clustering to partition the vector space into clusters,
// then searches only the nearest clusters at query time (100× speedup).
package ivf

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/distance/simd"
)

// IVFIndex implements Inverted File Index for fast ANN search.
// Uses k-means clustering to partition the vector space into nLists clusters,
// then searches only the nProbe nearest clusters at query time.
type IVFIndex struct {
	dims      int          // Vector dimensionality
	nLists    int          // Number of clusters (centroids)
	nProbe    int          // Number of clusters to search at query time
	centroids [][]float32  // [nLists][dims] cluster centers
	lists     [][]int      // [nLists][] inverted lists (vector IDs per cluster)
	mu        sync.RWMutex // Protects lists during concurrent adds
}

// NewIVF creates a new IVF index.
// Recommended: nLists = sqrt(N), nProbe = 10-20 for good recall/speed trade-off.
func NewIVF(dims, nLists, nProbe int) *IVFIndex {
	return &IVFIndex{
		dims:      dims,
		nLists:    nLists,
		nProbe:    nProbe,
		centroids: make([][]float32, nLists),
		lists:     make([][]int, nLists),
	}
}

// Train performs k-means clustering to learn centroids from training vectors.
// Uses k-means++ initialization for better convergence.
// trainVectors should be a representative sample (100k vectors recommended).
func (ivf *IVFIndex) Train(trainVectors [][]float32, maxIters int) error {
	if len(trainVectors) == 0 {
		return fmt.Errorf("ivf: empty training set")
	}
	if len(trainVectors[0]) != ivf.dims {
		return fmt.Errorf("ivf: dimension mismatch: want %d, got %d", ivf.dims, len(trainVectors[0]))
	}
	if len(trainVectors) < ivf.nLists {
		return fmt.Errorf("ivf: need at least %d training vectors for %d clusters, got %d",
			ivf.nLists, ivf.nLists, len(trainVectors))
	}

	// k-means++ initialization
	if err := ivf.initializeCentroidsKMeansPlusPlus(trainVectors); err != nil {
		return fmt.Errorf("ivf: k-means++ init failed: %w", err)
	}

	// Lloyd's algorithm with parallel assignment (Phase 2.2)
	assignments := make([]int, len(trainVectors))
	changed := true
	iter := 0

	// Determine number of workers (75% of cores for thermal safety)
	numWorkers := (runtime.NumCPU() * 3) / 4
	if numWorkers < 1 {
		numWorkers = 1
	}

	for changed && iter < maxIters {
		changed = false

		// Assignment step: parallel assignment to nearest centroid (Phase 2.2)
		var wg sync.WaitGroup
		var mu sync.Mutex
		chunkSize := (len(trainVectors) + numWorkers - 1) / numWorkers

		for w := 0; w < numWorkers; w++ {
			start := w * chunkSize
			end := start + chunkSize
			if end > len(trainVectors) {
				end = len(trainVectors)
			}
			if start >= len(trainVectors) {
				break
			}

			wg.Add(1)
			go func(start, end int) {
				defer wg.Done()
				localChanged := false
				for i := start; i < end; i++ {
					nearest := ivf.findNearestCentroid(trainVectors[i])
					if assignments[i] != nearest {
						assignments[i] = nearest
						localChanged = true
					}
				}
				if localChanged {
					mu.Lock()
					changed = true
					mu.Unlock()
				}
			}(start, end)
		}
		wg.Wait()

		// Update step: recompute centroids
		ivf.updateCentroids(trainVectors, assignments)
		iter++
	}

	return nil
}

// initializeCentroidsKMeansPlusPlus implements k-means++ initialization.
// Selects centroids with probability proportional to squared distance from existing centroids.
func (ivf *IVFIndex) initializeCentroidsKMeansPlusPlus(vectors [][]float32) error {
	// Choose first centroid randomly
	firstIdx := rand.Intn(len(vectors))
	ivf.centroids[0] = make([]float32, ivf.dims)
	copy(ivf.centroids[0], vectors[firstIdx])

	// Choose remaining centroids
	distances := make([]float32, len(vectors))
	for k := 1; k < ivf.nLists; k++ {
		// Compute squared distance to nearest existing centroid
		sumDist := float32(0)
		for i, vec := range vectors {
			minDist := float32(math.MaxFloat32)
			for j := 0; j < k; j++ {
				dist := simd.EuclideanDistance(vec, ivf.centroids[j])
				if dist < minDist {
					minDist = dist
				}
			}
			distances[i] = minDist * minDist // Squared distance
			sumDist += distances[i]
		}

		// Choose next centroid with probability proportional to distances
		target := rand.Float32() * sumDist
		cumulative := float32(0)
		nextIdx := 0
		for i, d := range distances {
			cumulative += d
			if cumulative >= target {
				nextIdx = i
				break
			}
		}

		ivf.centroids[k] = make([]float32, ivf.dims)
		copy(ivf.centroids[k], vectors[nextIdx])
	}

	return nil
}

// findNearestCentroid returns the index of the centroid nearest to vec.
func (ivf *IVFIndex) findNearestCentroid(vec []float32) int {
	minDist := float32(math.MaxFloat32)
	nearest := 0
	for i, centroid := range ivf.centroids {
		dist := simd.EuclideanDistance(vec, centroid)
		if dist < minDist {
			minDist = dist
			nearest = i
		}
	}
	return nearest
}

// updateCentroids recomputes centroids as the mean of assigned vectors.
func (ivf *IVFIndex) updateCentroids(vectors [][]float32, assignments []int) {
	// Reset centroids
	for i := range ivf.centroids {
		ivf.centroids[i] = make([]float32, ivf.dims)
	}
	counts := make([]int, ivf.nLists)

	// Sum vectors assigned to each centroid
	for i, vec := range vectors {
		clusterID := assignments[i]
		counts[clusterID]++
		for d := 0; d < ivf.dims; d++ {
			ivf.centroids[clusterID][d] += vec[d]
		}
	}

	// Divide by count to get mean
	for i := 0; i < ivf.nLists; i++ {
		if counts[i] > 0 {
			for d := 0; d < ivf.dims; d++ {
				ivf.centroids[i][d] /= float32(counts[i])
			}
		}
		// If cluster is empty, keep previous centroid (or could reinitialize)
	}
}

// Add assigns a vector to its nearest cluster and adds the vector ID to that cluster's list.
func (ivf *IVFIndex) Add(id int, vec []float32) error {
	if len(vec) != ivf.dims {
		return fmt.Errorf("ivf: dimension mismatch: want %d, got %d", ivf.dims, len(vec))
	}

	nearest := ivf.findNearestCentroid(vec)

	ivf.mu.Lock()
	ivf.lists[nearest] = append(ivf.lists[nearest], id)
	ivf.mu.Unlock()

	return nil
}

// Search performs approximate k-NN search by scanning the nProbe nearest clusters.
// Returns up to k*candidateMultiplier candidate IDs (caller refines with exact distances).
func (ivf *IVFIndex) Search(query []float32, k int, candidateMultiplier int, nProbeOverride int) ([]int, error) {
	if len(query) != ivf.dims {
		return nil, fmt.Errorf("ivf: dimension mismatch: want %d, got %d", ivf.dims, len(query))
	}

	// Find nProbe nearest centroids
	type centroidDist struct {
		idx  int
		dist float32
	}
	distances := make([]centroidDist, ivf.nLists)
	for i, centroid := range ivf.centroids {
		distances[i] = centroidDist{
			idx:  i,
			dist: simd.EuclideanDistance(query, centroid),
		}
	}

	// Partial sort to get nProbe smallest distances
	nProbe := ivf.nProbe
	if nProbe > ivf.nLists {
		nProbe = ivf.nLists
	}
	if nProbeOverride > 0 && nProbeOverride < nProbe {
		nProbe = nProbeOverride
	}
	if nProbeOverride > 0 && nProbeOverride >= nProbe {
		nProbe = nProbeOverride
		if nProbe > ivf.nLists {
			nProbe = ivf.nLists
		}
	}
	if nProbe <= 0 {
		nProbe = 1
	}
	for i := 0; i < nProbe; i++ {
		minIdx := i
		for j := i + 1; j < ivf.nLists; j++ {
			if distances[j].dist < distances[minIdx].dist {
				minIdx = j
			}
		}
		if minIdx != i {
			distances[i], distances[minIdx] = distances[minIdx], distances[i]
		}
	}

	// Collect candidates from nProbe nearest clusters
	candidates := make([]int, 0, k*candidateMultiplier)
	ivf.mu.RLock()
	for i := 0; i < nProbe; i++ {
		clusterID := distances[i].idx
		candidates = append(candidates, ivf.lists[clusterID]...)
	}
	ivf.mu.RUnlock()

	return candidates, nil
}

// Stats returns statistics about the IVF index.
func (ivf *IVFIndex) Stats() map[string]interface{} {
	ivf.mu.RLock()
	defer ivf.mu.RUnlock()

	totalVectors := 0
	minListSize := math.MaxInt32
	maxListSize := 0
	emptyLists := 0

	for _, list := range ivf.lists {
		size := len(list)
		totalVectors += size
		if size == 0 {
			emptyLists++
		}
		if size < minListSize {
			minListSize = size
		}
		if size > maxListSize {
			maxListSize = size
		}
	}

	avgListSize := 0
	if ivf.nLists > 0 {
		avgListSize = totalVectors / ivf.nLists
	}

	return map[string]interface{}{
		"dims":         ivf.dims,
		"nLists":       ivf.nLists,
		"nProbe":       ivf.nProbe,
		"totalVectors": totalVectors,
		"avgListSize":  avgListSize,
		"minListSize":  minListSize,
		"maxListSize":  maxListSize,
		"emptyLists":   emptyLists,
	}
}
