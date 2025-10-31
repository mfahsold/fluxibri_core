// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/redisutil"
	"github.com/mfahsold/fluxibri_core/pkg/retriever"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	testutils "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Seeds a few documents into RediSearch with a simple TEXT field.
func seedRedisDocs(t *testing.T, addr, index string) {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD"), PoolSize: 10})
	ctx := context.Background()
	if err := redisutil.EnsureIndex(ctx, rdb, index); err != nil {
		testutil.AssertNoError(t, err, "ensure index")
	}
	docs := map[string]string{
		"doc:1": "alpha apple banana",
		"doc:2": "beta orange",
		"doc:3": "gamma apple",
	}
	for k, v := range docs {
		if err := rdb.HSet(ctx, k, "text", v).Err(); err != nil {
			testutil.AssertNoError(t, err, "HSET %s", k)
		}
	}
	// Give RediSearch a moment to index
	time.Sleep(250 * time.Millisecond)
	rdb.Close()
}

func TestSmokeRetrieverRedisBaseline(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	if os.Getenv("SKIP_INTEGRATION_TESTS") != "" {
		t.Skip("skipping in CI")
	}
	ctx := context.Background()

	logger.SectionStart("Redis Container Setup")
	// Start Redis Stack container
	req := testcontainers.ContainerRequest{Image: "redis/redis-stack-server:latest", ExposedPorts: []string{"6379/tcp"}, WaitingFor: wait.ForListeningPort("6379/tcp")}
	redisC, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{ContainerRequest: req, Started: true})
	testutil.AssertNoError(t, err, "redis container startup")
	defer func() { _ = redisC.Terminate(ctx) }()
	host, _ := redisC.Host(ctx)
	port, _ := redisC.MappedPort(ctx, "6379/tcp")
	addr := net.JoinHostPort(host, port.Port())
	logger.SectionEnd("Redis Container Setup")

	logger.SectionStart("Configuration Setup")
	testutils.SetupRedisEnvWithAddr(t, addr)
	t.Setenv("RS_INDEX_NAME", "emb_idx")
	t.Setenv("CTX_STORE", "redissearch")
	t.Setenv("NO_DOTENV", "1")
	config.Load()
	seedRedisDocs(t, addr, "emb_idx")
	logger.SectionEnd("Configuration Setup")

	logger.SectionStart("Retriever Service Setup")
	// Start retriever gRPC
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen on localhost")
	srv := grpc.NewServer(grpc.Creds(insecure.NewCredentials()))
	pb.RegisterRetrieverServer(srv, retriever.NewService())
	go srv.Serve(lis)
	defer srv.Stop()

	conn, err := grpc.Dial(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial retriever service")
	defer conn.Close()
	cli := pb.NewRetrieverClient(conn)
	logger.SectionEnd("Retriever Service Setup")

	logger.SectionStart("Query Execution")
	// Query and measure basic latency + recall
	start := time.Now()
	resp, err := cli.Retrieve(ctx, &pb.RetrievalRequest{QueryText: "apple", TopK: 2})
	testutil.AssertNoError(t, err, "retrieve query execution")
	dur := time.Since(start)
	testutil.AssertTrue(t, dur > 0, "query duration should be positive")
	logger.Metric("query_duration_ms", float64(dur.Milliseconds()), "ms")
	logger.SectionEnd("Query Execution")

	logger.SectionStart("Result Validation")
	// Expect doc:1 and/or doc:3 in results
	got := map[string]struct{}{}
	for _, d := range resp.GetResults() {
		got[d.GetDocId()] = struct{}{}
	}
	testutil.AssertTrue(t, len(got) > 0, "should have at least one result")
	if _, ok1 := got["doc:1"]; !ok1 {
		testutil.AssertTrue(t, false, "expected doc:1 in results: %+v", resp.GetResults())
	}
	logger.Success("Found expected document doc:1 in results")
	logger.SectionEnd("Result Validation")
}
