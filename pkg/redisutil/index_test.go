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

// extractFields returns the attribute definitions from an FT.INFO result.
// The input can either be a slice or a map returned by go-redis.
func extractFields(info interface{}) []interface{} {
	switch v := info.(type) {
	case []interface{}:
		for i := 0; i+1 < len(v); i += 2 {
			key, ok := v[i].(string)
			if !ok {
				continue
			}
			if key == "attributes" || key == "fields" {
				attrs, _ := v[i+1].([]interface{})
				return attrs
			}
		}
	case map[string]interface{}:
		for _, k := range []string{"attributes", "fields"} {
			if val, ok := v[k]; ok {
				attrs, _ := val.([]interface{})
				return attrs
			}
		}
	}
	return nil
}

// fieldName extracts the attribute name from one attribute specification.
// Each attribute may again be represented as a slice or a map.
func fieldName(attr interface{}) string {
	switch a := attr.(type) {
	case []interface{}:
		for i := 0; i+1 < len(a); i += 2 {
			k, ok := a[i].(string)
			if !ok {
				continue
			}
			if k == "attribute" || k == "identifier" || k == "name" {
				if v, ok := a[i+1].(string); ok {
					return v
				}
			}
		}
	case map[string]interface{}:
		for _, k := range []string{"attribute", "identifier", "name"} {
			if val, ok := a[k]; ok {
				if s, ok := val.(string); ok {
					return s
				}
			}
		}
	}
	return ""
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

	info, err := rdb.Do(ctx, "FT.INFO", "emb_idx").Result()
	if err != nil {
		t.Fatalf("info: %v", err)
	}
	fields := map[string]struct{}{}
	for _, attr := range extractFields(info) {
		if name := fieldName(attr); name != "" {
			fields[name] = struct{}{}
		}
	}
	if _, ok := fields["text"]; !ok {
		t.Fatalf("missing text field: %v", fields)
	}
	if _, ok := fields["content"]; !ok {
		t.Fatalf("missing content field: %v", fields)
	}
}
