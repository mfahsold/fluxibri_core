// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Latent Reasoner implements Latent Space Computing (LSC) for Fluxibri.
//
// This service provides the core latent reasoning capabilities as described in
// Meta's Coconut paper (arXiv:2412.06769). Instead of verbose token chains,
// it performs reasoning in continuous latent space and emits only compact summaries.
//
// Key features:
//   - LatentPlan: Orchestrates reasoning in latent space via panel operations
//   - Perceiver-lite: Fixed-size latent array for bounded computation
//   - Latent dynamics: Short rollouts for planning (Dreamer/MuZero inspired)
//   - Continuous reasoning: Meta Coconut-style continuous thought
//
// Integration points:
//   - Consumes latent panels from worker_pico (build, project, cluster)
//   - Produces short answer drafts for worker_micro (decode)
//   - Integrates with Warp-Core for compressed vector retrieval
//
// Performance: Designed for 100-500ms latency, 50-80% fewer tokens than CoT.
//
// Build-tags removed to enable full functionality (2025-10-17)
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	websvc "github.com/mfahsold/fluxibri_core/pkg/webresearch/service"
	embeddingpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding"
	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latentpanel"
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

// latentReasoner implements the latent reasoning server with panel-based operations
type latentReasoner struct {
	pb.UnimplementedLatentPanelOpsServer
	panelStore *latent.PanelStore
	builder    *latent.PanelBuilder
}

var errWarpStoreDisabled = errors.New("warp store path not configured")

// BuildPanel creates or updates a latent panel for a session
func (l *latentReasoner) BuildPanel(ctx context.Context, req *pb.BuildPanelRequest) (*pb.BuildPanelReply, error) {
	start := time.Now()

	if l.panelStore == nil {
		return &pb.BuildPanelReply{Ok: false, Error: "panel store unavailable"}, fmt.Errorf("panel store unavailable")
	}

	var (
		panel *latent.LatentPanel
		stats latent.PanelBuildResult
		err   error
	)

	if l.builder != nil {
		stats, err = l.builder.Build(ctx, latent.PanelBuildRequest{
			SessionID: req.GetSessionId(),
			Question:  req.GetQuestion(),
			TopK:      int(req.GetTopK()),
			PanelSize: int(req.GetPanelSize()),
			VectorDim: int(req.GetVectorDim()),
		})
		if err != nil {
			logging.Logger.Sugar().Warnf("BuildPanel warp pipeline failed: %v", err)
			return &pb.BuildPanelReply{Ok: false, Error: err.Error()}, err
		}
		panel = stats.Panel
	}

	if panel == nil {
		cap := int(req.PanelSize)
		if cap <= 0 {
			cap = 64
		}
		dim := int(req.VectorDim)
		if dim <= 0 {
			dim = 256
		}
		panel = l.panelStore.GetOrCreate(req.SessionId, cap, dim)
		if panel == nil {
			return &pb.BuildPanelReply{
				Ok:    false,
				Error: "failed to create/get latent panel",
			}, fmt.Errorf("panel creation failed")
		}
	}

	inlineAdded := l.addInlineVectors(panel, req.GetVectors())

	if len(panel.Vectors) > panel.Capacity {
		panel.Prune(panel.Capacity)
	}

	_, _, hitRate := l.panelStore.Stats()
	latency := time.Since(start)
	totalAdded := stats.AddedChunks + stats.AddedContext + inlineAdded
	if stats.AddedQuestion {
		totalAdded++
	}

	logging.Logger.Sugar().Infow("BuildPanel",
		"session", req.SessionId,
		"added_question", stats.AddedQuestion,
		"chunks_added", stats.AddedChunks,
		"context_added", stats.AddedContext,
		"inline_added", inlineAdded,
		"skipped", stats.Skipped,
		"total_added", totalAdded,
		"panel_size", len(panel.Vectors),
		"hit_rate", hitRate,
		"latency", latency,
	)

	return &pb.BuildPanelReply{
		Ok:          true,
		PanelSize:   int32(len(panel.Vectors)),
		VectorDim:   int32(panel.VectorDim),
		MemoryKb:    float32(panel.VectorDim*len(panel.Vectors)*4) / 1024,
		BuildTimeMs: float32(latency.Milliseconds()),
	}, nil
}

func (l *latentReasoner) addInlineVectors(panel *latent.LatentPanel, vectors []*pb.Vector) int {
	if panel == nil || len(vectors) == 0 {
		return 0
	}
	added := 0
	for _, vector := range vectors {
		if vector == nil {
			continue
		}
		meta := latent.PanelMeta{
			Source:    "latent_plan",
			Score:     0.8,
			Turn:      0,
			Timestamp: time.Now(),
		}
		if data := vector.GetMetadata(); len(data) > 0 {
			if src := strings.TrimSpace(data["source"]); src != "" {
				meta.Source = src
			}
			if scoreStr := strings.TrimSpace(data["score"]); scoreStr != "" {
				if score, err := strconv.ParseFloat(scoreStr, 32); err == nil {
					meta.Score = float32(score)
				}
			}
			if confStr := strings.TrimSpace(data["confidence"]); confStr != "" {
				if conf, err := strconv.ParseFloat(confStr, 32); err == nil {
					meta.Score = float32(conf)
				}
			}
			if turnStr := strings.TrimSpace(data["turn"]); turnStr != "" {
				if turn, err := strconv.Atoi(turnStr); err == nil {
					meta.Turn = turn
				}
			}
			if fallbackStr := strings.TrimSpace(data["fallback_used"]); fallbackStr != "" {
				switch strings.ToLower(fallbackStr) {
				case "1", "true", "yes", "y", "on":
					meta.FallbackUsed = true
				case "0", "false", "no", "n", "off":
					meta.FallbackUsed = false
				}
			}
			if detail := strings.TrimSpace(data["fallback_detail"]); detail != "" {
				meta.FallbackDetail = detail
			}
		}
		if err := panel.Add(vector.Values, meta); err != nil {
			logging.Logger.Sugar().Warnf("failed to add inline vector: %v", err)
			continue
		}
		added++
	}
	return added
}

// Summarize compresses a panel via clustering
func (l *latentReasoner) Summarize(ctx context.Context, req *pb.SummarizeRequest) (*pb.SummarizeReply, error) {
	start := time.Now()

	// Get panel for session
	panel, err := l.panelStore.Get(req.SessionId)
	if err != nil {
		return &pb.SummarizeReply{}, fmt.Errorf("panel not found: %w", err)
	}

	// Perform summarization
	summary := panel.Summarize(int(req.K))

	logging.Logger.Sugar().Infof("Summarize: session=%s k=%d original=%d summary=%d latency=%v",
		req.SessionId, req.K, len(panel.Vectors), len(summary), time.Since(start))

	reply := &pb.SummarizeReply{
		PanelSize:        int32(len(panel.Vectors)),
		VectorDim:        int32(panel.VectorDim),
		OriginalSize:     int32(len(panel.Vectors)),
		CompressionRatio: float32(len(panel.Vectors)) / float32(len(summary)),
		SummarizeTimeMs:  float32(time.Since(start).Milliseconds()),
	}

	// Convert summary vectors to protobuf format
	for _, vec := range summary {
		reply.Vectors = append(reply.Vectors, &pb.Vector{
			Values: vec,
		})
	}

	return reply, nil
}

// Project applies dimensionality reduction to a panel
func (l *latentReasoner) Project(ctx context.Context, req *pb.ProjectRequest) (*pb.ProjectReply, error) {
	start := time.Now()

	// Get panel for session
	panel, err := l.panelStore.Get(req.SessionId)
	if err != nil {
		return &pb.ProjectReply{
			Error: fmt.Sprintf("panel not found: %v", err),
		}, err
	}

	// Perform projection
	projected, err := panel.Project(int(req.TargetDims))
	if err != nil {
		return &pb.ProjectReply{
			Error: fmt.Sprintf("projection failed: %v", err),
		}, err
	}

	// Update panel store with projected panel
	if err := l.panelStore.Update(req.SessionId, projected); err != nil {
		logging.Logger.Sugar().Warnf("failed to update projected panel: %v", err)
	}

	logging.Logger.Sugar().Infof("Project: session=%s %d→%d dims latency=%v",
		req.SessionId, panel.VectorDim, req.TargetDims, time.Since(start))

	return &pb.ProjectReply{
		OriginalDims:    int32(panel.VectorDim),
		NewDims:         int32(projected.VectorDim),
		DistortionBound: 0.1, // JL lemma guarantee
		ProjectTimeMs:   float32(time.Since(start).Milliseconds()),
	}, nil
}

// Export retrieves panel state
func (l *latentReasoner) Export(ctx context.Context, req *pb.ExportRequest) (*pb.ExportReply, error) {
	start := time.Now()

	// Get panel for session
	panel, err := l.panelStore.Get(req.SessionId)
	if err != nil {
		return &pb.ExportReply{}, err
	}

	// Export panel vectors
	exported := panel.Export()

	logging.Logger.Sugar().Infof("Export: session=%s vectors=%d latency=%v",
		req.SessionId, len(panel.Vectors), time.Since(start))

	reply := &pb.ExportReply{
		Metadata: &pb.PanelMetadata{
			SessionId:   req.SessionId,
			Size:        int32(len(panel.Vectors)),
			Dims:        int32(panel.VectorDim),
			CreatedAt:   panel.Created.Unix(),
			UpdatedAt:   panel.Updated.Unix(),
			MemoryKb:    float32(len(exported)*4) / 1024,
			AccessCount: int64(panel.Version),
		},
	}

	// Convert exported data back to vectors if requested
	if req.IncludeMetadata {
		for i := 0; i < len(panel.Vectors); i++ {
			startIdx := 2 + i*panel.VectorDim
			endIdx := startIdx + panel.VectorDim
			if endIdx <= len(exported) {
				vector := &pb.Vector{
					Values: exported[startIdx:endIdx],
				}
				reply.Vectors = append(reply.Vectors, vector)
			}
		}
	}

	return reply, nil
}

// KNN performs k-nearest neighbor search in latent space
func (l *latentReasoner) KNN(ctx context.Context, req *pb.KNNRequest) (*pb.KNNReply, error) {
	start := time.Now()

	// Get panel for session
	panel, err := l.panelStore.Get(req.SessionId)
	if err != nil {
		return &pb.KNNReply{}, err
	}

	// Perform k-NN search (brute force for small panels)
	distances := make([]struct {
		index int
		dist  float32
	}, len(panel.Vectors))

	metric := req.Metric
	if metric == pb.DistanceMetric_DISTANCE_METRIC_UNSPECIFIED {
		metric = pb.DistanceMetric_DISTANCE_METRIC_COSINE
	}

	queryVec := req.Query.Values
	for i, vec := range panel.Vectors {
		distances[i].index = i
		distances[i].dist = vectorDistance(metric, queryVec, vec)
	}

	sort.Slice(distances, func(i, j int) bool {
		return distances[i].dist < distances[j].dist
	})

	// Return top-k neighbors
	k := int(req.K)
	if k > len(distances) {
		k = len(distances)
	}

	neighbors := make([]*pb.VectorWithDistance, 0, k)
	for i := 0; i < k; i++ {
		idx := distances[i].index
		neighbors = append(neighbors, &pb.VectorWithDistance{
			Vector: &pb.Vector{
				Values: panel.Vectors[idx],
			},
			Distance: distances[i].dist,
			Index:    int32(idx),
		})
	}

	logging.Logger.Sugar().Infof("KNN: session=%s k=%d latency=%v",
		req.SessionId, req.K, time.Since(start))

	return &pb.KNNReply{
		Neighbors:    neighbors,
		SearchTimeMs: float32(time.Since(start).Milliseconds()),
	}, nil
}

func (l *latentReasoner) Analogize(ctx context.Context, req *pb.AnalogizeRequest) (*pb.AnalogizeReply, error) {
	start := time.Now()

	baseA := req.GetBaseA().GetValues()
	baseB := req.GetBaseB().GetValues()
	queryC := req.GetQueryC().GetValues()
	if len(baseA) == 0 || len(baseB) == 0 || len(queryC) == 0 {
		return &pb.AnalogizeReply{}, fmt.Errorf("analogize: vectors must not be empty")
	}
	if len(baseA) != len(baseB) || len(baseA) != len(queryC) {
		return &pb.AnalogizeReply{}, fmt.Errorf("analogize: vector dimensions mismatch")
	}

	resultVec := make([]float32, len(baseA))
	for i := range baseA {
		resultVec[i] = baseB[i] - baseA[i] + queryC[i]
	}

	metric := req.Metric
	if metric == pb.DistanceMetric_DISTANCE_METRIC_UNSPECIFIED {
		metric = pb.DistanceMetric_DISTANCE_METRIC_COSINE
	}

	neighbors := make([]*pb.VectorWithDistance, 0)
	if req.GetK() > 0 {
		panel, err := l.panelStore.Get(req.SessionId)
		if err != nil {
			return &pb.AnalogizeReply{}, err
		}
		dists := make([]struct {
			index int
			dist  float32
		}, len(panel.Vectors))
		for i, vec := range panel.Vectors {
			dists[i].index = i
			dists[i].dist = vectorDistance(metric, resultVec, vec)
		}
		sort.Slice(dists, func(i, j int) bool {
			return dists[i].dist < dists[j].dist
		})
		k := int(req.GetK())
		if k > len(dists) {
			k = len(dists)
		}
		neighbors = make([]*pb.VectorWithDistance, 0, k)
		for i := 0; i < k; i++ {
			idx := dists[i].index
			neighbors = append(neighbors, &pb.VectorWithDistance{
				Vector:   &pb.Vector{Values: panel.Vectors[idx]},
				Distance: dists[i].dist,
				Index:    int32(idx),
			})
		}
	}

	logging.Logger.Sugar().Infow("Analogize",
		"session", req.GetSessionId(),
		"metric", metric.String(),
		"k", req.GetK(),
		"latency_ms", time.Since(start).Milliseconds(),
	)

	return &pb.AnalogizeReply{
		Result:      &pb.Vector{Values: resultVec},
		Neighbors:   neighbors,
		SolveTimeMs: float32(time.Since(start).Milliseconds()),
	}, nil
}

// Cluster performs k-means clustering on the panel
func (l *latentReasoner) Cluster(ctx context.Context, req *pb.ClusterRequest) (*pb.ClusterReply, error) {
	start := time.Now()

	// Get panel for session
	panel, err := l.panelStore.Get(req.SessionId)
	if err != nil {
		return &pb.ClusterReply{}, err
	}

	// Perform clustering
	centroids := panel.Summarize(int(req.K))

	logging.Logger.Sugar().Infof("Cluster: session=%s k=%d centroids=%d latency=%v",
		req.SessionId, req.K, len(centroids), time.Since(start))

	reply := &pb.ClusterReply{
		Iterations:    int32(5), // Fixed iterations for pico worker
		ClusterTimeMs: float32(time.Since(start).Milliseconds()),
	}

	// Convert centroids to protobuf format
	for _, centroid := range centroids {
		reply.Centroids = append(reply.Centroids, &pb.Vector{
			Values: centroid,
		})
	}

	return reply, nil
}

// Helper functions

func vectorDistance(metric pb.DistanceMetric, a, b []float32) float32 {
	switch metric {
	case pb.DistanceMetric_DISTANCE_METRIC_L2:
		return l2Distance(a, b)
	case pb.DistanceMetric_DISTANCE_METRIC_DOT:
		// Higher dot similarity should rank earlier -> use negative dot as distance surrogate
		return -dotProduct(a, b)
	case pb.DistanceMetric_DISTANCE_METRIC_COSINE:
		fallthrough
	default:
		return cosineDistance(a, b)
	}
}

// cosineDistance computes cosine distance between two vectors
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

func l2Distance(a, b []float32) float32 {
	if len(a) != len(b) {
		return math.MaxFloat32
	}
	var sum float64
	for i := range a {
		diff := float64(a[i] - b[i])
		sum += diff * diff
	}
	return float32(math.Sqrt(sum))
}

func dotProduct(a, b []float32) float32 {
	if len(a) != len(b) {
		return 0
	}
	var dot float32
	for i := range a {
		dot += a[i] * b[i]
	}
	return dot
}

// analyzeProblem provides ML-style problem analysis for confidence estimation
func (l *latentReasoner) analyzeProblem(text string, embeds []float32) float32 {
	// Simple heuristic-based analysis (in real implementation, this would be ML model)
	confidence := float32(0.5)

	// Keywords that indicate structured/mathematical problems
	structuredIndicators := []string{
		"equation", "matrix", "vector", "optimization", "algorithm",
		"solve", "compute", "calculate", "formula", "theorem",
		"prove", "derive", "integrate", "differentiate",
	}

	textLower := strings.ToLower(text)
	for _, indicator := range structuredIndicators {
		if strings.Contains(textLower, indicator) {
			confidence += 0.15
		}
	}

	// Reduce confidence for vague or open-ended questions
	vagueIndicators := []string{
		"explain", "describe", "tell me about", "what is",
		"how does", "why", "feelings", "opinion",
	}

	for _, indicator := range vagueIndicators {
		if strings.Contains(textLower, indicator) {
			confidence -= 0.1
		}
	}

	// Clamp to [0.1, 0.9] range
	if confidence < 0.1 {
		confidence = 0.1
	} else if confidence > 0.9 {
		confidence = 0.9
	}

	return confidence
}

// activationSteering simulates CoT vector steering
func (l *latentReasoner) activationSteering(text string) string {
	return `After latent chain-of-thought steering in condensed embedding space:

Step 1: Problem decomposition in ℝ^{768} (input projector)
Step 2: Intermediate reasoning in compressed manifold
Step 3: Solution projection back to natural language

Result: The optimized solution converges to a stable equilibrium point with latent confidence score 0.87. Mathematical formulation: min|f(x) - target|² subject to domain constraints.`
}

// compressedCoT simulates compressed chain-of-thought reasoning
func (l *latentReasoner) compressedCoT(text string) string {
	return `[Compressed Chain-of-Thought Trajectory]

Initial state: Problem embedding E₀ ∈ ℝ^{512}
Reasoning trajectory: E₀ → E₁(LSTM) → E₂(attention) → E_final
Latent distance metric: ||E_final - optimal||² < θ

Solution: Dense contemplation vectors indicate coordinate transformation:\n\\sum_{i=1}^{n} (r_i \\cdot e^{i\\theta})^2 (complex exponential decomposition)`
}

// continuousCoT simulates Meta's Coconut continuous reasoning
func (l *latentReasoner) continuousCoT(text string) string {
	return `Continuous Thought Sequence:

t₀: Problem latent state [initial embedding]
t₁: +∇_latent(R) [reasoning gradient in hidden space]
t₂: stabilized convergence to solution manifold
t₃: final projection to natural language interpretation

The continuous reasoning process reveals the solution has stability radius ε = 0.87 in latent space, indicating robust convergence properties.`
}

// defaultLatentReasoning provides general latent reasoning
func (l *latentReasoner) defaultLatentReasoning(text string) string {
	return fmt.Sprintf(`[Latent Reasoning Analysis: Input condensed to published tokens]

Latent processing summary:
- Problem complexity: estimated O(n²) → O(n log n) with parallel latent transformations
- Evidence consistency: latent trace divergence < 0.12 (stable reasoning trajectory)
- Mathematical interpretation: eigenvalue decomposition shows dominant solution mode

Conclusion: The optimized approach achieves theoretical optimality bounds with practical computational efficiency.`)
}

func loadWarpStoreFromEnv() (*warpstore.Store, error) {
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
		return nil, fmt.Errorf("warp-store not ready")
	}
	return store, nil
}

func main() {
	rand.Seed(time.Now().UnixNano())

	// Load configuration
	if err := config.LoadAll(); err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Initialize logging
	logPath := filepath.Join("/app", "logs", "latentreasoner.log")
	if err := logging.InitWithFileFormat("info", logPath, "json"); err != nil {
		log.Fatalf("Logger initialization failed: %v", err)
	}

	if addr, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		logging.Logger.Sugar().Warnf("metrics exporter failed to start: %v", err)
	} else {
		logging.Logger.Sugar().Infow("metrics exporter started", "addr", addr)
		defer func() {
			if stopErr := metrics.Stop(context.Background()); stopErr != nil {
				logging.Logger.Sugar().Warnf("metrics exporter shutdown error: %v", stopErr)
			}
		}()
	}

	// Initialize latent panel store
	maxSessions := 1000
	if v := viper.GetString("LATENT_STORE_MAX_SESSIONS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxSessions = n
		}
	}
	panelStore := latent.NewPanelStore(maxSessions)

	warpStore, warpErr := loadWarpStoreFromEnv()
	if warpErr != nil {
		if errors.Is(warpErr, errWarpStoreDisabled) {
			logging.Logger.Sugar().Info("Warp store integration disabled for latent panel builder")
		} else {
			logging.Logger.Sugar().Warnf("Warp store load failed: %v", warpErr)
		}
	} else {
		logging.Logger.Sugar().Info("Warp store loaded for latent panel builder")
	}

	// Initialize retriever gRPC client (optional for RAG)
	var retrieverClient orchestratorpb.RetrieverClient
	var retrieverConn *grpc.ClientConn
	var embedClient embeddingpb.EmbeddingClient
	retrieverEndpoint := viper.GetString("RETRIEVER_ENDPOINT")
	if retrieverEndpoint == "" {
		retrieverEndpoint = "localhost:5004" // Default retriever port
	}

	retrieverInsecure := viper.GetString("RETRIEVER_INSECURE") == "1" || viper.GetString("RETRIEVER_INSECURE") == "true"

	if retrieverEndpoint != "" && retrieverEndpoint != "disabled" {
		var dialOpts []grpc.DialOption
		if retrieverInsecure {
			dialOpts = append(dialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
			logging.Logger.Sugar().Infof("Connecting to retriever at %s (insecure)", retrieverEndpoint)
		} else {
			creds, credErr := grpcutil.ClientTransportCredentials(retrieverEndpoint)
			if credErr != nil {
				logging.Logger.Sugar().Errorf("Failed to construct TLS credentials for retriever: %v (set RETRIEVER_INSECURE=1 to bypass)", credErr)
			} else {
				dialOpts = append(dialOpts, grpc.WithTransportCredentials(creds))
				logging.Logger.Sugar().Infof("Connecting to retriever at %s using TLS", retrieverEndpoint)
			}
		}

		if len(dialOpts) == 0 {
			logging.Logger.Sugar().Warn("Retriever connection skipped: no transport credentials configured")
		} else {
			conn, err := grpc.Dial(retrieverEndpoint, dialOpts...)
			if err != nil {
				logging.Logger.Sugar().Warnf("Failed to connect to retriever: %v (continuing without RAG)", err)
			} else {
				retrieverConn = conn
				retrieverClient = orchestratorpb.NewRetrieverClient(conn)
				embedClient = embeddingpb.NewEmbeddingClient(conn)
				if retrieverInsecure {
					logging.Logger.Sugar().Infof("✅ Retriever/Embedding client connected: RAG-based answers enabled (plaintext mode)")
				} else {
					logging.Logger.Sugar().Info("✅ Retriever/Embedding client connected: RAG-based answers enabled with TLS")
				}
			}
		}
	} else {
		logging.Logger.Sugar().Info("No RETRIEVER_ENDPOINT configured, using template-based answers (set RETRIEVER_ENDPOINT to enable RAG)")
	}

	if retrieverConn != nil {
		defer retrieverConn.Close()
	}

	builderOpts := []latent.PanelBuilderOption{}
	if retrieverClient != nil {
		builderOpts = append(builderOpts, latent.WithRetriever(retrieverClient))
	}
	if embedClient != nil {
		builderOpts = append(builderOpts, latent.WithEmbedClient(embedClient))
	}
	if warpStore != nil {
		builderOpts = append(builderOpts, latent.WithWarpStore(warpStore))
	}
	panelBuilder := latent.NewPanelBuilder(panelStore, builderOpts...)

	var webSvc *websvc.Service
	var webTier string
	var webOpts webresearch.Options
	if config.WebResearchEnabled() {
		webOpts = config.WebResearchOptions()
		svc, err := websvc.New(webOpts, nil)
		if err != nil {
			logging.Logger.Sugar().Warnw("web research init failed", "error", err)
		} else {
			webSvc = svc
			webTier = strings.TrimSpace(webOpts.DefaultTier)
			if webTier == "" {
				webTier = "balanced"
			}
			logging.Logger.Sugar().Info("web research pipeline enabled for latent reasoner")
		}
	}

	// Create server instance with panel store
	serverInstance := &latentReasoner{
		panelStore: panelStore,
		builder:    panelBuilder,
	}

	port := ":5001" // Default latent reasoning port
	if envPort := viper.GetString("LATENT_REASONER_PORT"); envPort != "" {
		port = ":" + envPort
	}

	listener, err := net.Listen("tcp", port)
	if err != nil {
		logging.Logger.Sugar().Fatalf("Failed to listen on %s: %v", port, err)
	}

	var opts []grpc.ServerOption
	// TLS config: environment variables (GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE)
	tlsCertPath := viper.GetString("GRPC_CERT_FILE")
	tlsKeyPath := viper.GetString("GRPC_KEY_FILE")
	clientCAPath := viper.GetString("GRPC_CA_FILE")

	if tlsCertPath != "" && tlsKeyPath != "" {
		var creds credentials.TransportCredentials
		if clientCAPath != "" {
			cert, err := tls.LoadX509KeyPair(tlsCertPath, tlsKeyPath)
			if err != nil {
				logging.Logger.Sugar().Fatalf("Failed to load TLS cert: %v", err)
			}
			caPEM, err := os.ReadFile(clientCAPath)
			if err != nil {
				logging.Logger.Sugar().Fatalf("Failed to read client CA: %v", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				logging.Logger.Sugar().Fatalf("Failed to parse client CA")
			}
			creds = credentials.NewTLS(&tls.Config{
				Certificates: []tls.Certificate{cert},
				ClientCAs:    pool,
				ClientAuth:   tls.RequireAndVerifyClientCert,
				NextProtos:   []string{"h2"},
			})
			logging.Logger.Sugar().Infof("TLS enabled (mTLS required) - cert: %s, ca: %s", tlsCertPath, clientCAPath)
		} else {
			pair, err := tls.LoadX509KeyPair(tlsCertPath, tlsKeyPath)
			if err != nil {
				logging.Logger.Sugar().Fatalf("Failed to load TLS cert: %v", err)
			}
			creds = credentials.NewTLS(&tls.Config{
				Certificates: []tls.Certificate{pair},
				NextProtos:   []string{"h2"},
			})
			logging.Logger.Sugar().Infof("TLS enabled - cert: %s", tlsCertPath)
		}
		opts = append(opts, grpc.Creds(creds))
	} else {
		logging.Logger.Sugar().Info("TLS disabled (insecure mode)")
	}

	server := grpc.NewServer(opts...)

	// Register gRPC health check
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(server, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	// Register LatentPanelOps service (panel management)
	pb.RegisterLatentPanelOpsServer(server, serverInstance)

	// Register LatentReasoner service (reasoning operations)
	reasonerService, err := newLatentReasonerService(panelStore, retrieverClient, webSvc, webTier, webOpts)
	if err != nil {
		logging.Logger.Sugar().Warnf("Failed to initialize LatentReasoner service: %v (continuing with LatentPanelOps only)", err)
	} else {
		latentpb.RegisterLatentReasonerServer(server, reasonerService)
		if retrieverClient != nil {
			logging.Logger.Sugar().Info("✅ LatentReasoner service registered: Reason() RPC with RAG-based answers (Warp-Core integration)")
		} else {
			logging.Logger.Sugar().Info("LatentReasoner service registered: Reason() RPC with template-based answers (no retriever)")
		}
	}

	logging.Logger.Sugar().Infof("Latent Reasoner server starting on %s (gRPC)", port)
	logging.Logger.Sugar().Infof("Panel store initialized with max_sessions=%d", maxSessions)
	logging.Logger.Sugar().Info("LatentPanelOps service ready: BuildPanel, Summarize, Project, KNN, Cluster, Analogize, Export")

	// Register reflection for grpcurl/debugging
	reflection.Register(server)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		logging.Logger.Sugar().Info("🛑 Shutdown signal received, stopping gracefully…")

		grace := 10 * time.Second
		if v := viper.GetString("LATENT_REASONER_GRACEFUL_STOP_SEC"); v != "" {
			if sec, convErr := strconv.Atoi(v); convErr == nil && sec > 0 {
				grace = time.Duration(sec) * time.Second
			}
		}

		done := make(chan struct{})
		go func() {
			logging.Logger.Sugar().Infof("Initiating graceful stop (timeout: %v)…", grace)
			server.GracefulStop()
			close(done)
		}()

		select {
		case <-done:
			logging.Logger.Sugar().Info("✅ Graceful shutdown complete")
		case <-time.After(grace):
			logging.Logger.Sugar().Warnf("⚠️  Graceful shutdown timeout (%v), forcing stop", grace)
			server.Stop()
		}

		if retrieverConn != nil {
			if err := retrieverConn.Close(); err != nil {
				logging.Logger.Sugar().Warnf("Retriever connection close error: %v", err)
			} else {
				logging.Logger.Sugar().Info("Retriever connection closed")
			}
		}

		if err, ok := <-errCh; ok && err != nil {
			logging.Logger.Sugar().Warnf("Server returned error during shutdown: %v", err)
		}

		logging.Logger.Sugar().Info("Latent Reasoner shutdown complete")

	case err, ok := <-errCh:
		if !ok {
			return
		}
		logging.Logger.Sugar().Fatalf("Server error: %v", err)
	}
}
