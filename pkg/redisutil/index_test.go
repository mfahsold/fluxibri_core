// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Start Redis Server")
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	logger.Metric("redis_addr", addr, "address")
	logger.SectionEnd("Start Redis Server")

	logger.SectionStart("Create Redis Client")
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	ctx := context.Background()
	logger.SectionEnd("Create Redis Client")

	logger.SectionStart("Check RediSearch Availability")
	if err := rdb.Do(ctx, "FT._LIST").Err(); err != nil {
		testutil.AssertNoError(t, err, "RediSearch should be available")
	}
	logger.SectionEnd("Check RediSearch Availability")

	logger.SectionStart("Ensure Index First Time")
	err := EnsureIndex(ctx, rdb, "emb_idx")
	testutil.AssertNoError(t, err, "first ensure index should succeed")
	logger.SectionEnd("Ensure Index First Time")

	logger.SectionStart("Ensure Index Second Time (Idempotent)")
	err = EnsureIndex(ctx, rdb, "emb_idx")
	testutil.AssertNoError(t, err, "second ensure index should succeed (idempotent)")
	logger.SectionEnd("Ensure Index Second Time (Idempotent)")

	logger.SectionStart("Verify Index Structure")
	res, err := rdb.Do(ctx, "FT.INFO", "emb_idx").Result()
	testutil.AssertNoError(t, err, "FT.INFO should succeed")
	vals, err := InfoToMap(res)
	testutil.AssertNoError(t, err, "parsing FT.INFO should succeed")
	logger.SectionEnd("Verify Index Structure")

	logger.SectionStart("Extract and Validate Fields")
	fields := map[string]struct{}{}
	addField := func(v any) {
		if parts, ok := v.([]any); ok {
			for j := 0; j+1 < len(parts); j += 2 {
				k, ok := parts[j].(string)
				if !ok {
					continue
				}
				if k == "attribute" || k == "identifier" || k == "name" {
					if s, ok := parts[j+1].(string); ok {
						fields[s] = struct{}{}
					}
				}
			}
			return
		}
		if m, ok := v.(map[string]any); ok {
			for mk, mv := range m {
				if mk == "attribute" || mk == "identifier" || mk == "name" {
					if s, ok := mv.(string); ok {
						fields[s] = struct{}{}
					}
				}
			}
			return
		}
		if m, ok := v.(map[any]any); ok {
			for mk, mv := range m {
				ks, ok := mk.(string)
				if !ok {
					continue
				}
				if ks == "attribute" || ks == "identifier" || ks == "name" {
					if s, ok := mv.(string); ok {
						fields[s] = struct{}{}
					}
				}
			}
			return
		}
	}
	for _, key := range []string{"attributes", "fields"} {
		attr, ok := vals[key]
		if !ok {
			continue
		}
		switch attrs := attr.(type) {
		case []any:
			for _, a := range attrs {
				addField(a)
			}
		case map[string]any:
			for _, v := range attrs {
				addField(v)
			}
		case map[any]any:
			for _, v := range attrs {
				addField(v)
			}
		}
	}
	testutil.AssertTrue(t, len(fields) > 0, "should have some fields in index")
	_, hasText := fields["text"]
	testutil.AssertTrue(t, hasText, "index should have text field")
	_, hasContent := fields["content"]
	testutil.AssertTrue(t, hasContent, "index should have content field")
	logger.Metric("index_fields_found", len(fields), "count")
	logger.Success("Redis index creation and idempotency working correctly")
	logger.SectionEnd("Extract and Validate Fields")
}
