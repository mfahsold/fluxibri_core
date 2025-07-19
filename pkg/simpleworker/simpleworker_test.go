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
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type stubService struct{ tokens []string }

func (s *stubService) Generate(_ string, _ int, cb func(string) bool) error {
	for _, t := range s.tokens {
		if !cb(t) {
			return nil
		}
	}
	return nil
}
func (s *stubService) Embed(string) ([]float64, error) { return nil, nil }
func (s *stubService) Close() error                    { return nil }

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

func TestLoadConfigOverrides(t *testing.T) {
	t.Setenv("REDIS_HOST", "host")
	t.Setenv("REDIS_PORT", "1234")
	t.Setenv("REDIS_DB", "2")
	t.Setenv("WORKER_THREADS", "5")
	t.Setenv("CONSUMER_NAME", "c")
	t.Setenv("MODEL_ENV", "/m")
	t.Setenv("QUEUE_ENV", "q")
	opt := Options{ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "d"}
	cfg := loadConfig(opt)
	if cfg.redisAddr != "host:1234" || cfg.redisDB != 2 || cfg.threads != 5 || cfg.consumer != "c" || cfg.queue != "q" || cfg.modelPath != "/m" {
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
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	if err := preflightChecks(context.Background(), rdb); err != nil {
		t.Fatalf("preflight: %v", err)
	}
}

func TestHandleJob(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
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

func (s slowService) Generate(_ string, _ int, cb func(string) bool) error {
	for _, t := range s.tokens {
		time.Sleep(s.delay)
		if !cb(t) {
			break
		}
	}
	return nil
}
func (slowService) Embed(string) ([]float64, error) { return nil, nil }
func (slowService) Close() error                    { return nil }

func TestHandleJobTimeout(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	workerName = "w"
	cfg := config{threads: 1}
	j := job{JobID: "2", Prompt: "p", Timeout: 1}
	svc := slowService{tokens: []string{"a", "b", "c", "d"}, delay: 600 * time.Millisecond}
	handleJob(context.Background(), rdb, svc, cfg, j)
	res, err := rdb.LPop(context.Background(), "result:2").Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	var out map[string]string
	if json.Unmarshal([]byte(res), &out) != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out["output"] != "a" {
		t.Fatalf("expected partial result \"a\", got %q", out["output"])
	}
}

func TestHandleJobTimeoutPartialOutput(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	workerName = "w"
	cfg := config{threads: 1}
	j := job{JobID: "3", Prompt: "p", Timeout: 1}
	svc := slowService{tokens: []string{"a", "b", "c"}, delay: 600 * time.Millisecond}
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
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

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
	go srv.Serve(lis)
	defer srv.Stop()

	t.Setenv("REDIS_HOST", strings.Split(mr.Addr(), ":")[0])
	t.Setenv("REDIS_PORT", strings.Split(mr.Addr(), ":")[1])
	t.Setenv("MODEL_ENV", "/m")
	t.Setenv("QUEUE_ENV", "jobs")
	t.Setenv("ORCHESTRATOR_HOST", strings.Split(lis.Addr().String(), ":")[0])
	t.Setenv("ORCHESTRATOR_GRPC_PORT", strings.Split(lis.Addr().String(), ":")[1])
	t.Setenv("ENABLE_KV_CACHE", "1")

	ServiceNew = func(string) (llmservice.Service, error) { return &stubService{tokens: []string{"ok"}}, nil }
	defer func() { ServiceNew = llmservice.NewFromEnv }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opt := Options{Name: "worker_test", ModelEnv: "MODEL_ENV", QueueEnv: "QUEUE_ENV", DefaultQueue: "jobs", Creds: credentials.NewTLS(&tls.Config{InsecureSkipVerify: true})}
	go Run(ctx, opt)
	time.Sleep(50 * time.Millisecond)

	jobData, _ := json.Marshal(job{JobID: "99", Prompt: "p", Adapters: nil})
	if _, err := rdb.XAdd(ctx, &redis.XAddArgs{Stream: "jobs", Values: map[string]any{"data": string(jobData)}}).Result(); err != nil {
		t.Fatalf("xadd: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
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
	time.Sleep(10 * time.Millisecond)
	reg.mu.Lock()
	if reg.regs == 0 {
		t.Fatalf("register not called")
	}
	reg.mu.Unlock()
}

func TestRunModelLoadError(t *testing.T) {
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
	go srv.Serve(lis)
	defer srv.Stop()

	t.Setenv("REDIS_HOST", strings.Split(mr.Addr(), ":")[0])
	t.Setenv("REDIS_PORT", strings.Split(mr.Addr(), ":")[1])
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
	err = Run(ctx, opt)
	if !errors.Is(err, stubErr) {
		t.Fatalf("unexpected error: %v", err)
	}
	want := fmt.Errorf("model load %s: %w", "/m", stubErr).Error()
	if err.Error() != want {
		t.Fatalf("expected %q, got %q", want, err.Error())
	}
}
