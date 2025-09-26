// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo && onnx

package orchestrator

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/pkg/simpleworker"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// stubRetriever returns no documents.
type stubRetriever struct{}

func (stubRetriever) Retrieve(ctx context.Context, in *pb.RetrievalRequest, opts ...grpc.CallOption) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{}, nil
}

func startScheduler(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	mr := miniredis.RunT(t)
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("retriever listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, stubRetriever{})
	go rSrv.Serve(rLis)
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	nrSvc := noderegistry.NewService()
	srv, err := NewServer(nrSvc.Registry(), nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	pb.RegisterLLMServiceServer(gSrv, srv)
	pb.RegisterNodeRegistryServer(gSrv, nrSvc)
	go gSrv.Serve(lis)

	cleanup = func() {
		gSrv.Stop()
		rSrv.Stop()
		lis.Close()
		rLis.Close()
		srv.Close()
		nrSvc.Close()
		mr.Close()
	}
	return lis.Addr().String(), cleanup
}

func TestSchedulerStreamIntegration(t *testing.T) {
	addr, cleanup := startScheduler(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("PROM_PORT", "0")

	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(file))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
	data, err := os.ReadFile(b64Path)
	if err != nil {
		t.Fatalf("read model: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		t.Fatalf("decode model: %v", err)
	}
	modelPath := filepath.Join(t.TempDir(), "trivial.onnx")
	if err := os.WriteFile(modelPath, raw, 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}

	t.Setenv("SMALL_MODEL_PATH", modelPath)
	t.Setenv("FLUXIBRI_BACKEND", "onnx")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan struct{})
	go func() {
		opt := simpleworker.Options{
			Name:         "worker_small",
			ModelEnv:     "SMALL_MODEL_PATH",
			AltModelEnv:  "MICRO_MODEL_PATH",
			QueueEnv:     "JOB_QUEUE_SMALL",
			DefaultQueue: "jobs.small",
		}
		if err := simpleworker.Run(ctx, opt, ready); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()

	<-ready

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)

	stream, err := client.GenerateStream(context.Background(), &pb.GenerateRequest{Prompt: "hello world"})
	if err != nil {
		t.Fatalf("generate stream: %v", err)
	}
	var tokens []string
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		tokens = append(tokens, resp.GetOutputText())
		if resp.GetEos() {
			break
		}
	}
	want := []string{"hello ", "world ", ""}
	if !reflect.DeepEqual(tokens, want) {
		t.Fatalf("unexpected tokens %q", tokens)
	}
}
