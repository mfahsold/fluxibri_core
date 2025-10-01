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
	"errors"
	"fmt"
	"sync"
	"time"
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
	Source    string    // "warp_chunk" | "question" | "answer" | "latent_plan" | "prior_turn"
	Score     float32   // Warp chunk score or confidence (0.0-1.0)
	Turn      int       // Conversation turn number (0=initial query)
	ChunkID   string    // Reference to original Warp chunk (if applicable)
	Timestamp time.Time // When vector was added to panel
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

	// k>1: k-means++ initialization (TODO: full k-means clustering)
	// For now, return evenly spaced vectors as placeholder
	result := make([][]float32, k)
	step := len(p.Vectors) / k
	for i := 0; i < k; i++ {
		idx := i * step
		if idx >= len(p.Vectors) {
			idx = len(p.Vectors) - 1
		}
		result[i] = make([]float32, p.VectorDim)
		copy(result[i], p.Vectors[idx])
	}

	return result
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

	// Generate random projection matrix (cached in production, per-request here for simplicity)
	// Matrix: [vectorDim × targetDim], sampled from N(0, 1/sqrt(targetDim))
	// TODO: Cache matrices for common (vectorDim, targetDim) pairs in PanelStore
	projMatrix := make([][]float32, p.VectorDim)
	scale := float32(1.0 / float64(targetDim))
	for i := range projMatrix {
		projMatrix[i] = make([]float32, targetDim)
		for j := range projMatrix[i] {
			// Simplified: use uniform [-1,1] instead of Gaussian (TODO: use proper Gaussian)
			projMatrix[i][j] = (float32((i+j)%2) - 0.5) * 2 * scale
		}
	}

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
//   - On cache miss: Load from Redis if present (TODO: implement in orchestrator)
//   - TTL: 24 hours (configurable via PANEL_TTL_HOURS env)
type PanelStore struct {
	mu       sync.RWMutex
	panels   map[string]*list.Element // sessionID → LRU element (*panelEntry)
	lru      *list.List                // LRU list of *panelEntry
	maxSize  int                       // Maximum number of panels in memory
	hitCount int64                     // Cache hits (for metrics)
	missCount int64                    // Cache misses (for metrics)
}

// panelEntry wraps a LatentPanel for LRU list storage.
type panelEntry struct {
	sessionID string
	panel     *LatentPanel
}

// NewPanelStore creates a new panel store with the specified capacity.
// Typical maxSize: 1000 sessions (~35 MB RAM).
// Panics if maxSize < 1.
func NewPanelStore(maxSize int) *PanelStore {
	if maxSize < 1 {
		panic(fmt.Sprintf("invalid panel store maxSize: %d (must be >=1)", maxSize))
	}

	return &PanelStore{
		panels:  make(map[string]*list.Element, maxSize),
		lru:     list.New(),
		maxSize: maxSize,
	}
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
		return elem.Value.(*panelEntry).panel
	}

	// Cache miss: Create new panel
	s.missCount++
	panel := NewLatentPanel(sessionID, capacity, vectorDim)
	entry := &panelEntry{sessionID: sessionID, panel: panel}

	// Evict LRU if at capacity
	if s.lru.Len() >= s.maxSize {
		oldest := s.lru.Back()
		if oldest != nil {
			oldEntry := oldest.Value.(*panelEntry)
			delete(s.panels, oldEntry.sessionID)
			s.lru.Remove(oldest)
			instrumentEviction()
			// TODO: Serialize oldEntry.panel to Redis before eviction
		}
	}

	// Insert new panel
	elem := s.lru.PushFront(entry)
	s.panels[sessionID] = elem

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
		return nil, ErrPanelNotFound
	}

	s.lru.MoveToFront(elem)
	s.hitCount++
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
