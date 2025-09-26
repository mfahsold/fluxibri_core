// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"net"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	orchestrator "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func startOrchestrator(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	_ = testhelpers.EnsureTool(t, "docker")
	ctx := context.Background()
	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Name:         "redis-orch-test",
			Image:        "redis/redis-stack-server:latest",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForListeningPort("6379/tcp"),
		},
		Started: true,
		Reuse:   false,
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
	origTimeout := os.Getenv("JOB_TIMEOUT_SEC")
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
	t.Setenv("NODE_REGISTRY_BACKEND", "redis")
	config.Load()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	nrSvc, err := noderegistry.NewService()
	if err != nil {
		t.Fatalf("node registry service: %v", err)
	}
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
		if origTimeout != "" {
			t.Setenv("JOB_TIMEOUT_SEC", origTimeout)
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
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}
	if err := ensureTestWorker(addr, "worker_micro", config.JobQueueMicro()); err != nil {
		t.Fatalf("register worker: %v", err)
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		t.Fatalf("worker not registered: %v", err)
	}
	if err := waitForQueueGroup(config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		t.Fatalf("queue group not ready: %v", err)
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	done := make(chan error, 1)
	go func() {
		done <- completeNextJob(config.JobQueueMicro(), "wrk-micro", "pong", 10*time.Second)
	}()

	client := pb.NewLLMServiceClient(conn)
	ctxGen, cancelGen := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelGen()
	resp, err := client.Generate(ctxGen, &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("complete job: %v", err)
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
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}
	if err := ensureTestWorker(addr, "worker_micro", config.JobQueueMicro()); err != nil {
		t.Fatalf("register worker: %v", err)
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		t.Fatalf("worker not registered: %v", err)
	}
	if err := waitForQueueGroup(config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		t.Fatalf("queue group not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	errCh := make(chan error, 1)
	go func() {
		job, err := dequeueNextJob(config.JobQueueMicro(), "wrk-micro", 10*time.Second)
		if err != nil {
			errCh <- err
			return
		}
		time.Sleep(100 * time.Millisecond)
		if err := publishTokens(job.Payload.JobID, []string{"p", "o", "n", "g"}); err != nil {
			errCh <- err
			return
		}
		errCh <- pushResult(job.Payload.JobID, "")
	}()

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
	if err := <-errCh; err != nil {
		t.Fatalf("complete job: %v", err)
	}
	want := []string{"p", "o", "n", "g", ""}
	if !reflect.DeepEqual(tokens, want) {
		t.Fatalf("unexpected tokens %q", tokens)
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
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}
	if err := ensureTestWorker(addr, "worker_micro", config.JobQueueMicro()); err != nil {
		t.Fatalf("register worker: %v", err)
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		t.Fatalf("worker not registered: %v", err)
	}
	if err := waitForQueueGroup(config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		t.Fatalf("queue group not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	errCh := make(chan error, 1)
	go func() {
		job, err := dequeueNextJob(config.JobQueueMicro(), "wrk-micro", 10*time.Second)
		if err != nil {
			errCh <- err
			return
		}
		time.Sleep(100 * time.Millisecond)
		if err := publishTokens(job.Payload.JobID, []string{"p", "o", "n", "g", ""}); err != nil {
			errCh <- err
			return
		}
		errCh <- pushResult(job.Payload.JobID, "")
	}()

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
	if err := <-errCh; err != nil {
		t.Fatalf("complete job: %v", err)
	}
	want := []string{"p", "o", "n", "g", "", ""}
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
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}
	queue := config.JobQueueSmall()
	if err := ensureTestWorker(addr, "w1", queue); err != nil {
		t.Fatalf("register w1: %v", err)
	}
	if err := ensureTestWorker(addr, "w2", queue); err != nil {
		t.Fatalf("register w2: %v", err)
	}
	if err := waitForWorkers(addr, "w1", "w2"); err != nil {
		t.Fatalf("workers not registered: %v", err)
	}
	if err := waitForQueueGroup(queue, "wrk-w1", 10*time.Second); err != nil {
		t.Fatalf("group w1 not ready: %v", err)
	}
	if err := waitForQueueGroup(queue, "wrk-w2", 10*time.Second); err != nil {
		t.Fatalf("group w2 not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	beforeW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	beforeW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))

	done1 := make(chan error, 1)
	go func() {
		done1 <- completeNextJob(queue, "", "job1", 10*time.Second)
	}()
	ctx1, cancel1 := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel1()
	resp1, err := client.Generate(ctx1, &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate 1: %v", err)
	}
	if err := <-done1; err != nil {
		t.Fatalf("complete job 1: %v", err)
	}
	done2 := make(chan error, 1)
	go func() {
		done2 <- completeNextJob(queue, "", "job2", 10*time.Second)
	}()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel2()
	resp2, err := client.Generate(ctx2, &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		t.Fatalf("generate 2: %v", err)
	}
	if err := <-done2; err != nil {
		t.Fatalf("complete job 2: %v", err)
	}
	afterW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	afterW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))
	if afterW1-beforeW1 < 1 {
		t.Fatalf("expected w1 to receive a job, counter delta=%f", afterW1-beforeW1)
	}
	if afterW2-beforeW2 < 1 {
		t.Fatalf("expected w2 to receive a job, counter delta=%f", afterW2-beforeW2)
	}
	if resp1.GetOutputText() == resp2.GetOutputText() {
		t.Fatalf("expected different job outputs, got %s and %s", resp1.GetOutputText(), resp2.GetOutputText())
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
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")

	if err := waitForPort(addr, 5*time.Second); err != nil {
		t.Fatalf("orchestrator not ready: %v", err)
	}
	queue := config.JobQueueSmall()
	if err := ensureTestWorker(addr, "w1", queue); err != nil {
		t.Fatalf("register w1: %v", err)
	}
	if err := ensureTestWorker(addr, "w2", queue); err != nil {
		t.Fatalf("register w2: %v", err)
	}
	if err := waitForWorkers(addr, "w1", "w2"); err != nil {
		t.Fatalf("workers not registered: %v", err)
	}
	if err := waitForQueueGroup(queue, "wrk-w1", 10*time.Second); err != nil {
		t.Fatalf("group w1 not ready: %v", err)
	}
	if err := waitForQueueGroup(queue, "wrk-w2", 10*time.Second); err != nil {
		t.Fatalf("group w2 not ready: %v", err)
	}

	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	beforeW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	beforeW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))

	send := func(token string) (string, error) {
		job, err := dequeueNextJob(queue, "", 10*time.Second)
		if err != nil {
			return "", err
		}
		time.Sleep(100 * time.Millisecond)
		if err := publishTokens(job.Payload.JobID, []string{token, ""}); err != nil {
			return "", err
		}
		if err := pushResult(job.Payload.JobID, ""); err != nil {
			return "", err
		}
		return token, nil
	}

	collect := func(token string) string {
		errCh := make(chan error, 1)
		go func() {
			_, err := send(token)
			errCh <- err
		}()
		ctxStream, cancelStream := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelStream()
		stream, err := client.GenerateStream(ctxStream, &pb.GenerateRequest{Prompt: "hi"})
		if err != nil {
			t.Fatalf("generate stream: %v", err)
		}
		var out string
		for {
			resp, err := stream.Recv()
			if err != nil {
				t.Fatalf("recv: %v", err)
			}
			out += resp.GetOutputText()
			if resp.GetEos() {
				break
			}
		}
		if err := <-errCh; err != nil {
			t.Fatalf("complete stream: %v", err)
		}
		return out
	}

	first := collect("w1")
	second := collect("w2")
	afterW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	afterW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))
	if afterW1-beforeW1 < 1 {
		t.Fatalf("expected w1 to receive a stream job")
	}
	if afterW2-beforeW2 < 1 {
		t.Fatalf("expected w2 to receive a stream job")
	}
	if first == second {
		t.Fatalf("expected different streams, got %s and %s", first, second)
	}
}
