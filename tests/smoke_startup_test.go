//go:build smoke

package tests

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/mfahsold/llm_local/pkg/noderegistry"
	orchestrator "github.com/mfahsold/llm_local/pkg/orchestrator"
	"github.com/mfahsold/llm_local/pkg/simpleworker"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/mfahsold/llm_local/testhelpers"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type retrieverStub struct {
	pb.UnimplementedRetrieverServer
}

func (retrieverStub) Retrieve(context.Context, *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{}, nil
}

type modelServer struct {
	pb.UnimplementedLLMServiceServer
}

func (modelServer) Generate(context.Context, *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	return &pb.GenerateResponse{OutputText: "ok", Eos: true}, nil
}

func (modelServer) GenerateStream(*pb.GenerateRequest, pb.LLMService_GenerateStreamServer) error {
	return nil
}

func startModelServer(t *testing.T) (string, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := grpc.NewServer()
	pb.RegisterLLMServiceServer(s, modelServer{})
	go func() { _ = s.Serve(lis) }()
	cleanup := func() {
		s.Stop()
		if err := lis.Close(); err != nil {
			t.Logf("model server close: %v", err)
		}
	}
	return lis.Addr().String(), cleanup
}

type modelClient struct {
	pb.LLMServiceClient
	conn *grpc.ClientConn
}

func newModelClient(addr string) (*modelClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	c := pb.NewLLMServiceClient(conn)
	return &modelClient{c, conn}, nil
}

func (m *modelClient) Generate(prompt string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	resp, err := m.LLMServiceClient.Generate(context.Background(), &pb.GenerateRequest{Prompt: prompt})
	if err != nil {
		return err
	}
	cb(resp.GetOutputText())
	return nil
}

func (m *modelClient) Embed(string) ([]float64, error) { return nil, nil }
func (m *modelClient) Close() error                    { return m.conn.Close() }

func startOrch(t *testing.T) (string, func()) {
	t.Helper()
	ctx := context.Background()
	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Name:         "redis-smoke-test",
			Image:        "redis/redis-stack-server:latest",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForListeningPort("6379/tcp"),
		},
		Started: true,
		Reuse:   true,
	}
	if req.Reuse {
		t.Setenv("TESTCONTAINERS_RYUK_DISABLED", "1")
	}
	redisC, err := testcontainers.GenericContainer(ctx, req)
	if err != nil {
		t.Fatalf("redis container: %v", err)
	}
	host, err := redisC.Host(ctx)
	if err != nil {
		t.Fatalf("redis host: %v", err)
	}
	port, err := redisC.MappedPort(ctx, "6379/tcp")
	if err != nil {
		t.Fatalf("redis port: %v", err)
	}
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port.Port())

	t.Setenv("FLUXIBRI_MAX_WAIT", "60s")
	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("retriever listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, retrieverStub{})
	go rSrv.Serve(rLis)
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

	t.Setenv("NO_DOTENV", "1")
	config.Load()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	nrSvc := noderegistry.NewService()
	srv, err := orchestrator.NewServer(nrSvc.Registry(), nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	pb.RegisterLLMServiceServer(gSrv, srv)
	pb.RegisterNodeRegistryServer(gSrv, nrSvc)
	go gSrv.Serve(lis)

	cleanup := func() {
		gSrv.Stop()
		rSrv.Stop()
		lis.Close()
		rLis.Close()
		srv.Close()
		nrSvc.Close()
		if err := redisC.Terminate(ctx); err != nil {
			t.Logf("redis terminate: %v", err)
		}
	}
	return lis.Addr().String(), cleanup
}

func TestSmokeStartupShutdown(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	if err := exec.Command(testhelpers.EnsureTool(t, "docker"), "info").Run(); err != nil {
		t.Skip("docker daemon not running")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrch(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	addrModel, stopModel := startModelServer(t)
	simpleworker.ServiceNew = func(string) (llmservice.Service, error) { return newModelClient(addrModel) }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()
	defer stopModel()

	go func() {
		opt := simpleworker.Options{
			Name:         "worker_micro",
			ModelEnv:     "MICRO_MODEL_PATH",
			QueueEnv:     "JOB_QUEUE_MICRO",
			DefaultQueue: "jobs.micro",
		}
		if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()
	if err := waitForPort(addr, time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Generate(context.Background(), &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.GetOutputText() != "ok" {
		t.Fatalf("unexpected output %q", resp.GetOutputText())
	}
}
