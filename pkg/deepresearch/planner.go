// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package deepresearch

import (
	"context"
	"sort"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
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
	Ranker     CrossEncoder
}

// CrossEncoder scores (query, document) pairs. A higher score means more
// relevant context. CTX-16 introduces a real model; tests use a stub.
type CrossEncoder interface {
	Score(ctx context.Context, query string, doc *pb.Document) (float32, error)
}

// MultiStepSearch retrieves documents from the primary index and, when a
// Backclient is available, merges its results from the backchannel. The planner
// issues a single backchannel request per call. If a CrossEncoder is set, the
// combined list is reranked (CTX-16) before returning.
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

	if p.Ranker != nil {
		type scoredDoc struct {
			d *pb.Document
			s float32
		}
		scored := make([]scoredDoc, len(docs))
		for i, d := range docs {
			score, err := p.Ranker.Score(ctx, query, d)
			if err != nil {
				return nil, err
			}
			scored[i] = scoredDoc{d: d, s: score}
		}
		sort.Slice(scored, func(i, j int) bool { return scored[i].s > scored[j].s })
		for i, sd := range scored {
			docs[i] = sd.d
		}
	}

	return docs, nil
}
