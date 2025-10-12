// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// worker_pico implements ultra-cheap latent operations for Latent Space Computing (LSC).
//
// This worker handles the "pico" tier operations in Fluxibri's latent reasoning pipeline:
//   - Panel building: Populate latent panel with Warp chunks + question embeddings
//   - k-NN hops: Navigate latent space via nearest neighbor search
//   - JL projection: Johnson-Lindenstrauss random projection for dimensionality reduction
//   - Clustering: Group similar latent vectors for summarization
//
// Performance characteristics:
//   - Ultra-low latency: ~100μs-1ms per operation
//   - Minimal memory: Operates on small latent panels (16-64 vectors × 256 dims)
//   - CPU-only: No GPU dependencies, runs on edge devices
//   - Stateless: All state managed in latent panel store
//
// Integration with LSC pipeline:
//
//	worker_pico → worker_micro (Perceiver-lite) → worker_small (refinement) → worker_big (polish)
//
// Research foundation: Coconut paper (Hao et al., 2024) latent reasoning + JL lemma for compression.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	grpcinsecure "google.golang.org/grpc/credentials/insecure"

	embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

func workerName() string {
	if n := viper.GetString("WORKER_NAME"); n != "" {
		return n
	}
	return "worker_pico"
}

func waitForBackchannel()                           { simpleworker.WaitClient() }
func sendBackchannelRequest(jobID, q string, k int) { simpleworker.SendRequest(jobID, q, k) }

// reference optional helper for optional backchannel usage
var _ = sendBackchannelRequest

// PicoJob represents a latent operation request for worker_pico.
type PicoJob struct {
	JobID      string    `json:"job_id"`
	SessionID  string    `json:"session_id"`
	Operation  string    `json:"operation"`  // "build_panel" | "knn_hop" | "project" | "cluster"
	Question   string    `json:"question"`   // For panel building
	TopK       int       `json:"top_k"`      // For retrieval/clustering
	TargetDim  int       `json:"target_dim"` // For projection
	PanelSize  int       `json:"panel_size"` // Panel capacity (default 64)
	VectorDim  int       `json:"vector_dim"` // Vector dimension (default 256)
	Iterations int       `json:"iterations"` // For iterative operations
	Timestamp  time.Time `json:"timestamp"`
}

// PicoResult represents the result of a latent operation.
type PicoResult struct {
	JobID     string      `json:"job_id"`
	SessionID string      `json:"session_id"`
	Operation string      `json:"operation"`
	Success   bool        `json:"success"`
	Result    interface{} `json:"result,omitempty"` // Operation-specific result
	Error     string      `json:"error,omitempty"`
	Duration  int64       `json:"duration_ns"`          // Operation duration in nanoseconds
	PanelSize int         `json:"panel_size,omitempty"` // Final panel size
	VectorDim int         `json:"vector_dim,omitempty"` // Vector dimension
	Timestamp time.Time   `json:"timestamp"`
}

// LatentOperations handles all pico-level latent space operations.
type LatentOperations struct {
	panelStore  *latent.PanelStore
	warpClient  pb.RetrieverClient
	embedClient embeddingpb.EmbeddingClient
	warpStore   *warpstore.Store
}

// NewLatentOperations creates a new latent operations handler.
func NewLatentOperations(panelStore *latent.PanelStore, warpClient pb.RetrieverClient, embedClient embeddingpb.EmbeddingClient) *LatentOperations {
	ops := &LatentOperations{
		panelStore:  panelStore,
		warpClient:  warpClient,
		embedClient: embedClient,
	}
	store, err := loadWarpStore()
	if err != nil {
		if !errors.Is(err, errWarpStoreDisabled) {
			logging.Logger.Sugar().Warnf("warp-store reuse disabled: %v", err)
		}
		return ops
	}
	logging.Logger.Sugar().Infow("warp-store vector reuse enabled", "vectors", len(store.Decode(0)))
	ops.warpStore = store
	return ops
}

// BuildPanel populates a latent panel with Warp chunks and question embedding.
// This is the entry point for latent reasoning - creates the initial context.
func (lo *LatentOperations) BuildPanel(ctx context.Context, job PicoJob) (*PicoResult, error) {
	start := time.Now()

	// Get or create latent panel for session
	panel := lo.panelStore.GetOrCreate(job.SessionID, job.PanelSize, job.VectorDim)
	if panel == nil {
		return &PicoResult{
			Success:  false,
			Error:    "failed to create/get latent panel",
			Duration: time.Since(start).Nanoseconds(),
		}, fmt.Errorf("panel creation failed")
	}

	// Retrieve top-k chunks from Warp-Core
	retrievalCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	chunks, err := lo.warpClient.Retrieve(retrievalCtx, &pb.RetrievalRequest{
		QueryText: job.Question,
		TopK:      int32(job.TopK),
	})
	cancel()

	if err != nil {
		return &PicoResult{
			Success:  false,
			Error:    fmt.Sprintf("warp retrieval failed: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	// Embed retrieved chunk contents in a batch and add them to the panel
	added := 0
	res := chunks.GetResults()
	fallback := latent.FallbackSummaryFromEnergy(chunks.GetEnergy())
	if len(res) > 0 {
		texts := make([]string, 0, len(res))
		ids := make([]string, 0, len(res))
		var warpVectors int
		for _, d := range res {
			docID := strings.TrimSpace(d.GetDocId())
			if vec, ok := lo.tryWarpVector(docID, job.VectorDim); ok {
				meta := latent.PanelMeta{
					Source:         "warp_chunk",
					Score:          0.8,
					Turn:           0,
					ChunkID:        docID,
					FallbackUsed:   fallback.Used,
					FallbackDetail: fallback.Detail,
				}
				if err := panel.Add(vec, meta); err != nil {
					logging.Logger.Sugar().Warnf("add warp vector %s: %v", docID, err)
				} else {
					added++
					warpVectors++
				}
				continue
			}
			if c := d.GetContent(); c != "" {
				texts = append(texts, c)
				ids = append(ids, docID)
			}
		}
		if len(texts) > 0 {
			embedCtx, cancelE := context.WithTimeout(ctx, 4*time.Second)
			batch, err := lo.embedClient.BatchEncode(embedCtx, &embeddingpb.BatchEmbedRequest{Texts: texts})
			cancelE()
			if err != nil {
				logging.Logger.Sugar().Warnf("batch embed failed: %v", err)
			} else {
				outs := batch.GetOutputs()
				for i := 0; i < len(outs) && i < len(ids); i++ {
					vec := outs[i].GetVector()
					if len(vec) != job.VectorDim {
						logging.Logger.Sugar().Warnf("chunk embedding dimension mismatch: got %d, expected %d (doc=%s)", len(vec), job.VectorDim, ids[i])
						continue
					}
					meta := latent.PanelMeta{
						Source:         "warp_chunk",
						Score:          0.8,
						Turn:           0,
						ChunkID:        ids[i],
						FallbackUsed:   fallback.Used,
						FallbackDetail: fallback.Detail,
					}
					if err := panel.Add(vec, meta); err != nil {
						logging.Logger.Sugar().Warnf("add chunk %s: %v", ids[i], err)
						continue
					}
					added++
				}
			}
		}
		if warpVectors > 0 {
			logging.Logger.Sugar().Debugw("added warp vectors to panel",
				"count", warpVectors,
				"session", job.SessionID,
			)
		}
	}

	// Add question embedding to panel
	if job.Question != "" {
		questionCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		questionResp, err := lo.embedClient.Encode(questionCtx, &embeddingpb.EmbedRequest{
			Text: job.Question,
		})
		cancel()

		if err == nil && len(questionResp.GetVector()) > 0 {
			meta := latent.PanelMeta{
				Source:    "question",
				Score:     1.0,
				Turn:      0,
				Timestamp: time.Now(),
			}

			// Ensure question embedding matches panel dimension
			questionVec := questionResp.GetVector()
			if len(questionVec) == job.VectorDim {
				panel.Add(questionVec, meta)
				added++
			} else {
				logging.Logger.Sugar().Warnf("question embedding dimension mismatch: got %d, expected %d",
					len(questionVec), job.VectorDim)
			}
		}
	}

	result := map[string]interface{}{
		"chunks_added": added,
		"panel_size":   len(panel.Vectors),
	}
	if lo.warpStore != nil {
		result["warp_store"] = "enabled"
	}

	return &PicoResult{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Result:    result,
		Duration:  time.Since(start).Nanoseconds(),
		PanelSize: len(panel.Vectors),
		VectorDim: job.VectorDim,
		Timestamp: time.Now(),
	}, nil
}

var errWarpStoreDisabled = errors.New("warp store path not configured")

func loadWarpStore() (*warpstore.Store, error) {
	viper.AutomaticEnv()
	path := strings.TrimSpace(viper.GetString("LATENT_WARP_STORE_PATH"))
	if path == "" {
		path = strings.TrimSpace(viper.GetString("WARP_STORE_PATH"))
	}
	if path == "" {
		path = config.WarpMetadataPath()
	}
	if path == "" {
		return nil, errWarpStoreDisabled
	}
	store, err := warpstore.Load(path)
	if err != nil {
		return nil, err
	}
	if store == nil || !store.IsLoaded() {
		return nil, fmt.Errorf("warp-store not ready: %w", warpstore.ErrNilStore)
	}
	return store, nil
}

func parseWarpDocID(docID string) (int, error) {
	trimmed := strings.TrimSpace(docID)
	if trimmed == "" {
		return 0, fmt.Errorf("empty doc id")
	}
	if !strings.HasPrefix(trimmed, "warp_") {
		return 0, fmt.Errorf("not a warp doc id: %s", docID)
	}
	value := strings.TrimPrefix(trimmed, "warp_")
	id, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid warp doc id %q: %w", docID, err)
	}
	if id < 0 {
		return 0, fmt.Errorf("invalid warp doc id %q: negative", docID)
	}
	return id, nil
}

func (lo *LatentOperations) tryWarpVector(docID string, expectDim int) ([]float32, bool) {
	if lo == nil || lo.warpStore == nil || !strings.HasPrefix(docID, "warp_") {
		return nil, false
	}
	id, err := parseWarpDocID(docID)
	if err != nil {
		logging.Logger.Sugar().Debugf("parse warp doc id %s: %v", docID, err)
		return nil, false
	}
	vec, err := lo.warpStore.GetVector(id)
	if err != nil {
		logging.Logger.Sugar().Debugf("warp vector fetch %s: %v", docID, err)
		return nil, false
	}
	if len(vec) != expectDim {
		logging.Logger.Sugar().Warnf("warp vector dimension mismatch: got %d, expected %d (doc=%s)", len(vec), expectDim, docID)
		return nil, false
	}
	return vec, true
}

// KNNHop performs k-nearest neighbor navigation in latent space.
// Useful for exploring related concepts or finding similar contexts.
func (lo *LatentOperations) KNNHop(ctx context.Context, job PicoJob) (*PicoResult, error) {
	start := time.Now()

	// Get panel for session
	panel, err := lo.panelStore.Get(job.SessionID)
	if err != nil {
		return &PicoResult{
			Success:  false,
			Error:    fmt.Sprintf("panel not found: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	if len(panel.Vectors) == 0 {
		return &PicoResult{
			Success:  false,
			Error:    "panel is empty",
			Duration: time.Since(start).Nanoseconds(),
		}, fmt.Errorf("empty panel")
	}

	// Use the most recent vector as query (or question if provided)
	var (
		queryVec         []float32
		usingPanelVector bool
	)
	if job.Question != "" {
		// Embed question for k-NN query
		questionCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		questionResp, err := lo.embedClient.Encode(questionCtx, &embeddingpb.EmbedRequest{
			Text: job.Question,
		})
		cancel()

		if err == nil {
			qv := questionResp.GetVector()
			if len(qv) == panel.VectorDim {
				queryVec = qv
			} else {
				logging.Logger.Sugar().Warnf("question embedding dimension mismatch: got %d, expected %d", len(qv), panel.VectorDim)
				queryVec = panel.Vectors[len(panel.Vectors)-1]
				usingPanelVector = true
			}
		} else {
			// Fallback to most recent panel vector
			logging.Logger.Sugar().Warnf("question embedding failed: %v; using last panel vector", err)
			queryVec = panel.Vectors[len(panel.Vectors)-1]
			usingPanelVector = true
		}
	} else {
		// Use most recent vector in panel
		queryVec = panel.Vectors[len(panel.Vectors)-1]
		usingPanelVector = true
	}

	// Perform k-NN within the panel (brute force for small panels)
	distances := make([]struct {
		index int
		dist  float32
	}, len(panel.Vectors))

	for i, vec := range panel.Vectors {
		distances[i].index = i
		distances[i].dist = cosineDistance(queryVec, vec)
	}

	// Sort by distance (ascending)
	sort.Slice(distances, func(i, j int) bool { return distances[i].dist < distances[j].dist })

	// Return top-k nearest neighbors (excluding self if query is from panel)
	maxNeighbors := len(distances)
	selfIndex := -1
	if usingPanelVector {
		selfIndex = len(panel.Vectors) - 1
		if maxNeighbors > 0 {
			maxNeighbors--
		}
	}

	k := job.TopK
	if k <= 0 {
		if maxNeighbors > 0 {
			if maxNeighbors < 5 {
				k = maxNeighbors
			} else {
				k = 5
			}
		} else {
			k = 0
		}
	}
	if k > maxNeighbors {
		k = maxNeighbors
	}

	neighbors := make([]map[string]interface{}, 0, k)
	if k > 0 {
		for _, candidate := range distances {
			if candidate.index == selfIndex {
				continue
			}
			neighbors = append(neighbors, map[string]interface{}{
				"index":    candidate.index,
				"distance": candidate.dist,
				"source":   panel.Metadata[candidate.index].Source,
				"score":    panel.Metadata[candidate.index].Score,
				"chunk_id": panel.Metadata[candidate.index].ChunkID,
			})
			if len(neighbors) == k {
				break
			}
		}
	}

	return &PicoResult{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Result: map[string]interface{}{
			"neighbors":    neighbors,
			"query_source": getQuerySource(queryVec, panel),
		},
		Duration:  time.Since(start).Nanoseconds(),
		PanelSize: len(panel.Vectors),
		VectorDim: job.VectorDim,
		Timestamp: time.Now(),
	}, nil
}

// Project performs Johnson-Lindenstrauss random projection for dimensionality reduction.
func (lo *LatentOperations) Project(ctx context.Context, job PicoJob) (*PicoResult, error) {
	start := time.Now()

	// Get panel for session
	panel, err := lo.panelStore.Get(job.SessionID)
	if err != nil {
		return &PicoResult{
			Success:  false,
			Error:    fmt.Sprintf("panel not found: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	if len(panel.Vectors) == 0 {
		return &PicoResult{
			Success:  false,
			Error:    "panel is empty",
			Duration: time.Since(start).Nanoseconds(),
		}, fmt.Errorf("empty panel")
	}

	// Perform JL projection
	projected, err := panel.Project(job.TargetDim)
	if err != nil {
		return &PicoResult{
			Success:  false,
			Error:    fmt.Sprintf("projection failed: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	// Update panel store with projected panel
	if err := lo.panelStore.Update(job.SessionID, projected); err != nil {
		logging.Logger.Sugar().Warnf("failed to update projected panel: %v", err)
	}

	return &PicoResult{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Result: map[string]interface{}{
			"original_dim":      job.VectorDim,
			"projected_dim":     job.TargetDim,
			"compression_ratio": float64(job.VectorDim) / float64(job.TargetDim),
		},
		Duration:  time.Since(start).Nanoseconds(),
		PanelSize: len(projected.Vectors),
		VectorDim: job.TargetDim,
		Timestamp: time.Now(),
	}, nil
}

// Cluster performs clustering on the latent panel for summarization.
func (lo *LatentOperations) Cluster(ctx context.Context, job PicoJob) (*PicoResult, error) {
	start := time.Now()

	// Get panel for session
	panel, err := lo.panelStore.Get(job.SessionID)
	if err != nil {
		return &PicoResult{
			Success:  false,
			Error:    fmt.Sprintf("panel not found: %v", err),
			Duration: time.Since(start).Nanoseconds(),
		}, err
	}

	if len(panel.Vectors) == 0 {
		return &PicoResult{
			Success:  false,
			Error:    "panel is empty",
			Duration: time.Since(start).Nanoseconds(),
		}, fmt.Errorf("empty panel")
	}

	// Perform clustering (k-means or centroid)
	k := job.TopK
	if k <= 0 {
		k = 1 // Default to centroid
	}

	clusters := panel.Summarize(k)

	return &PicoResult{
		JobID:     job.JobID,
		SessionID: job.SessionID,
		Operation: job.Operation,
		Success:   true,
		Result: map[string]interface{}{
			"clusters":     len(clusters),
			"centroid_dim": job.VectorDim,
		},
		Duration:  time.Since(start).Nanoseconds(),
		PanelSize: len(panel.Vectors),
		VectorDim: job.VectorDim,
		Timestamp: time.Now(),
	}, nil
}

// Process handles a pico job request.
func (lo *LatentOperations) Process(ctx context.Context, job PicoJob) (*PicoResult, error) {
	switch job.Operation {
	case "build_panel":
		return lo.BuildPanel(ctx, job)
	case "knn_hop":
		return lo.KNNHop(ctx, job)
	case "project":
		return lo.Project(ctx, job)
	case "cluster":
		return lo.Cluster(ctx, job)
	default:
		return &PicoResult{
			JobID:     job.JobID,
			SessionID: job.SessionID,
			Operation: job.Operation,
			Success:   false,
			Error:     fmt.Sprintf("unknown operation: %s", job.Operation),
		}, fmt.Errorf("unknown operation: %s", job.Operation)
	}
}

// Helper functions

// cosineDistance computes cosine distance between two vectors.
func cosineDistance(a, b []float32) float32 {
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

// getQuerySource determines if query vector came from panel or external question.
func getQuerySource(queryVec []float32, panel *latent.LatentPanel) string {
	if len(panel.Vectors) == 0 {
		return "external"
	}

	// Check if query matches the last vector in panel
	lastVec := panel.Vectors[len(panel.Vectors)-1]
	if len(queryVec) == len(lastVec) {
		for i := 0; i < len(queryVec); i++ {
			if queryVec[i] != lastVec[i] {
				return "external"
			}
		}
		return "panel_last"
	}

	return "external"
}

// Global latent operations instance
var latentOps *LatentOperations

func RunE() error {
	if err := config.LoadAll(); err != nil {
		return fmt.Errorf("load env: %w", err)
	}
	if err := logging.InitFromEnv("info"); err != nil {
		return err
	}
	defer logging.Shutdown()
	defer waitForBackchannel()

	// Initialize latent panel store
	maxSessions := 1000
	if v := viper.GetString("LATENT_STORE_MAX_SESSIONS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxSessions = n
		}
	}
	panelStore := latent.NewPanelStore(maxSessions)

	// Setup gRPC clients for Warp and Embedder
	orchHost := viper.GetString("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost"
	}
	orchPort := viper.GetString("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000"
	}

	tlsCert := flag.String("tls-cert", "", "client certificate for the orchestrator")
	tlsKey := flag.String("tls-key", "", "client key for the orchestrator")
	caCert := flag.String("ca-cert", "", "CA certificate to verify the orchestrator")
	insecure := flag.Bool("insecure", false, "skip TLS certificate verification")
	enableStreaming := flag.Bool("enable-streaming", false, "enable Redis token streaming output")
	flag.Parse()
	workerutil.ApplyTLSFlags(tlsCert, tlsKey, caCert)

	if *tlsCert == "" {
		*tlsCert = config.GRPCCertFile()
	}
	if *tlsKey == "" {
		*tlsKey = config.GRPCKeyFile()
	}
	if *caCert == "" {
		*caCert = config.GRPCCAFile()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var creds credentials.TransportCredentials
	if *tlsCert != "" || *caCert != "" {
		tlsConf := &tls.Config{InsecureSkipVerify: *insecure}
		if *caCert != "" {
			caPEM, err := os.ReadFile(*caCert)
			if err != nil {
				return err
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("parse ca cert")
			}
			tlsConf.RootCAs = pool
		}
		if *tlsCert != "" && *tlsKey != "" {
			cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
			if err != nil {
				return err
			}
			tlsConf.Certificates = []tls.Certificate{cert}
		}
		creds = credentials.NewTLS(tlsConf)
	} else if *insecure {
		creds = nil
	} else {
		return fmt.Errorf("no TLS credentials; pass --insecure to disable verification")
	}

	// Connect to orchestrator
	orchTarget := orchHost + ":" + orchPort
	var dialOpts []grpc.DialOption
	if creds != nil {
		dialOpts = append(dialOpts, grpc.WithTransportCredentials(creds))
	} else {
		dialOpts = append(dialOpts, grpc.WithTransportCredentials(grpcinsecure.NewCredentials()))
	}
	conn, err := grpc.Dial(orchTarget, dialOpts...)
	if err != nil {
		return fmt.Errorf("grpc dial: %w", err)
	}
	defer conn.Close()

	warpClient := pb.NewRetrieverClient(conn)
	embedClient := embeddingpb.NewEmbeddingClient(conn)

	// Initialize latent operations
	latentOps = NewLatentOperations(panelStore, warpClient, embedClient)

	opt := simpleworker.Options{
		Name:            workerName(),
		ModelEnv:        "LATENT_MODEL_PATH", // Use latent model path for pico tier
		AltModelEnv:     "",
		QueueEnv:        "JOB_QUEUE_PICO",
		DefaultQueue:    "jobs.pico",
		Creds:           creds,
		Tier:            "pico",
		Models:          []string{},
		EnableStreaming: *enableStreaming,
	}
	if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
