// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	json "github.com/goccy/go-json"

	health "google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	miniredis "github.com/alicebob/miniredis/v2"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/energy"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	orchestrator "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1024 * 1024

type retrieverStub struct {
	pb.UnimplementedRetrieverServer
}

func (retrieverStub) Retrieve(context.Context, *pb.RetrievalRequest) (*pb.RetrievalResponse, error) {
	return &pb.RetrievalResponse{}, nil
}

func startServer(t *testing.T) (*grpc.ClientConn, func(), *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("retriever listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, retrieverStub{})
	go func() { _ = rSrv.Serve(rLis) }()
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())
	t.Setenv("REDIS_URL", "")
	t.Setenv("NODE_REGISTRY_BACKEND", "redis")
	config.Load()

	l := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	nrSvc, err := noderegistry.NewService()
	if err != nil {
		t.Fatalf("node registry service: %v", err)
	}
	srv, err := orchestrator.NewServer(nrSvc.Registry(), insecure.NewCredentials())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	// DEPRECATED: LLMService removed from orchestrator proto
	// pb.RegisterLLMServiceServer(s, srv)
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	if err := nrSvc.Registry().Register("node-test", "127.0.0.1", "", noderegistry.NodeOptions{Tier: "small"}); err != nil {
		t.Fatalf("register node: %v", err)
	}
	if ok := nrSvc.Registry().UpdateHeartbeat("node-test"); !ok {
		t.Fatalf("node heartbeat should succeed")
	}
	if err := workerregistry.Register(context.Background(), srv.RDB, "worker-test", workerregistry.Worker{
		ModelClass: "llama",
		Addr:       "127.0.0.1:9999",
		Tier:       "small",
	}, time.Minute); err != nil {
		t.Fatalf("register worker: %v", err)
	}
	cancel := startHealthWatch(healthSrv, srv.RDB, nrSvc.Registry(), 10*time.Millisecond)
	go func() { _ = s.Serve(l) }()
	ctx := context.Background()
	//nolint:staticcheck // grpc.DialContext is fine for in-memory tests
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return l.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	cleanup := func() {
		if err := conn.Close(); err != nil {
			t.Fatalf("close conn: %v", err)
		}
		cancel()
		s.Stop()
		rSrv.Stop()
		if err := l.Close(); err != nil {
			t.Fatalf("close lis: %v", err)
		}
		_ = rLis.Close()
		srv.Close()
		if err := nrSvc.Close(); err != nil {
			t.Fatalf("close registry: %v", err)
		}
		mr.Close()
	}
	return conn, cleanup, mr
}

/*
func TestPing(t *testing.T) {
	conn, cleanup, _ := startServer(t)
	defer cleanup()
	client := pb.NewLLMServiceClient(conn)
	resp, err := client.Ping(context.Background(), &pb.PingRequest{})
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if resp.GetMsg() != "pong" {
		t.Fatalf("unexpected reply %v", resp.GetMsg())
	}
}
*/

func TestHealth(t *testing.T) {
	conn, cleanup, mr := startServer(t)
	defer cleanup()
	client := healthpb.NewHealthClient(conn)
	// initial state should be SERVING
	resp, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Fatalf("unexpected health status %v", resp.GetStatus())
	}

	// redis stop should flip status to NOT_SERVING
	mr.Close()
	// Give the async watch loop time to notice the shutdown.
	// 50 ms keeps tests stable even on slower machines.
	time.Sleep(50 * time.Millisecond)
	// Wait up to five seconds for the health update.
	// This generous buffer avoids flakes if the watch loop is delayed.
	// Allow several seconds for the server to notice the outage.
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err = client.Check(context.Background(), &healthpb.HealthCheckRequest{})
		if err != nil {
			t.Fatalf("Health after stop: %v", err)
		}
		if resp.GetStatus() == healthpb.HealthCheckResponse_NOT_SERVING {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for NOT_SERVING, got %v", resp.GetStatus())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHealthRedisDownStartup(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("retriever listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, retrieverStub{})
	go func() { _ = rSrv.Serve(rLis) }()
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())
	t.Setenv("REDIS_URL", "")
	t.Setenv("NODE_REGISTRY_BACKEND", "redis")
	config.Load()

	l := bufconn.Listen(bufSize)
	s := grpc.NewServer()
	nrSvc, err := noderegistry.NewService()
	if err != nil {
		t.Fatalf("node registry service: %v", err)
	}
	srv, err := orchestrator.NewServer(nrSvc.Registry(), insecure.NewCredentials())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	// DEPRECATED: LLMService removed from orchestrator proto
	// pb.RegisterLLMServiceServer(s, srv)
	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(s, healthSrv)
	mr.Close()
	// Give the watch loop time to process the disconnect.
	time.Sleep(50 * time.Millisecond)
	cancel := startHealthWatch(healthSrv, srv.RDB, nrSvc.Registry(), 10*time.Millisecond)
	go func() { _ = s.Serve(l) }()
	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return l.Dial()
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	client := healthpb.NewHealthClient(conn)
	var resp *healthpb.HealthCheckResponse
	// Wait up to five seconds for the health status change.
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err = client.Check(context.Background(), &healthpb.HealthCheckRequest{})
		if err != nil {
			t.Fatalf("Health: %v", err)
		}
		if resp.GetStatus() == healthpb.HealthCheckResponse_NOT_SERVING {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for NOT_SERVING, got %v", resp.GetStatus())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close conn: %v", err)
	}
	cancel()
	s.Stop()
	rSrv.Stop()
	if err := l.Close(); err != nil {
		t.Fatalf("close lis: %v", err)
	}
	_ = rLis.Close()
	srv.Close()
	if err := nrSvc.Close(); err != nil {
		t.Fatalf("close registry: %v", err)
	}
}

func TestSelectWorkerFallback(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())
	t.Setenv("REDIS_POOL_SIZE", "5")

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, retrieverStub{})
	go rSrv.Serve(rLis)
	defer rSrv.Stop()
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

	config.Load()
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	defer reg.Close()
	srv, err := orchestrator.NewServer(reg, insecure.NewCredentials())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	if srv.RDB.Options().PoolSize != 5 {
		t.Fatalf("pool size %d", srv.RDB.Options().PoolSize)
	}

	t.Setenv("ENERGY_MODE", "eco")
	profileEco := energy.ParseProfile("eco")
	energy.SetCurrent(profileEco)
	srv.Mode.Store(profileEco)
	if node := srv.SelectWorker("", ""); node != "worker_small" {
		t.Fatalf("expected worker_small, got %s", node)
	}

	t.Setenv("ENERGY_MODE", "performance")
	profilePerf := energy.ParseProfile("performance")
	energy.SetCurrent(profilePerf)
	srv.Mode.Store(profilePerf)
	if node := srv.SelectWorker("", ""); node != "worker_big" {
		t.Fatalf("expected worker_big, got %s", node)
	}
}

func TestSelectWorkerCPUPref(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55", noderegistry.NodeOptions{Tier: "big", WarmCache: true}); err != nil {
		t.Fatalf("register n2: %v", err)
	}
	reg.UpdateHeartbeat("n1")
	reg.UpdateHeartbeat("n2")
	cpuInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 8, MemoryGb: 32, HasGpu: false})
	gpuInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 8, MemoryGb: 32, HasGpu: true})
	if !reg.SetHardwareInfo("n1", cpuInfo) {
		t.Fatalf("set hardware n1 failed")
	}
	if !reg.SetHardwareInfo("n2", gpuInfo) {
		t.Fatalf("set hardware n2 failed")
	}
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	srv := &orchestrator.Server{Registry: reg, RDB: rdb}
	srv.Mode.Store(energy.ParseProfile("eco"))
	node := srv.SelectWorker("", "")
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectWorkerGPUPref(t *testing.T) {
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	defer reg.Close()
	if err := reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55", noderegistry.NodeOptions{Tier: "big", WarmCache: true}); err != nil {
		t.Fatalf("register n2: %v", err)
	}
	reg.UpdateHeartbeat("n1")
	reg.UpdateHeartbeat("n2")
	cpuInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 8, MemoryGb: 32, HasGpu: false})
	gpuInfo, _ := json.Marshal(pb.HardwareInfo{Cores: 16, MemoryGb: 48, HasGpu: true})
	if !reg.SetHardwareInfo("n1", cpuInfo) {
		t.Fatalf("set hardware n1 failed")
	}
	if !reg.SetHardwareInfo("n2", gpuInfo) {
		t.Fatalf("set hardware n2 failed")
	}
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	srv := &orchestrator.Server{Registry: reg, RDB: rdb}
	srv.Mode.Store(energy.ParseProfile("performance"))
	node := srv.SelectWorker("", "")
	if node != "n2" && node != "worker_big" {
		t.Fatalf("unexpected node %s", node)
	}
}

func TestServerSetEnergyMode(t *testing.T) {
	srv := &orchestrator.Server{}
	os.Unsetenv("ENERGY_MODE")
	energy.SetCurrent(energy.ParseProfile(""))
	_, err := srv.SetEnergyMode(context.Background(), &pb.SetEnergyModeRequest{Mode: "eco"})
	if err != nil {
		t.Fatalf("rpc: %v", err)
	}
	if m := srv.CurrentMode(); m != "eco" {
		t.Fatalf("current %s", m)
	}
	if os.Getenv("ENERGY_MODE") != "eco" {
		t.Fatalf("env %s", os.Getenv("ENERGY_MODE"))
	}
	if energy.Current().String() != "eco" {
		t.Fatalf("profile %s", energy.Current().String())
	}
}

func TestEnvDuration(t *testing.T) {
	t.Setenv("TEST_DUR", "5")
	d := envDuration("TEST_DUR", 2*time.Second)
	if d != 5*time.Second {
		t.Fatalf("expected 5s, got %v", d)
	}
	t.Setenv("TEST_DUR", "bad")
	if d := envDuration("TEST_DUR", 3*time.Second); d != 3*time.Second {
		t.Fatalf("fallback failed: %v", d)
	}
}

func TestNewServerRedisError(t *testing.T) {
	t.Setenv("REDIS_HOST", "127.0.0.1")
	t.Setenv("REDIS_PORT", "1")
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer reg.Close()
	if _, err := orchestrator.NewServer(reg, insecure.NewCredentials()); err == nil {
		t.Fatalf("expected redis ping error")
	}
}

func TestNewServerRetrieverDialError(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())
	t.Setenv("RETRIEVER_ADDR", "127.0.0.1:1")
	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer reg.Close()
	if _, err := orchestrator.NewServer(reg, insecure.NewCredentials()); err == nil {
		t.Fatalf("expected dial error")
	}
}

func TestServerClose(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()
	t.Setenv("REDIS_HOST", mr.Host())
	t.Setenv("REDIS_PORT", mr.Port())

	rLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("retriever listen: %v", err)
	}
	rSrv := grpc.NewServer()
	pb.RegisterRetrieverServer(rSrv, retrieverStub{})
	go func() { _ = rSrv.Serve(rLis) }()
	t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

	reg := noderegistry.New(filepath.Join(t.TempDir(), "nodes.yaml"))
	defer reg.Close()

	l := bufconn.Listen(bufSize)
	gSrv := grpc.NewServer()
	srv, err := orchestrator.NewServer(reg, insecure.NewCredentials())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	// DEPRECATED: LLMService removed from orchestrator proto
	// pb.RegisterLLMServiceServer(gSrv, srv)
	go func() { _ = gSrv.Serve(l) }()

	srv.Close()

	if err := srv.RDB.Ping(context.Background()).Err(); err == nil {
		t.Fatalf("expected ping error after close")
	}
	if st := srv.RetrConn.GetState(); st != connectivity.Shutdown {
		t.Fatalf("expected Shutdown, got %v", st)
	}

	gSrv.Stop()
	rSrv.Stop()
	l.Close()
	rLis.Close()
}
