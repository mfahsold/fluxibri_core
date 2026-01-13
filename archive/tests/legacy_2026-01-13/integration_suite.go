// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke || integration

package tests

import (
	"context"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	orchestrator "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// IntegrationTestSuite provisions common infrastructure for smoke/integration tests.
type IntegrationTestSuite struct {
	t               *testing.T
	Manager         *TestServiceManager
	Env             *EnvironmentHelper
	RedisAddr       string
	OrchAddr        string
	RetrieverAddr   string
	grpcServer      *grpc.Server
	retrieverServer *grpc.Server
	orchLis         net.Listener
	retrieverLis    net.Listener
}

// NewIntegrationTestSuite starts Redis, a retriever stub, and the orchestrator.
func NewIntegrationTestSuite(t *testing.T) *IntegrationTestSuite {
	t.Helper()
	_ = testhelpers.EnsureTool(t, "docker")
	suite := &IntegrationTestSuite{
		t:       t,
		Manager: NewTestServiceManager(),
		Env:     NewEnvironmentHelper(t),
	}

	suite.setupEnvironment()
	suite.startRedis(t)
	suite.startRetrieverStub(t)
	suite.startOrchestrator(t)

	return suite
}

func (s *IntegrationTestSuite) setupEnvironment() {
	s.Env.Setenv("NO_DOTENV", "1")
	s.Env.Setenv("NODE_REGISTRY_BACKEND", "redis")
	s.Env.Setenv("FLUXIBRI_MAX_WAIT", "60s")
}

func (s *IntegrationTestSuite) startRedis(t *testing.T) {
	t.Helper()

	ctx := context.Background()
	req := testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Name:         "redis-integration-test",
			Image:        "redis/redis-stack-server:latest",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForListeningPort("6379/tcp"),
		},
		Started: true,
		Reuse:   true,
	}
	if req.Reuse {
		s.Env.Setenv("TESTCONTAINERS_RYUK_DISABLED", "1")
	}

	container, err := testcontainers.GenericContainer(ctx, req)
	testutil.AssertNoError(t, err, "start redis container")

	host, err := container.Host(ctx)
	testutil.AssertNoError(t, err, "resolve redis host")

	port, err := container.MappedPort(ctx, "6379/tcp")
	testutil.AssertNoError(t, err, "resolve redis port")

	s.RedisAddr = net.JoinHostPort(host, port.Port())
	s.Env.Setenv("REDIS_HOST", host)
	s.Env.Setenv("REDIS_PORT", port.Port())

	s.Manager.AddService(func() error {
		return container.Terminate(ctx)
	})
}

func (s *IntegrationTestSuite) startRetrieverStub(t *testing.T) {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen retriever stub")

	server := grpc.NewServer()
	pb.RegisterRetrieverServer(server, stubRetriever{})
	go server.Serve(lis)

	s.retrieverServer = server
	s.retrieverLis = lis
	s.RetrieverAddr = lis.Addr().String()
	s.Env.Setenv("RETRIEVER_ADDR", s.RetrieverAddr)

	s.Manager.AddService(func() error {
		server.Stop()
		return lis.Close()
	})
}

func (s *IntegrationTestSuite) startOrchestrator(t *testing.T) {
	t.Helper()
	for _, key := range []string{"WARP_PATH", "WARP_STORE_PATH", "LATENT_WARP_STORE_PATH", "WARP_MEMVID_PATH", "WARP_SEGMENT_DIR"} {
		t.Setenv(key, os.Getenv(key))
	}

	testutil.AssertNoError(t, cfgpkg.LoadAll(), "load configuration")

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	testutil.AssertNoError(t, err, "listen orchestrator")

	gServer := grpc.NewServer()

	nrSvc, err := noderegistry.NewService()
	testutil.AssertNoError(t, err, "create node registry service")
	orch, err := orchestrator.NewServer(nrSvc.Registry(), nil)
	testutil.AssertNoError(t, err, "create orchestrator server")

	pb.RegisterLLMServiceServer(gServer, orch)
	pb.RegisterNodeRegistryServer(gServer, nrSvc)

	go gServer.Serve(lis)

	s.grpcServer = gServer
	s.orchLis = lis
	s.OrchAddr = lis.Addr().String()

	host, port, _ := net.SplitHostPort(s.OrchAddr)
	s.Env.Setenv("ORCHESTRATOR_HOST", host)
	s.Env.Setenv("ORCHESTRATOR_GRPC_PORT", port)

	s.Manager.AddService(func() error {
		gServer.Stop()
		orch.Close()
		if err := lis.Close(); err != nil {
			return err
		}
		return nrSvc.Close()
	})
}

// Teardown stops services and restores environment overrides.
func (s *IntegrationTestSuite) Teardown() error {
	s.Env.Restore()
	return s.Manager.Teardown()
}

// WaitForServices blocks until the orchestrator gRPC endpoint responds.
func (s *IntegrationTestSuite) WaitForServices(t *testing.T) {
	t.Helper()
	testutil.AssertNoError(t, waitForPort(s.OrchAddr, 10*time.Second), "wait for orchestrator")
}

// RegisterTestWorker registers a worker with the orchestrator and Redis.
func (s *IntegrationTestSuite) RegisterTestWorker(t *testing.T, name, queue string) {
	t.Helper()
	testutil.AssertNoError(t, ensureTestWorker(s.OrchAddr, s.RedisAddr, name, queue), "register worker")
}

// GetOrchestratorClient returns a typed client and registers connection cleanup on t.
func (s *IntegrationTestSuite) GetOrchestratorClient(t *testing.T) pb.LLMServiceClient {
	t.Helper()
	conn, err := grpc.Dial(s.OrchAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial orchestrator")
	t.Cleanup(func() { conn.Close() })
	return pb.NewLLMServiceClient(conn)
}

func fakeIPFor(name string) string {
	sum := 0
	for _, r := range name {
		sum = (sum*31 + int(r)) & 0xffff
	}
	octet := 10 + (sum % 200)
	return fmt.Sprintf("127.0.0.%d", octet)
}

func fakeMACFor(name string) string {
	sum := 0
	for _, r := range name {
		sum = (sum*33 + int(r)) & 0xffffff
	}
	return fmt.Sprintf("02:00:%02x:%02x:%02x:%02x", (sum>>24)&0xff, (sum>>16)&0xff, (sum>>8)&0xff, sum&0xff)
}
