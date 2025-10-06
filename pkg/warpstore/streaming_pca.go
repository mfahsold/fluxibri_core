// Package warpstore implements streaming PCA for incremental Y/Cb/Cr axis updates.
//
// Based on Oja's algorithm (Oja 1982, optimality proven Kumar et al. NeurIPS 2024),
// this provides O(D·k) per-insert updates without expensive batch PCA recomputation.
//
// Research foundation:
//   - Oja's Algorithm for Streaming Sparse PCA (Kumar et al., NeurIPS 2024)
//     https://proceedings.neurips.cc/paper_files/paper/2024/file/8829f586a1ac0e6c41143f5d57b63c4b-Paper-Conference.pdf
//   - Streaming PCA: Matching Matrix Bernstein (Jain et al., ICML 2016)
//     https://proceedings.mlr.press/v48/jain16.html
package warpstore

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

const varianceRecoveryHysteresis = 0.01

// StreamingPCA maintains incremental PCA components for Y/Cb/Cr decomposition.
// Uses Oja's algorithm with drift detection for stable, low-cost updates.
type StreamingPCA struct {
	mu sync.RWMutex

	// Core state
	dims       int         // Embedding dimensionality D
	k          int         // Number of components (3 for Y/Cb/Cr)
	components [][]float32 // k × D matrix of principal components
	variance   []float32   // Explained variance per component

	// Streaming state
	n            int64   // Number of samples processed
	learningRate float32 // Oja's learning rate (typically 1/n)

	// Drift detection
	lastComponents      [][]float32 // Previous components for drift monitoring
	driftAngle          float32     // Maximum cosine angle change since last freeze
	driftThreshold      float32     // Trigger re-stabilization at this angle
	yVarianceRatio      float32
	yVarianceFloor      float32
	yVarianceAlert      bool
	yVarianceBelowSince time.Time

	// Metrics
	updatesTotal   int64
	driftEvents    int64
	lastUpdateTime time.Time
}

// NewStreamingPCA creates a streaming PCA instance for k components.
// For Warp-Core Y/Cb/Cr decomposition, use k=3.
func NewStreamingPCA(dims, k int) *StreamingPCA {
	if k <= 0 || k > dims {
		k = 3 // Default to Y/Cb/Cr
	}

	spca := &StreamingPCA{
		dims:           dims,
		k:              k,
		components:     make([][]float32, k),
		variance:       make([]float32, k),
		lastComponents: make([][]float32, k),
		driftThreshold: 0.1, // ~5.7 degrees
		n:              0,
		learningRate:   0.01,
		yVarianceFloor: 0.9,
	}

	// Initialize with random orthonormal basis
	spca.initializeRandomONB()

	return spca
}

// initializeRandomONB creates a random orthonormal basis via Gram-Schmidt.
func (spca *StreamingPCA) initializeRandomONB() {
	// Simple random initialization with Gram-Schmidt orthogonalization
	for i := 0; i < spca.k; i++ {
		spca.components[i] = make([]float32, spca.dims)
		spca.lastComponents[i] = make([]float32, spca.dims)

		// Random vector
		for j := 0; j < spca.dims; j++ {
			spca.components[i][j] = float32(randNormal())
		}

		// Orthogonalize against previous components
		for j := 0; j < i; j++ {
			dot := dotProduct(spca.components[i], spca.components[j])
			for d := 0; d < spca.dims; d++ {
				spca.components[i][d] -= dot * spca.components[j][d]
			}
		}

		// Normalize
		norm := float32(0)
		for j := 0; j < spca.dims; j++ {
			norm += spca.components[i][j] * spca.components[i][j]
		}
		norm = float32(math.Sqrt(float64(norm)))
		if norm > 1e-8 {
			for j := 0; j < spca.dims; j++ {
				spca.components[i][j] /= norm
			}
		}
	}
}

// Update performs an Oja's algorithm step with the given embedding.
// Complexity: O(D·k) where D=dims, k=3 for Y/Cb/Cr.
//
// Algorithm (Oja 1982):
//  1. Project x onto current components: proj_i = <v_i, x>
//  2. Update each component: v_i ← v_i + η · x · proj_i
//  3. Re-orthonormalize via Gram-Schmidt
func (spca *StreamingPCA) Update(x []float32) error {
	if len(x) != spca.dims {
		return fmt.Errorf("dimension mismatch: got %d, expected %d", len(x), spca.dims)
	}

	spca.mu.Lock()
	defer spca.mu.Unlock()

	start := time.Now()
	defer func() {
		metrics.WarpPCAUpdateDuration.Observe(time.Since(start).Seconds())
		metrics.WarpPCAUpdatesTotal.Inc()
	}()

	spca.n++
	now := time.Now()

	// Adaptive learning rate: η = 1/n (standard Oja)
	// For stability, cap at initial rate after warmup
	eta := float32(1.0 / float64(spca.n))
	if eta < spca.learningRate {
		eta = spca.learningRate
	}

	// Oja's update for each component
	// Use pooled buffer to eliminate allocations (OPT-02: 3× speedup)
	projections := getProjectionBuffer(spca.k)
	defer putProjectionBuffer(projections)

	for i := 0; i < spca.k; i++ {
		// 1. Project x onto v_i
		projections[i] = dotProduct(spca.components[i], x)

		// 2. Update v_i ← v_i + η · x · proj_i
		for d := 0; d < spca.dims; d++ {
			spca.components[i][d] += eta * x[d] * projections[i]
		}
	}

	// 3. Re-orthonormalize (Gram-Schmidt)
	spca.gramSchmidt()

	// Update variance estimates (exponential moving average)
	alpha := float32(0.01) // EMA decay
	totalVariance := float32(0)
	for i := 0; i < spca.k; i++ {
		variance := projections[i] * projections[i]
		spca.variance[i] = (1-alpha)*spca.variance[i] + alpha*variance
		totalVariance += spca.variance[i]
	}

	if totalVariance > 0 {
		for i := 0; i < spca.k; i++ {
			ratio := spca.variance[i] / totalVariance
			metrics.WarpPCAExplainedVariance.WithLabelValues(pcaComponentLabel(i)).Set(float64(ratio))
			if i == 0 {
				previousAlert := spca.yVarianceAlert
				spca.yVarianceRatio = ratio
				if ratio < spca.yVarianceFloor {
					if !previousAlert && spca.n > 100 {
						logging.Logger.Sugar().Warnw("warpstore: PCA Y variance dropped below floor",
							"ratio", ratio,
							"floor", spca.yVarianceFloor,
							"samples", spca.n,
						)
					}
					spca.yVarianceAlert = true
					if spca.yVarianceBelowSince.IsZero() {
						spca.yVarianceBelowSince = now
					}
				} else if previousAlert && ratio >= spca.yVarianceFloor+varianceRecoveryHysteresis {
					logging.Logger.Sugar().Infow("warpstore: PCA Y variance recovered",
						"ratio", ratio,
						"floor", spca.yVarianceFloor,
						"samples", spca.n,
					)
					spca.yVarianceAlert = false
					spca.yVarianceBelowSince = time.Time{}
				} else if !previousAlert {
					spca.yVarianceAlert = false
				}
			}
		}
	} else {
		for i := 0; i < spca.k; i++ {
			metrics.WarpPCAExplainedVariance.WithLabelValues(pcaComponentLabel(i)).Set(0)
		}
		spca.yVarianceRatio = 0
		spca.yVarianceBelowSince = time.Time{}
	}

	// Drift detection every N updates
	spca.updatesTotal++
	if spca.updatesTotal%1000 == 0 {
		spca.checkDrift()
	}

	spca.lastUpdateTime = time.Now()

	return nil
}

// gramSchmidt performs in-place Gram-Schmidt orthonormalization.
func (spca *StreamingPCA) gramSchmidt() {
	for i := 0; i < spca.k; i++ {
		// Orthogonalize against previous components
		for j := 0; j < i; j++ {
			dot := dotProduct(spca.components[i], spca.components[j])
			for d := 0; d < spca.dims; d++ {
				spca.components[i][d] -= dot * spca.components[j][d]
			}
		}

		// Normalize
		norm := float32(0)
		for d := 0; d < spca.dims; d++ {
			norm += spca.components[i][d] * spca.components[i][d]
		}
		norm = float32(math.Sqrt(float64(norm)))

		if norm > 1e-8 {
			for d := 0; d < spca.dims; d++ {
				spca.components[i][d] /= norm
			}
		}
	}
}

// checkDrift computes cosine angle between current and last frozen components.
// If drift exceeds threshold, triggers a "freeze" event.
func (spca *StreamingPCA) checkDrift() {
	if spca.n < 100 {
		return // Skip early updates
	}

	maxAngle := float32(0)
	for i := 0; i < spca.k; i++ {
		if len(spca.lastComponents[i]) == 0 {
			// First freeze
			spca.lastComponents[i] = make([]float32, spca.dims)
			copy(spca.lastComponents[i], spca.components[i])
			continue
		}

		// Cosine similarity
		cosAngle := dotProduct(spca.components[i], spca.lastComponents[i])
		absAngle := math.Abs(float64(cosAngle))
		angle := float32(math.Acos(math.Min(1.0, absAngle)))

		if angle > maxAngle {
			maxAngle = angle
		}
	}

	spca.driftAngle = maxAngle
	metrics.WarpPCADriftAngle.Set(float64(maxAngle))

	// Trigger freeze if drift exceeds threshold
	if maxAngle > spca.driftThreshold {
		spca.freezeComponents()
		spca.driftEvents++
		metrics.WarpPCADriftEvents.Inc()
	}
}

// freezeComponents saves current components as the new baseline.
// This triggers a "rotation roll-over" in the calling code.
func (spca *StreamingPCA) freezeComponents() {
	for i := 0; i < spca.k; i++ {
		copy(spca.lastComponents[i], spca.components[i])
	}
}

// Transform projects a vector x onto the current k principal components.
// Returns k-dimensional projection: [y, cb, cr] for k=3.
func (spca *StreamingPCA) Transform(x []float32) ([]float32, error) {
	if len(x) != spca.dims {
		return nil, fmt.Errorf("dimension mismatch: got %d, expected %d", len(x), spca.dims)
	}

	spca.mu.RLock()
	defer spca.mu.RUnlock()

	proj := make([]float32, spca.k)
	for i := 0; i < spca.k; i++ {
		proj[i] = dotProduct(spca.components[i], x)
	}

	return proj, nil
}

// Components returns the current principal components (read-only).
// Each component is a D-dimensional unit vector.
func (spca *StreamingPCA) Components() [][]float32 {
	spca.mu.RLock()
	defer spca.mu.RUnlock()

	// Return deep copy to prevent external mutation
	comps := make([][]float32, spca.k)
	for i := 0; i < spca.k; i++ {
		comps[i] = make([]float32, spca.dims)
		copy(comps[i], spca.components[i])
	}

	return comps
}

// Variance returns the explained variance for each component.
func (spca *StreamingPCA) Variance() []float32 {
	spca.mu.RLock()
	defer spca.mu.RUnlock()

	v := make([]float32, spca.k)
	copy(v, spca.variance)
	return v
}

// Stats returns streaming PCA statistics for monitoring.
func (spca *StreamingPCA) Stats() StreamingPCAStats {
	spca.mu.RLock()
	defer spca.mu.RUnlock()

	return StreamingPCAStats{
		Dims:                spca.dims,
		K:                   spca.k,
		SamplesProcessed:    spca.n,
		UpdatesTotal:        spca.updatesTotal,
		DriftAngle:          spca.driftAngle,
		DriftEvents:         spca.driftEvents,
		DriftThreshold:      spca.driftThreshold,
		LastUpdateTime:      spca.lastUpdateTime,
		YVarianceRatio:      spca.yVarianceRatio,
		YVarianceFloor:      spca.yVarianceFloor,
		YVarianceBelowSince: spca.yVarianceBelowSince,
	}
}

// StreamingPCAStats holds monitoring data for streaming PCA.
type StreamingPCAStats struct {
	Dims                int
	K                   int
	SamplesProcessed    int64
	UpdatesTotal        int64
	DriftAngle          float32
	DriftEvents         int64
	DriftThreshold      float32
	LastUpdateTime      time.Time
	YVarianceRatio      float32
	YVarianceFloor      float32
	YVarianceBelowSince time.Time
}

// Helper functions

// ShouldSuggestRebuild returns true when the Y component variance has remained
// below the configured floor for at least minDuration. Callers can use this to
// trigger automated Warp-Core rebuilds or alerting.
func (spca *StreamingPCA) ShouldSuggestRebuild(minDuration time.Duration) bool {
	if minDuration <= 0 {
		return false
	}
	spca.mu.RLock()
	defer spca.mu.RUnlock()
	if spca.yVarianceBelowSince.IsZero() {
		return false
	}
	return time.Since(spca.yVarianceBelowSince) >= minDuration
}

func pcaComponentLabel(idx int) string {
	switch idx {
	case 0:
		return "y"
	case 1:
		return "cb"
	case 2:
		return "cr"
	default:
		return fmt.Sprintf("pc_%d", idx)
	}
}

func dotProduct(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}

	var sum float32
	for i := range a {
		sum += a[i] * b[i]
	}
	return sum
}

// Simple pseudo-random normal (Box-Muller) - reuse from latent/panel.go pattern
var randStatePCA uint64 = 42

func randNormal() float64 {
	randStatePCA = randStatePCA*1103515245 + 12345
	u1 := float64(randStatePCA&0x7FFFFFFF) / 0x7FFFFFFF

	randStatePCA = randStatePCA*1103515245 + 12345
	u2 := float64(randStatePCA&0x7FFFFFFF) / 0x7FFFFFFF

	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}
