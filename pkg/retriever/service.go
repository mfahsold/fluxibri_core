package retriever

import (
	"context"
	"encoding/json"
	"os"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// Service exposes a RediSearch index via gRPC.
type Service struct {
	pb.UnimplementedRetrieverServer
	idx *redisearch.Client
}

// NewService creates a retriever using environment variables.
// REDIS_RS_HOST/PORT override REDIS_HOST/PORT.
// RS_INDEX_NAME sets the RediSearch index name (default "emb_idx").
func NewService() *Service {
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
	return &Service{idx: redisearch.NewClient(addr, index)}
}

// Retrieve queries the RediSearch index and returns matching documents.
func (s *Service) Retrieve(ctx context.Context, req *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	topK := int(req.GetTopK())
	if topK <= 0 {
		topK = 5
	}
	q := redisearch.NewQuery(req.GetQueryText()).Limit(0, topK)
	docs, _, err := s.idx.Search(q)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	res := make([]*pb.Document, 0, len(docs))
	for _, d := range docs {
		text, _ := d.Properties["text"].(string)
		meta, _ := json.Marshal(d.Properties)
		res = append(res, &pb.Document{DocId: d.Id, Content: text, Metadata: string(meta)})
	}
	return &pb.RetrievalResponse{Results: res}, nil
}
