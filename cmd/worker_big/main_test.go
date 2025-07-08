//go:build cgo

package main

import (
	"context"
	"errors"
	"log"
	"os"
	"testing"

	llmservice "github.com/mfahsold/llm_local/pkg/llm_service" // alias löst „unused / undefined“ Fehler
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type stubRetriever struct{ docs []string }

func (s stubRetriever) Retrieve(
	ctx context.Context,
	in *pb.RetrievalRequest,
	opts ...grpc.CallOption,
) (*pb.RetrievalResponse, error) {
	res := make([]*pb.Document, len(s.docs))
	for i, d := range s.docs {
		res[i] = &pb.Document{Content: d}
	}
	return &pb.RetrievalResponse{Results: res}, nil
}

func TestRequestContext(t *testing.T) {
	stub := stubRetriever{docs: []string{"a", "b"}}
	out := requestContext(context.Background(), stub, "foo", 2)
	if len(out) != 2 || out[0] != "a" || out[1] != "b" {
		t.Fatalf("unexpected output %v", out)
	}
}

func TestCheckModelPathEmpty(t *testing.T) {
	called := false
	fatalf = func(format string, args ...interface{}) { called = true }
	defer func() { fatalf = log.Fatalf }()

	checkModelPath("")
	if !called {
		t.Fatal("fatalf not triggered")
	}
}

type stubService struct{}

func (stubService) Generate(string, int, func(string) bool) error { return nil }
func (stubService) Embed(string) ([]float64, error)               { return nil, nil }
func (stubService) Close() error                                  { return nil }

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	os.Setenv("BIG_MODEL_PATH", "dummy")
	serviceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { serviceNew = llmservice.NewFromEnv }()

	if err := run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
}
