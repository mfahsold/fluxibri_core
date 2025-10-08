// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service" // alias avoids "unused/undefined" errors
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	th "github.com/mfahsold/fluxibri_core/tests/testhelpers"
	"github.com/redis/go-redis/v9"
	viper "github.com/spf13/viper"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
)

var (
	_ = testutil.NewLogger
	_ = testutil.NewPerformanceTracker
)

type stubRetriever struct{ docs []string }

func (s stubRetriever) Retrieve(
	ctx context.Context,
	in *pb.RetrievalRequest,
	opts ...grpc.CallOption,
) (*pb.RetrievalResponse, error) {
	res := make([]*pb.Document, len(s.docs))
	for i, d := range s.docs {
		res[i] = &pb.Document{Content: d}
	}
	return &pb.RetrievalResponse{Results: res}, nil
}

func TestRequestContext(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	stub := stubRetriever{docs: []string{"a", "b"}}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	out := requestContext(context.Background(), stub, "foo", 2)
	testutil.AssertEqual(t, 2, len(out), "output length")
	testutil.AssertEqual(t, "a", out[0], "first document")
	testutil.AssertEqual(t, "b", out[1], "second document")
	logger.Success("Request context retrieved correctly")
	logger.SectionEnd("Test Execution")
}

func TestCheckModelPathEmpty(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	called := false
	fatalf = func(format string, args ...interface{}) { called = true }
	defer func() { fatalf = log.Fatalf }()
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	checkModelPath("")
	testutil.AssertTrue(t, called, "fatalf function called")
	logger.Success("Model path validation works correctly")
	logger.SectionEnd("Test Execution")
}

type stubService struct{}

func (stubService) Generate(context.Context, string, llmservice.GenerateOptions, func(string) bool) error {
	return nil
}
func (stubService) Embed(string) ([]float64, error)          { return nil, nil }
func (stubService) Close() error                             { return nil }
func (stubService) GetLastMetrics() *llmservice.TokenMetrics { return nil }

func init() {
	viper.AutomaticEnv()
	if os.Getenv("BIG_MODEL_PATH") == "" {
		_ = os.Setenv("BIG_MODEL_PATH", "dummy")
	}
	if os.Getenv("NO_DOTENV") == "" {
		_ = os.Setenv("NO_DOTENV", "1")
	}
}

func TestRunCancelled(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	th.UseTestMetrics(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	os.Setenv("BIG_MODEL_PATH", "dummy")
	serviceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { serviceNew = llmservice.NewFromEnv }()
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err := run(ctx, nil, nil)
	testutil.AssertTrue(t, errors.Is(err, context.Canceled), "context cancellation handled")
	logger.Success("Run cancelled correctly on context cancellation")
	logger.SectionEnd("Test Execution")
}

func TestRunRedisOptions(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	th.UseTestMetrics(t)
	mr := miniredis.RunT(t)
	defer mr.Close()

	host, port, _ := strings.Cut(mr.Addr(), ":")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	t.Setenv("BIG_MODEL_PATH", "dummy")
	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("REDIS_POOL_SIZE", "6")
	t.Setenv("REDIS_POOL_TIMEOUT_MS", "180")
	cfgpkg.Load()

	serviceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { serviceNew = llmservice.NewFromEnv }()

	optsCh := make(chan *redis.Options, 1)
	newRedisClient = func(o *redis.Options) *redis.Client {
		optsCh <- o
		return redis.NewClient(o)
	}
	defer func() { newRedisClient = redis.NewClient }()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready := make(chan struct{})
	go func() {
		_ = run(ctx, nil, ready)
		close(done)
	}()
	<-ready
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	addr := th.WaitForMetricsAddr(t)
	testutil.AssertFalse(t, strings.HasSuffix(addr, ":0"), "metrics address assigned")

	var opts *redis.Options
	select {
	case opts = <-optsCh:
	case <-time.After(200 * time.Millisecond):
		testutil.AssertTrue(t, false, "redis client created within timeout")
	}
	cancel()
	<-done

	testutil.AssertNotNil(t, opts, "redis options received")
	testutil.AssertEqual(t, 6, opts.PoolSize, "pool size")
	testutil.AssertEqual(t, 180*time.Millisecond, opts.PoolTimeout, "pool timeout")
	logger.Success("Redis options configured correctly")
	logger.SectionEnd("Test Execution")
}

func TestClaimPending(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	testutil.AssertNoError(t, rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(), "create consumer group")
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "c1", Streams: []string{stream, ">"}, Count: 1})
	mr.FastForward(time.Minute + time.Second)
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	claimPending(context.Background(), rdb, stream, group, "c2", time.Minute, time.Second)
	pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
	testutil.AssertNoError(t, err, "get pending messages")
	testutil.AssertEqual(t, 1, len(pend), "pending messages count")
	testutil.AssertEqual(t, id, pend[0].ID, "message ID")
	testutil.AssertEqual(t, "c2", pend[0].Consumer, "consumer name")
	logger.Success("Pending messages claimed correctly")
	logger.SectionEnd("Test Execution")
}

func TestAutoClaim(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	testutil.AssertNoError(t, rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(), "create consumer group")
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	ch := make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	go autoClaim(ctx, rdb, stream, group, "c2", ch, time.Second, 10*time.Millisecond)

	select {
	case got := <-ch:
		testutil.AssertEqual(t, id, got, "claimed message ID")
	case <-time.After(time.Second):
		testutil.AssertTrue(t, false, "message claimed within timeout")
	}
	logger.Success("Auto claim functionality works correctly")
	logger.SectionEnd("Test Execution")
}

func TestRunERequiresTLS(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	t.Setenv("PROM_PORT", "0")
	t.Setenv("BIG_MODEL_PATH", "dummy")
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("TLS_CERT", "")
	t.Setenv("TLS_KEY", "")
	t.Setenv("CA_CERT", "")
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_big"}
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err := RunE()
	testutil.AssertNotNil(t, err, "TLS error expected")
	testutil.AssertFalse(t, strings.Contains(buf.String(), "prometheus exporter"), "metrics exporter not started")
	logger.Success("TLS requirement enforced correctly")
	logger.SectionEnd("Test Execution")
}

func TestPrometheusAddrLogged(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	th.UseTestMetrics(t)
	mr := miniredis.RunT(t)
	defer mr.Close()

	host, port, _ := strings.Cut(mr.Addr(), ":")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	t.Setenv("PROM_PORT", "0")
	t.Setenv("BIG_MODEL_PATH", "dummy")
	cfgpkg.Load()

	serviceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { serviceNew = llmservice.NewFromEnv }()

	core, logs := observer.New(zap.InfoLevel)
	oldLogger := logging.Logger
	logging.Logger = zap.New(core)
	defer func() { logging.Logger = oldLogger }()
	defer func() { _ = logging.Logger.Sync() }()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready := make(chan struct{})
	go func() {
		_ = run(ctx, nil, ready)
		close(done)
	}()
	<-ready
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	addr := th.WaitForMetricsAddr(t)
	testutil.AssertFalse(t, strings.HasSuffix(addr, ":0"), "metrics address assigned")
	cancel()
	<-done

	found := false
	for _, entry := range logs.All() {
		if strings.Contains(entry.Message, "prometheus exporter") {
			found = true
			break
		}
	}
	testutil.AssertTrue(t, found, "prometheus exporter address logged")
	logger.Success("Prometheus address logging works correctly")
	logger.SectionEnd("Test Execution")
}

func TestLoadConfigThreadsFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Execution")
	t.Setenv("ENERGY_MODE", "performance")
	t.Setenv("WORKER_THREADS", "")
	cfg := loadConfig()
	testutil.AssertEqual(t, runtime.NumCPU(), cfg.threads, "threads fallback to CPU count")

	t.Setenv("WORKER_THREADS", "5")
	t.Setenv("ENERGY_MODE", "")
	cfg = loadConfig()
	testutil.AssertEqual(t, 5, cfg.threads, "threads override to specified value")
	logger.Success("Thread configuration fallback works correctly")
	logger.SectionEnd("Test Execution")
}
