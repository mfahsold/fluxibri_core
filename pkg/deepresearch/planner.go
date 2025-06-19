package deepresearch

import (
	"context"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// BackchannelRequester abstracts the backchannel RPC used by MultiStepSearch.
// It is intentionally small so callers can provide custom implementations.
type BackchannelRequester interface {
	Request(ctx context.Context, req *pb.BackchannelRequest) (*pb.BackchannelResponse, error)
}

// Planner orchestrates multi-step retrieval loops.
type Planner struct {
	Retriever  pb.RetrieverClient
	Backclient BackchannelRequester
}

// MultiStepSearch retrieves documents from the primary index and, when a
// Backclient is available, merges its results from the backchannel. Future work
// may rerank once CTX-16 and CTX-17 land.
func (p *Planner) MultiStepSearch(ctx context.Context, jobID, query string, topK int32) ([]*pb.Document, error) {
	if topK <= 0 {
		topK = 5
	}
	resp, err := p.Retriever.Retrieve(ctx, &pb.RetrievalRequest{QueryText: query, TopK: topK})
	if err != nil {
		return nil, err
	}
	docs := resp.GetResults()

	if p.Backclient != nil {
		bcResp, err := p.Backclient.Request(ctx, &pb.BackchannelRequest{JobId: jobID, QueryText: query})
		if err != nil {
			return nil, err
		}
		docs = append(docs, bcResp.GetResults()...)
	}

	return docs, nil
}
