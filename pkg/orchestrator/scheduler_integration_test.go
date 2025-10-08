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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	testutil.AssertNoError(t, err, "should listen for retriever")
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, stubRetriever{})
	go rSrv.Serve(rLis)
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

	t.Setenv("NO_DOTENV", "1")
	t.Setenv("PROM_PORT", "0")
	config.Load()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "should listen for orchestrator")
	gSrv := grpc.NewServer()
	nrSvc := noderegistry.NewService()
	srv, err := NewServer(nrSvc.Registry(), nil)
	testutil.AssertNoError(t, err, "should create new server")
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Scheduler")
	addr, cleanup := startScheduler(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("PROM_PORT", "0")
	logger.SectionEnd("Setup Scheduler")

	logger.SectionStart("Load Test Model")
	_, file, _, _ := runtime.Caller(0)
	repoRoot := filepath.Dir(filepath.Dir(file))
	b64Path := filepath.Join(repoRoot, "tests", "onnx_data", "trivial.onnx.b64")
	data, err := os.ReadFile(b64Path)
	testutil.AssertNoError(t, err, "should read model file")

	raw, err := base64.StdEncoding.DecodeString(string(data))
	testutil.AssertNoError(t, err, "should decode model data")

	modelPath := filepath.Join(t.TempDir(), "trivial.onnx")
	err = os.WriteFile(modelPath, raw, 0o644)
	testutil.AssertNoError(t, err, "should write model file")

	t.Setenv("SMALL_MODEL_PATH", modelPath)
	t.Setenv("FLUXIBRI_BACKEND", "onnx")
	logger.SectionEnd("Load Test Model")

	logger.SectionStart("Start Worker")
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
			logger.Error("Worker failed: %v", err)
		}
	}()

	<-ready
	logger.SectionEnd("Start Worker")

	logger.SectionStart("Test Streaming Generation")
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "should dial orchestrator")
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)

	stream, err := client.GenerateStream(context.Background(), &pb.GenerateRequest{Prompt: "hello world"})
	testutil.AssertNoError(t, err, "should create generate stream")

	var tokens []string
	for {
		resp, err := stream.Recv()
		if err == io.EOF {
			break
		}
		testutil.AssertNoError(t, err, "should receive stream response")
		tokens = append(tokens, resp.GetOutputText())
		if resp.GetEos() {
			break
		}
	}
	want := []string{"hello ", "world ", ""}
	testutil.AssertEqual(t, want, tokens, "tokens should match expected sequence")
	logger.Success("Streaming generation test completed successfully")
	logger.SectionEnd("Test Streaming Generation")
}
