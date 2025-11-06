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
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	testutil "github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
			testutil.AssertTrue(t, false, "timeout waiting for %s", key)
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	setViperString(t, "FLUXIBRI_BACKEND", "")
	setViperString(t, "NODE_BACKENDS", "")
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	meta := nodeMetadataFromEnv(Options{})
	testutil.AssertEqual(t, len(meta.backends), 1, "expected default llama backend")
	testutil.AssertEqual(t, meta.backends[0], "llama", "expected default llama backend")
	logger.Success("Default backend metadata validated")
	logger.SectionEnd("Test Execution")
}

func TestNodeMetadataCustomBackends(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	setViperString(t, "NODE_BACKENDS", "bitnet, LLAMA ")
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	meta := nodeMetadataFromEnv(Options{})
	testutil.AssertEqual(t, len(meta.backends), 2, "expected two backends")
	testutil.AssertEqual(t, meta.backends[0], "bitnet", "unexpected backend order")
	testutil.AssertEqual(t, meta.backends[1], "llama", "unexpected backend order")
	logger.Success("Custom backends metadata validated")
	logger.SectionEnd("Test Execution")
}

func genCert(t *testing.T) (string, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	testutil.AssertNoError(t, err, "should generate RSA key")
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
	testutil.AssertNoError(t, err, "should create certificate")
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
	testutil.AssertNoError(t, err, "grpc dial should succeed")
	cleanup := func() {
		conn.Close()
		s.Stop()
		l.Close()
	}
	return conn, cleanup
}

func TestLoadConfigOverrides(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	cfg := loadConfig(opt)
	testutil.AssertEqual(t, cfg.redisAddr, "host:1234", "unexpected redis address")
	testutil.AssertEqual(t, cfg.redisDB, 2, "unexpected redis DB")
	testutil.AssertEqual(t, cfg.threads, 5, "unexpected thread count")
	testutil.AssertEqual(t, cfg.consumer, "c", "unexpected consumer name")
	testutil.AssertEqual(t, cfg.queue, "q", "unexpected queue name")
	testutil.AssertEqual(t, cfg.modelPath, "/m", "unexpected model path")
	testutil.AssertEqual(t, cfg.tier, "micro", "unexpected tier")
	logger.Success("Config overrides loaded successfully")
	logger.SectionEnd("Test Execution")
}

func TestCheckModelPathFatal(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	called := false
	old := Fatalf
	Fatalf = func(string, ...any) { called = true }
	defer func() { Fatalf = old }()
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	checkModelPath("MODEL_ENV", "")
	testutil.AssertTrue(t, called, "expected Fatalf to be called")
	logger.Success("Model path validation triggered Fatalf as expected")
	logger.SectionEnd("Test Execution")
}

func TestPreflightChecks(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	addr, cleanup := th.StartRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err := preflightChecks(context.Background(), rdb)
	testutil.AssertNoError(t, err, "preflight checks should pass")
	logger.Success("Preflight checks completed successfully")
	logger.SectionEnd("Test Execution")
}

func TestHandleJob(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	addr := mr.Addr()
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	workerName = "w"
	cfg := config{threads: 1}
	j := job{JobID: "1", Prompt: "a b", Adapters: nil}
	svc := &stubService{tokens: []string{"x", "y"}}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:1").Result()
	testutil.AssertNoError(t, err, "should get result from Redis")
	var out map[string]string
	err = json.Unmarshal([]byte(res), &out)
	testutil.AssertNoError(t, err, "should unmarshal result")
	testutil.AssertEqual(t, out["output"], "xy", "unexpected output")
	logger.Success("Job handled successfully with correct output")
	logger.SectionEnd("Test Execution")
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:2").Result()
	testutil.AssertNoError(t, err, "should get result from Redis")
	var out map[string]string
	err = json.Unmarshal([]byte(res), &out)
	testutil.AssertNoError(t, err, "should unmarshal result")
	total := strings.Join(svc.tokens, "")
	testutil.AssertTrue(t, out["output"] != "", "expected partial output, got empty string")
	testutil.AssertTrue(t, strings.HasPrefix(out["output"], svc.tokens[0]), "partial output does not include first token")
	testutil.AssertNotEqual(t, out["output"], total, "expected truncated output, got full sequence")
	logger.Success("Job timeout handled correctly with partial output")
	logger.SectionEnd("Test Execution")
}

func TestHandleJobTimeoutPartialOutput(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:3").Result()
	testutil.AssertNoError(t, err, "should get result from Redis")
	var out map[string]string
	err = json.Unmarshal([]byte(res), &out)
	testutil.AssertNoError(t, err, "should unmarshal result")
	testutil.AssertTrue(t, out["output"] == "" || !strings.Contains(out["output"], "c"), "partial output should not contain 'c'")
	logger.Success("Partial output timeout handled correctly")
	logger.SectionEnd("Test Execution")
}

func TestHandleJobMixError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	handleJob(context.Background(), rdb, svc, cfg, j)
	testutil.AssertTrue(t, called, "metaMix should have been called")

	res, err := rdb.LPop(context.Background(), "result:3").Result()
	testutil.AssertNoError(t, err, "should get result from Redis")
	var out map[string]string
	json.Unmarshal([]byte(res), &out)
	testutil.AssertEqual(t, out["output"], "a", "unexpected output")

	found := false
	for _, entry := range logs.All() {
		if strings.Contains(entry.Message, "mix adapters") {
			found = true
			break
		}
	}
	testutil.AssertTrue(t, found, "expected mix adapters error logged")
	logger.Success("Adapter mixing error handled correctly")
	logger.SectionEnd("Test Execution")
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	testutil.AssertNoError(t, err, "should listen on localhost")
	certFile, keyFile := genCert(t)
	creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
	testutil.AssertNoError(t, err, "should create server TLS credentials")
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
	testutil.AssertEqual(t, viper.GetString("ENABLE_KV_CACHE"), "1", "ENABLE_KV_CACHE should be set to 1")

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
			testutil.AssertNoError(t, err, "run should not return unexpected error")
		}
	})
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	select {
	case err := <-errCh:
		if err != nil {
			testutil.AssertNoError(t, err, "worker should not fail to start")
		}
		return
	case <-time.After(200 * time.Millisecond):
	}

	jobData, _ := json.Marshal(job{JobID: "99", Prompt: "p", Adapters: nil})
	_, err = rdb.XAdd(ctx, &redis.XAddArgs{Stream: "jobs", Values: map[string]any{"data": string(jobData)}}).Result()
	testutil.AssertNoError(t, err, "should add job to stream")
	waitForResult(t, rdb, "result:99")
	res, err := rdb.LPop(ctx, "result:99").Result()
	testutil.AssertNoError(t, err, "should get result")
	var out map[string]string
	json.Unmarshal([]byte(res), &out)
	testutil.AssertEqual(t, out["output"], "ok", "output should be 'ok'")
	cancel()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, context.Canceled) {
			testutil.AssertNoError(t, err, "run should return context canceled error")
		}
	case <-time.After(10 * time.Second):
		testutil.AssertTrue(t, false, "worker should have stopped within timeout")
	}
	reg.mu.Lock()
	testutil.AssertTrue(t, reg.regs > 0, "register should have been called")
	reg.mu.Unlock()
	logger.Success("Integration test completed successfully")
	logger.SectionEnd("Test Execution")
}

func TestRunModelLoadError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	th.UseTestMetrics(t)
	mr := miniredis.RunT(t)
	defer mr.Close()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "should listen on localhost")
	certFile, keyFile := genCert(t)
	creds, err := credentials.NewServerTLSFromFile(certFile, keyFile)
	testutil.AssertNoError(t, err, "should create server TLS credentials")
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
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err = Run(ctx, opt, nil)
	testutil.AssertTrue(t, errors.Is(err, stubErr), "should return stub error")
	want := fmt.Errorf("model load %s: %w", "/m", stubErr).Error()
	testutil.AssertEqual(t, err.Error(), want, "error message should match expected format")
	logger.Success("Model load error handled correctly")
	logger.SectionEnd("Test Execution")
}

func TestWaitClientStopsListener(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	testutil.AssertNoError(t, err, "should start backchannel client")
	bc.Wait()

	bcClient = bc
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	WaitClient()

	select {
	case <-srv.closed:
	case <-time.After(50 * time.Millisecond):
		testutil.AssertTrue(t, false, "listener should have been closed")
	}
	testutil.AssertTrue(t, bcClient == nil, "bcClient should be cleared")
	logger.Success("Backchannel client stopped listener correctly")
	logger.SectionEnd("Test Execution")
}

func TestRunRedisOptions(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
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
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	var opts *redis.Options
	select {
	case opts = <-optsCh:
	case <-time.After(200 * time.Millisecond):
		testutil.AssertTrue(t, false, "redis client should have been created")
	}
	testutil.AssertEqual(t, opts.PoolSize, 4, "pool size should be 4")
	testutil.AssertEqual(t, opts.PoolTimeout, 90*time.Millisecond, "pool timeout should be 90ms")
	logger.Success("Redis options configured correctly")
	logger.SectionEnd("Test Execution")
}

func TestPrometheusAddr(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	th.UseTestMetrics(t)
	testutil.AssertEqual(t, metrics.Addr(), "", "expected metrics server not running")
	addr, err := metrics.Start(":0", nil)
	testutil.AssertNoError(t, err, "should start metrics server")
	_, port, err := net.SplitHostPort(addr)
	testutil.AssertNoError(t, err, "should split host port")
	testutil.AssertNotEqual(t, port, "0", "port should not be 0")
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), time.Second)
	testutil.AssertNoError(t, err, "should dial metrics server")
	testutil.AssertNoError(t, conn.Close(), "should close connection")
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	err = metrics.Stop(context.Background())
	testutil.AssertNoError(t, err, "should stop metrics server")
	logger.Success("Prometheus metrics server lifecycle managed correctly")
	logger.SectionEnd("Test Execution")
}

func TestClaimPending(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err()
	testutil.AssertNoError(t, err, "should create stream group")
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "c1", Streams: []string{stream, ">"}, Count: 1})
	mr.FastForward(time.Minute + time.Second)
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	claimPending(context.Background(), rdb, stream, group, "c2", time.Minute, time.Second)
	pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
	testutil.AssertNoError(t, err, "should get pending messages")
	testutil.AssertEqual(t, len(pend), 1, "should have one pending message")
	testutil.AssertEqual(t, pend[0].ID, id, "pending message ID should match")
	testutil.AssertEqual(t, pend[0].Consumer, "c2", "pending message consumer should be c2")
	logger.Success("Pending message claimed successfully")
	logger.SectionEnd("Test Execution")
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	h := &cmdHook{}
	rdb.AddHook(h)

	stream := "jobs"
	group := "g"
	err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err()
	testutil.AssertNoError(t, err, "should create stream group")
	_, err = rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	testutil.AssertNoError(t, err, "should add message to stream")
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	claimPending(context.Background(), rdb, stream, group, "c", time.Minute, time.Second)

	found := false
	for _, c := range h.calls {
		if c == "xautoclaim" {
			found = true
			break
		}
	}
	testutil.AssertTrue(t, found, "xautoclaim command should have been called")
	logger.Success("XAUTOCLAIM command used for claiming pending messages")
	logger.SectionEnd("Test Execution")
}

func TestClaimPendingXAFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	rdb.AddHook(failXAHook{})

	stream := "jobs"
	group := "g"
	err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err()
	testutil.AssertNoError(t, err, "should create stream group")
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": "x"}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	claimPendingXA(context.Background(), rdb, stream, group, "c", nil, time.Second, 0)

	pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
	testutil.AssertNoError(t, err, "should get pending messages")
	testutil.AssertEqual(t, len(pend), 1, "should have one pending message")
	testutil.AssertEqual(t, pend[0].ID, id, "pending message ID should match")
	testutil.AssertEqual(t, pend[0].Consumer, "c", "pending message consumer should be c")
	logger.Success("XA fallback mechanism worked correctly")
	logger.SectionEnd("Test Execution")
}

func TestAutoClaim(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	stream := "jobs"
	group := "g"
	err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err()
	testutil.AssertNoError(t, err, "should create stream group")
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": `{"job_id":"1","prompt":"p"}`}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	ch := make(chan string, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go autoClaim(ctx, rdb, stream, group, "c", ch, time.Second, 10*time.Millisecond, 0)
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	select {
	case got := <-ch:
		testutil.AssertEqual(t, got, id, "received ID should match expected")
	case <-time.After(time.Second):
		testutil.AssertTrue(t, false, "should receive message ID within timeout")
	}
	logger.Success("Auto claim mechanism worked correctly")
	logger.SectionEnd("Test Execution")
}

func TestAutoClaimFallback(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	rdb.AddHook(failXAHook{})

	stream := "jobs"
	group := "g"
	err := rdb.XGroupCreateMkStream(context.Background(), stream, group, "0").Err()
	testutil.AssertNoError(t, err, "should create stream group")
	id, _ := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": `{"job_id":"1","prompt":"p"}`}}).Result()
	rdb.XReadGroup(context.Background(), &redis.XReadGroupArgs{Group: group, Consumer: "old", Streams: []string{stream, ">"}, Count: 1})

	ch := make(chan string)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go autoClaim(ctx, rdb, stream, group, "c", ch, time.Second, 10*time.Millisecond, 0)
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	deadline := time.Now().Add(200 * time.Millisecond)
	for {
		pend, err := rdb.XPendingExt(context.Background(), &redis.XPendingExtArgs{Stream: stream, Group: group, Start: "-", End: "+", Count: 10}).Result()
		testutil.AssertNoError(t, err, "should get pending messages")
		if len(pend) == 1 && pend[0].ID == id && pend[0].Consumer == "c" {
			break
		}
		if time.Now().After(deadline) {
			testutil.AssertTrue(t, false, "pending message should be claimed by consumer c")
		}
		time.Sleep(10 * time.Millisecond)
	}
	logger.Success("Auto claim fallback mechanism worked correctly")
	logger.SectionEnd("Test Execution")
}

func TestPendingRecovery(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Phase")
	resetGlobals(t)
	th.UseTestMetrics(t)
	addr, cleanup := th.StartRedis(t)
	if cleanup != nil {
		defer cleanup()
	}
	rdb := redis.NewClient(&redis.Options{Addr: addr})

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "should listen on localhost")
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
	err = rdb.XGroupCreateMkStream(context.Background(), "jobs", groupName, "0").Err()
	testutil.AssertNoError(t, err, "should create group")
	jd, _ := json.Marshal(job{JobID: "7", Prompt: "p"})
	_, err = rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: "jobs", Values: map[string]any{"data": string(jd)}}).Result()
	testutil.AssertNoError(t, err, "should add job")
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
		testutil.AssertTrue(t, false, "should receive ready signal within timeout")
	}
	logger.SectionEnd("Setup Phase")

	logger.SectionStart("Test Execution")
	waitForResult(t, rdb, "result:7")
	logger.Success("Pending recovery test completed successfully")
	logger.SectionEnd("Test Execution")
}
