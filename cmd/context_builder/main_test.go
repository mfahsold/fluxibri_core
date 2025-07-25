package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	redigo "github.com/gomodule/redigo/redis"
	"github.com/mfahsold/llm_local/pkg/redisutil"
	goredis "github.com/redis/go-redis/v9"
)

func TestIndexSearch(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello world"), 0o644)
	cfg := config{docsDir: dir, indexPath: filepath.Join(dir, "idx.json")}
	idx, err := buildIndex(cfg)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := idx.Save(cfg.indexPath); err != nil {
		t.Fatalf("save: %v", err)
	}
	var loaded Index
	if err := loaded.Load(cfg.indexPath); err != nil {
		t.Fatalf("load: %v", err)
	}
	res := loaded.Search("hello", 1)
	if len(res) != 1 || res[0] == "" {
		t.Fatalf("unexpected result %v", res)
	}
}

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
	_ = l.Close()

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

	addr = fmt.Sprintf("127.0.0.1:%d", port)
	ready := false
	for i := 0; i < 50; i++ {
		c, err := redigo.Dial("tcp", addr)
		if err == nil {
			_ = c.Close()
			ready = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Kill()
		t.Skip("redis-server not ready")
	}

	cleanup = func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
	return addr, cleanup
}

func TestRunEOneshot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CTX_DOC_DIR", dir)
	t.Setenv("CTX_PERSIST_PATH", filepath.Join(dir, "idx.json"))
	t.Setenv("CTX_ONESHOT", "1")

	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("foo"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	if err := RunE(); err != nil {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "idx.json")); err != nil {
		t.Fatalf("index not created: %v", err)
	}
}

func TestRunERedis(t *testing.T) {
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}

	c := goredis.NewClient(&goredis.Options{Addr: addr})
	defer func() { _ = c.Close() }()
	if _, err := c.Do(context.Background(), "FT._LIST").Result(); err != nil {
		t.Skipf("rediSearch not available: %v", err)
	}

	host, port, _ := net.SplitHostPort(addr)
	dir := t.TempDir()
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("RS_INDEX_NAME", "emb_idx")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("CTX_DOC_DIR", dir)
	t.Setenv("CTX_PERSIST_PATH", filepath.Join(dir, "idx.json"))
	t.Setenv("CTX_ONESHOT", "1")
	t.Setenv("CTX_INDEX_REDIS", "1")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)

	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello world"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	if err := RunE(); err != nil {
		t.Fatalf("%v", err)
	}
	res, err := c.Do(context.Background(), "FT.INFO", "emb_idx").Result()
	if err != nil {
		t.Fatalf("FT.INFO: %v", err)
	}
	vals, err := redisutil.InfoToMap(res)
	if err != nil {
		t.Fatalf("parse info: %v", err)
	}
	failures, err := redigo.Int(vals["indexing_failures"], nil)
	if err != nil {
		t.Fatalf("parse failures: %v", err)
	}
	if failures != 0 {
		t.Fatalf("indexing failures: %d", failures)
	}

	client := redisearch.NewClient(addr, "emb_idx")
	q := redisearch.NewQuery("hello").Limit(0, 1)
	docs, _, err := client.Search(q)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(docs) == 0 {
		t.Fatalf("no docs indexed")
	}
}
