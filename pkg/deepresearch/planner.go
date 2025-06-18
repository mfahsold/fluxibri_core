package deepresearch

import (
	"context"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// Planner orchestrates multi-step retrieval loops.
type Planner struct {
	Retriever  pb.RetrieverClient
	Backclient pb.BackchannelServiceClient
}

// MultiStepSearch performs a simple retrieval and returns the initial results.
// Future implementations will trigger additional backchannel requests and reranking
// once CTX-16 and CTX-17 land.
func (p *Planner) MultiStepSearch(ctx context.Context, jobID, query string, topK int32) ([]*pb.Document, error) {
	if topK <= 0 {
		topK = 5
	}
	resp, err := p.Retriever.Retrieve(ctx, &pb.RetrievalRequest{QueryText: query, TopK: topK})
	if err != nil {
		return nil, err
	}
	// TODO: integrate p.Backclient to fetch more context via the backchannel
	return resp.GetResults(), nil
}
