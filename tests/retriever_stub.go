//go:build smoke

package tests

import (
	"context"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

type stubRetriever struct {
	pb.UnimplementedRetrieverServer
}

func (stubRetriever) Retrieve(context.Context, *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{}, nil
}
