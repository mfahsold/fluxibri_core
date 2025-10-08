// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	orchestrator "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/redis/go-redis/v9"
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
		testutil.AssertNoError(t, err, "redis container")
	}
	host, err := redisC.Host(ctx)
	if err != nil {
		testutil.AssertNoError(t, err, "redis host")
	}
	port, err := redisC.MappedPort(ctx, "6379/tcp")
	if err != nil {
		testutil.AssertNoError(t, err, "redis port")
	}
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port.Port())

	t.Setenv("FLUXIBRI_MAX_WAIT", "60s")
	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		testutil.AssertNoError(t, err, "retriever listen")
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, retrieverStub{})
	go rSrv.Serve(rLis)
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

	t.Setenv("NO_DOTENV", "1")
	t.Setenv("NODE_REGISTRY_BACKEND", "redis")
	config.Load()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		testutil.AssertNoError(t, err, "listen")
	}
	gSrv := grpc.NewServer()
	nrSvc, err := noderegistry.NewService()
	if err != nil {
		testutil.AssertNoError(t, err, "node registry service")
	}
	srv, err := orchestrator.NewServer(nrSvc.Registry(), nil)
	if err != nil {
		testutil.AssertNoError(t, err, "NewServer")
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Environment")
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
	t.Setenv("ORCHESTRATOR_HOST", host)
	t.Setenv("ORCHESTRATOR_GRPC_PORT", port)
	t.Setenv("MICRO_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Wait for Services")
	if err := waitForPort(addr, 10*time.Second); err != nil {
		testutil.AssertNoError(t, err, "orchestrator not ready")
	}
	if err := ensureTestWorker(addr, "worker_micro", config.JobQueueMicro()); err != nil {
		testutil.AssertNoError(t, err, "register worker")
	}
	if err := waitForWorkers(addr, "worker_micro"); err != nil {
		testutil.AssertNoError(t, err, "worker not registered")
	}
	if err := waitForQueueGroup(config.JobQueueMicro(), "wrk-micro", 10*time.Second); err != nil {
		testutil.AssertNoError(t, err, "queue group not ready")
	}
	logger.SectionEnd("Wait for Services")

	logger.SectionStart("Execute Test Request")
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial orchestrator")
	defer conn.Close()

	done := make(chan error, 1)
	go func() {
		done <- completeNextJob(config.JobQueueMicro(), "wrk-micro", "ok", 10*time.Second)
	}()
	client := pb.NewLLMServiceClient(conn)
	ctxCall, cancelCall := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelCall()
	resp, err := client.Generate(ctxCall, &pb.GenerateRequest{Prompt: "hi"})
	if err != nil {
		logQueueDepths(t, "jobs.micro", "jobs.small")
		if perr := <-done; perr != nil {
			t.Logf("complete job error: %v", perr)
		}
		testutil.AssertNoError(t, err, "generate request")
	}
	if perr := <-done; perr != nil {
		testutil.AssertNoError(t, perr, "complete job")
	}
	testutil.AssertEqual(t, "ok", resp.GetOutputText(), "response output text")
	logger.Success("Smoke startup test completed successfully")
	logger.SectionEnd("Execute Test Request")
}

func logQueueDepths(t *testing.T, queues ...string) {
	t.Helper()
	addr := os.Getenv("REDIS_HOST") + ":" + os.Getenv("REDIS_PORT")
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	defer rdb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, q := range queues {
		if q == "" {
			continue
		}
		n, err := rdb.XLen(ctx, q).Result()
		if err != nil {
			t.Logf("queue %s len error: %v", q, err)
			continue
		}
		t.Logf("queue %s len=%d", q, n)
		if groups, err := rdb.XInfoGroups(ctx, q).Result(); err == nil {
			for _, g := range groups {
				t.Logf("queue %s group=%s pending=%d consumers=%d", q, g.Name, g.Pending, g.Consumers)
			}
		}
		if msgs, err := rdb.XRange(ctx, q, "-", "+").Result(); err == nil && len(msgs) > 0 {
			if data, ok := msgs[0].Values["data"].(string); ok {
				t.Logf("queue %s first-msg=%s", q, data)
			}
		}
	}
}
