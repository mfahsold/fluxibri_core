// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo

package simpleworker

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/mfahsold/fluxibri_core/pkg/backchannel"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/lora"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	th "github.com/mfahsold/fluxibri_core/tests/testhelpers"
)

func init() {
	if os.Getenv("SKIP_INTEGRATION_TESTS") == "" {
		_ = os.Setenv("SKIP_INTEGRATION_TESTS", "1")
	}
	if os.Getenv("REDIS_STREAM_BLOCK_MS") == "" {
		_ = os.Setenv("REDIS_STREAM_BLOCK_MS", "100")
	}
}

type stubService struct{ tokens []string }

func (s *stubService) Generate(_ context.Context, _ string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	for _, t := range s.tokens {
		if !cb(t) {
			return nil
		}
	}
	return nil
}
func (s *stubService) Embed(string) ([]float64, error)          { return nil, nil }
func (s *stubService) Close() error                             { return nil }
func (s *stubService) GetLastMetrics() *llmservice.TokenMetrics { return nil }

func waitForResult(t *testing.T, rdb *redis.Client, key string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if n, _ := rdb.LLen(ctx, key).Result(); n > 0 {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timeout waiting for %s", key)
		case <-ticker.C:
		}
	}
}

func resetGlobals(t *testing.T) {
	t.Cleanup(func() {
		bcClient = nil
		workerName = ""
	})
}

func setViperString(t *testing.T, key, value string) {
	orig := viper.GetString(key)
	t.Cleanup(func() {
		viper.Set(key, orig)
	})
	viper.Set(key, value)
}

func TestDefaultBackendMetadata(t *testing.T) {
	resetGlobals(t)
	setViperString(t, "FLUXIBRI_BACKEND", "")
	setViperString(t, "NODE_BACKENDS", "")
	meta := nodeMetadataFromEnv(Options{})
	if len(meta.backends) != 1 || meta.backends[0] != "llama" {
		t.Fatalf("expected default llama backend, got %#v", meta.backends)
	}
}

func TestNodeMetadataCustomBackends(t *testing.T) {
	resetGlobals(t)
	setViperString(t, "NODE_BACKENDS", "bitnet, LLAMA ")
	meta := nodeMetadataFromEnv(Options{})
	if len(meta.backends) != 2 {
		t.Fatalf("expected two backends, got %#v", meta.backends)
	}
	if meta.backends[0] != "bitnet" || meta.backends[1] != "llama" {
		t.Fatalf("unexpected backend order %#v", meta.backends)
	}
}

func genCert(t *testing.T) (string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	dir := t.TempDir()
	certFile := filepath.Join(dir, "cert.pem")
	keyFile := filepath.Join(dir, "key.pem")
	os.WriteFile(certFile, certPEM, 0600)
	os.WriteFile(keyFile, keyPEM, 0600)
	return certFile, keyFile
}

const bcBufSize = 1024 * 1024

type stubBCServer struct {
	pb.UnimplementedBackchannelServiceServer
	closed chan struct{}
}

func (s *stubBCServer) Backchannel(stream pb.BackchannelService_BackchannelServer) error {
	<-stream.Context().Done()
	close(s.closed)
	return nil
}

func startBCServer(t *testing.T, srv pb.BackchannelServiceServer) (*grpc.ClientConn, func()) {
	t.Helper()
	l := bufconn.Listen(bcBufSize)
	s := grpc.NewServer()
	pb.RegisterBackchannelServiceServer(s, srv)
	go func() { _ = s.Serve(l) }()
	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return l.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func TestLoadConfigOverrides(t *testing.T) {
	setViperString(t, "REDIS_URL", "")
	setViperString(t, "REDIS_HOST", "host")
	setViperString(t, "REDIS_PORT", "1234")
	setViperString(t, "REDIS_DB", "2")
	setViperString(t, "WORKER_THREADS", "5")
	t.Setenv("WORKER_THREADS", "5")
	setViperString(t, "CONSUMER_NAME", "c")
	setViperString(t, "MODEL_ENV", "/m")
	setViperString(t, "QUEUE_ENV", "q")
	setViperString(t, "NODE_TIER", "small")
	opt := Options{ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "d", Tier: "micro"}
	cfg := loadConfig(opt)
	if cfg.redisAddr != "host:1234" || cfg.redisDB != 2 || cfg.threads != 5 || cfg.consumer != "c" || cfg.queue != "q" || cfg.modelPath != "/m" || cfg.tier != "micro" {
		t.Fatalf("unexpected config %+v", cfg)
	}
}

func TestCheckModelPathFatal(t *testing.T) {
	called := false
	old := Fatalf
	Fatalf = func(string, ...interface{}) { called = true }
	defer func() { Fatalf = old }()
	checkModelPath("MODEL_ENV", "")
	if !called {
		t.Fatalf("expected Fatalf")
	}
}

func TestPreflightChecks(t *testing.T) {
	addr, cleanup := th.StartRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	if err := preflightChecks(context.Background(), rdb); err != nil {
		t.Fatalf("preflight: %v", err)
	}
}

func TestHandleJob(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	workerName = "w"
	cfg := config{threads: 1}
	j := job{JobID: "1", Prompt: "a b", Adapters: nil}
	svc := &stubService{tokens: []string{"x", "y"}}
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:1").Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	var out map[string]string
	if json.Unmarshal([]byte(res), &out) != nil || out["output"] != "xy" {
		t.Fatalf("unexpected output %v", out)
	}
}

type slowService struct {
	tokens []string
	delay  time.Duration
}

func (s slowService) Generate(_ context.Context, _ string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	for i, t := range s.tokens {
		if i > 0 {
			time.Sleep(s.delay)
		}
		if !cb(t) {
			break
		}
	}
	return nil
}
func (slowService) Embed(string) ([]float64, error)          { return nil, nil }
func (slowService) Close() error                             { return nil }
func (slowService) GetLastMetrics() *llmservice.TokenMetrics { return nil }

func TestHandleJobTimeout(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	workerName = "w"
	cfg := config{threads: 1}
	j := job{JobID: "2", Prompt: "p", Timeout: 1}
	origUnit := jobTimeoutUnit
	jobTimeoutUnit = 10 * time.Millisecond
	t.Cleanup(func() { jobTimeoutUnit = origUnit })
	svc := slowService{tokens: []string{"a", "b", "c", "d"}, delay: 8 * time.Millisecond}
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:2").Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	var out map[string]string
	if json.Unmarshal([]byte(res), &out) != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	total := strings.Join(svc.tokens, "")
	if out["output"] == "" {
		t.Fatalf("expected partial output, got empty string")
	}
	if !strings.HasPrefix(out["output"], svc.tokens[0]) {
		t.Fatalf("partial output does not include first token: %q", out["output"])
	}
	if out["output"] == total {
		t.Fatalf("expected truncated output, got full sequence %q", out["output"])
	}
}

func TestHandleJobTimeoutPartialOutput(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	workerName = "w"
	cfg := config{threads: 1}
	j := job{JobID: "3", Prompt: "p", Timeout: 1}
	origUnit := jobTimeoutUnit
	jobTimeoutUnit = 10 * time.Millisecond
	t.Cleanup(func() { jobTimeoutUnit = origUnit })
	svc := slowService{tokens: []string{"a", "b", "c"}, delay: 8 * time.Millisecond}
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:3").Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	var out map[string]string
	if json.Unmarshal([]byte(res), &out) != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out["output"] == "" || strings.Contains(out["output"], "c") {
		t.Fatalf("partial output not stored: %v", out)
	}
}

func TestHandleJobMixError(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	workerName = "w"
	cfg := config{threads: 1}
	dir := t.TempDir()
	adPath := filepath.Join(dir, "ad")
	os.WriteFile(adPath, []byte("0.1 0.2"), 0600)
	j := job{JobID: "3", Prompt: "p", Adapters: []string{adPath}}
	svc := &stubService{tokens: []string{"a"}}

	called := false
	oldMix := metaMix
	metaMix = func(base lora.Adapter, adapters []lora.Adapter, weights []float32) (lora.Adapter, error) {
		called = true
		return nil, errors.New("boom")
	}
	defer func() { metaMix = oldMix }()

	core, logs := observer.New(zap.DebugLevel)
	oldLogger := logging.Logger
	logging.Logger = zap.New(core)
	defer func() { logging.Logger = oldLogger }()
	defer logging.Logger.Sync()

	handleJob(context.Background(), rdb, svc, cfg, j)
	if !called {
		t.Fatalf("metaMix not called")
	}

	res, err := rdb.LPop(context.Background(), "result:3").Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	var out map[string]string
	json.Unmarshal([]byte(res), &out)
	if out["output"] != "a" {
		t.Fatalf("unexpected output %v", out)
	}

	found := false
	for _, entry := range logs.All() {
		if strings.Contains(entry.Message, "mix adapters") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected mix adapters error logged")
	}
}

type stubNodeRegistry struct {
	pb.UnimplementedNodeRegistryServer
	mu   sync.Mutex
	regs int
}

func (s *stubNodeRegistry) RegisterNode(ctx context.Context, req *pb.RegisterNodeRequest) (*pb.RegisterNodeReply, error) {
	s.mu.Lock()
	s.regs++
	s.mu.Unlock()
	return &pb.RegisterNodeReply{}, nil
}
func (s *stubNodeRegistry) Heartbeat(ctx context.Context, req *pb.NodeHeartbeatRequest) (*pb.NodeHeartbeatReply, error) {
	return &pb.NodeHeartbeatReply{Ok: true}, nil
}
func (s *stubNodeRegistry) UpdateHardwareInfo(ctx context.Context, req *pb.UpdateHardwareInfoRequest) (*pb.NodeHeartbeatReply, error) {
	return &pb.NodeHeartbeatReply{Ok: true}, nil
}

func TestRunIntegration(t *testing.T) {
	if os.Getenv("SKIP_INTEGRATION_TESTS") == "1" {
		t.Skip("skipping integration test")
	}
	th.UseTestMetrics(t)
	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	mr := miniredis.RunT(t)
	defer mr.Close()
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	certFile, keyFile := genCert(t)
	creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
	if err != nil {
		t.Fatalf("creds: %v", err)
	}
	srv := grpc.NewServer(grpc.Creds(creds))
	reg := &stubNodeRegistry{}
	pb.RegisterNodeRegistryServer(srv, reg)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	t.Setenv("REDIS_HOST", strings.Split(addr, ":")[0])
	t.Setenv("REDIS_PORT", strings.Split(addr, ":")[1])
	t.Setenv("REDIS_URL", "")
	t.Setenv("REDIS_RS_HOST", strings.Split(addr, ":")[0])
	t.Setenv("REDIS_RS_PORT", strings.Split(addr, ":")[1])
	t.Setenv("MODEL_ENV", "/m")
	t.Setenv("QUEUE_ENV", "jobs")
	t.Setenv("ORCHESTRATOR_HOST", strings.Split(lis.Addr().String(), ":")[0])
	t.Setenv("ORCHESTRATOR_GRPC_PORT", strings.Split(lis.Addr().String(), ":")[1])
	setViperString(t, "ENABLE_KV_CACHE", "1")
	t.Setenv("ENABLE_KV_CACHE", "1")
	if v := viper.GetString("ENABLE_KV_CACHE"); v != "1" {
		t.Fatalf("expected ENABLE_KV_CACHE=1, got %q", v)
	}

	ServiceNew = func(string) (llmservice.Service, error) { return &stubService{tokens: []string{"ok"}}, nil }
	defer func() { ServiceNew = llmservice.NewFromEnv }()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	opt := Options{Name: "worker_test", ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "jobs", Creds: credentials.NewTLS(&tls.Config{InsecureSkipVerify: true})}
	errCh := make(chan error, 1)
	go func() {
		errCh <- Run(ctx, opt, nil)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-errCh; err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("run returned error: %v", err)
		}
	})
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("worker failed to start: %v", err)
		}
		return
	case <-time.After(200 * time.Millisecond):
	}

	jobData, _ := json.Marshal(job{JobID: "99", Prompt: "p", Adapters: nil})
	if _, err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: "jobs", Values: map[string]any{"data": string(jobData)}}).Result(); err != nil {
		t.Fatalf("xadd: %v", err)
	}
	waitForResult(t, rdb, "result:99")
	res, err := rdb.LPop(ctx, "result:99").Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	var out map[string]string
	json.Unmarshal([]byte(res), &out)
	if out["output"] != "ok" {
		t.Fatalf("output %v", out)
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("worker did not stop")
	}
	reg.mu.Lock()
	if reg.regs == 0 {
		t.Fatalf("register not called")
	}
	reg.mu.Unlock()
}

func TestRunModelLoadError(t *testing.T) {
	th.UseTestMetrics(t)
	mr := miniredis.RunT(t)
	defer mr.Close()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	certFile, keyFile := genCert(t)
	creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
	if err != nil {
		t.Fatalf("creds: %v", err)
	}
	srv := grpc.NewServer(grpc.Creds(creds))
	reg := &stubNodeRegistry{}
	pb.RegisterNodeRegistryServer(srv, reg)
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	redHost := strings.Split(mr.Addr(), ":")[0]
	redPort := strings.Split(mr.Addr(), ":")[1]
	setViperString(t, "REDIS_HOST", redHost)
	setViperString(t, "REDIS_PORT", redPort)
	setViperString(t, "MODEL_ENV", "/m")
	setViperString(t, "QUEUE_ENV", "jobs")
	setViperString(t, "ORCHESTRATOR_HOST", strings.Split(lis.Addr().String(), ":")[0])
	setViperString(t, "ORCHESTRATOR_GRPC_PORT", strings.Split(lis.Addr().String(), ":")[1])
	t.Setenv("REDIS_HOST", redHost)
	t.Setenv("REDIS_PORT", redPort)
	t.Setenv("MODEL_ENV", "/m")
	t.Setenv("QUEUE_ENV", "jobs")
	t.Setenv("ORCHESTRATOR_HOST", strings.Split(lis.Addr().String(), ":")[0])
	t.Setenv("ORCHESTRATOR_GRPC_PORT", strings.Split(lis.Addr().String(), ":")[1])
	t.Setenv("ENABLE_KV_CACHE", "1")

	stubErr := errors.New("fail")
	ServiceNew = func(string) (llmservice.Service, error) { return nil, stubErr }
	defer func() { ServiceNew = llmservice.NewFromEnv }()

	ctx := context.Background()
	opt := Options{Name: "worker_test", ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "jobs", Creds: credentials.NewTLS(&tls.Config{InsecureSkipVerify: true})}
	err = Run(ctx, opt, nil)
	if !errors.Is(err, stubErr) {
		t.Fatalf("unexpected error: %v", err)
	}
	want := fmt.Errorf("model load %s: %w", "/m", stubErr).Error()
	if err.Error() != want {
		t.Fatalf("expected %q, got %q", want, err.Error())
	}
}

func TestWaitClientStopsListener(t *testing.T) {
	resetGlobals(t)
	ctx := context.Background()
	addr, cleanup := th.StartRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})

	srv := &stubBCServer{closed: make(chan struct{})}
	conn, cleanup := startBCServer(t, srv)
	defer cleanup()

	client := pb.NewBackchannelServiceClient(conn)
	bc, err := backchannel.StartClient(ctx, client, rdb, logging.Logger)
	if err != nil {
		t.Fatalf("StartClient: %v", err)
	}
	bc.Wait()

	bcClient = bc
	WaitClient()

	select {
	case <-srv.closed:
	case <-time.After(50 * time.Millisecond):
		t.Fatalf("listener not closed")
	}
	if bcClient != nil {
		t.Fatalf("bcClient not cleared")
	}
}

func TestRunRedisOptions(t *testing.T) {
	resetGlobals(t)
	th.UseTestMetrics(t)
	viper.Reset()
	mr := miniredis.RunT(t)
	defer mr.Close()

	host, port, _ := strings.Cut(mr.Addr(), ":")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	t.Setenv("MODEL_ENV", "M")
	t.Setenv("QUEUE_ENV", "Q")
	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("REDIS_POOL_SIZE", "4")
	t.Setenv("REDIS_POOL_TIMEOUT_MS", "90")
	cfgpkg.Load()

	ServiceNew = func(string) (llmservice.Service, error) { return &stubService{}, nil }
	defer func() { ServiceNew = llmservice.NewFromEnv }()

	optsCh := make(chan *redis.Options, 1)
	newRedisClient = func(o *redis.Options) *redis.Client {
		optsCh <- o
		return redis.NewClient(o)
	}
	defer func() { newRedisClient = redis.NewClient }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	opt := Options{Name: "w", ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "Q", Creds: credentials.NewTLS(&tls.Config{InsecureSkipVerify: true})}
	_ = Run(ctx, opt, nil)
	cancel()

	var opts *redis.Options
	select {
	case opts = <-optsCh:
	case <-time.After(200 * time.Millisecond):
		t.Fatalf("redis client not created")
	}
	if opts.PoolSize != 4 {
		t.Fatalf("pool size %d", opts.PoolSize)
	}
	if opts.PoolTimeout != 90*time.Millisecond {
		t.Fatalf("pool timeout %v", opts.PoolTimeout)
	}
}

func TestPrometheusAddr(t *testing.T) {
	resetGlobals(t)
	th.UseTestMetrics(t)
	if addr := metrics.Addr(); addr != "" {
		t.Fatalf("expected metrics server not running, got %q", addr)
	}
	addr, err := metrics.Start(":0", nil)
	if err != nil {
		t.Fatalf("start metrics: %v", err)
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	if port == "0" {
		t.Fatalf("addr %q", addr)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), time.Second)
	if err != nil {
		t.Fatalf("dial metrics: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close conn: %v", err)
	}
	if err := metrics.Stop(context.Background()); err != nil {
		t.Fatalf("stop metrics: %v", err)
	}
}

func TestClaimPending(t *testing.T) {
	resetGlobals(t)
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

	claimPending(context.Background(), rdb, stream, group, "c2", time.Minute, time.Second)
	pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
	if err != nil {
		t.Fatalf("xpending: %v", err)
	}
	if len(pend) != 1 || pend[0].ID != id || pend[0].Consumer != "c2" {
		t.Fatalf("unexpected pending %#v", pend)
	}
}

type cmdHook struct{ calls []string }

func (h *cmdHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (h *cmdHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		h.calls = append(h.calls, cmd.Name())
		return next(ctx, cmd)
	}
}

func (h *cmdHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		for _, c := range cmds {
			h.calls = append(h.calls, c.Name())
		}
		return next(ctx, cmds)
	}
}

type failXAHook struct{}

func (failXAHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "xautoclaim" {
			return fmt.Errorf("ERR unknown command 'XAUTOCLAIM'")
		}
		return next(ctx, cmd)
	}
}

func (failXAHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (failXAHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestClaimPendingXA(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	h := &cmdHook{}
	rdb.AddHook(h)

	stream := "jobs"
	group := "g"
	if err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(); err != nil {
		t.Fatalf("group: %v", err)
	}
	if _, err := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result(); err != nil {
		t.Fatalf("xadd: %v", err)
	}

	claimPending(context.Background(), rdb, stream, group, "c", time.Minute, time.Second)

	found := false
	for _, c := range h.calls {
		if c == "xautoclaim" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("xautoclaim not called")
	}
}

func TestClaimPendingXAFallback(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	rdb.AddHook(failXAHook{})

	stream := "jobs"
	group := "g"
	if err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(); err != nil {
		t.Fatalf("group: %v", err)
	}
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	claimPendingXA(context.Background(), rdb, stream, group, "c", nil, time.Second, 0)

	pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
	if err != nil {
		t.Fatalf("xpending: %v", err)
	}
	if len(pend) != 1 || pend[0].ID != id || pend[0].Consumer != "c" {
		t.Fatalf("unexpected pending %#v", pend)
	}
}

func TestAutoClaim(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	if err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(); err != nil {
		t.Fatalf("group: %v", err)
	}
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": `{"job_id":"1","prompt":"p"}`}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	ch := make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go autoClaim(ctx, rdb, stream, group, "c", ch, time.Second, 10*time.Millisecond, 0)

	select {
	case got := <-ch:
		if got != id {
			t.Fatalf("unexpected id %s", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout")
	}
}

func TestAutoClaimFallback(t *testing.T) {
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	rdb.AddHook(failXAHook{})

	stream := "jobs"
	group := "g"
	if err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err(); err != nil {
		t.Fatalf("group: %v", err)
	}
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": `{"job_id":"1","prompt":"p"}`}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	ch := make(chan string)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go autoClaim(ctx, rdb, stream, group, "c", ch, time.Second, 10*time.Millisecond, 0)

	deadline := time.Now().Add(200 * time.Millisecond)
	for {
		pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
		if err != nil {
			t.Fatalf("xpending: %v", err)
		}
		if len(pend) == 1 && pend[0].ID == id && pend[0].Consumer == "c" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("unexpected pending %#v", pend)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPendingRecovery(t *testing.T) {
	resetGlobals(t)
	th.UseTestMetrics(t)
	addr, cleanup := th.StartRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer()
	pb.RegisterNodeRegistryServer(srv, &stubNodeRegistry{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	t.Setenv("PROM_PORT", "0")
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("REDIS_HOST", strings.Split(addr, ":")[0])
	t.Setenv("REDIS_PORT", strings.Split(addr, ":")[1])
	t.Setenv("REDIS_URL", "")
	t.Setenv("REDIS_RS_HOST", strings.Split(addr, ":")[0])
	t.Setenv("REDIS_RS_PORT", strings.Split(addr, ":")[1])
	t.Setenv("MODEL_ENV", "/m")
	t.Setenv("QUEUE_ENV", "jobs")
	t.Setenv("ORCHESTRATOR_HOST", strings.Split(lis.Addr().String(), ":")[0])
	t.Setenv("ORCHESTRATOR_GRPC_PORT", strings.Split(lis.Addr().String(), ":")[1])

	opt := Options{Name: "w", ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "jobs"}
	groupName := "wrk-" + strings.TrimPrefix(opt.Name, "worker_")
	if err := rdb.XGroupCreateMkStream(context.Background(), "jobs", groupName, "0").Err(); err != nil {
		t.Fatalf("create group: %v", err)
	}
	jd, _ := json.Marshal(job{JobID: "7", Prompt: "p"})
	if _, err := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: "jobs", Values: map[string]any{"data": string(jd)}}).Result(); err != nil {
		t.Fatalf("xadd: %v", err)
	}
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: groupName, Consumer: "old", Streams: []string{"jobs", ">"}, Count: 1})

	ServiceNew = func(string) (llmservice.Service, error) { return &stubService{tokens: []string{"ok"}}, nil }
	defer func() { ServiceNew = llmservice.NewFromEnv }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan struct{})
	go func() { _ = Run(ctx, opt, ready) }()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout waiting for ready signal")
	}

	waitForResult(t, rdb, "result:7")
}
