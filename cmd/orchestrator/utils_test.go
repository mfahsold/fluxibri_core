package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type stubRetriever struct {
	results []string
}

func (s stubRetriever) Retrieve(ctx context.Context, in *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	docs := make([]*pb.Document, len(s.results))
	for i, r := range s.results {
		docs[i] = &pb.Document{Content: r}
	}
	return &pb.RetrievalResponse{Results: docs}, nil
}

func TestAssemblePrompt(t *testing.T) {
	srv := &server{retriever: stubRetriever{results: []string{"alpha", "beta"}}}
	out := srv.assemblePrompt(context.Background(), "foo {bar}")
	exp := "Answer precisely based on the documents.\n\n[CONTEXT]\nalpha\nbeta\n\n[QUESTION]\nfoo bar"
	if out != exp {
		t.Fatalf("unexpected prompt: %q", out)
	}
}

func TestCurrentModeEnv(t *testing.T) {
	os.Setenv("ENERGY_MODE", "performance")
	defer os.Unsetenv("ENERGY_MODE")
	if m := currentMode(); m != "performance" {
		t.Fatalf("mode %s", m)
	}
}

func TestSelectWorker(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	reg.Register("worker_big", "192.168.0.3", "00:11:22:33:44:55")
	reg.UpdateHeartbeat("worker_big")
	srv := &server{registry: reg}
	os.Setenv("ENERGY_MODE", "performance")
	defer os.Unsetenv("ENERGY_MODE")
	if !srv.selectWorker() {
		t.Fatalf("expected big worker")
	}
}
