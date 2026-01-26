// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package retriever

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	"github.com/gomodule/redigo/redis"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func startRedis(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Redis Binary")
	bin := os.Getenv("REDIS_SERVER_BIN")
	if bin == "" {
		if _, err := exec.LookPath("redis-stack-server"); err == nil {
			bin = "redis-stack-server"
		} else {
			bin = "redis-server"
		}
	}
	if _, err := exec.LookPath(bin); err != nil {
		t.Skipf("redis-server not found: %v", err)
	}
	logger.SectionEnd("Setup Redis Binary")

	logger.SectionStart("Start Redis Server")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()

	dir := t.TempDir()
	cmd := exec.Command(bin,
		"--port", strconv.Itoa(port),
		"--bind", "127.0.0.1",
		"--dir", dir,
		"--save", "",
		"--appendonly", "no",
	)
	testutil.AssertNoError(t, cmd.Start(), "start redis")

	cleanup = func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}

	addr = fmt.Sprintf("127.0.0.1:%d", port)
	logger.SectionEnd("Start Redis Server")

	logger.SectionStart("Wait for Redis Ready")
	ready := false
	for i := 0; i < 50; i++ {
		c, err := redis.Dial("tcp", addr)
		if err == nil {
			c.Close()
			ready = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		cleanup()
		t.Skip("redis-server not ready")
	}
	logger.SectionEnd("Wait for Redis Ready")

	logger.SectionStart("Verify RediSearch")
	c, err := redis.Dial("tcp", addr)
	testutil.AssertNoError(t, err, "redis dial")
	defer c.Close()
	if _, err := c.Do("FT._LIST"); err != nil {
		cleanup()
		if strings.Contains(err.Error(), "unknown command") {
			t.Skip("RediSearch module not available; skipping integration test")
		}
		testutil.AssertNoError(t, err, "redis RediSearch probe")
	}
	logger.Success("Redis server with RediSearch started successfully")
	logger.SectionEnd("Verify RediSearch")

	return addr, cleanup
}

func TestRetrieveLive(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Start Redis Server")
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	logger.SectionEnd("Start Redis Server")

	logger.SectionStart("Setup RediSearch Index")
	index := "test_idx"
	client := redisearch.NewClient(addr, index)
	_ = client.Drop()
	schema := redisearch.NewSchema(redisearch.DefaultOptions).
		AddField(redisearch.NewTextField("text")).
		AddField(redisearch.NewTextField("title"))
	testutil.AssertNoError(t, client.CreateIndex(schema), "create index")
	logger.SectionEnd("Setup RediSearch Index")

	logger.SectionStart("Index Test Document")
	doc := redisearch.NewDocument("d1", 1.0).
		Set("text", "hello world").
		Set("title", "greeting")
	testutil.AssertNoError(t, client.IndexOptions(redisearch.DefaultIndexingOptions, doc), "index doc")
	logger.SectionEnd("Index Test Document")

	logger.SectionStart("Perform Retrieval")
	svc := &Service{backends: []Backend{&redisBackend{client: client}}}
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hello", TopK: 1})
	testutil.AssertNoError(t, err, "Retrieve")
	testutil.AssertEqual(t, 1, len(resp.GetResults()), "expected 1 result")
	logger.SectionEnd("Perform Retrieval")

	logger.SectionStart("Verify Result")
	r := resp.GetResults()[0]
	testutil.AssertEqual(t, "d1", r.GetDocId(), "document ID")
	testutil.AssertEqual(t, "hello world", r.GetContent(), "document content")
	logger.Success("Live retrieval test completed successfully")
	logger.SectionEnd("Verify Result")
}
