package main

import (
	"context"
	json "github.com/goccy/go-json"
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
	os.Unsetenv("SYSTEM_PROMPT")
	srv := &server{retriever: stubRetriever{results: []string{"alpha", "beta"}}}
	out := srv.assemblePrompt(context.Background(), "foo {bar}")
	exp := "Answer precisely based on the documents.\n\n[CONTEXT]\nalpha\nbeta\n\n[QUESTION]\nfoo bar"
	if out != exp {
		t.Fatalf("unexpected prompt: %q", out)
	}
}

func TestAssemblePromptOverride(t *testing.T) {
	os.Setenv("SYSTEM_PROMPT", "Override")
	defer os.Unsetenv("SYSTEM_PROMPT")
	srv := &server{retriever: stubRetriever{results: []string{"alpha"}}}
	out := srv.assemblePrompt(context.Background(), "bar")
	exp := "Override\n\n[CONTEXT]\nalpha\n\n[QUESTION]\nbar"
	if out != exp {
		t.Fatalf("unexpected prompt: %q", out)
	}
}

func TestCurrentModeEnv(t *testing.T) {
	os.Setenv("ENERGY_MODE", "performance")
	defer os.Unsetenv("ENERGY_MODE")
	srv := &server{}
	srv.mode.Store(os.Getenv("ENERGY_MODE"))
	if m := srv.currentMode(); m != "performance" {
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
	srv.mode.Store(os.Getenv("ENERGY_MODE"))
	if node := srv.selectWorker(); node != "worker_big" {
		t.Fatalf("expected worker_big, got %s", node)
	}
}

func TestHardwareInfoParse(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF"); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55"); err != nil {
		t.Fatalf("register n2: %v", err)
	}

	if !reg.SetHardwareInfo("n1", []byte(`{"cpu_count":4,"total_memory_gb":8,"gpu":["GPU"]}`)) {
		t.Fatalf("set hardware info n1 failed")
	}
	pbInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 2, MemoryGb: 4, HasGpu: true})
	if !reg.SetHardwareInfo("n2", pbInfo) {
		t.Fatalf("set hardware info n2 failed")
	}

	srv := &server{registry: reg}
	info := srv.hardwareInfo()
	if len(info) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(info))
	}
	hw, ok := info["n1"]
	if !ok {
		t.Fatalf("expected info for n1")
	}
	if hw.Cores != 4 || hw.MemoryGB != 8 || !hw.HasGPU {
		t.Fatalf("unexpected info %+v", hw)
	}
	hw2, ok := info["n2"]
	if !ok {
		t.Fatalf("expected info for n2")
	}
	if hw2.Cores != 2 || hw2.MemoryGB != 4 || !hw2.HasGPU {
		t.Fatalf("unexpected info n2 %+v", hw2)
	}
}
