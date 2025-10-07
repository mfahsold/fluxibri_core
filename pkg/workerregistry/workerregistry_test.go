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
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	cleanRedisForTest(t, "nodes:*", "result:*")
	ctx := context.Background()

	logger.SectionStart("Register Worker")
	err := Register(ctx, testRedisClient, "n1", Worker{ModelClass: "phi", Addr: "1"}, time.Second)
	testutil.AssertNoError(t, err, "register worker n1")
	logger.Metric("worker_id", "n1", "string")
	logger.Metric("model_class", "phi", "string")
	logger.SectionEnd("Register Worker")

	logger.SectionStart("Verify Worker Info")
	w, err := Info(ctx, testRedisClient, "n1")
	testutil.AssertNoError(t, err, "get worker info")
	testutil.AssertEqual(t, w.ModelClass, "phi", "model class")
	testutil.AssertEqual(t, w.Status, "idle", "worker status")
	logger.Success("Worker registered with correct info")
	logger.SectionEnd("Verify Worker Info")

	logger.SectionStart("Send Heartbeat")
	err = Heartbeat(ctx, testRedisClient, "n1", time.Second)
	testutil.AssertNoError(t, err, "send heartbeat")
	ttl, err := testRedisClient.TTL(ctx, "nodes:n1").Result()
	testutil.AssertNoError(t, err, "get TTL")
	testutil.AssertTrue(t, ttl > 0, "TTL should be positive")
	logger.Metric("ttl_ms", ttl.Milliseconds(), "ms")
	logger.SectionEnd("Send Heartbeat")

	logger.SectionStart("Manage Active Jobs")
	err = IncActiveJobs(ctx, testRedisClient, "n1")
	testutil.AssertNoError(t, err, "increment active jobs")
	w, _ = Info(ctx, testRedisClient, "n1")
	testutil.AssertEqual(t, w.ActiveJobs, 1, "active jobs after increment")
	logger.Metric("active_jobs_after_inc", w.ActiveJobs, "count")

	err = DecActiveJobs(ctx, testRedisClient, "n1")
	testutil.AssertNoError(t, err, "decrement active jobs")
	w, _ = Info(ctx, testRedisClient, "n1")
	testutil.AssertEqual(t, w.ActiveJobs, 0, "active jobs after decrement")
	logger.Metric("active_jobs_after_dec", w.ActiveJobs, "count")
	logger.Success("Job count tracking works correctly")
	logger.SectionEnd("Manage Active Jobs")
}

func TestActiveJobCounts(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	cleanRedisForTest(t, "nodes:*", "result:*")
	ctx := context.Background()

	logger.SectionStart("Register Multiple Workers")
	err := Register(ctx, testRedisClient, "n1", Worker{ModelClass: "phi", Addr: "1"}, 0)
	testutil.AssertNoError(t, err, "register n1")
	err = Register(ctx, testRedisClient, "n2", Worker{ModelClass: "phi", Addr: "2"}, 0)
	testutil.AssertNoError(t, err, "register n2")
	logger.Metric("workers_registered", 2, "count")
	logger.SectionEnd("Register Multiple Workers")

	logger.SectionStart("Distribute Jobs Across Workers")
	for i := 0; i < 3; i++ {
		err := IncActiveJobs(ctx, testRedisClient, "n1")
		testutil.AssertNoError(t, err, "inc n1 job")
	}
	err = IncActiveJobs(ctx, testRedisClient, "n2")
	testutil.AssertNoError(t, err, "inc n2 job")
	err = DecActiveJobs(ctx, testRedisClient, "n2")
	testutil.AssertNoError(t, err, "dec n2 job")
	logger.Metric("n1_jobs", 3, "count")
	logger.Metric("n2_jobs", 0, "count")
	logger.SectionEnd("Distribute Jobs Across Workers")

	logger.SectionStart("Query Job Counts")
	counts, err := ActiveJobCounts(ctx, testRedisClient, []string{"n1", "n2", "missing"})
	testutil.AssertNoError(t, err, "get active job counts")
	testutil.AssertEqual(t, counts["n1"], 3, "n1 job count")
	
	val, ok := counts["n2"]
	testutil.AssertTrue(t, ok, "n2 should be present")
	testutil.AssertEqual(t, val, 0, "n2 job count")
	
	_, ok = counts["missing"]
	testutil.AssertFalse(t, ok, "missing worker should not be present")
	logger.Success("Job count query handles existing and missing workers")
	logger.SectionEnd("Query Job Counts")
}
