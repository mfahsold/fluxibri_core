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

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

func startRedis(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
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

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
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
	if err := cmd.Start(); err != nil {
		t.Skipf("start redis: %v", err)
	}

	cleanup = func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}

	addr = fmt.Sprintf("127.0.0.1:%d", port)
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

	c, err := redis.Dial("tcp", addr)
	if err != nil {
		cleanup()
		t.Fatalf("redis dial: %v", err)
	}
	defer c.Close()
	if _, err := c.Do("FT._LIST"); err != nil {
		cleanup()
		if strings.Contains(err.Error(), "unknown command") {
			t.Skip("RediSearch module not available; skipping integration test")
		}
		t.Fatalf("redis RediSearch probe failed: %v", err)
	}

	return addr, cleanup
}

func TestRetrieveLive(t *testing.T) {
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}

	index := "test_idx"
	client := redisearch.NewClient(addr, index)
	_ = client.Drop()
	schema := redisearch.NewSchema(redisearch.DefaultOptions).
		AddField(redisearch.NewTextField("text")).
		AddField(redisearch.NewTextField("title"))
	if err := client.CreateIndex(schema); err != nil {
		t.Fatalf("create index: %v", err)
	}
	doc := redisearch.NewDocument("d1", 1.0).
		Set("text", "hello world").
		Set("title", "greeting")
	if err := client.IndexOptions(redisearch.DefaultIndexingOptions, doc); err != nil {
		t.Fatalf("index doc: %v", err)
	}

	svc := &Service{backends: []Backend{&redisBackend{client: client}}}
	resp, err := svc.Retrieve(context.Background(), &pb.RetrievalRequest{QueryText: "hello", TopK: 1})
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if len(resp.GetResults()) != 1 {
		t.Fatalf("expected 1 result got %d", len(resp.GetResults()))
	}
	r := resp.GetResults()[0]
	if r.GetDocId() != "d1" || r.GetContent() != "hello world" {
		t.Fatalf("unexpected doc %+v", r)
	}
}
