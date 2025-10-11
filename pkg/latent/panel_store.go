// Package latent implements Latent Space Computing (LSC) components for Fluxibri.
//
// This package provides the core infrastructure for continuous latent reasoning
// as described in Meta's Coconut paper (arXiv:2412.06769). Latent reasoning enables
// models to think in continuous hidden state vectors instead of discrete token chains,
// reducing token generation by 50-80% while maintaining or improving accuracy.
//
// Key components:
//   - PanelStore: Session-keyed LRU cache for latent vector panels
//   - LatentPanel: Fixed-size vector memory per session (analogous to KV cache)
//   - Operations: Add, Summarize, Project (JL), Export for persistence
//
// Research Foundation:
//   - Coconut (Hao et al., 2024): Training Large Language Models to Reason in a Continuous Latent Space
//   - Johnson-Lindenstrauss (1984): Random projection preserves distances with high probability
//
// Usage:
//
//	store := latent.NewPanelStore(maxSessions)
//	panel := store.GetOrCreate(sessionID, capacity, vectorDim)
//	panel.Add(embedding, PanelMeta{Source: "warp_chunk"})
//	projected := panel.Project(targetDim) // JL random projection
//	summary := panel.Summarize(k)         // Centroid or PCA-reduced summary
package latent

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/vmihailenco/msgpack/v5"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// Common errors returned by panel operations.
var (
	ErrPanelNotFound  = errors.New("latent panel not found for session")
	ErrPanelFull      = errors.New("latent panel at capacity")
	ErrDimensionMatch = errors.New("vector dimension mismatch")
	ErrEmptyPanel     = errors.New("panel has no vectors")
)

// PanelMeta stores metadata for each vector in the panel.
// Tracks provenance (warp_chunk, question, answer, latent_plan) for debugging and visualization.
type PanelMeta struct {
	Source         string    // "warp_chunk" | "question" | "answer" | "latent_plan" | "prior_turn"
	Score          float32   // Warp chunk score or confidence (0.0-1.0)
	Turn           int       // Conversation turn number (0=initial query)
	ChunkID        string    // Reference to original Warp chunk (if applicable)
	Path           []int     // Optional context tree path identifiers (root → leaf)
	FallbackUsed   bool      // True when retrieval fell back to a secondary backend
	FallbackDetail string    // Serialized fallback chain (e.g., warp-core->redissearch:error)
	Timestamp      time.Time // When vector was added to panel
}

// LatentPanel is a fixed-size vector memory for a single session.
// Analogous to KV cache in LLM inference, but operates on continuous embeddings
// rather than discrete tokens. Supports up to 64 vectors of 256-512 dimensions.
//
// Panel lifecycle:
//   - Created on first query for session_id
//   - Populated with Warp retrieval embeddings + question embedding
//   - Updated with prior turn summaries (Q+A embeddings compressed via JL)
//   - Pruned when >64 vectors (keep most recent + highest-scoring chunks)
//   - Persisted to Redis on eviction (serialize to MessagePack)
//   - TTL: 24 hours inactive → Redis eviction
//
// Memory layout (example for 32 vectors of 256 dims):
//
//	Panel: [32 vectors × 256 floats × 4 bytes] = 32 KB
//	Metadata: [32 × ~100 bytes] = 3.2 KB
//	Total per panel: ~35 KB
//	1000 sessions: ~35 MB
type LatentPanel struct {
	SessionID string      // Unique session identifier (UUID or hash)
	Vectors   [][]float32 // [num_vectors][vector_dim] - max 64 vectors
	Metadata  []PanelMeta // Parallel array with Vectors (same length)
	Capacity  int         // Maximum number of vectors (typically 64)
	VectorDim int         // Dimension of each vector (256-512)
	Created   time.Time   // Panel creation timestamp
	Updated   time.Time   // Last update timestamp
	Version   int         // Increment on update (for optimistic concurrency)
}

// Snapshot summarises the panel into a canonical PanelSnapshot for persistence
// or downstream latent reasoning. The snapshot uses the centroid of the panel
// as representative vector and attaches per-dimension mean/stddev statistics.
func (p *LatentPanel) Snapshot(opts PanelSnapshotOptions) (*PanelSnapshot, error) {
	if len(p.Vectors) == 0 {
		return nil, ErrEmptyPanel
	}
	centroid := p.Summarize(1)
	if len(centroid) == 0 || len(centroid[0]) == 0 {
		return nil, fmt.Errorf("panel centroid empty")
	}
	mean, stddev := p.statistics()
	opts.Mean = mean
	opts.StdDev = stddev
	return NewPanelSnapshot(centroid[0], opts)
}

// statistics computes mean and unbiased standard deviation per dimension.
func (p *LatentPanel) statistics() ([]float32, []float32) {
	if len(p.Vectors) == 0 {
		return nil, nil
	}
	dim := p.VectorDim
	mean := make([]float32, dim)
	for _, vec := range p.Vectors {
		for i, v := range vec {
			mean[i] += v
		}
	}
	inv := float32(1.0 / float64(len(p.Vectors)))
	for i := range mean {
		mean[i] *= inv
	}
	if len(p.Vectors) == 1 {
		return mean, make([]float32, dim)
	}
	variance := make([]float32, dim)
	for _, vec := range p.Vectors {
		for i, v := range vec {
			diff := v - mean[i]
			variance[i] += diff * diff
		}
	}
	factor := float32(1.0 / float64(len(p.Vectors)-1))
	for i := range variance {
		variance[i] = float32(math.Sqrt(float64(variance[i] * factor)))
	}
	return mean, variance
}

// NewLatentPanel creates a new panel with the specified capacity and vector dimension.
// Capacity is typically 64 (Coconut paper uses 32-64), vector dimension 256-512.
// Panics if capacity or vectorDim are invalid (<1 or >1024).
func NewLatentPanel(sessionID string, capacity, vectorDim int) *LatentPanel {
	if capacity < 1 || capacity > 1024 {
		panic(fmt.Sprintf("invalid panel capacity: %d (must be 1-1024)", capacity))
	}
	if vectorDim < 1 || vectorDim > 2048 {
		panic(fmt.Sprintf("invalid vector dimension: %d (must be 1-2048)", vectorDim))
	}

	now := time.Now()
	return &LatentPanel{
		SessionID: sessionID,
		Vectors:   make([][]float32, 0, capacity),
		Metadata:  make([]PanelMeta, 0, capacity),
		Capacity:  capacity,
		VectorDim: vectorDim,
		Created:   now,
		Updated:   now,
		Version:   0,
	}
}

// Add appends a vector and its metadata to the panel.
// Returns ErrPanelFull if capacity exceeded, ErrDimensionMatch if vector dimension wrong.
// Caller should check capacity before adding or implement pruning strategy.
//
// Thread-safety: Caller must hold panel lock (PanelStore synchronizes access).
func (p *LatentPanel) Add(vector []float32, meta PanelMeta) error {
	if len(p.Vectors) >= p.Capacity {
		return ErrPanelFull
	}
	if len(vector) != p.VectorDim {
		return fmt.Errorf("%w: got %d, expected %d", ErrDimensionMatch, len(vector), p.VectorDim)
	}

	// Copy vector to avoid aliasing (caller may reuse slice)
	vcopy := make([]float32, p.VectorDim)
	copy(vcopy, vector)

	meta.Timestamp = time.Now()
	p.Vectors = append(p.Vectors, vcopy)
	p.Metadata = append(p.Metadata, meta)
	p.Updated = time.Now()
	p.Version++

	// Update metrics
	p.instrumentAdd()

	return nil
}

// Summarize returns a compact representation of the panel (k vectors or less).
// Strategy: Compute centroid of all vectors (mean pooling). For k>1, use k-means++
// to select k representative vectors. Returns empty slice if panel empty.
//
// Coconut paper: Perceiver-lite uses mean pooling of latent array (32 → 1 vector).
// This implements same approach for arbitrary panel size.
//
// Thread-safety: Caller must hold panel lock.
func (p *LatentPanel) Summarize(k int) [][]float32 {
	if len(p.Vectors) == 0 {
		return nil
	}

	// Update metrics
	instrumentSummarize()
	if k <= 0 {
		k = 1 // Default to centroid
	}
	if k >= len(p.Vectors) {
		// Return copy of all vectors
		result := make([][]float32, len(p.Vectors))
		for i, v := range p.Vectors {
			result[i] = make([]float32, len(v))
			copy(result[i], v)
		}
		return result
	}

	// k=1: Return centroid (mean pooling)
	if k == 1 {
		centroid := make([]float32, p.VectorDim)
		for _, v := range p.Vectors {
			for j, val := range v {
				centroid[j] += val
			}
		}
		scale := float32(1.0 / float64(len(p.Vectors)))
		for j := range centroid {
			centroid[j] *= scale
		}
		return [][]float32{centroid}
	}

	// k>1: run a lightweight k-means (k<=8, iters<=5) to pick representatives
	return kmeans(p.Vectors, k, 5)
}

// Project applies Johnson-Lindenstrauss random projection to reduce dimensionality.
// Returns new panel with vectors projected to targetDim. Original panel unchanged.
//
// JL Lemma: Random projection via Gaussian matrix preserves pairwise distances
// with high probability. For n points in R^d, projection to k dims with
// k >= O((log n) / ε²) preserves distances within (1±ε) with probability >1-δ.
//
// Coconut application: Compress 512-dim embeddings → 256 dims before Perceiver-lite
// to reduce memory and computation (attention is O(n²d)).
//
// Thread-safety: Creates new panel, safe to call concurrently.
func (p *LatentPanel) Project(targetDim int) (*LatentPanel, error) {
	if targetDim < 1 || targetDim > p.VectorDim {
		return nil, fmt.Errorf("invalid target dimension: %d (must be 1-%d)", targetDim, p.VectorDim)
	}
	if len(p.Vectors) == 0 {
		return nil, ErrEmptyPanel
	}

	// Update metrics
	instrumentProject()

	// Generate or reuse a projection matrix sampled ~ N(0, 1/sqrt(targetDim))
	projMatrix := jlProjectionMatrix(p.VectorDim, targetDim)

	// Project all vectors: v_new = v_old @ projMatrix
	projected := NewLatentPanel(p.SessionID, p.Capacity, targetDim)
	for i, v := range p.Vectors {
		newVec := make([]float32, targetDim)
		for j := 0; j < targetDim; j++ {
			for k, val := range v {
				newVec[j] += val * projMatrix[k][j]
			}
		}
		if err := projected.Add(newVec, p.Metadata[i]); err != nil {
			return nil, fmt.Errorf("project: %w", err)
		}
	}

	return projected, nil
}

// ProjectVectors applies a Johnson-Lindenstrauss random projection to a slice of
// vectors without requiring a LatentPanel instance. The returned slice contains
// freshly allocated vectors with the requested dimensionality.
func ProjectVectors(vectors [][]float32, targetDim int) ([][]float32, error) {
	if len(vectors) == 0 {
		return nil, ErrEmptyPanel
	}
	sourceDim := len(vectors[0])
	if targetDim < 1 || targetDim > sourceDim {
		return nil, fmt.Errorf("invalid target dimension: %d (must be 1-%d)", targetDim, sourceDim)
	}
	for i, v := range vectors {
		if len(v) != sourceDim {
			return nil, fmt.Errorf("%w: vector %d has dimension %d (expected %d)", ErrDimensionMatch, i, len(v), sourceDim)
		}
	}
	if targetDim == sourceDim {
		out := make([][]float32, len(vectors))
		for i, v := range vectors {
			row := make([]float32, sourceDim)
			copy(row, v)
			out[i] = row
		}
		return out, nil
	}

	instrumentProject()
	projMatrix := jlProjectionMatrix(sourceDim, targetDim)
	projected := make([][]float32, len(vectors))
	for i, v := range vectors {
		row := make([]float32, targetDim)
		for j := 0; j < targetDim; j++ {
			for k, val := range v {
				row[j] += val * projMatrix[k][j]
			}
		}
		projected[i] = row
	}
	return projected, nil
}

// kmeans performs a very small k-means on vectors and returns k centroids.
// It uses k-means++ init and a fixed number of iterations for speed.
func kmeans(vectors [][]float32, k, iters int) [][]float32 {
	n := len(vectors)
	d := 0
	if n > 0 {
		d = len(vectors[0])
	}
	if k <= 0 || n == 0 || d == 0 {
		return nil
	}
	if k >= n {
		// Return copies
		out := make([][]float32, n)
		for i := range vectors {
			v := make([]float32, d)
			copy(v, vectors[i])
			out[i] = v
		}
		return out
	}
	// k-means++ init
	centers := make([][]float32, 0, k)
	used := make(map[int]struct{}, k)
	rnd := rand.New(rand.NewSource(0xC0C0A))
	pick := func(idx int) {
		c := make([]float32, d)
		copy(c, vectors[idx])
		centers = append(centers, c)
		used[idx] = struct{}{}
	}
	pick(rnd.Intn(n))
	for len(centers) < k {
		// Dist^2 to nearest center
		dist := make([]float64, n)
		sum := 0.0
		for i := 0; i < n; i++ {
			if _, ok := used[i]; ok {
				dist[i] = 0
				continue
			}
			min := math.MaxFloat64
			for _, c := range centers {
				dd := euclid2(vectors[i], c)
				if dd < min {
					min = dd
				}
			}
			dist[i] = min
			sum += min
		}
		if sum == 0 {
			// All points identical
			break
		}
		r := rnd.Float64() * sum
		acc := 0.0
		chosen := -1
		for i := 0; i < n; i++ {
			acc += dist[i]
			if acc >= r {
				chosen = i
				break
			}
		}
		if chosen == -1 {
			chosen = rnd.Intn(n)
		}
		if _, ok := used[chosen]; !ok {
			pick(chosen)
		}
	}
	// Lloyd iterations
	if iters <= 0 {
		iters = 5
	}
	assign := make([]int, n)
	for iter := 0; iter < iters; iter++ {
		// Assign
		for i := 0; i < n; i++ {
			best, bestD := 0, math.MaxFloat64
			for c := 0; c < len(centers); c++ {
				dd := euclid2(vectors[i], centers[c])
				if dd < bestD {
					bestD = dd
					best = c
				}
			}
			assign[i] = best
		}
		// Update
		sums := make([][]float32, len(centers))
		counts := make([]int, len(centers))
		for c := 0; c < len(centers); c++ {
			sums[c] = make([]float32, d)
		}
		for i := 0; i < n; i++ {
			c := assign[i]
			for j := 0; j < d; j++ {
				sums[c][j] += vectors[i][j]
			}
			counts[c]++
		}
		for c := 0; c < len(centers); c++ {
			if counts[c] == 0 {
				continue
			}
			inv := float32(1.0 / float64(counts[c]))
			for j := 0; j < d; j++ {
				centers[c][j] = sums[c][j] * inv
			}
		}
	}
	return centers
}

func euclid2(a, b []float32) float64 {
	if len(a) != len(b) {
		return math.MaxFloat64
	}
	var s float64
	for i := 0; i < len(a); i++ {
		d := float64(a[i] - b[i])
		s += d * d
	}
	return s
}

var (
	jlMu     sync.Mutex
	jlMatrix = make(map[[2]int][][]float32) // key: [sourceDim,targetDim]
)

// jlProjectionMatrix returns a cached random projection matrix ~ N(0, 1/sqrt(k)).
func jlProjectionMatrix(sourceDim, targetDim int) [][]float32 {
	key := [2]int{sourceDim, targetDim}
	jlMu.Lock()
	defer jlMu.Unlock()
	if m, ok := jlMatrix[key]; ok {
		return m
	}
	// Deterministic seed for reproducibility across runs of same dims
	rnd := rand.New(rand.NewSource(int64(sourceDim*10007 + targetDim*1009)))
	scale := float32(1.0 / math.Sqrt(float64(targetDim)))
	m := make([][]float32, sourceDim)
	for i := 0; i < sourceDim; i++ {
		row := make([]float32, targetDim)
		for j := 0; j < targetDim; j++ {
			// Box-Muller transform for gaussian ~ N(0,1)
			u1 := rnd.Float64()
			u2 := rnd.Float64()
			z := math.Sqrt(-2.0*math.Log(u1)) * math.Cos(2.0*math.Pi*u2)
			row[j] = float32(z) * scale
		}
		m[i] = row
	}
	jlMatrix[key] = m
	return m
}

// Prune keeps at most n vectors by preferring newer and higher-scoring entries.
// It modifies the panel in place.
func (p *LatentPanel) Prune(n int) {
	if n <= 0 {
		if len(p.Vectors) == 0 {
			return
		}
		p.Vectors = p.Vectors[:0]
		p.Metadata = p.Metadata[:0]
		p.Version++
		latentPanelSize.WithLabelValues(p.SessionID).Set(float64(len(p.Vectors)))
		return
	}
	if len(p.Vectors) <= n {
		return
	}
	type item struct {
		idx   int
		score float32
		ts    time.Time
	}
	items := make([]item, 0, len(p.Vectors))
	for i, m := range p.Metadata {
		s := m.Score
		if s < 0 {
			s = 0
		}
		items = append(items, item{idx: i, score: s, ts: m.Timestamp})
	}
	// sort by score desc, then timestamp desc
	sort.Slice(items, func(i, j int) bool {
		if items[i].score == items[j].score {
			return items[i].ts.After(items[j].ts)
		}
		return items[i].score > items[j].score
	})
	keep := items
	if len(items) > n {
		keep = items[:n]
	}
	// rebuild vectors/metadata
	newV := make([][]float32, 0, len(keep))
	newM := make([]PanelMeta, 0, len(keep))
	for _, it := range keep {
		v := make([]float32, len(p.Vectors[it.idx]))
		copy(v, p.Vectors[it.idx])
		newV = append(newV, v)
		newM = append(newM, p.Metadata[it.idx])
	}
	p.Vectors = newV
	p.Metadata = newM
	p.Version++
	latentPanelSize.WithLabelValues(p.SessionID).Set(float64(len(p.Vectors)))
}

// Export serializes the panel to a flat float32 slice for persistence (e.g., Redis).
// Format: [num_vectors, vector_dim, v1[0], v1[1], ..., v1[dim-1], v2[0], ...]
// Metadata not included (serialize separately if needed).
//
// Thread-safety: Caller must hold panel lock.
func (p *LatentPanel) Export() []float32 {
	// Update metrics
	instrumentExport()

	if len(p.Vectors) == 0 {
		return []float32{0, float32(p.VectorDim)} // Empty panel marker
	}

	// Header: [num_vectors, vector_dim]
	result := make([]float32, 2+len(p.Vectors)*p.VectorDim)
	result[0] = float32(len(p.Vectors))
	result[1] = float32(p.VectorDim)

	// Flatten vectors
	idx := 2
	for _, v := range p.Vectors {
		copy(result[idx:idx+p.VectorDim], v)
		idx += p.VectorDim
	}

	return result
}

// ApplyDecay attenuates all vectors and metadata scores by the provided factor (0<f<1).
// Older vectors therefore contribute less to future similarity calculations.
func (p *LatentPanel) ApplyDecay(factor float32) {
	if p == nil {
		return
	}
	if factor <= 0 || factor >= 1 {
		return
	}
	if len(p.Vectors) == 0 {
		return
	}
	start := time.Now()
	for i := range p.Vectors {
		vec := p.Vectors[i]
		for j := range vec {
			vec[j] *= factor
		}
		p.Metadata[i].Score *= factor
	}
	p.Version++
	latentPanelOpsTotal.WithLabelValues("decay").Inc()
	if latentPanelDecayDurationSeconds != nil {
		latentPanelDecayDurationSeconds.Observe(time.Since(start).Seconds())
	}
}

// PanelStore manages a session-keyed LRU cache of latent panels.
// Evicts least-recently-used panels when maxSize exceeded. Supports concurrent access.
//
// Typical configuration:
//   - maxSize: 1000 sessions (occupies ~35 MB with 32 vectors × 256 dims per panel)
//   - Capacity per panel: 64 vectors
//   - Vector dimension: 256-512 (configurable via LATENT_PANEL_DIM env)
//
// Integration with Redis:
//   - On eviction: Serialize panel to MessagePack, store under key "session:<id>:panel"
//   - On cache miss: Load from Redis if present
//   - TTL: 24 hours (configurable via PANEL_TTL_HOURS env)
type PanelStore struct {
	mu        sync.RWMutex
	panels    map[string]*list.Element // sessionID → LRU element (*panelEntry)
	lru       *list.List               // LRU list of *panelEntry
	maxSize   int                      // Maximum number of panels in memory
	hitCount  int64                    // Cache hits (for metrics)
	missCount int64                    // Cache misses (for metrics)
	persist   redisPersistence
	clock     func() time.Time
}

type redisPersistence struct {
	client    *redis.Client
	ttl       time.Duration
	timeout   time.Duration
	keyPrefix string
}

func (r redisPersistence) enabled() bool {
	return r.client != nil && r.ttl > 0
}

// panelEntry wraps a LatentPanel for LRU list storage.
type panelEntry struct {
	sessionID string
	panel     *LatentPanel
}

// NewPanelStore creates a new panel store with the specified capacity.
// Typical maxSize: 1000 sessions (~35 MB RAM).
// Panics if maxSize < 1.
func NewPanelStore(maxSize int, opts ...PanelStoreOption) *PanelStore {
	if maxSize < 1 {
		panic(fmt.Sprintf("invalid panel store maxSize: %d (must be >=1)", maxSize))
	}

	store := &PanelStore{
		panels:  make(map[string]*list.Element, maxSize),
		lru:     list.New(),
		maxSize: maxSize,
		clock:   time.Now,
		persist: redisPersistence{ttl: 24 * time.Hour, timeout: 500 * time.Millisecond, keyPrefix: "session"},
	}

	for _, opt := range opts {
		if opt != nil {
			opt(store)
		}
	}

	return store
}

// PanelStoreOption configures optional behaviour for the panel store.
type PanelStoreOption func(*PanelStore)

// WithRedisPersistence enables Redis-backed persistence for evicted panels.
// When ttl <= 0 a 24-hour default is used. Writes use a 500ms timeout by default.
func WithRedisPersistence(client *redis.Client, ttl time.Duration) PanelStoreOption {
	return func(store *PanelStore) {
		if client == nil {
			return
		}
		store.persist.client = client
		if ttl <= 0 {
			store.persist.ttl = 24 * time.Hour
		} else {
			store.persist.ttl = ttl
		}
	}
}

// WithPersistenceTimeout overrides the default Redis write timeout.
func WithPersistenceTimeout(timeout time.Duration) PanelStoreOption {
	return func(store *PanelStore) {
		if timeout > 0 {
			store.persist.timeout = timeout
		}
	}
}

// WithPersistenceKeyPrefix customises the Redis key prefix (default: "session").
func WithPersistenceKeyPrefix(prefix string) PanelStoreOption {
	return func(store *PanelStore) {
		trimmed := strings.TrimSpace(prefix)
		if trimmed != "" {
			store.persist.keyPrefix = trimmed
		}
	}
}

// WithClock overrides the time source used for timestamps (useful for tests).
func WithClock(clock func() time.Time) PanelStoreOption {
	return func(store *PanelStore) {
		if clock != nil {
			store.clock = clock
		}
	}
}

func (s *PanelStore) evictLRULocked() {
	oldest := s.lru.Back()
	if oldest == nil {
		return
	}

	oldEntry := oldest.Value.(*panelEntry)
	delete(s.panels, oldEntry.sessionID)
	s.lru.Remove(oldest)
	instrumentEviction()
	metrics.LatentPanelEvictionsTotal.Inc()

	if s.persist.enabled() {
		s.persistPanelLocked(oldEntry.panel)
	}

	latentPanelSize.DeleteLabelValues(oldEntry.sessionID)
}

func (s *PanelStore) persistKey(sessionID string) string {
	return fmt.Sprintf("%s:%s:panel", s.persist.keyPrefix, sessionID)
}

func (s *PanelStore) persistPanelLocked(panel *LatentPanel) {
	if panel == nil || !s.persist.enabled() {
		return
	}

	snapshot := newPanelSnapshot(panel)
	encoded, err := msgpack.Marshal(snapshot)
	if err != nil {
		logging.Logger.Sugar().Warnf("latent: failed to encode panel %s for persistence: %v", panel.SessionID, err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.persist.timeout)
	defer cancel()

	start := s.clock()
	if err := s.persist.client.Set(ctx, s.persistKey(panel.SessionID), encoded, s.persist.ttl).Err(); err != nil {
		logging.Logger.Sugar().Warnf("latent: failed to persist panel %s: %v", panel.SessionID, err)
		return
	}

	metrics.LatentPanelPersistDuration.Observe(time.Since(start).Seconds())
	metrics.LatentPanelPersistTotal.Inc()
}

func (s *PanelStore) hydratePanelLocked(sessionID string, fallbackCapacity, fallbackDim int) (*LatentPanel, bool) {
	if !s.persist.enabled() {
		return nil, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.persist.timeout)
	defer cancel()

	start := s.clock()
	data, err := s.persist.client.Get(ctx, s.persistKey(sessionID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false
	}
	if err != nil {
		logging.Logger.Sugar().Warnf("latent: failed to hydrate panel %s: %v", sessionID, err)
		return nil, false
	}

	var snapshot panelSnapshot
	if err := msgpack.Unmarshal(data, &snapshot); err != nil {
		logging.Logger.Sugar().Warnf("latent: failed to decode panel %s: %v", sessionID, err)
		return nil, false
	}

	panel := snapshot.toPanel(sessionID, fallbackCapacity, fallbackDim, s.clock)
	metrics.LatentPanelHydrateDuration.Observe(time.Since(start).Seconds())
	return panel, true
}

type panelSnapshot struct {
	SessionID string      `msgpack:"session_id"`
	Capacity  int         `msgpack:"capacity"`
	VectorDim int         `msgpack:"vector_dim"`
	Vectors   [][]float32 `msgpack:"vectors"`
	Metadata  []PanelMeta `msgpack:"metadata"`
	Created   time.Time   `msgpack:"created"`
	Updated   time.Time   `msgpack:"updated"`
	Version   int         `msgpack:"version"`
}

func newPanelSnapshot(panel *LatentPanel) panelSnapshot {
	return panelSnapshot{
		SessionID: panel.SessionID,
		Capacity:  panel.Capacity,
		VectorDim: panel.VectorDim,
		Vectors:   panel.Vectors,
		Metadata:  panel.Metadata,
		Created:   panel.Created,
		Updated:   panel.Updated,
		Version:   panel.Version,
	}
}

func (ps panelSnapshot) toPanel(sessionID string, fallbackCapacity, fallbackDim int, clock func() time.Time) *LatentPanel {
	capacity := fallbackCapacity
	if ps.Capacity > 0 {
		capacity = ps.Capacity
	}
	vectorDim := fallbackDim
	if ps.VectorDim > 0 {
		vectorDim = ps.VectorDim
	}

	panel := &LatentPanel{
		SessionID: sessionID,
		Vectors:   ps.Vectors,
		Metadata:  ps.Metadata,
		Capacity:  capacity,
		VectorDim: vectorDim,
		Created:   ps.Created,
		Updated:   ps.Updated,
		Version:   ps.Version,
	}

	if panel.Created.IsZero() {
		panel.Created = clock()
	}
	if panel.Updated.IsZero() {
		panel.Updated = panel.Created
	}

	return panel
}

// GetOrCreate retrieves an existing panel or creates a new one if absent.
// Moves panel to front of LRU on access (marks as recently used).
// Evicts least-recently-used panel if cache full.
//
// Thread-safe: Acquires exclusive lock during update.
func (s *PanelStore) GetOrCreate(sessionID string, capacity, vectorDim int) *LatentPanel {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check cache
	if elem, ok := s.panels[sessionID]; ok {
		s.lru.MoveToFront(elem)
		s.hitCount++
		metrics.LatentPanelCacheHits.Inc()
		return elem.Value.(*panelEntry).panel
	}

	// Cache miss: Create new panel
	s.missCount++
	metrics.LatentPanelCacheMisses.Inc()

	panel, hydrated := s.hydratePanelLocked(sessionID, capacity, vectorDim)
	if panel == nil {
		panel = NewLatentPanel(sessionID, capacity, vectorDim)
		panel.Created = s.clock()
		panel.Updated = panel.Created
	}
	latentPanelSize.WithLabelValues(sessionID).Set(float64(len(panel.Vectors)))

	entry := &panelEntry{sessionID: sessionID, panel: panel}

	// Evict LRU if at capacity
	if s.lru.Len() >= s.maxSize {
		s.evictLRULocked()
	}

	// Insert new panel
	elem := s.lru.PushFront(entry)
	s.panels[sessionID] = elem

	if hydrated {
		metrics.LatentPanelHydrateTotal.Inc()
	}

	return panel
}

// Get retrieves a panel without creating if absent.
// Returns ErrPanelNotFound if session not in cache.
// Moves panel to front of LRU on hit.
//
// Thread-safe: Acquires exclusive lock during update.
func (s *PanelStore) Get(sessionID string) (*LatentPanel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	elem, ok := s.panels[sessionID]
	if !ok {
		s.missCount++
		metrics.LatentPanelCacheMisses.Inc()
		return nil, ErrPanelNotFound
	}

	s.lru.MoveToFront(elem)
	s.hitCount++
	metrics.LatentPanelCacheHits.Inc()
	return elem.Value.(*panelEntry).panel, nil
}

// Update replaces an existing panel (used after modification outside store).
// Returns ErrPanelNotFound if session not in cache.
// Does NOT move to front of LRU (assume caller holds reference and accessed recently).
//
// Thread-safe: Acquires exclusive lock during update.
func (s *PanelStore) Update(sessionID string, panel *LatentPanel) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	elem, ok := s.panels[sessionID]
	if !ok {
		return ErrPanelNotFound
	}

	elem.Value.(*panelEntry).panel = panel
	latentPanelSize.WithLabelValues(sessionID).Set(float64(len(panel.Vectors)))
	return nil
}

// Stats returns cache statistics for monitoring.
// Thread-safe: Acquires read lock.
func (s *PanelStore) Stats() (size, maxSize int, hitRate float64) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	size = s.lru.Len()
	maxSize = s.maxSize
	total := s.hitCount + s.missCount
	if total > 0 {
		hitRate = float64(s.hitCount) / float64(total)
	}

	// Update metrics (outside lock to avoid recursion)
	defer instrumentCacheStats(size, hitRate)

	return size, maxSize, hitRate
}
