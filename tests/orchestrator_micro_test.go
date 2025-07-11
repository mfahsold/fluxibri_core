package tests

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/mfahsold/llm_local/pkg/config"
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/noderegistry"
	orchestrator "github.com/mfahsold/llm_local/pkg/orchestrator"
	"github.com/mfahsold/llm_local/pkg/simpleworker"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type stubRetriever struct {
	pb.UnimplementedRetrieverServer
}

func (stubRetriever) Retrieve(context.Context, *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{}, nil
}

type stubService struct{}

func (stubService) Generate(_ string, _ int, cb func(string) bool) error { cb("pong"); return nil }
func (stubService) Embed(string) ([]float64, error)                      { return nil, nil }
func (stubService) Close() error                                         { return nil }

func startOrchestrator(t *testing.T) (addr string, cleanup func()) {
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

	config.Load()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	nrSvc := noderegistry.NewService()
	srv, err := orchestrator.NewServer(nrSvc.Registry())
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

func TestOrchestratorWorkerMicro(t *testing.T) {
	addr, cleanup := startOrchestrator(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	simpleworker.ServiceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()

	go func() {
		opt := simpleworker.Options{
			Name:         "worker_micro",
			ModelEnv:     "MICRO_MODEL_PATH",
			QueueEnv:     "JOB_QUEUE_MICRO",
			DefaultQueue: "jobs.micro",
		}
		if err := simpleworker.Run(ctx, opt); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()

	// allow worker to register
	time.Sleep(100 * time.Millisecond)

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Generate(context.Background(), &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.GetOutputText() != "pong" {
		t.Fatalf("unexpected output %q", resp.GetOutputText())
	}
}
