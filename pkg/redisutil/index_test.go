package redisutil

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func startRedis(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	bin := os.Getenv("REDIS_SERVER_BIN")
	if bin == "" {
		if _, err := exec.LookPath("redis-stack-server"); err == nil {
			bin = "redis-stack-server"
		} else if _, err := exec.LookPath("redis-server"); err == nil {
			bin = "redis-server"
		} else {
			t.Skip("redis-server not found")
		}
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
		c := redis.NewClient(&redis.Options{Addr: addr})
		if err := c.Ping(context.Background()).Err(); err == nil {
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

func TestEnsureIndexIdempotent(t *testing.T) {
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}

	rdb := redis.NewClient(&redis.Options{Addr: addr})
	ctx := context.Background()

	if err := rdb.Do(ctx, "FT._LIST").Err(); err != nil {
		t.Skipf("rediSearch not available: %v", err)
	}

	if err := EnsureIndex(ctx, rdb, "emb_idx"); err != nil {
		t.Fatalf("ensure1: %v", err)
	}
	if err := EnsureIndex(ctx, rdb, "emb_idx"); err != nil {
		t.Fatalf("ensure2: %v", err)
	}

	res, err := rdb.Do(ctx, "FT.INFO", "emb_idx").Result()
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	vals, err := InfoToMap(res)
	if err != nil {
		t.Fatalf("parse info: %v", err)
	}
	fields := map[string]struct{}{}
	for _, key := range []string{"attributes", "fields"} {
		attr, ok := vals[key]
		if !ok {
			continue
		}
		attrs, _ := attr.([]any)
		for _, a := range attrs {
			parts, _ := a.([]any)
			for j := 0; j+1 < len(parts); j += 2 {
				k, ok := parts[j].(string)
				if !ok {
					continue
				}
				if k == "attribute" || k == "identifier" || k == "name" {
					if v, ok := parts[j+1].(string); ok {
						fields[v] = struct{}{}
					}
				}
			}
		}
	}
	if _, ok := fields["text"]; !ok {
		t.Fatalf("missing text field: %v", fields)
	}
	if _, ok := fields["content"]; !ok {
		t.Fatalf("missing content field: %v", fields)
	}
}
