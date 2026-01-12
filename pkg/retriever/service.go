// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package retriever provides document retrieval services for Fluxibri Core.
//
// This package implements high-performance document retrieval from multiple
// storage backends including RediSearch, Warp-Core, and Memvid. It provides
// a unified gRPC interface for document search with automatic fallback,
// health monitoring, and performance metrics collection.
//
// # Backend Support
//
// The retriever supports multiple document storage backends:
//   - RediSearch: Redis-based full-text search with vector similarity
//   - Warp-Core: High-performance vector indexing with SIMD optimizations
//   - Memvid: Video-based document storage with temporal search
//   - Qdrant: External vector database integration (planned)
//
// # Key Features
//
//   - Multi-Backend Fallback: Automatic failover between storage backends
//   - Health Monitoring: Continuous monitoring of backend availability
//   - Performance Metrics: Detailed latency and success rate tracking
//   - Energy Hints: Power consumption tracking for energy-aware scheduling
//   - Metadata Extraction: Rich document metadata and source information
//   - Context Propagation: Warp hints and query optimization metadata
//
// # Retrieval Pipeline
//
// The retrieval process follows this pipeline:
//  1. Query preprocessing and normalization
//  2. Backend selection and health checking
//  3. Parallel search across available backends
//  4. Result aggregation and deduplication
//  5. Metadata enrichment and source attribution
//  6. Energy consumption tracking and optimization
//
// # Configuration
//
// Backend selection is controlled by CTX_STORE environment variable:
//   - "warp": Warp-Core (default, with fallbacks to memvid and redis)
//   - "memvid": Memvid (with redis fallback)
//   - "redis": Redis only (legacy mode)
//   - "redis_only": Redis only (explicit)
//
// # Usage
//
//	// Create retriever service with automatic backend selection
//	svc := retriever.NewService()
//
//	// Retrieve documents with energy tracking
//	response, err := svc.Retrieve(ctx, &pb.RetrievalRequest{
//	    QueryText: "machine learning algorithms",
//	    TopK: 10,
//	})
//
//	// Access results with metadata
//	for _, doc := range response.Results {
//	    fmt.Printf("Document: %s\n", doc.Content)
//	    fmt.Printf("Source: %s\n", doc.Metadata)
//	}
//
//	// Check energy consumption
//	if response.Energy != nil {
//	    fmt.Printf("Energy: %f joules\n", response.Energy.Joules)
//	}
package retriever

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	json "github.com/goccy/go-json"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"github.com/spf13/viper"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	embeddingpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/embedding"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/memvid"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// Service exposes a RediSearch index via gRPC.
// Backend abstracts the retrieval store.
type SearchResult struct {
	Documents []*pb.Document
	Energy    *pb.EnergyHint
}

type Backend interface {
	Search(ctx context.Context, query string, topK int) (*SearchResult, error)
	Name() string
}

// Service exposes a retrieval backend via gRPC.
type Service struct {
	pb.UnimplementedRetrieverServer
	embeddingpb.UnimplementedEmbeddingServer
	backends []Backend

	healthMu sync.RWMutex
	health   map[string]backendHealth
}

type backendHealth struct {
	healthy bool
	reason  string
	checked bool
}

type healthCheckBackend interface {
	HealthCheck(ctx context.Context) error
}

const (
	healthCheckInterval = 15 * time.Second
	healthCheckTimeout  = 3 * time.Second
)

var (
	warpBackendFactory    = newWarpBackend
	memvidBackendFactory  = newMemvidBackend
	redisBackendFactory   = newRedisBackend
	qdrantBackendFactory  = newQdrantBackend
	lancedbBackendFactory = newLanceDBBackend
)

// NewService creates a retriever using environment variables.
// REDIS_RS_HOST/PORT override REDIS_HOST/PORT.
// RS_INDEX_NAME sets the RediSearch index name (default "emb_idx").
// redisBackend implements Backend using RediSearch.
type redisBackend struct{ client *redisearch.Client }

func newRedisBackend() Backend {
	host := viper.GetString("REDIS_RS_HOST")
	if host == "" {
		host = viper.GetString("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := viper.GetString("REDIS_RS_PORT")
	if port == "" {
		port = viper.GetString("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	idxName := viper.GetString("RS_INDEX_NAME")
	if idxName == "" {
		idxName = "emb_idx"
	}
	addr := host + ":" + port
	return &redisBackend{client: redisearch.NewClient(addr, idxName)}
}

func (b *redisBackend) Search(_ context.Context, query string, topK int) (*SearchResult, error) {
	q := redisearch.NewQuery(query).Limit(0, topK)
	docs, _, err := b.client.Search(q)
	if err != nil {
		return nil, err
	}
	res := make([]*pb.Document, 0, len(docs))
	for _, d := range docs {
		text, _ := d.Properties["text"].(string)
		meta, _ := json.Marshal(d.Properties)
		res = append(res, &pb.Document{DocId: d.Id, Content: text, Metadata: string(meta)})
	}
	return &SearchResult{Documents: res}, nil
}

func (b *redisBackend) Name() string { return "redissearch" }

// memvidBackend wraps the Go memvid store.
type memvidBackend struct{ store *memvid.Store }

func newMemvidBackend() Backend {
	dir := viper.GetString("CTX_DOC_DIR")
	if dir == "" {
		dir = "context_builder/documents"
	}
	vpath := viper.GetString("MEMVID_PATH")
	if vpath == "" {
		vpath = filepath.Join(dir, "memvid.mp4")
	}
	store := memvid.NewStore(dir, vpath)

	// Use lazy embedder initialization to avoid startup race conditions with gRPC services.
	// The embedder will be initialized on first use (search/build) rather than at startup.
	store.SetEmbedderFactory(func() (func(string) ([]float64, error), error) {
		embedder, err := embedding.SelectEmbedder()
		if err == nil && embedder != nil {
			logging.Logger.Sugar().Infof("🎯 Lazy embedder initialized: %s (%s)", embedder.Endpoint, embedder.Source)
			return embedder.Embed, nil
		}

		if errors.Is(err, embedding.ErrEnvEmbedderUnavailable) && strings.ToLower(viper.GetString("FLUXIBRI_BACKEND")) == "llama-server" {
			svc, svcErr := llmservice.NewFromEnv("")
			if svcErr == nil && svc != nil {
				logging.Logger.Sugar().Info("🎯 Lazy embedder initialized: llama-server fallback")
				return svc.Embed, nil
			}
			logging.Logger.Sugar().Warnf("memvid embedder init (llama-server fallback) failed: %v", svcErr)
			return nil, svcErr
		}

		if err != nil && !errors.Is(err, embedding.ErrEnvEmbedderUnavailable) {
			logging.Logger.Sugar().Warnf("memvid embedder init failed: %v", err)
			return nil, err
		}

		// No embedder configured
		return nil, embedding.ErrEnvEmbedderUnavailable
	})

	if _, err := os.Stat(vpath); err == nil {
		if err := store.Load(); err != nil {
			logging.Logger.Sugar().Errorf("memvid load failed: %v", err)
			if rebuildErr := store.Build(); rebuildErr != nil {
				logging.Logger.Sugar().Errorf("memvid rebuild failed after load error: %v", rebuildErr)
			} else {
				logging.Logger.Sugar().Info("memvid index rebuilt after load error")
			}
		}
	} else {
		if err := store.Build(); err != nil {
			logging.Logger.Sugar().Errorf("memvid build failed: %v", err)
		}
	}
	if !store.Loaded() {
		logging.Logger.Sugar().Warn("CTX-23: Memvid store unavailable, falling back to RedisSearch")
		return newRedisBackend()
	}
	return &memvidBackend{store: store}
}

func (b *memvidBackend) Search(_ context.Context, query string, topK int) (*SearchResult, error) {
	texts := b.store.Search(query, topK)
	res := make([]*pb.Document, len(texts))
	for i, t := range texts {
		res[i] = &pb.Document{DocId: fmt.Sprintf("%d", i), Content: t}
	}
	return &SearchResult{Documents: res}, nil
}

func (b *memvidBackend) Name() string { return "memvid" }

// lancedbBackend wraps the LanceDB retriever.
type lancedbBackend struct {
	retriever Backend
}

func newLanceDBBackend() Backend {
	uri := viper.GetString("LANCEDB_URI")
	if uri == "" {
		// Default to local file storage
		uri = viper.GetString("CTX_DOC_DIR")
		if uri == "" {
			uri = "context_builder/documents"
		}
		uri = filepath.Join(uri, "lancedb")
	}
	tableName := viper.GetString("LANCEDB_TABLE_NAME")
	if tableName == "" {
		tableName = "documents"
	}

	// Import the lancedb package
	lancedbRetriever, err := func() (Backend, error) {
		// Dynamic import to avoid compile-time dependency
		// This is a workaround until lancedb-go is stable
		return nil, fmt.Errorf("lancedb backend not yet implemented")
	}()

	if err != nil {
		logging.Logger.Sugar().Warnf("lancedb backend init failed: %v", err)
		return nil
	}

	return &lancedbBackend{retriever: lancedbRetriever}
}

func (b *lancedbBackend) Search(ctx context.Context, query string, topK int) (*SearchResult, error) {
	if b.retriever == nil {
		return nil, fmt.Errorf("lancedb backend not initialized")
	}
	return b.retriever.Search(ctx, query, topK)
}

func (b *lancedbBackend) Name() string { return "lancedb" }

// Encode computes vector embeddings for the given text using available backend embedders.
//
// This function attempts to compute embeddings using backends that support the embedding
// interface, falling back to the global embedding service if no backend provides embedding
// capabilities. It serves as a bridge between the retriever's document storage and the
// embedding computation services.
//
// Parameters:
//   - ctx: Context for cancellation and timeout handling
//   - req: Embedding request containing the text to embed
//
// Returns:
//   - *embeddingpb.EmbedResponse: Vector embedding as float32 slice
//   - error: Any error that occurred during embedding computation
//
// The function prioritizes:
//  1. Backend-specific embedders (e.g., Warp-Core with native embeddings)
//  2. Global embedding service (e.g., embed_server gRPC service)
//  3. Returns appropriate error if no embedding service is available
//
// Example:
//
//	response, err := retriever.Encode(ctx, &embeddingpb.EmbedRequest{
//	    Text: "machine learning algorithms",
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	embedding := response.Vector
//	fmt.Printf("Embedding dimension: %d\n", len(embedding))
func (s *Service) Encode(ctx context.Context, req *embeddingpb.EmbedRequest) (*embeddingpb.EmbedResponse, error) {
	// Try to use a backend that supports embedding first
	for _, backend := range s.backends {
		if embedder, ok := backend.(embedding.Embedder); ok {
			vec, err := embedder.Embed(req.Text)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "embedding failed: %v", err)
			}
			f32vec := make([]float32, len(vec))
			for i, v := range vec {
				f32vec[i] = float32(v)
			}
			return &embeddingpb.EmbedResponse{Vector: f32vec}, nil
		}
	}

	// If no backend supports embedding, use embedding.SelectEmbedder() to connect to embed_server
	embedder, err := embedding.SelectEmbedder()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "embedding service unavailable: %v", err)
	}
	if embedder == nil || embedder.Embed == nil {
		return nil, status.Error(codes.Unimplemented, "no embedding service available")
	}

	vec, err := embedder.Embed(req.Text)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "embedding failed: %v", err)
	}
	f32vec := make([]float32, len(vec))
	for i, v := range vec {
		f32vec[i] = float32(v)
	}
	return &embeddingpb.EmbedResponse{Vector: f32vec}, nil
}

// NewService creates a new retriever service with automatic backend selection based on configuration.
//
// This function initializes the document retrieval service by selecting appropriate
// storage backends based on the CTX_STORE environment variable. It supports multiple
// backend types with automatic fallback chains and health monitoring.
//
// Supported backend configurations:
//   - "warp": Warp-Core (default) with memvid and redis fallbacks
//   - "memvid": Memvid with redis fallback
//   - "redis": Redis only (legacy mode)
//   - "redis_only": Redis only (explicit)
//
// Returns:
//   - *Service: Configured retriever service with health monitoring
//
// Example:
//
//	service := retriever.NewService()
//	response, err := service.Retrieve(ctx, &pb.RetrievalRequest{
//	    QueryText: "machine learning",
//	    TopK: 10,
//	})
func NewService() *Service {
	backends := selectBackends()
	if len(backends) == 0 {
		logging.Logger.Sugar().Error("retriever backend selection returned no candidates; forcing redis fallback")
		if fallback := newRedisBackend(); fallback != nil {
			backends = []Backend{fallback}
		}
	}
	names := make([]string, 0, len(backends))
	for _, backend := range backends {
		if backend == nil {
			continue
		}
		names = append(names, backend.Name())
	}
	if len(names) == 0 {
		logging.Logger.Sugar().Warn("retriever backend list empty after filtering; defaulting to redissearch")
		if fallback := newRedisBackend(); fallback != nil {
			backends = []Backend{fallback}
			names = []string{fallback.Name()}
		}
	}
	logging.Logger.Sugar().Infof("retriever backend chain: %s", strings.Join(names, " -> "))
	svc := &Service{
		backends: backends,
		health:   make(map[string]backendHealth, len(backends)),
	}
	svc.startHealthMonitoring()
	return svc
}

func (s *Service) startHealthMonitoring() {
	if s == nil {
		return
	}
	for _, backend := range s.backends {
		if backend == nil {
			continue
		}
		hc, ok := backend.(healthCheckBackend)
		if !ok {
			continue
		}
		name := backend.Name()
		go s.monitorBackendHealth(name, hc)
	}
}

func (s *Service) monitorBackendHealth(name string, backend healthCheckBackend) {
	s.runHealthCheck(name, backend)
	ticker := time.NewTicker(healthCheckInterval)
	defer ticker.Stop()
	for range ticker.C {
		s.runHealthCheck(name, backend)
	}
}

func (s *Service) runHealthCheck(name string, backend healthCheckBackend) {
	ctx, cancel := context.WithTimeout(context.Background(), healthCheckTimeout)
	defer cancel()
	if err := backend.HealthCheck(ctx); err != nil {
		s.setBackendHealth(name, false, err.Error())
		return
	}
	s.setBackendHealth(name, true, "")
}

func (s *Service) setBackendHealth(name string, healthy bool, reason string) {
	s.healthMu.Lock()
	prev, ok := s.health[name]
	s.health[name] = backendHealth{healthy: healthy, reason: reason, checked: true}
	s.healthMu.Unlock()
	if !ok || prev.healthy != healthy || prev.reason != reason {
		if healthy {
			logging.Logger.Sugar().Infow("retriever backend health restored", "backend", name)
		} else {
			logging.Logger.Sugar().Warnw("retriever backend health degraded", "backend", name, "reason", reason)
		}
	}
}

func (s *Service) backendHealthy(name string) (bool, string, bool) {
	s.healthMu.RLock()
	state, ok := s.health[name]
	s.healthMu.RUnlock()
	if !ok || !state.checked {
		return true, "", false
	}
	return state.healthy, state.reason, true
}

func (s *Service) BatchEncode(ctx context.Context, req *embeddingpb.BatchEmbedRequest) (*embeddingpb.BatchEmbedResponse, error) {
	return nil, status.Error(codes.Unimplemented, "BatchEncode not implemented")
}

// Retrieve performs document retrieval across available backends with automatic fallback and health monitoring.
//
// This function implements the core retrieval pipeline, attempting to retrieve documents
// from each configured backend in order until successful results are found. It includes
// automatic fallback, health checking, performance metrics, and energy consumption tracking.
//
// Parameters:
//   - ctx: Context for cancellation and timeout handling
//   - req: Retrieval request containing query text and parameters
//
// Returns:
//   - *pb.RetrievalResponse: Retrieved documents with metadata and energy hints
//   - error: Any error that occurred during retrieval (no fallbacks available)
//
// The function automatically:
//   - Determines optimal TopK value from request or environment configuration
//   - Processes Warp hints from gRPC metadata for query optimization
//   - Attempts retrieval from each backend in the configured chain
//   - Tracks performance metrics and fallback behavior
//   - Aggregates energy consumption data across backend attempts
//   - Returns results from the first successful backend
//
// Example:
//
//	response, err := retriever.Retrieve(ctx, &pb.RetrievalRequest{
//	    QueryText: "machine learning algorithms",
//	    TopK: 10,
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	for _, doc := range response.Results {
//	    fmt.Printf("Document: %s\n", doc.Content)
//	}
func (s *Service) Retrieve(ctx context.Context, req *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	topK := int(req.GetTopK())
	if topK <= 0 {
		if v := strings.TrimSpace(viper.GetString("FLUXIBRI_RETRIEVER_TOPK")); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				topK = n
			}
		}
		if topK <= 0 {
			topK = 5
		}
	}
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if hints := extractWarpHintMetadata(md); len(hints) > 0 {
			ctx = contextWithWarpHints(ctx, hints)
		}
	}
	if len(s.backends) == 0 {
		logging.Logger.Sugar().Error("retriever service has no backends configured")
		return nil, status.Error(codes.Internal, "retriever backend unavailable")
	}
	var (
		lastErr        error
		aggregatedHint *pb.EnergyHint
	)
	for idx, backend := range s.backends {
		if backend == nil {
			continue
		}
		backendName := backend.Name()
		if healthy, reason, checked := s.backendHealthy(backendName); checked && !healthy {
			nextName := nextBackendName(s.backends, idx)
			if nextName != "" {
				logging.Logger.Sugar().Warnw("retriever skipping unhealthy backend", "backend", backendName, "reason", reason, "fallback", nextName)
				metrics.RetrieverFallbacks.WithLabelValues(backendName, nextName, "health").Inc()
				aggregatedHint = annotateFallbackHint(aggregatedHint, backendName, nextName, fmt.Sprintf("health:%s", reason))
				warnIfRedisFallback(backendName, nextName, "health")
				continue
			}
			logging.Logger.Sugar().Warnw("retriever using unhealthy backend due to lack of fallbacks", "backend", backendName, "reason", reason)
		}
		start := time.Now()
		res, err := backend.Search(ctx, req.GetQueryText(), topK)
		metrics.RetrieverLatencySeconds.WithLabelValues(backendName).Observe(time.Since(start).Seconds())
		if err != nil {
			nextName := nextBackendName(s.backends, idx)
			logging.Logger.Sugar().Warnf("retriever backend %s search failed: %v", backendName, err)
			if nextName != "" {
				metrics.RetrieverFallbacks.WithLabelValues(backendName, nextName, "error").Inc()
				aggregatedHint = annotateFallbackHint(aggregatedHint, backendName, nextName, "error")
				warnIfRedisFallback(backendName, nextName, "error")
			}
			lastErr = err
			continue
		}
		aggregatedHint = mergeEnergyHints(aggregatedHint, res)
		if res == nil || len(res.Documents) == 0 {
			nextName := nextBackendName(s.backends, idx)
			if nextName != "" {
				logging.Logger.Sugar().Infow("retriever fallback", "from", backendName, "to", nextName, "reason", "zero_results")
				metrics.RetrieverFallbacks.WithLabelValues(backendName, nextName, "zero_results").Inc()
				aggregatedHint = annotateFallbackHint(aggregatedHint, backendName, nextName, "zero_results")
				warnIfRedisFallback(backendName, nextName, "zero_results")
				continue
			}
			metrics.RetrieverZeroHits.WithLabelValues(backendName).Inc()
			if aggregatedHint != nil {
				return &pb.RetrievalResponse{Energy: aggregatedHint}, nil
			}
			return &pb.RetrievalResponse{}, nil
		}
		metrics.RetrieverSuccesses.WithLabelValues(backendName).Inc()
		return &pb.RetrievalResponse{Results: res.Documents, Energy: aggregatedHint}, nil
	}
	if lastErr != nil {
		return nil, status.Error(codes.Internal, lastErr.Error())
	}
	logging.Logger.Sugar().Infow("retriever exhausted backends without results")
	return &pb.RetrievalResponse{Energy: aggregatedHint}, nil
}

func selectBackends() []Backend {
	pref := strings.TrimSpace(strings.ToLower(viper.GetString("CTX_STORE")))
	var candidates []func() Backend

	// Respect explicit backend preference first
	switch pref {
	case "redissearch", "redis", "redis_only":
		// Explicit Redis preference - use only Redis
		candidates = []func() Backend{redisBackendFactory}
	case "memvid":
		// Explicit Memvid preference - try memvid, fallback to redis
		candidates = []func() Backend{memvidBackendFactory, redisBackendFactory}
	case "warp", "warp_core":
		// Explicit Warp-Core preference - try warp, fallback to memvid, then redis
		candidates = []func() Backend{warpBackendFactory, memvidBackendFactory, redisBackendFactory}
	case "lancedb":
		// Explicit LanceDB preference (v2 stack) - try lancedb, fallback to memvid, then redis
		candidates = []func() Backend{lancedbBackendFactory, memvidBackendFactory, redisBackendFactory}
	case "disable_warp", "no_warp":
		// Warp-Core explicitly disabled - use legacy backends only
		candidates = []func() Backend{memvidBackendFactory, redisBackendFactory}
	default:
		// Default: LanceDB is the new v2 stack default, with fallbacks to legacy backends
		// Note: Change this to lancedbBackendFactory once LanceDB is stable
		candidates = []func() Backend{warpBackendFactory, memvidBackendFactory, redisBackendFactory}
	}

	var backends []Backend
	for _, factory := range candidates {
		if factory == nil {
			continue
		}
		backend := factory()
		if backend == nil {
			continue
		}
		name := backend.Name()
		skip := false
		for _, existing := range backends {
			if existing != nil && existing.Name() == name {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		backends = append(backends, backend)
	}

	if len(backends) == 0 {
		if backend := redisBackendFactory(); backend != nil {
			backends = append(backends, backend)
		}
	}

	return backends
}

func nextBackendName(backends []Backend, idx int) string {
	for j := idx + 1; j < len(backends); j++ {
		if backends[j] != nil {
			return backends[j].Name()
		}
	}
	return ""
}

func mergeEnergyHints(base *pb.EnergyHint, res *SearchResult) *pb.EnergyHint {
	if res == nil || res.Energy == nil {
		return base
	}
	if base == nil {
		base = &pb.EnergyHint{
			Mode:         res.Energy.GetMode(),
			Joules:       res.Energy.GetJoules(),
			Detail:       res.Energy.GetDetail(),
			Refinement:   res.Energy.GetRefinement(),
			Fallbacks:    cloneFallbacks(res.Energy.GetFallbacks()),
			FallbackUsed: res.Energy.GetFallbackUsed(),
		}
		return base
	}
	if base.Mode == "" {
		base.Mode = res.Energy.GetMode()
	}
	if res.Energy.GetJoules() != 0 {
		base.Joules = res.Energy.GetJoules()
	}
	if res.Energy.GetRefinement() != 0 {
		base.Refinement = res.Energy.GetRefinement()
	}
	if detail := strings.TrimSpace(res.Energy.GetDetail()); detail != "" {
		if base.Detail != "" {
			base.Detail += "; "
		}
		base.Detail += detail
	}
	if res.Energy.GetFallbackUsed() {
		base.FallbackUsed = true
	}
	if traces := res.Energy.GetFallbacks(); len(traces) > 0 {
		base.Fallbacks = append(base.Fallbacks, cloneFallbacks(traces)...)
	}
	return base
}

func annotateFallbackHint(base *pb.EnergyHint, from, to, reason string) *pb.EnergyHint {
	if base == nil {
		base = &pb.EnergyHint{}
	}
	detail := fmt.Sprintf("fallback:%s->%s reason=%s", from, to, reason)
	if base.Detail != "" {
		base.Detail += "; "
	}
	base.Detail += detail
	base.FallbackUsed = true
	base.Fallbacks = append(base.Fallbacks, &pb.FallbackTrace{FromBackend: from, ToBackend: to, Reason: reason})
	return base
}

func cloneFallbacks(src []*pb.FallbackTrace) []*pb.FallbackTrace {
	if len(src) == 0 {
		return nil
	}
	out := make([]*pb.FallbackTrace, 0, len(src))
	for _, trace := range src {
		if trace == nil {
			continue
		}
		out = append(out, &pb.FallbackTrace{
			FromBackend: trace.GetFromBackend(),
			ToBackend:   trace.GetToBackend(),
			Reason:      trace.GetReason(),
		})
	}
	return out
}

func warnIfRedisFallback(from, to, reason string) {
	if strings.EqualFold(to, "redissearch") {
		logging.Logger.Sugar().Warnw("retriever degrading to redissearch", "from", from, "reason", reason)
	}
}
