//go:build qdrant

package retriever

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/mfahsold/llm_local/pkg/logging"
	"os"
	"strings"

	qdrant "github.com/qdrant/go-client/qdrant"
	"google.golang.org/grpc"

	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// qdrantBackend talks to a Qdrant vector database over gRPC.
type qdrantBackend struct {
	client   qdrant.PointsServiceClient
	embedder llmservice.Service
}

func newQdrantBackend() Backend {
	addr := os.Getenv("QDRANT_GRPC_ADDR")
	if addr == "" {
		addr = "localhost:6334"
	}
	conn, err := grpc.Dial(addr, grpc.WithInsecure())
	if err != nil {
		logging.Logger.Sugar().Errorf("qdrant dial: %v", err)
		return nil
	}

	var embedder llmservice.Service
	if strings.ToLower(os.Getenv("FLUXIBRI_BACKEND")) == "llama-server" {
		embedder, err = llmservice.NewFromEnv("")
		if err != nil {
			logging.Logger.Sugar().Errorf("qdrant embedder: %v", err)
		}
	}
	return &qdrantBackend{client: qdrant.NewPointsServiceClient(conn), embedder: embedder}
}

func (b *qdrantBackend) Search(query string, topK int) ([]*pb.Document, error) {
	if b.embedder == nil {
		return nil, fmt.Errorf("qdrant embedder missing")
	}
	vec, err := b.embedder.Embed(query)
	if err != nil {
		return nil, err
	}
	if topK <= 0 {
		topK = 5
	}
	req := &qdrant.SearchPointsRequest{
		CollectionName: "fluxibri_docs",
		Vector:         vec,
		Limit:          uint64(topK),
		WithPayload:    &qdrant.WithPayloadSelector{Selector: &qdrant.WithPayloadSelector_Enable{Enable: true}},
	}
	resp, err := b.client.Search(context.Background(), req)
	if err != nil {
		return nil, err
	}
	out := make([]*pb.Document, len(resp.Result))
	for i, p := range resp.Result {
		id := fmt.Sprintf("%v", p.Id.GetNum())
		text, _ := p.Payload["text"].(string)
		meta, _ := json.Marshal(p.Payload)
		out[i] = &pb.Document{DocId: id, Content: text, Metadata: string(meta)}
	}
	return out, nil
}
