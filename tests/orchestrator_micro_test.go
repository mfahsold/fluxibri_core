// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"fmt"
	"math/rand"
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
	testutils "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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

	// Clean up any stale containers from previous test runs
	cleanupStaleContainers(ctx)

	// Generate truly unique container name with random suffix to avoid conflicts
	// Use random 6-digit number to ensure no collision even in parallel test runs
	randomSuffix := rand.Intn(1000000)
	containerName := fmt.Sprintf("redis-orch-test-%s-%d", t.Name(), randomSuffix)

	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Name:         containerName,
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
		testutils.AssertNoError(t, err, "redis container")
	}
	host, err := redisC.Host(ctx)
	if err != nil {
		testutils.AssertNoError(t, err, "redis host")
	}
	port, err := redisC.MappedPort(ctx, "6379/tcp")
	if err != nil {
		testutils.AssertNoError(t, err, "redis port")
	}
	addr = net.JoinHostPort(host, port.Port())
	if err := waitForPort(addr, 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "redis not ready")
	}
	testutils.SetupRedisEnvWithAddr(t, addr)
	origTimeout := os.Getenv("JOB_TIMEOUT_SEC")
	t.Setenv("JOB_TIMEOUT_SEC", "5")
	t.Setenv("FLUXIBRI_MAX_WAIT", "60s")

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		testutils.AssertNoError(t, err, "retriever listen")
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
		testutils.AssertNoError(t, err, "listen")
	}
	gSrv := grpc.NewServer()
	nrSvc, err := noderegistry.NewService()
	if err != nil {
		testutils.AssertNoError(t, err, "node registry service")
	}
	srv, err := orchestrator.NewServer(nrSvc.Registry(), nil)
	if err != nil {
		testutils.AssertNoError(t, err, "NewServer")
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

func redisAddrFromEnv() string {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}
	return net.JoinHostPort(host, port)
}

// cleanupStaleContainers removes any leftover redis-orch-test containers
// This is a safety net for when tests crash or hang without proper cleanup
func cleanupStaleContainers(ctx context.Context) {
	cli, err := testcontainers.DockerClient(ctx)
	if err != nil {
		return // Docker not available, skip cleanup
	}
	defer cli.Close()

	// List all containers matching pattern
	containers, err := cli.ContainerList(ctx, nil)
	if err != nil {
		return
	}

	for _, container := range containers {
		for _, name := range container.Names {
			if len(name) > 1 && name[1:] == "redis-orch-test" || len(name) > 17 && name[1:17] == "redis-orch-test-" {
				// Force remove stale container (ignore errors)
				_ = cli.ContainerRemove(ctx, container.ID, nil)
			}
		}
	}
}

func TestSmokeOrchestratorWorkerMicro(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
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
	redisAddr := redisAddrFromEnv()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutils.AssertNoError(t, err, "orchestrator not ready")
	}
	if err := ensureTestWorker(addr, redisAddr, "worker_micro", config.JobQueueMicro()); err != nil {
		testutils.AssertNoError(t, err, "register worker")
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		testutils.AssertNoError(t, err, "worker not registered")
	}
	if err := waitForQueueGroup(redisAddr, config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "queue group not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Test Request")
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutils.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()

	done := make(chan error, 1)
	go func() {
		done <- completeNextJob(redisAddr, config.JobQueueMicro(), "wrk-micro", "pong", 10*time.Second)
	}()

	client := pb.NewLLMServiceClient(conn)
	ctxGen, cancelGen := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelGen()
	resp, err := client.Generate(ctxGen, NewQueryBuilder().WithPrompt("hi").Build())
	testutils.AssertNoError(t, err, "generate request")

	if err := <-done; err != nil {
		testutils.AssertNoError(t, err, "complete job")
	}
	testutils.AssertEqual(t, "pong", resp.GetOutputText(), "response output text")
	logger.Success("Micro orchestrator test completed successfully")
	logger.SectionEnd("Execute Test Request")
}

func TestSmokeGenerateStreamIncremental(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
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
	redisAddr := redisAddrFromEnv()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutils.AssertNoError(t, err, "orchestrator not ready")
	}
	if err := ensureTestWorker(addr, redisAddr, "worker_micro", config.JobQueueMicro()); err != nil {
		testutils.AssertNoError(t, err, "register worker")
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		testutils.AssertNoError(t, err, "worker not registered")
	}
	if err := waitForQueueGroup(redisAddr, config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "queue group not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Streaming Test")
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutils.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	stream, err := client.GenerateStream(context.Background(), NewQueryBuilder().WithPrompt("hi").Build())
	testutils.AssertNoError(t, err, "generate stream")

	// Start worker AFTER stream is initiated to ensure subscription is active
	errCh := make(chan error, 1)
	go func() {
		// Give orchestrator time to set up subscription
		time.Sleep(50 * time.Millisecond)
		job, err := dequeueNextJob(redisAddr, config.JobQueueMicro(), "wrk-micro", 10*time.Second)
		if err != nil {
			errCh <- err
			return
		}
		time.Sleep(100 * time.Millisecond)
		if err := publishTokens(redisAddr, job.Payload.JobID, []string{"p", "o", "n", "g"}); err != nil {
			errCh <- err
			return
		}
		errCh <- pushResult(redisAddr, job.Payload.JobID, "")
	}()

	var tokens []string
	for {
		resp, err := stream.Recv()
		if err != nil {
			testutils.AssertNoError(t, err, "recv stream")
		}
		tokens = append(tokens, resp.GetOutputText())
		if resp.GetEos() {
			break
		}
	}
	if err := <-errCh; err != nil {
		testutils.AssertNoError(t, err, "complete job")
	}
	want := []string{"p", "o", "n", "g", ""}
	testutils.AssertTrue(t, reflect.DeepEqual(tokens, want), "unexpected tokens %q", tokens)
	logger.Success("Incremental streaming test completed successfully")
	logger.SectionEnd("Execute Streaming Test")
}

func TestSmokeGenerateStream(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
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
	redisAddr := redisAddrFromEnv()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutils.AssertNoError(t, err, "orchestrator not ready")
	}
	if err := ensureTestWorker(addr, redisAddr, "worker_micro", config.JobQueueMicro()); err != nil {
		testutils.AssertNoError(t, err, "register worker")
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		testutils.AssertNoError(t, err, "worker not registered")
	}
	if err := waitForQueueGroup(redisAddr, config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "queue group not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Streaming Test")
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutils.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()

	errCh := make(chan error, 1)
	go func() {
		job, err := dequeueNextJob(redisAddr, config.JobQueueMicro(), "wrk-micro", 10*time.Second)
		if err != nil {
			errCh <- err
			return
		}
		time.Sleep(100 * time.Millisecond)
		if err := publishTokens(redisAddr, job.Payload.JobID, []string{"p", "o", "n", "g", ""}); err != nil {
			errCh <- err
			return
		}
		errCh <- pushResult(redisAddr, job.Payload.JobID, "")
	}()

	client := pb.NewLLMServiceClient(conn)
	stream, err := client.GenerateStream(context.Background(), NewQueryBuilder().WithPrompt("hi").Build())
	testutils.AssertNoError(t, err, "generate stream")

	var tokens []string
	for {
		resp, err := stream.Recv()
		if err != nil {
			testutils.AssertNoError(t, err, "recv stream")
		}
		tokens = append(tokens, resp.GetOutputText())
		if resp.GetEos() {
			break
		}
	}
	if err := <-errCh; err != nil {
		testutils.AssertNoError(t, err, "complete job")
	}
	want := []string{"p", "o", "n", "g", ""}
	testutils.AssertTrue(t, reflect.DeepEqual(tokens, want), "unexpected tokens %q", tokens)
	logger.Success("Streaming test completed successfully")
	logger.SectionEnd("Execute Streaming Test")
}

func TestSmokeRoundRobinByJobs(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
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
	redisAddr := redisAddrFromEnv()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutils.AssertNoError(t, err, "orchestrator not ready")
	}
	queue := config.JobQueueSmall()
	if err := ensureTestWorker(addr, redisAddr, "w1", queue); err != nil {
		testutils.AssertNoError(t, err, "register w1")
	}
	if err := ensureTestWorker(addr, redisAddr, "w2", queue); err != nil {
		testutils.AssertNoError(t, err, "register w2")
	}
	if err := waitForWorkers(addr, "w1", "w2"); err != nil {
		testutils.AssertNoError(t, err, "workers not registered")
	}
	if err := waitForQueueGroup(redisAddr, queue, "wrk-w1", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "group w1 not ready")
	}
	if err := waitForQueueGroup(redisAddr, queue, "wrk-w2", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "group w2 not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Round Robin Test")
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutils.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	beforeW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	beforeW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))

	done1 := make(chan error, 1)
	go func() {
		done1 <- completeNextJob(redisAddr, queue, "", "job1", 10*time.Second)
	}()
	ctx1, cancel1 := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel1()
	resp1, err := client.Generate(ctx1, NewQueryBuilder().WithPrompt("hi").Build())
	testutils.AssertNoError(t, err, "generate 1")

	if err := <-done1; err != nil {
		testutils.AssertNoError(t, err, "complete job 1")
	}
	done2 := make(chan error, 1)
	go func() {
		done2 <- completeNextJob(redisAddr, queue, "", "job2", 10*time.Second)
	}()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel2()
	resp2, err := client.Generate(ctx2, NewQueryBuilder().WithPrompt("hi").Build())
	testutils.AssertNoError(t, err, "generate 2")

	if err := <-done2; err != nil {
		testutils.AssertNoError(t, err, "complete job 2")
	}
	afterW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	afterW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))
	deltaTotal := (afterW1 - beforeW1) + (afterW2 - beforeW2)
	testutils.AssertTrue(t, deltaTotal >= 2, "expected two jobs to be scheduled, total delta=%f", deltaTotal)
	testutils.AssertTrue(t, resp1.GetOutputText() != resp2.GetOutputText(), "expected different job outputs, got %s and %s", resp1.GetOutputText(), resp2.GetOutputText())
	logger.Success("Round robin test completed successfully")
	logger.SectionEnd("Execute Round Robin Test")
}

func TestSmokeRoundRobinByJobsStream(t *testing.T) {
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Environment")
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
	redisAddr := redisAddrFromEnv()
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 5*time.Second); err != nil {
		testutils.AssertNoError(t, err, "orchestrator not ready")
	}
	queue := config.JobQueueSmall()
	if err := ensureTestWorker(addr, redisAddr, "w1", queue); err != nil {
		testutils.AssertNoError(t, err, "register w1")
	}
	if err := ensureTestWorker(addr, redisAddr, "w2", queue); err != nil {
		testutils.AssertNoError(t, err, "register w2")
	}
	if err := waitForWorkers(addr, "w1", "w2"); err != nil {
		testutils.AssertNoError(t, err, "workers not registered")
	}
	if err := waitForQueueGroup(redisAddr, queue, "wrk-w1", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "group w1 not ready")
	}
	if err := waitForQueueGroup(redisAddr, queue, "wrk-w2", 10*time.Second); err != nil {
		testutils.AssertNoError(t, err, "group w2 not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Streaming Round Robin Test")
	conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutils.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()

	client := pb.NewLLMServiceClient(conn)
	beforeW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	beforeW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))

	send := func(token string) (string, error) {
		job, err := dequeueNextJob(redisAddr, queue, "", 10*time.Second)
		if err != nil {
			return "", err
		}
		time.Sleep(100 * time.Millisecond)
		if err := publishTokens(redisAddr, job.Payload.JobID, []string{token, ""}); err != nil {
			return "", err
		}
		if err := pushResult(redisAddr, job.Payload.JobID, ""); err != nil {
			return "", err
		}
		return token, nil
	}

	collect := func(token string) string {
		ctxStream, cancelStream := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelStream()
		stream, err := client.GenerateStream(ctxStream, NewQueryBuilder().WithPrompt("hi").Build())
		testutils.AssertNoError(t, err, "generate stream")

		// Start worker AFTER stream is initiated to ensure subscription is active
		errCh := make(chan error, 1)
		go func() {
			// Give orchestrator time to set up subscription
			time.Sleep(50 * time.Millisecond)
			_, err := send(token)
			errCh <- err
		}()

		var out string
		for {
			resp, err := stream.Recv()
			if err != nil {
				testutils.AssertNoError(t, err, "recv stream")
			}
			out += resp.GetOutputText()
			if resp.GetEos() {
				break
			}
		}
		if err := <-errCh; err != nil {
			testutils.AssertNoError(t, err, "complete stream")
		}
		return out
	}

	first := collect("w1")
	second := collect("w2")
	afterW1 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w1"))
	afterW2 := testutil.ToFloat64(metrics.JobsScheduled.WithLabelValues("w2"))
	deltaTotal := (afterW1 - beforeW1) + (afterW2 - beforeW2)
	testutils.AssertTrue(t, deltaTotal >= 2, "expected two stream jobs to be scheduled, total delta=%f", deltaTotal)
	testutils.AssertTrue(t, first != second, "expected different streams, got %s and %s", first, second)
	logger.Success("Streaming round robin test completed successfully")
	logger.SectionEnd("Execute Streaming Round Robin Test")
}
