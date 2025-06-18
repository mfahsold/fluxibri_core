package deepresearch

import (
	"context"
	"testing"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type stubRetriever struct{ docs []*pb.Document }

func (s stubRetriever) Retrieve(ctx context.Context, req *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{Results: s.docs}, nil
}

func TestMultiStepSearch(t *testing.T) {
	docs := []*pb.Document{{Content: "a"}, {Content: "b"}}
	p := &Planner{Retriever: stubRetriever{docs: docs}}
	res, err := p.MultiStepSearch(context.Background(), "job", "foo", 2)
	if err != nil {
		t.Fatalf("MultiStepSearch: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("expected 2 results, got %d", len(res))
	}
}
