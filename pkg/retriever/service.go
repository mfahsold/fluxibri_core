package retriever

import (
	"context"
	"fmt"
	"github.com/mfahsold/llm_local/pkg/logging"
	"os"
	"path/filepath"
	"strings"

	json "github.com/goccy/go-json"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mfahsold/llm_local/pkg/embedding"
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/memvid"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// Service exposes a RediSearch index via gRPC.
// Backend abstracts the retrieval store.
type Backend interface {
	Search(query string, topK int) ([]*pb.Document, error)
}

// Service exposes a retrieval backend via gRPC.
type Service struct {
	pb.UnimplementedRetrieverServer
	backend Backend
}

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

func (b *redisBackend) Search(query string, topK int) ([]*pb.Document, error) {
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
	return res, nil
}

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
	if url := os.Getenv("PHI_MINI_ENDPOINT"); url != "" {
		svc := embedding.NewPhiMini(url)
		store.SetEmbedder(svc.Embed)
	} else if strings.ToLower(os.Getenv("FLUXIBRI_BACKEND")) == "llama-server" {
		svc, err := llmservice.NewFromEnv("")
		if err == nil {
			store.SetEmbedder(svc.Embed)
		} else {
			logging.Logger.Sugar().Errorf("memvid embedder init: %v", err)
		}
	}
	if _, err := os.Stat(vpath); err == nil {
		if err := store.Load(); err != nil {
			logging.Logger.Sugar().Errorf("memvid load failed: %v", err)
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

func (b *memvidBackend) Search(query string, topK int) ([]*pb.Document, error) {
	texts := b.store.Search(query, topK)
	res := make([]*pb.Document, len(texts))
	for i, t := range texts {
		res[i] = &pb.Document{DocId: fmt.Sprintf("%d", i), Content: t}
	}
	return res, nil
}

// NewService picks a backend based on CTX_STORE.
func NewService() *Service {
	switch os.Getenv("CTX_STORE") {
	case "memvid":
		return &Service{backend: newMemvidBackend()}
	case "warp":
		if b := newWarpBackend(); b != nil {
			return &Service{backend: b}
		}
		fallthrough
	case "qdrant":
		if b := newQdrantBackend(); b != nil {
			return &Service{backend: b}
		}
		fallthrough
	default:
		return &Service{backend: newRedisBackend()}
	}
}

// Retrieve queries the RediSearch index and returns matching documents.
func (s *Service) Retrieve(ctx context.Context, req *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	topK := int(req.GetTopK())
	if topK <= 0 {
		topK = 5
	}
	res, err := s.backend.Search(req.GetQueryText(), topK)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &pb.RetrievalResponse{Results: res}, nil
}
