// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package deepresearch

import (
	"context"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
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

type stubRanker struct{ scores map[string]float32 }

func (s stubRanker) Score(ctx context.Context, query string, doc *pb.Document) (float32, error) {
	return s.scores[doc.GetContent()], nil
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

func TestMultiStepSearchRanker(t *testing.T) {
	docs := []*pb.Document{{Content: "a"}, {Content: "b"}}
	p := &Planner{
		Retriever: stubRetriever{docs: docs},
		Ranker:    stubRanker{scores: map[string]float32{"a": 0.2, "b": 0.8}},
	}
	res, err := p.MultiStepSearch(context.Background(), "job", "foo", 2)
	if err != nil {
		t.Fatalf("MultiStepSearch: %v", err)
	}
	if len(res) != 2 || res[0].GetContent() != "b" {
		t.Fatalf("unexpected order %v", res)
	}
}

func TestMultiStepSearchRankerBackchannel(t *testing.T) {
	base := []*pb.Document{{Content: "a"}}
	extra := []*pb.Document{{Content: "c"}}
	p := &Planner{
		Retriever:  stubRetriever{docs: base},
		Backclient: stubBackclient{docs: extra},
		Ranker:     stubRanker{scores: map[string]float32{"a": 0.1, "c": 0.9}},
	}
	res, err := p.MultiStepSearch(context.Background(), "job", "foo", 1)
	if err != nil {
		t.Fatalf("MultiStepSearch: %v", err)
	}
	if len(res) != 2 || res[0].GetContent() != "c" {
		t.Fatalf("unexpected results %v", res)
	}
}
