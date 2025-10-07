// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerregistry

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// Global test infrastructure
var (
	testMiniredis   *miniredis.Miniredis
	testRedisClient *redis.Client
)

func TestMain(m *testing.M) {
	// Setup global miniredis instance
	testMiniredis = miniredis.NewMiniRedis()
	if err := testMiniredis.Start(); err != nil {
		panic("failed to start miniredis: " + err.Error())
	}

	// Create Redis client
	testRedisClient = redis.NewClient(&redis.Options{
		Addr: testMiniredis.Addr(),
	})

	// Run tests
	code := m.Run()

	// Cleanup
	testRedisClient.Close()
	testMiniredis.Close()

	os.Exit(code)
}

// cleanRedisForTest flushes test-specific Redis keys to ensure test isolation.
// Call this in tests that use the shared Redis client.
// Supports both exact keys and glob patterns (e.g., "nodes:*").
func cleanRedisForTest(t *testing.T, keys ...string) {
	t.Helper()
	ctx := context.Background()
	for _, key := range keys {
		// Check if it's a pattern (contains * or ?)
		if strings.ContainsAny(key, "*?") {
			// Use SCAN to find matching keys
			iter := testRedisClient.Scan(ctx, 0, key, 100).Iterator()
			for iter.Next(ctx) {
				if err := testRedisClient.Del(ctx, iter.Val()).Err(); err != nil {
					t.Logf("warning: failed to clean key %s: %v", iter.Val(), err)
				}
			}
			if err := iter.Err(); err != nil {
				t.Logf("warning: scan error for pattern %s: %v", key, err)
			}
		} else {
			// Exact key deletion
			if err := testRedisClient.Del(ctx, key).Err(); err != nil {
				t.Logf("warning: failed to clean key %s: %v", key, err)
			}
		}
	}
}

func TestRegisterAndHeartbeat(t *testing.T) {
	cleanRedisForTest(t, "nodes:*", "result:*")
	ctx := context.Background()

	if err := Register(ctx, testRedisClient, "n1", Worker{ModelClass: "phi", Addr: "1"}, time.Second); err != nil {
		t.Fatalf("register: %v", err)
	}
	w, err := Info(ctx, testRedisClient, "n1")
	if err != nil || w.ModelClass != "phi" || w.Status != "idle" {
		t.Fatalf("info after register: %+v err=%v", w, err)
	}
	if err := Heartbeat(ctx, testRedisClient, "n1", time.Second); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	ttl, err := testRedisClient.TTL(ctx, "nodes:n1").Result()
	if err != nil {
		t.Fatalf("ttl: %v", err)
	}
	if ttl <= 0 {
		t.Fatalf("expected ttl >0, got %v", ttl)
	}

	if err := IncActiveJobs(ctx, testRedisClient, "n1"); err != nil {
		t.Fatalf("inc jobs: %v", err)
	}
	w, _ = Info(ctx, testRedisClient, "n1")
	if w.ActiveJobs != 1 {
		t.Fatalf("expected 1 job, got %d", w.ActiveJobs)
	}
	if err := DecActiveJobs(ctx, testRedisClient, "n1"); err != nil {
		t.Fatalf("dec jobs: %v", err)
	}
	w, _ = Info(ctx, testRedisClient, "n1")
	if w.ActiveJobs != 0 {
		t.Fatalf("expected 0 jobs, got %d", w.ActiveJobs)
	}
}

func TestActiveJobCounts(t *testing.T) {
	cleanRedisForTest(t, "nodes:*", "result:*")
	ctx := context.Background()

	if err := Register(ctx, testRedisClient, "n1", Worker{ModelClass: "phi", Addr: "1"}, 0); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := Register(ctx, testRedisClient, "n2", Worker{ModelClass: "phi", Addr: "2"}, 0); err != nil {
		t.Fatalf("register n2: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := IncActiveJobs(ctx, testRedisClient, "n1"); err != nil {
			t.Fatalf("inc n1: %v", err)
		}
	}
	if err := IncActiveJobs(ctx, testRedisClient, "n2"); err != nil {
		t.Fatalf("inc n2: %v", err)
	}
	if err := DecActiveJobs(ctx, testRedisClient, "n2"); err != nil {
		t.Fatalf("dec n2: %v", err)
	}

	counts, err := ActiveJobCounts(ctx, testRedisClient, []string{"n1", "n2", "missing"})
	if err != nil {
		t.Fatalf("active job counts: %v", err)
	}
	if counts["n1"] != 3 {
		t.Fatalf("expected n1=3, got %d", counts["n1"])
	}
	if val, ok := counts["n2"]; !ok || val != 0 {
		t.Fatalf("expected n2=0 present, got %d (present=%v)", val, ok)
	}
	if _, ok := counts["missing"]; ok {
		t.Fatalf("expected missing worker to be absent, got %v", counts["missing"])
	}
}
