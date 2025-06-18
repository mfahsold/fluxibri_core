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

type stubBackclient struct{ docs []*pb.Document }

func (s stubBackclient) Request(ctx context.Context, req *pb.BackchannelRequest) (*pb.BackchannelResponse, error) {
	return &pb.BackchannelResponse{JobId: req.GetJobId(), Results: s.docs}, nil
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

func TestMultiStepSearchBackchannel(t *testing.T) {
	base := []*pb.Document{{Content: "a"}}
	extra := []*pb.Document{{Content: "c"}}
	p := &Planner{
		Retriever:  stubRetriever{docs: base},
		Backclient: stubBackclient{docs: extra},
	}

	res, err := p.MultiStepSearch(context.Background(), "job", "foo", 1)
	if err != nil {
		t.Fatalf("MultiStepSearch: %v", err)
	}
	if len(res) != 2 || res[1].GetContent() != "c" {
		t.Fatalf("unexpected results %v", res)
	}
}
