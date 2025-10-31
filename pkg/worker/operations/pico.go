// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package operations provides pico worker operations for ultra-lightweight tasks.
// This implements ultra-cheap latent operations for edge devices and CPU-only
// deployments, focusing on minimal resource usage and fast operations.
package operations

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	embeddingpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/embedding"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// PicoOperations implements WorkerOperations for ultra-lightweight latent operations.
// This handles CPU-only operations optimized for edge devices and minimal power usage.
type PicoOperations struct {
	// Core components
	panelStore  *latent.PanelStore
	warpClient  pb.RetrieverClient
	embedClient embeddingpb.EmbeddingClient
	warpStore   *warpstore.Store

	// Configuration
	config WorkerConfig
}

// NewPicoOperations creates a new pico operations handler.
func NewPicoOperations() *PicoOperations {
	return &PicoOperations{}
}

// Setup initializes the pico operations with minimal resource requirements.
func (p *PicoOperations) Setup(ctx context.Context, cfg WorkerConfig) error {
	p.config = cfg

	// Initialize latent panel store with minimal capacity
	maxSessions := 100 // Much smaller than other tiers
	if v := viper.GetString("LATENT_STORE_MAX_SESSIONS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxSessions = n
		}
	}
	p.panelStore = latent.NewPanelStore(maxSessions)

	// Connect to orchestrator for retrieval
	orchHost := viper.GetString("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost"
	}
	orchPort := viper.GetString("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000"
	}

	orchTarget := orchHost + ":" + orchPort
	conn, err := grpc.Dial(orchTarget, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("failed to connect to orchestrator: %w", err)
	}

	p.warpClient = pb.NewRetrieverClient(conn)
	p.embedClient = embeddingpb.NewEmbeddingClient(conn)

	// Load warp store for vector reuse (optional)
	store, err := p.loadWarpStore()
	if err != nil {
		logging.Logger.Sugar().Warnf("Warp store disabled: %v", err)
	} else {
		p.warpStore = store
		logging.Logger.Sugar().Infow("Warp store vector reuse enabled", "vectors", len(store.Decode(0)))
	}

	logging.Logger.Sugar().Infow("PicoOperations setup complete",
		"tier", cfg.Tier,
		"max_sessions", maxSessions,
		"has_warp_store", p.warpStore != nil,
	)

	return nil
}

// ProcessJob handles a pico job request for ultra-lightweight operations.
func (p *PicoOperations) ProcessJob(ctx context.Context, job Job) (*Result, error) {
	start := time.Now()

	// Validate job
	if err := ValidateJob(job); err != nil {
		return &Result{
			Success:   false,
			Error:     err.Error(),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	// Route to appropriate handler based on operation
	switch job.Operation {
	case "build_panel":
		return p.handleBuildPanel(ctx, job, start)
	case "knn_hop":
		return p.handleKNNHop(ctx, job, start)
	case "project":
		return p.handleProject(ctx, job, start)
	case "cluster":
		return p.handleCluster(ctx, job, start)
	default:
		return &Result{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     fmt.Sprintf("unknown operation: %s", job.Operation),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, ErrUnknownOperation
	}
}

// Shutdown cleans up pico operations resources.
func (p *PicoOperations) Shutdown(ctx context.Context) error {
	logging.Logger.Sugar().Debug("PicoOperations shutdown complete")
	return nil
}

// Operation handlers

func (p *PicoOperations) handleBuildPanel(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}
	question := job.GetPayloadString("question")
	topK := job.GetPayloadInt("top_k")
	if topK <= 0 {
		topK = 10 // default
	}

	// Get or create latent panel for session
	panel := p.panelStore.GetOrCreate(sessionID, 32, 256) // Minimal size for pico
	if panel == nil {
		return &Result{
			Success:   false,
			Error:     "failed to create/get latent panel",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, fmt.Errorf("panel creation failed")
	}

	// Retrieve chunks from Warp-Core with configurable timeout
	// Default: 3s (fast for pico tier), configurable via PICO_RETRIEVAL_TIMEOUT_SEC
	viper.SetDefault("PICO_RETRIEVAL_TIMEOUT_SEC", 3)
	retrievalCtx, cancel := context.WithTimeout(ctx, time.Duration(viper.GetInt("PICO_RETRIEVAL_TIMEOUT_SEC"))*time.Second)
	chunks, err := p.warpClient.Retrieve(retrievalCtx, &pb.RetrievalRequest{
		QueryText: question,
		TopK:      int32(topK),
	})
	cancel()

	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("warp retrieval failed: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	// Process retrieved chunks efficiently
	added := 0
	res := chunks.GetResults()
	for _, d := range res {
		docID := strings.TrimSpace(d.GetDocId())

		// Try warp store first for efficiency
		if vec, ok := p.tryWarpVector(docID, 256); ok {
			meta := latent.PanelMeta{
				Source:  "warp_chunk",
				Score:   0.8,
				Turn:    0,
				ChunkID: docID,
			}
			if err := panel.Add(vec, meta); err != nil {
				logging.Logger.Sugar().Warnf("Add warp vector %s: %v", docID, err)
			} else {
				added++
			}
			continue
		}

		// Fallback to embedding with configurable timeout
		// Default: 2s (fast for pico tier), configurable via PICO_EMBEDDING_TIMEOUT_SEC
		if c := d.GetContent(); c != "" {
			viper.SetDefault("PICO_EMBEDDING_TIMEOUT_SEC", 2)
			embedCtx, cancelE := context.WithTimeout(ctx, time.Duration(viper.GetInt("PICO_EMBEDDING_TIMEOUT_SEC"))*time.Second)
			batch, err := p.embedClient.BatchEncode(embedCtx, &embeddingpb.BatchEmbedRequest{Texts: []string{c}})
			cancelE()

			if err == nil && len(batch.GetOutputs()) > 0 {
				vec := batch.GetOutputs()[0].GetVector()
				if len(vec) == 256 { // Ensure correct dimension
					meta := latent.PanelMeta{
						Source:  "warp_chunk",
						Score:   0.8,
						Turn:    0,
						ChunkID: docID,
					}
					if err := panel.Add(vec, meta); err != nil {
						logging.Logger.Sugar().Warnf("Add chunk %s: %v", docID, err)
						continue
					}
					added++
				}
			}
		}
	}

	// Add question embedding with configurable timeout
	// Default: 1s (very fast for pico tier), configurable via PICO_QUESTION_TIMEOUT_SEC
	if question != "" {
		viper.SetDefault("PICO_QUESTION_TIMEOUT_SEC", 1)
		questionCtx, cancel := context.WithTimeout(ctx, time.Duration(viper.GetInt("PICO_QUESTION_TIMEOUT_SEC"))*time.Second)
		questionResp, err := p.embedClient.Encode(questionCtx, &embeddingpb.EmbedRequest{
			Text: question,
		})
		cancel()

		if err == nil && len(questionResp.GetVector()) > 0 {
			questionVec := questionResp.GetVector()
			if len(questionVec) == 256 {
				meta := latent.PanelMeta{
					Source:    "question",
					Score:     1.0,
					Turn:      0,
					Timestamp: time.Now(),
				}
				panel.Add(questionVec, meta)
				added++
			}
		}
	}

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"chunks_added": added,
			"panel_size":   len(panel.Vectors),
			"warp_store":   p.warpStore != nil,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: 0.85, // High confidence for simple operations
		Timestamp:  time.Now(),
	}, nil
}

func (p *PicoOperations) handleKNNHop(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}
	topK := job.GetPayloadInt("top_k")
	if topK <= 0 {
		topK = 5 // Small default for pico
	}

	// Get panel for session
	panel, err := p.panelStore.Get(sessionID)
	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("panel not found: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	if len(panel.Vectors) == 0 {
		return &Result{
			Success:   false,
			Error:     "panel is empty",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, fmt.Errorf("empty panel")
	}

	// Use most recent vector as query
	queryVec := panel.Vectors[len(panel.Vectors)-1]

	// Perform efficient k-NN within the panel
	distances := make([]struct {
		index int
		dist  float32
	}, len(panel.Vectors))

	for i, vec := range panel.Vectors {
		distances[i].index = i
		distances[i].dist = p.cosineDistance(queryVec, vec)
	}

	// Sort by distance (ascending)
	sort.Slice(distances, func(i, j int) bool { return distances[i].dist < distances[j].dist })

	// Return top-k nearest neighbors (excluding self)
	maxNeighbors := len(distances) - 1
	if topK > maxNeighbors {
		topK = maxNeighbors
	}

	neighbors := make([]map[string]interface{}, 0, topK)
	for _, candidate := range distances {
		if candidate.index == len(panel.Vectors)-1 {
			continue // Skip self
		}
		neighbors = append(neighbors, map[string]interface{}{
			"index":    candidate.index,
			"distance": candidate.dist,
			"source":   panel.Metadata[candidate.index].Source,
			"score":    panel.Metadata[candidate.index].Score,
			"chunk_id": panel.Metadata[candidate.index].ChunkID,
		})
		if len(neighbors) == topK {
			break
		}
	}

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"neighbors":    neighbors,
			"query_source": "panel_last",
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: 0.9,
		Timestamp:  time.Now(),
	}, nil
}

func (p *PicoOperations) handleProject(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}
	targetDim := job.GetPayloadInt("target_dim")
	if targetDim <= 0 {
		targetDim = 128 // Default compression for pico
	}

	// Get panel for session
	panel, err := p.panelStore.Get(sessionID)
	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("panel not found: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	if len(panel.Vectors) == 0 {
		return &Result{
			Success:   false,
			Error:     "panel is empty",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, fmt.Errorf("empty panel")
	}

	// Perform efficient JL projection
	projected, err := panel.Project(targetDim)
	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("projection failed: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	// Update panel store with projected panel
	if err := p.panelStore.Update(sessionID, projected); err != nil {
		logging.Logger.Sugar().Warnf("Failed to update projected panel: %v", err)
	}

	compressionRatio := float64(256) / float64(targetDim) // Assuming original dim 256

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"original_dim":      256,
			"projected_dim":     targetDim,
			"compression_ratio": compressionRatio,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: 0.95,
		Timestamp:  time.Now(),
	}, nil
}

func (p *PicoOperations) handleCluster(ctx context.Context, job Job, start time.Time) (*Result, error) {
	sessionID := job.GetPayloadString("session_id")
	if sessionID == "" {
		sessionID = job.SessionID
	}
	k := job.GetPayloadInt("top_k")
	if k <= 0 {
		k = 1 // Default to centroid for pico
	}

	// Get panel for session
	panel, err := p.panelStore.Get(sessionID)
	if err != nil {
		return &Result{
			Success:   false,
			Error:     fmt.Sprintf("panel not found: %v", err),
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, err
	}

	if len(panel.Vectors) == 0 {
		return &Result{
			Success:   false,
			Error:     "panel is empty",
			Duration:  time.Since(start).Nanoseconds(),
			Timestamp: time.Now(),
		}, fmt.Errorf("empty panel")
	}

	// Perform efficient clustering (centroid-based for pico)
	clusters := panel.Summarize(k)

	return &Result{
		JobID:     job.JobID,
		SessionID: sessionID,
		Operation: job.Operation,
		Success:   true,
		Output: map[string]interface{}{
			"clusters":     len(clusters),
			"centroid_dim": 256,
		},
		Duration:   time.Since(start).Nanoseconds(),
		Confidence: 0.9,
		Timestamp:  time.Now(),
	}, nil
}

// Helper methods

// cosineDistance computes cosine distance between two vectors (efficient implementation)
func (p *PicoOperations) cosineDistance(a, b []float32) float32 {
	if len(a) != len(b) {
		return 1.0 // Maximum distance
	}

	var dot, normA, normB float32
	for i := 0; i < len(a); i++ {
		dot += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 1.0
	}

	// Cosine similarity to distance: (1 - similarity) / 2
	similarity := dot / (float32(math.Sqrt(float64(normA))) * float32(math.Sqrt(float64(normB))))
	return (1.0 - similarity) / 2.0
}

// tryWarpVector attempts to get a vector from warp store for efficiency
func (p *PicoOperations) tryWarpVector(docID string, expectDim int) ([]float32, bool) {
	if p.warpStore == nil || !strings.HasPrefix(docID, "warp_") {
		return nil, false
	}

	// Parse warp doc ID to get index
	parts := strings.Split(docID, "_")
	if len(parts) != 2 {
		return nil, false
	}

	id, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, false
	}

	vec, err := p.warpStore.GetVector(id)
	if err != nil {
		return nil, false
	}

	if len(vec) != expectDim {
		logging.Logger.Sugar().Warnf("Warp vector dimension mismatch: got %d, expected %d", len(vec), expectDim)
		return nil, false
	}

	return vec, true
}

// loadWarpStore loads the warp store for vector reuse
func (p *PicoOperations) loadWarpStore() (*warpstore.Store, error) {
	path := viper.GetString("LATENT_WARP_STORE_PATH")
	if path == "" {
		path = viper.GetString("WARP_STORE_PATH")
	}
	if path == "" {
		return nil, fmt.Errorf("warp store path not configured")
	}

	store, err := warpstore.Load(path)
	if err != nil {
		return nil, err
	}

	if store == nil || !store.IsLoaded() {
		return nil, fmt.Errorf("warp store not ready")
	}

	return store, nil
}
