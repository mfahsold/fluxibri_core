// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	json "github.com/goccy/go-json"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/memvid"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

// Service exposes a RediSearch index via gRPC.
// Backend abstracts the retrieval store.
type SearchResult struct {
	Documents []*pb.Document
	Energy    *pb.EnergyHint
}

type Backend interface {
	Search(query string, topK int) (*SearchResult, error)
	Name() string
}

// Service exposes a retrieval backend via gRPC.
type Service struct {
	pb.UnimplementedRetrieverServer
	backends []Backend
}

var (
	warpBackendFactory   = newWarpBackend
	memvidBackendFactory = newMemvidBackend
	redisBackendFactory  = newRedisBackend
	qdrantBackendFactory = newQdrantBackend
)

// NewService creates a retriever using environment variables.
// REDIS_RS_HOST/PORT override REDIS_HOST/PORT.
// RS_INDEX_NAME sets the RediSearch index name (default "emb_idx").
// redisBackend implements Backend using RediSearch.
type redisBackend struct{ client *redisearch.Client }

func newRedisBackend() Backend {
	host := os.Getenv("REDIS_RS_HOST")
	if host == "" {
		host = os.Getenv("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := os.Getenv("REDIS_RS_PORT")
	if port == "" {
		port = os.Getenv("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	index := os.Getenv("RS_INDEX_NAME")
	if index == "" {
		index = "emb_idx"
	}
	addr := host + ":" + port
	return &redisBackend{client: redisearch.NewClient(addr, index)}
}

func (b *redisBackend) Search(query string, topK int) (*SearchResult, error) {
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
	dir := os.Getenv("CTX_DOC_DIR")
	if dir == "" {
		dir = "context_builder/documents"
	}
	vpath := os.Getenv("MEMVID_PATH")
	if vpath == "" {
		vpath = filepath.Join(dir, "memvid.mp4")
	}
	store := memvid.NewStore(dir, vpath)
	if embedder, err := embedding.SelectEmbedder(); err == nil {
		logging.Logger.Sugar().Infof("memvid embedding via %s (%s)", embedder.Endpoint, embedder.Source)
		store.SetEmbedder(embedder.Embed)
	} else if errors.Is(err, embedding.ErrEnvEmbedderUnavailable) && strings.ToLower(os.Getenv("FLUXIBRI_BACKEND")) == "llama-server" {
		svc, err := llmservice.NewFromEnv("")
		if err == nil {
			store.SetEmbedder(svc.Embed)
		} else {
			logging.Logger.Sugar().Errorf("memvid embedder init: %v", err)
		}
	} else if err != nil && !errors.Is(err, embedding.ErrEnvEmbedderUnavailable) {
		logging.Logger.Sugar().Errorf("memvid embedder init: %v", err)
	}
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

func (b *memvidBackend) Search(query string, topK int) (*SearchResult, error) {
	texts := b.store.Search(query, topK)
	res := make([]*pb.Document, len(texts))
	for i, t := range texts {
		res[i] = &pb.Document{DocId: fmt.Sprintf("%d", i), Content: t}
	}
	return &SearchResult{Documents: res}, nil
}

func (b *memvidBackend) Name() string { return "memvid" }

// NewService picks a backend based on CTX_STORE.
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
	return &Service{backends: backends}
}

// Retrieve queries the RediSearch index and returns matching documents.
func (s *Service) Retrieve(ctx context.Context, req *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	topK := int(req.GetTopK())
	if topK <= 0 {
		if v := strings.TrimSpace(os.Getenv("FLUXIBRI_RETRIEVER_TOPK")); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				topK = n
			}
		}
		if topK <= 0 {
			topK = 5
		}
	}
	if len(s.backends) == 0 {
		logging.Logger.Sugar().Error("retriever service has no backends configured")
		return nil, status.Error(codes.Internal, "retriever backend unavailable")
	}
	var lastErr error
	for idx, backend := range s.backends {
		if backend == nil {
			continue
		}
		backendName := backend.Name()
		start := time.Now()
		res, err := backend.Search(req.GetQueryText(), topK)
		metrics.RetrieverLatencySeconds.WithLabelValues(backendName).Observe(time.Since(start).Seconds())
		if err != nil {
			nextName := nextBackendName(s.backends, idx)
			logging.Logger.Sugar().Warnf("retriever backend %s search failed: %v", backendName, err)
			if nextName != "" {
				metrics.RetrieverFallbacks.WithLabelValues(backendName, nextName, "error").Inc()
			}
			lastErr = err
			continue
		}
		if res == nil || len(res.Documents) == 0 {
			nextName := nextBackendName(s.backends, idx)
			if nextName != "" {
				logging.Logger.Sugar().Infow("retriever fallback", "from", backendName, "to", nextName, "reason", "zero_results")
				metrics.RetrieverFallbacks.WithLabelValues(backendName, nextName, "zero_results").Inc()
				continue
			}
			metrics.RetrieverZeroHits.WithLabelValues(backendName).Inc()
			if res != nil && res.Energy != nil {
				return &pb.RetrievalResponse{Energy: res.Energy}, nil
			}
			return &pb.RetrievalResponse{}, nil
		}
		metrics.RetrieverSuccesses.WithLabelValues(backendName).Inc()
		return &pb.RetrievalResponse{Results: res.Documents, Energy: res.Energy}, nil
	}
	if lastErr != nil {
		return nil, status.Error(codes.Internal, lastErr.Error())
	}
	logging.Logger.Sugar().Infow("retriever exhausted backends without results")
	return &pb.RetrievalResponse{}, nil
}

func selectBackends() []Backend {
	pref := strings.TrimSpace(strings.ToLower(os.Getenv("CTX_STORE")))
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
	case "disable_warp", "no_warp":
		// Warp-Core explicitly disabled - use legacy backends only
		candidates = []func() Backend{memvidBackendFactory, redisBackendFactory}
	default:
		// Default: Warp-Core is the new default, with fallbacks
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
