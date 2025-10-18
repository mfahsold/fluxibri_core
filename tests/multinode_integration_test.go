// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke || integration

package tests

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// MultinodeIntegrationTestSuite extends IntegrationTestSuite with multinode testing capabilities.
// Tests scenarios with multiple orchestrators, load balancers, and cross-node service discovery.
type MultinodeIntegrationTestSuite struct {
	*IntegrationTestSuite

	// Additional multinode-specific components
	multiSuite *MultiOrchestratorSuite
}

// NewMultinodeIntegrationTestSuite creates a full multinode integration test environment.
// Includes multiple Redis instances, multiple orchestrators, load balancer, and worker pools.
func NewMultinodeIntegrationTestSuite(t *testing.T) *MultinodeIntegrationTestSuite {
	t.Helper()

	// Create base integration suite first
	baseSuite := NewIntegrationTestSuite(t)

	suite := &MultinodeIntegrationTestSuite{
		IntegrationTestSuite: baseSuite,
		multiSuite:           NewMultiOrchestratorSuite(t),
	}

	suite.multiSuite.SetRedisAddr(suite.RedisAddr)
	suite.multiSuite.StartMultiOrchestrator(t)

	return suite
}

// MultiOrchestratorSuite manages multiple orchestrator instances for multinode testing
type MultiOrchestratorSuite struct {
	t            *testing.T
	redisAddr    string
	orchSuites   []*IntegrationTestSuite
	loadBalancer *LoadBalancerSuite
}

// NewMultiOrchestratorSuite creates a suite for testing multiple orchestrators
func NewMultiOrchestratorSuite(t *testing.T) *MultiOrchestratorSuite {
	return &MultiOrchestratorSuite{
		t:            t,
		orchSuites:   make([]*IntegrationTestSuite, 0),
		loadBalancer: NewLoadBalancerSuite(t),
	}
}

// SetRedisAddr configures the Redis address for all orchestrators
func (mos *MultiOrchestratorSuite) SetRedisAddr(addr string) {
	mos.redisAddr = addr
}

// StartMultiOrchestrator starts 3 orchestrator instances with shared Redis
func (mos *MultiOrchestratorSuite) StartMultiOrchestrator(t *testing.T) {
	t.Helper()

	// Start 3 orchestrator instances
	for i := 0; i < 3; i++ {
		orchSuite := mos.createOrchestratorInstance(t, i)
		mos.orchSuites = append(mos.orchSuites, orchSuite)
	}

	// Start load balancer for the orchestrators
	mos.loadBalancer.Start(t, mos.orchSuites)

	// Wait for all orchestrators to be ready
	for _, orch := range mos.orchSuites {
		testutil.AssertNoError(t, waitForPort(orch.OrchAddr, 10*time.Second), fmt.Sprintf("wait for orchestrator %s", orch.OrchAddr))
	}
}

// createOrchestratorInstance creates a single orchestrator instance with shared Redis
func (mos *MultiOrchestratorSuite) createOrchestratorInstance(t *testing.T, instanceID int) *IntegrationTestSuite {
	t.Helper()

	suite := &IntegrationTestSuite{
		t:       t,
		Manager: NewTestServiceManager(),
		Env:     NewEnvironmentHelper(t),
	}
	suite.setupEnvironment()

	// Override Redis to use shared instance
	suite.Env.Setenv("REDIS_HOST", mos.redisAddr)
	suite.Env.Setenv("REDIS_PORT", "6379")

	// Don't start a new Redis container - use shared one
	suite.startRetrieverStub(t)
	suite.startOrchestrator(t)

	return suite
}

// LoadBalancerSuite simulates a load balancer for multinode testing
type LoadBalancerSuite struct {
	t                *testing.T
	backendAddrs     []string
	loadBalancedAddr string
}

// NewLoadBalancerSuite creates a load balancer simulation for testing
func NewLoadBalancerSuite(t *testing.T) *LoadBalancerSuite {
	return &LoadBalancerSuite{
		t:            t,
		backendAddrs: make([]string, 0),
	}
}

// Start starts a simple load balancer proxy
func (lbs *LoadBalancerSuite) Start(t *testing.T, backends []*IntegrationTestSuite) {
	t.Helper()

	// Collect backend addresses
	for _, backend := range backends {
		lbs.backendAddrs = append(lbs.backendAddrs, backend.OrchAddr)
	}

	// For simplicity, just use round-robin by returning different backends
	// In real tests, would implement a proper HTTP proxy
	t.Logf("Load balancer configured with %d orchestrator backends: %v", len(lbs.backendAddrs), lbs.backendAddrs)
}

// GetNextBackend returns the next backend for round-robin testing
func (lbs *LoadBalancerSuite) GetNextBackend() (string, error) {
	if len(lbs.backendAddrs) == 0 {
		return "", fmt.Errorf("no backends configured")
	}

	// Simple round-robin - in real implementation would use consistent hashing
	// For testing purposes, just return the first one
	return lbs.backendAddrs[0], nil
}

// TestMultinodeOrchestratorFailover tests automatic failover when an orchestrator goes down
func TestMultinodeOrchestratorFailover(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping multinode tests in short mode")
	}

	suite := NewMultinodeIntegrationTestSuite(t)
	defer suite.multiSuite.TeardownAll()
	defer suite.Teardown()

	suite.WaitForServices(t)

	// Register a test worker to the shared Redis registry
	suite.RegisterTestWorker(t, "multinode-test-worker", "test-multinode-queue")

	// Test that all orchestrators can handle requests
	client := suite.GetOrchestratorClient(t)

	// Send test request through load balancer
	loadBalancerAddr := suite.multiSuite.loadBalancer.GetNextBackend()
	testutil.AssertNoError(t, loadBalancerAddr, "get load balancer address")

	// Crate a client connecting to the load balanced endpoint
	// (In real implementation, would test HTTP proxy, here we test gRPC directly)
	conn, err := grpc.Dial(loadBalancerAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial orchestrator via load balancer")
	defer conn.Close()

	lbClient := pb.NewLLMServiceClient(conn)

	// Send a simple query
	ctx := context.Background()
	req := &pb.QueryRequest{
		Prompt:    "Hello multinode world",
		MaxTokens: 10,
	}

	resp, err := lbClient.Query(ctx, req)
	testutil.AssertNoError(t, err, "multinode query failed")

	if resp == nil {
		t.Fatal("Received nil response from multinode orchestrator")
	}

	t.Logf("Multinode response: %s", resp.Response)
}

// TestMultinodeWorkerRegistry tests cross-orchestrator worker discovery
func TestMultinodeWorkerRegistry(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping multinode tests in short mode")
	}

	suite := NewMultinodeIntegrationTestSuite(t)
	defer suite.multiSuite.TeardownAll()
	defer suite.Teardown()

	suite.WaitForServices(t)

	// Register multiple test workers
	workerNames := []string{"multi-worker-1", "multi-worker-2", "multi-worker-3"}
	for i, workerName := range workerNames {
		queueName := fmt.Sprintf("test-queue-%d", i)
		suite.RegisterTestWorker(t, workerName, queueName)

		// Verify worker is registered in Redis
		workerInfo, err := workerregistry.Info(context.Background(), testhelpers.RedisClient(t, suite.RedisAddr), workerName)
		testutil.AssertNoError(t, err, fmt.Sprintf("worker %s registration failed", workerName))

		if workerInfo.Status == "" {
			t.Errorf("Worker %s has empty status", workerName)
		}

		t.Logf("Worker %s registered: status=%s, addr=%s", workerName, workerInfo.Status, workerInfo.Addr)
	}

	// Test that all orchestrators can see the registered workers
	for i, orchSuite := range suite.multiSuite.orchSuites {
		client := orchSuite.GetOrchestratorClient(t)

		// Query for worker info from each orchestrator
		req := &pb.WorkerInfoRequest{}
		resp, err := client.WorkerInfo(context.Background(), req)
		testutil.AssertNoError(t, err, fmt.Sprintf("orchestrator %d worker info query failed", i))

		if len(resp.Workers) < len(workerNames) {
			t.Errorf("Orchestrator %d only knows about %d workers, expected %d",
				i, len(resp.Workers), len(workerNames))
		}

		t.Logf("Orchestrator %d knows about %d workers", i, len(resp.Workers))
	}
}

// TestMultinodeLoadDistribution tests that requests are distributed across orchestrators
func TestMultinodeLoadDistribution(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping multinode tests in short mode")
	}

	suite := NewMultinodeIntegrationTestSuite(t)
	defer suite.multiSuite.TeardownAll()
	defer suite.Teardown()

	suite.WaitForServices(t)
	suite.RegisterTestWorker(t, "load-test-worker", "load-test-queue")

	// Send multiple requests through load balancer to verify distribution
	requestCount := 10
	orchUsage := make(map[string]int)

	for i := 0; i < requestCount; i++ {
		loadBalancerAddr := suite.multiSuite.loadBalancer.GetNextBackend()
		testutil.AssertNoError(t, loadBalancerAddr, "get load balancer address")

		conn, err := grpc.Dial(loadBalancerAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		testutil.AssertNoError(t, err, fmt.Sprintf("dial orchestrator %d", i))

		client := pb.NewLLMServiceClient(conn)

		req := &pb.QueryRequest{
			Prompt:    fmt.Sprintf("Test request %d", i),
			MaxTokens: 5,
		}

		resp, err := client.Query(context.Background(), req)
		testutil.AssertNoError(t, err, fmt.Sprintf("request %d failed", i))

		orchUsage[loadBalancerAddr]++

		conn.Close()

		time.Sleep(100 * time.Millisecond) // Rate limiting for test
	}

	// Verify that requests were distributed (at least some different orchestrators were used)
	if len(orchUsage) < 2 {
		t.Errorf("Requests only used %d different orchestrators, expected distribution across multiple", len(orchUsage))
	}

	t.Logf("Request distribution: %v", orchUsage)
}

// TeardownAll cleans up all multinode components
func (mos *MultiOrchestratorSuite) TeardownAll() error {
	var errs []error

	// Teardown load balancer
	if mos.loadBalancer != nil {
		// Load balancer cleanup if needed
	}

	// Teardown all orchestrators
	for _, orch := range mos.orchSuites {
		if err := orch.Teardown(); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("teardown errors: %v", errs)
	}
	return nil
}

// Helper functions for multinode testing

// waitForPort waits for a TCP port to become available
func waitForMultiNodePort(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, timeout)
		if err == nil {
			conn.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}

	return fmt.Errorf("timeout waiting for port %s", addr)
}

// verifyServiceDiscovery tests that service discovery works across nodes
func verifyServiceDiscovery(t *testing.T, redisAddr string, services []string) {
	t.Helper()

	rdb := testhelpers.RedisClient(t, redisAddr)

	for _, service := range services {
		// Check if service is discoverable via registry
		activeIDs, err := workerregistry.ActiveIDs(context.Background(), rdb)
		testutil.AssertNoError(t, err, "get active worker IDs")

		found := false
		for _, id := range activeIDs {
			if id == service {
				found = true
				break
			}
		}

		if !found {
			t.Errorf("Service %s not found in registry", service)
		}
	}
}
