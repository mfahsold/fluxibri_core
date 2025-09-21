//go:build smoke

package tests

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"reflect"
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

type stubService struct{}

func (stubService) Generate(_ string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	cb("pong")
	return nil
}
func (stubService) Embed(string) ([]float64, error) { return nil, nil }
func (stubService) Close() error                    { return nil }

type stubStreamService struct{ tokens []string }

func (s stubStreamService) Generate(_ string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	tokens := s.tokens
	if tokens == nil {
		tokens = []string{"p", "o", "n", "g"}
	}
	for _, t := range tokens {
		if !cb(t) {
			break
		}
	}
	return nil
}
func (stubStreamService) Embed(string) ([]float64, error) { return nil, nil }
func (stubStreamService) Close() error                    { return nil }

type rrService struct{ out string }

func (s rrService) Generate(_ string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	<-ctx.Done()
	cb(s.out)
	return nil
}
func (rrService) Embed(string) ([]float64, error) { return nil, nil }
func (rrService) Close() error                    { return nil }

func startOrchestrator(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	if err := exec.Command(testhelpers.EnsureTool(t, "docker"), "info").Run(); err != nil {
		t.Skip("docker daemon not running")
	}
	ctx := context.Background()
	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Name:         "redis-orch-test",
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
	addr = net.JoinHostPort(host, port.Port())
	if err := waitForPort(addr, 10*time.Second); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port.Port())
	t.Setenv("JOB_TIMEOUT_SEC", "5")
	t.Setenv("FLUXIBRI_MAX_WAIT", "60s")

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("retriever listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, stubRetriever{})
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

	cleanup = func() {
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

func TestSmokeOrchestratorWorkerMicro(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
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
		if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()

	// wait for the orchestrator gRPC port to accept connections
	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	//nolint:staticcheck // grpc.Dial is fine for tests
	//nolint:staticcheck // grpc.Dial is fine for tests
	//nolint:staticcheck // grpc.Dial is fine for tests
	//nolint:staticcheck // grpc.Dial is fine for tests
	//nolint:staticcheck // grpc.Dial is fine for tests
	//nolint:staticcheck // grpc.Dial is fine for tests
	//nolint:staticcheck // grpc.Dial is fine for tests
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	ctxGen, cancelGen := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelGen()
	resp, err := client.Generate(ctxGen, &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if resp.GetOutputText() != "pong" {
		t.Fatalf("unexpected output %q", resp.GetOutputText())
	}
}

func TestSmokeGenerateStreamIncremental(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	simpleworker.ServiceNew = func(string) (llmservice.Service, error) {
		return stubStreamService{tokens: []string{"a", "b"}}, nil
	}
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()

	go func() {
		opt := simpleworker.Options{
			Name:         "worker_stream",
			ModelEnv:     "MICRO_MODEL_PATH",
			QueueEnv:     "JOB_QUEUE_MICRO",
			DefaultQueue: "jobs.micro",
		}
		if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()

	// wait for orchestrator port
	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	stream, err := client.GenerateStream(context.Background(), &pb.GenerateRequest{Prompt: "hi"})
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
	want := []string{"a", "b", ""}
	if len(tokens) != len(want) {
		t.Fatalf("expected %v tokens, got %v", len(want), len(tokens))
	}
	for i, w := range want {
		if tokens[i] != w {
			t.Fatalf("token %d: expected %q, got %q", i, w, tokens[i])
		}
	}
}

func TestSmokeGenerateStream(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	simpleworker.ServiceNew = func(string) (llmservice.Service, error) { return stubStreamService{}, nil }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()

	go func() {
		opt := simpleworker.Options{
			Name:         "worker_stream",
			ModelEnv:     "MICRO_MODEL_PATH",
			QueueEnv:     "JOB_QUEUE_MICRO",
			DefaultQueue: "jobs.micro",
		}
		if err := simpleworker.Run(ctx, opt, nil); err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}()

	// wait for orchestrator port
	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	stream, err := client.GenerateStream(context.Background(), &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate stream: %v", err)
	}

	var tokens []string
	for {
		resp, err := stream.Recv()
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		tokens = append(tokens, resp.GetOutputText())
		if resp.GetEos() {
			break
		}
	}
	want := []string{"p", "o", "n", "g", ""}
	if !reflect.DeepEqual(tokens, want) {
		t.Fatalf("unexpected tokens %q", tokens)
	}
}

func TestSmokeRoundRobinByJobs(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("W1", "w1")
	t.Setenv("W2", "w2")
	t.Setenv("PROM_PORT", "0")

	simpleworker.ServiceNew = func(path string) (llmservice.Service, error) { return rrService{out: path}, nil }
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()

	go simpleworker.Run(ctx, simpleworker.Options{Name: "w1", ModelEnv: "W1", QueueEnv: "JOB_QUEUE_MICRO", DefaultQueue: "jobs.micro"}, nil)
	go simpleworker.Run(ctx, simpleworker.Options{Name: "w2", ModelEnv: "W2", QueueEnv: "JOB_QUEUE_MICRO", DefaultQueue: "jobs.micro"}, nil)

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)

	ch := make(chan string, 2)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		resp, _ := client.Generate(ctx, &pb.GenerateRequest{Prompt: "hi"})
		ch <- resp.GetOutputText()
	}()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		resp, _ := client.Generate(ctx, &pb.GenerateRequest{Prompt: "hi"})
		ch <- resp.GetOutputText()
	}()
	first := <-ch
	second := <-ch
	if first == second {
		t.Fatalf("expected different workers, got %s and %s", first, second)
	}
}

func TestSmokeRoundRobinByJobsStream(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("Skipping integration test in CI environment")
	}
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	addr, cleanup := startOrchestrator(t)
	defer cleanup()

	host, port, _ := net.SplitHostPort(addr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("W1", "w1")
	t.Setenv("W2", "w2")
	t.Setenv("PROM_PORT", "0")

	simpleworker.ServiceNew = func(path string) (llmservice.Service, error) {
		return stubStreamService{tokens: []string{path}}, nil
	}
	defer func() { simpleworker.ServiceNew = llmservice.NewFromEnv }()

	go simpleworker.Run(ctx, simpleworker.Options{Name: "w1", ModelEnv: "W1", QueueEnv: "JOB_QUEUE_MICRO", DefaultQueue: "jobs.micro"}, nil)
	go simpleworker.Run(ctx, simpleworker.Options{Name: "w2", ModelEnv: "W2", QueueEnv: "JOB_QUEUE_MICRO", DefaultQueue: "jobs.micro"}, nil)

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)

	ch := make(chan string, 2)
	send := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		stream, err := client.GenerateStream(ctx, &pb.GenerateRequest{Prompt: "hi"})
		if err != nil {
			t.Errorf("generate stream: %v", err)
			ch <- ""
			return
		}
		var out string
		for {
			resp, err := stream.Recv()
			if err != nil {
				t.Errorf("recv: %v", err)
				ch <- ""
				return
			}
			out += resp.GetOutputText()
			if resp.GetEos() {
				break
			}
		}
		ch <- out
	}
	go send()
	go send()

	first := <-ch
	second := <-ch
	if first == second {
		t.Fatalf("expected different workers, got %s and %s", first, second)
	}
}
