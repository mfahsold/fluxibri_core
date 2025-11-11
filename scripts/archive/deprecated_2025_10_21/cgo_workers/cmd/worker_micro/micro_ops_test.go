//go:build ignore
//go:build ignore
//go:build ignore

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"testing"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"google.golang.org/grpc"
)

type stubLatentClient struct {
	vectors [][]float32
}

func (s *stubLatentClient) BuildPanel(context.Context, *pb.BuildPanelRequest, ...grpc.CallOption) (*pb.BuildPanelReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubLatentClient) Summarize(context.Context, *pb.SummarizeRequest, ...grpc.CallOption) (*pb.SummarizeReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubLatentClient) Project(context.Context, *pb.ProjectRequest, ...grpc.CallOption) (*pb.ProjectReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubLatentClient) Export(context.Context, *pb.ExportRequest, ...grpc.CallOption) (*pb.ExportReply, error) {
	reply := &pb.ExportReply{}
	for _, vec := range s.vectors {
		reply.Vectors = append(reply.Vectors, &pb.Vector{Values: append([]float32(nil), vec...)})
	}
	return reply, nil
}

func (s *stubLatentClient) KNN(context.Context, *pb.KNNRequest, ...grpc.CallOption) (*pb.KNNReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubLatentClient) Cluster(context.Context, *pb.ClusterRequest, ...grpc.CallOption) (*pb.ClusterReply, error) {
	return nil, errors.New("not implemented")
}

func (s *stubLatentClient) Analogize(context.Context, *pb.AnalogizeRequest, ...grpc.CallOption) (*pb.AnalogizeReply, error) {
	return nil, errors.New("not implemented")
}

type stubRunner struct {
	refineReturn [][]float32
	refineErr    error
	decodeAnswer string
	decodeConf   float32
	decodeErr    error
	refineCalled bool
	decodeCalled bool
}

func (s *stubRunner) Refine(ctx context.Context, panel [][]float32) ([][]float32, error) {
	s.refineCalled = true
	return s.refineReturn, s.refineErr
}

func (s *stubRunner) Decode(ctx context.Context, latentVecs [][]float32, question string) (string, float32, error) {
	s.decodeCalled = true
	return s.decodeAnswer, s.decodeConf, s.decodeErr
}

func (s *stubRunner) Close() error { return nil }

func TestMicroOperationsUsesRunner(t *testing.T) {
	client := &stubLatentClient{
		vectors: [][]float32{{1, 0}, {0.5, 0.5}},
	}
	perceiver := latent.NewPerceiverLite(4, 2)
	runner := &stubRunner{
		refineReturn: [][]float32{{0.1, 0.2}, {0.3, 0.4}},
		decodeAnswer: "runner answer",
		decodeConf:   0.91,
	}
	mo := NewMicroOperations(client, perceiver, runner, perceiver.VectorDim())

	res, err := mo.PerceiverRefine(context.Background(), MicroJob{SessionID: "s", Operation: "perceiver_refine"})
	if err != nil {
		t.Fatalf("refine error: %v", err)
	}
	if !runner.refineCalled {
		t.Fatalf("expected runner Refine to be called")
	}
	resultMap, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("unexpected result payload: %#v", res.Result)
	}
	if provider, ok := resultMap["provider"].(string); !ok || provider != "onnx" {
		t.Fatalf("expected provider=onnx, got %#v", resultMap["provider"])
	}

	dRes, err := mo.LatentDecode(context.Background(), MicroJob{SessionID: "s", Operation: "latent_decode"})
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if !runner.decodeCalled {
		t.Fatalf("expected runner Decode to be called")
	}
	if dRes.ShortAnswer != "runner answer" {
		t.Fatalf("unexpected decode answer: %s", dRes.ShortAnswer)
	}
	if dRes.Confidence != 0.91 {
		t.Fatalf("unexpected confidence: %f", dRes.Confidence)
	}
}

func TestMicroOperationsFallbackOnRunnerFailure(t *testing.T) {
	client := &stubLatentClient{vectors: [][]float32{{0.2, 0.3}, {0.4, 0.1}}}
	perceiver := latent.NewPerceiverLite(4, 2)
	runner := &stubRunner{
		refineErr:  errors.New("boom"),
		decodeErr:  errors.New("decode panic"),
		decodeConf: 0,
	}
	mo := NewMicroOperations(client, perceiver, runner, perceiver.VectorDim())

	res, err := mo.PerceiverRefine(context.Background(), MicroJob{SessionID: "s", Operation: "perceiver_refine"})
	if err != nil {
		t.Fatalf("refine error: %v", err)
	}
	resultMap := res.Result.(map[string]any)
	if provider, _ := resultMap["provider"].(string); provider != "fallback" {
		t.Fatalf("expected fallback provider, got %v", provider)
	}

	dRes, err := mo.LatentDecode(context.Background(), MicroJob{SessionID: "s", Operation: "latent_decode"})
	if err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if dRes.ShortAnswer == "" {
		t.Fatalf("fallback decode returned empty answer")
	}
	if dRes.Confidence <= 0 {
		t.Fatalf("expected positive confidence, got %f", dRes.Confidence)
	}
}
