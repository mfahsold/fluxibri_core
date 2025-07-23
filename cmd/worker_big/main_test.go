package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	cfgpkg "github.com/mfahsold/llm_local/pkg/config"
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service" // alias avoids "unused/undefined" errors
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/metrics"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"net/http"
	"net/http/httptest"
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
	stub := stubRetriever{docs: []string{"a", "b"}}
	out := requestContext(context.Background(), stub, "foo", 2)
	if len(out) != 2 || out[0] != "a" || out[1] != "b" {
		t.Fatalf("unexpected output %v", out)
	}
}

func TestCheckModelPathEmpty(t *testing.T) {
	called := false
	fatalf = func(format string, args ...interface{}) { called = true }
	defer func() { fatalf = log.Fatalf }()

	checkModelPath("")
	if !called {
		t.Fatal("fatalf not triggered")
	}
}

type stubService struct{}

func (stubService) Generate(string, int, func(string) bool) error { return nil }
func (stubService) Embed(string) ([]float64, error)               { return nil, nil }
func (stubService) Close() error                                  { return nil }

func useTestMetrics(t *testing.T) {
	t.Helper()
	old := metrics.StartServer
	metrics.StartServer = func(_ string, h http.Handler) (*http.Server, string, func(context.Context) error, error) {
		ts := httptest.NewServer(h)
		return ts.Config, ts.Listener.Addr().String(), func(context.Context) error { ts.Close(); return nil }, nil
	}
	t.Cleanup(func() { metrics.StartServer = old })
}

func waitForMetricsAddr(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if a := metrics.Addr(); a != "" {
			return a
		}
		select {
		case <-ctx.Done():
			t.Fatal("timeout waiting for metrics addr")
		case <-ticker.C:
		}
	}
}

func TestRunCancelled(t *testing.T) {
	useTestMetrics(t)
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	os.Setenv("BIG_MODEL_PATH", "dummy")
	serviceNew = func(string) (llmservice.Service, error) { return stubService{}, nil }
	defer func() { serviceNew = llmservice.NewFromEnv }()

	if err := run(ctx, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
}

func TestRunRedisOptions(t *testing.T) {
	useTestMetrics(t)
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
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
	addr := waitForMetricsAddr(t)
	if strings.HasSuffix(addr, ":0") {
		t.Fatalf("unexpected addr %q", addr)
	}
	var opts *redis.Options
	select {
	case opts = <-optsCh:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("redis client not created")
	}
	cancel()
	<-done

	if opts == nil {
		t.Fatalf("redis client not created")
	}
	if opts.PoolSize != 6 {
		t.Fatalf("pool size %d", opts.PoolSize)
	}
	if opts.PoolTimeout != 180*time.Millisecond {
		t.Fatalf("pool timeout %v", opts.PoolTimeout)
	}
}

func TestClaimPending(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	if err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(); err != nil {
		t.Fatalf("group: %v", err)
	}
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "c1", Streams: []string{stream, ">"}, Count: 1})
	mr.FastForward(time.Minute + time.Second)

	claimPending(context.Background(), rdb, stream, group, "c2", time.Minute)
	pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
	if err != nil {
		t.Fatalf("xpending: %v", err)
	}
	if len(pend) != 1 || pend[0].ID != id || pend[0].Consumer != "c2" {
		t.Fatalf("unexpected pending %#v", pend)
	}
}

func TestAutoClaim(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	if err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(); err != nil {
		t.Fatalf("group: %v", err)
	}
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	ch := make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go autoClaim(ctx, rdb, stream, group, "c2", ch)

	select {
	case got := <-ch:
		if got != id {
			t.Fatalf("unexpected id %s", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout")
	}
}

func TestRunERequiresTLS(t *testing.T) {
	t.Setenv("PROM_PORT", "0")
	t.Setenv("TLS_CERT", "")
	t.Setenv("TLS_KEY", "")
	t.Setenv("CA_CERT", "")
	flag.CommandLine = flag.NewFlagSet(t.Name(), flag.ExitOnError)
	os.Args = []string{"worker_big"}
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	err := RunE()
	if err == nil {
		t.Fatal("expected tls error")
	}
	if strings.Contains(buf.String(), "prometheus exporter") {
		t.Fatal("metrics exporter started")
	}
}

func TestPrometheusAddrLogged(t *testing.T) {
	useTestMetrics(t)
	t.Cleanup(func() { _ = metrics.Stop(context.Background()) })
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
	addr := waitForMetricsAddr(t)
	if strings.HasSuffix(addr, ":0") {
		t.Fatalf("unexpected addr %q", addr)
	}
	cancel()
	<-done

	found := false
	for _, entry := range logs.All() {
		if strings.Contains(entry.Message, "prometheus exporter") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("prometheus exporter address not logged")
	}
}
