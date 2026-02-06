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

health "google.golang.org/grpc/health"
healthpb "google.golang.org/grpc/health/grpc_health_v1"

miniredis "github.com/alicebob/miniredis/v2"
pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
"github.com/mfahsold/fluxibri_core/pkg/config"
"github.com/mfahsold/fluxibri_core/pkg/energy"
"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
orchestrator "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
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
iredis: %v", err)
}
t.Setenv("REDIS_HOST", mr.Host())
t.Setenv("REDIS_PORT", mr.Port())

rLis, err := net.Listen("tcp", "127.0.0.1:0")
if err != nil {
: %v", err)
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
ode registry service: %v", err)
}
// Fixed: NewServer no longer takes registry arg
srv, err := orchestrator.NewServer(insecure.NewCredentials())
if err != nil {
ewServer: %v", err)
}
// DEPRECATED: LLMService removed from orchestrator proto
// pb.RegisterLLMServiceServer(s, srv)
healthSrv := health.NewServer()
healthpb.RegisterHealthServer(s, healthSrv)
if err := nrSvc.Registry().Register("node-test", "127.0.0.1", "", noderegistry.NodeOptions{Tier: "small"}); err != nil {
ode: %v", err)
}
if ok := nrSvc.Registry().UpdateHeartbeat("node-test"); !ok {
ode heartbeat should succeed")
}
if err := workerregistry.Register(context.Background(), srv.RDB, "worker-test", workerregistry.Worker{
      "127.0.0.1:9999",
     "small",
}, time.Minute); err != nil {
%v", err)
}
cancel := startHealthWatch(healthSrv, srv.RDB, nrSvc.Registry(), 10*time.Millisecond)
go func() { _ = s.Serve(l) }()
ctx := context.Background()
//nolint:staticcheck // grpc.DialContext is fine for in-memory tests
conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
 l.Dial()
}), grpc.WithTransportCredentials(insecure.NewCredentials()))
if err != nil {
err)
}
cleanup := func() {
:= conn.Close(); err != nil {
n: %v", err)
cel()
err := l.Close(); err != nil {
%v", err)
rLis.Close()
:= nrSvc.Close(); err != nil {
: %v", err)
 conn, cleanup, mr
}

func TestHealth(t *testing.T) {
conn, cleanup, mr := startServer(t)
defer cleanup()
client := healthpb.NewHealthClient(conn)
// initial state should be SERVING
resp, err := client.Check(context.Background(), &healthpb.HealthCheckRequest{})
if err != nil {
err)
}
if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
expected health status %v", resp.GetStatus())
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
= client.Check(context.Background(), &healthpb.HealthCheckRequest{})
!= nil {
stop: %v", err)
== healthpb.HealthCheckResponse_NOT_SERVING {
time.Now().After(deadline) {
g for NOT_SERVING, got %v", resp.GetStatus())
time.Millisecond)
}
}

func TestHealthRedisDownStartup(t *testing.T) {
mr, err := miniredis.Run()
if err != nil {
iredis: %v", err)
}
t.Setenv("REDIS_HOST", mr.Host())
t.Setenv("REDIS_PORT", mr.Port())

rLis, err := net.Listen("tcp", "127.0.0.1:0")
if err != nil {
: %v", err)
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
ode registry service: %v", err)
}
// Fixed: NewServer usage
srv, err := orchestrator.NewServer(insecure.NewCredentials())
if err != nil {
ewServer: %v", err)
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
 l.Dial()
}), grpc.WithTransportCredentials(insecure.NewCredentials()))
if err != nil {
err)
}
client := healthpb.NewHealthClient(conn)
var resp *healthpb.HealthCheckResponse
// Wait up to five seconds for the health status change.
deadline := time.Now().Add(5 * time.Second)
for {
= client.Check(context.Background(), &healthpb.HealthCheckRequest{})
!= nil {
err)
== healthpb.HealthCheckResponse_NOT_SERVING {
time.Now().After(deadline) {
g for NOT_SERVING, got %v", resp.GetStatus())
time.Millisecond)
}
if err := conn.Close(); err != nil {
n: %v", err)
}
cancel()
s.Stop()
rSrv.Stop()
if err := l.Close(); err != nil {
%v", err)
}
_ = rLis.Close()
srv.Close()
if err := nrSvc.Close(); err != nil {
: %v", err)
}
}

func TestServerSetEnergyMode(t *testing.T) {
// Fixed: Server struct initialization (no registry)
srv := &orchestrator.Server{}
os.Unsetenv("ENERGY_MODE")
energy.SetCurrent(energy.ParseProfile(""))
_, err := srv.SetEnergyMode(context.Background(), &pb.SetEnergyModeRequest{Mode: "eco"})
if err != nil {
err)
}
if m := srv.CurrentMode(); m != "eco" {
t %s", m)
}
if os.Getenv("ENERGY_MODE") != "eco" {
v %s", os.Getenv("ENERGY_MODE"))
}
if energy.Current().String() != "eco" {
energy.Current().String())
}
}

func TestEnvDuration(t *testing.T) {
t.Setenv("TEST_DUR", "5")
d := envDuration("TEST_DUR", 2*time.Second)
if d != 5*time.Second {
got %v", d)
}
t.Setenv("TEST_DUR", "bad")
if d := envDuration("TEST_DUR", 3*time.Second); d != 3*time.Second {
%v", d)
}
}

func TestNewServerRedisError(t *testing.T) {
t.Setenv("REDIS_HOST", "127.0.0.1")
t.Setenv("REDIS_PORT", "1")
// Removed unused registry creation
if _, err := orchestrator.NewServer(insecure.NewCredentials()); err == nil {
ping error")
}
}

func TestServerClose(t *testing.T) {
mr, err := miniredis.Run()
if err != nil {
iredis: %v", err)
}
defer mr.Close()
t.Setenv("REDIS_HOST", mr.Host())
t.Setenv("REDIS_PORT", mr.Port())

rLis, err := net.Listen("tcp", "127.0.0.1:0")
if err != nil {
: %v", err)
}
rSrv := grpc.NewServer()
pb.RegisterRetrieverServer(rSrv, retrieverStub{})
go func() { _ = rSrv.Serve(rLis) }()
t.Setenv("RETRIEVER_ADDR", rLis.Addr().String())

l := bufconn.Listen(bufSize)
gSrv := grpc.NewServer()
// Fixed: NewServer usage
srv, err := orchestrator.NewServer(insecure.NewCredentials())
if err != nil {
ewServer: %v", err)
}
// DEPRECATED: LLMService removed from orchestrator proto
// pb.RegisterLLMServiceServer(gSrv, srv)
go func() { _ = gSrv.Serve(l) }()

srv.Close()

if err := srv.RDB.Ping(context.Background()).Err(); err == nil {
g error after close")
}
// Removed RetrConn check as it's not present in Server struct anymore

gSrv.Stop()
rSrv.Stop()
l.Close()
rLis.Close()
}
