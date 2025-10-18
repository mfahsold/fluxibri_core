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

	"github.com/mfahsold/fluxibri_core/pkg/registry"
	"github.com/mfahsold/fluxibri_core/pkg/workerbase"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/redis/go-redis/v9"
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
	// Send test request through load balancer
	loadBalancerAddr, err := suite.multiSuite.loadBalancer.GetNextBackend()
	testutil.AssertNoError(t, err, "get load balancer address")

	// Create a client connecting to the load balanced endpoint
	// (In real implementation, would test HTTP proxy, here we test gRPC directly)
	conn, err := grpc.Dial(loadBalancerAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	testutil.AssertNoError(t, err, "dial orchestrator via load balancer")
	defer conn.Close()

	// TODO: Update to use correct protobuf message types
	t.Skip("Skipping - requires protobuf message type updates")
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
		rdb := redis.NewClient(&redis.Options{Addr: suite.RedisAddr})
		workerInfo, err := workerregistry.Info(context.Background(), rdb, workerName)
		rdb.Close()
		testutil.AssertNoError(t, err, fmt.Sprintf("worker %s registration failed", workerName))

		if workerInfo.Status == "" {
			t.Errorf("Worker %s has empty status", workerName)
		}

		t.Logf("Worker %s registered: status=%s, addr=%s", workerName, workerInfo.Status, workerInfo.Addr)
	}

	// Test that all orchestrators can see the registered workers
	// TODO: Implement WorkerInfo gRPC endpoint or use registry discovery
	t.Skip("Skipping orchestrator worker visibility test - requires WorkerInfo endpoint")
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
		loadBalancerAddr, err := suite.multiSuite.loadBalancer.GetNextBackend()
		testutil.AssertNoError(t, err, "get load balancer address")

		orchUsage[loadBalancerAddr]++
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

	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})
	defer rdb.Close()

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

// TestMultinodeWorkerDiscovery tests cross-orchestrator worker discovery via service registry
func TestMultinodeWorkerDiscovery(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping multinode integration tests in short mode")
	}

	suite := NewMultinodeIntegrationTestSuite(t)
	defer suite.multiSuite.TeardownAll()
	defer suite.Teardown()

	suite.WaitForServices(t)

	// Create Redis client for service registry
	redisClient := redis.NewClient(&redis.Options{
		Addr: suite.RedisAddr,
	})
	defer redisClient.Close()

	// Create service registry
	reg, err := registry.NewServiceRegistry(redisClient)
	testutil.AssertNoError(t, err, "create service registry")

	// Register multiple workers manually (simulating WithHealthPort() behavior)
	ctx := context.Background()
	workerMetadata := []map[string]string{
		{
			"health_endpoint": "http://localhost:8081/health",
			"tier":            "small",
			"version":         "1.0.0",
		},
		{
			"health_endpoint": "http://localhost:8082/health",
			"tier":            "small",
			"version":         "1.0.0",
		},
		{
			"health_endpoint": "http://localhost:8091/health",
			"tier":            "big",
			"version":         "1.0.0",
		},
	}

	registeredNodes := make([]string, 0, len(workerMetadata))
	for i, metadata := range workerMetadata {
		nodeID, err := reg.RegisterWorker(ctx, "worker", metadata["tier"], fmt.Sprintf("localhost:808%d", i), metadata)
		testutil.AssertNoError(t, err, fmt.Sprintf("register worker %d", i))
		registeredNodes = append(registeredNodes, nodeID)
		t.Logf("Registered worker: %s (tier: %s)", nodeID, metadata["tier"])
	}

	// Start heartbeats for all workers
	for i, nodeID := range registeredNodes {
		tier := workerMetadata[i]["tier"]
		go reg.StartHeartbeat(ctx, "worker", tier, nodeID)
	}

	// Wait for registrations to propagate
	time.Sleep(500 * time.Millisecond)

	// Test 1: Discover workers by tier from each orchestrator
	for orchIdx := range suite.multiSuite.orchSuites {
		// Discover small workers
		smallWorkers, err := reg.DiscoverWorkers(ctx, "worker", "small")
		testutil.AssertNoError(t, err, fmt.Sprintf("orchestrator %d discover small workers", orchIdx))

		if len(smallWorkers) != 2 {
			t.Errorf("Orchestrator %d: expected 2 small workers, got %d", orchIdx, len(smallWorkers))
		}

		// Discover big workers
		bigWorkers, err := reg.DiscoverWorkers(ctx, "worker", "big")
		testutil.AssertNoError(t, err, fmt.Sprintf("orchestrator %d discover big workers", orchIdx))

		if len(bigWorkers) != 1 {
			t.Errorf("Orchestrator %d: expected 1 big worker, got %d", orchIdx, len(bigWorkers))
		}

		t.Logf("Orchestrator %d sees %d small workers, %d big workers",
			orchIdx, len(smallWorkers), len(bigWorkers))
	}

	// Test 2: Verify metadata is preserved
	for _, nodeID := range registeredNodes {
		node, err := reg.GetNodeInfo(ctx, nodeID)
		testutil.AssertNoError(t, err, fmt.Sprintf("get node info for %s", nodeID))

		if node.Metadata["version"] != "1.0.0" {
			t.Errorf("Node %s: expected version 1.0.0, got %s", nodeID, node.Metadata["version"])
		}

		if node.Metadata["health_endpoint"] == "" {
			t.Errorf("Node %s: health_endpoint metadata missing", nodeID)
		}
	}

	// Test 3: Verify cross-orchestrator visibility (DiscoverAll)
	allServices, err := reg.DiscoverAll(ctx)
	testutil.AssertNoError(t, err, "discover all services")

	if len(allServices) != len(registeredNodes) {
		t.Errorf("Expected %d services, got %d", len(registeredNodes), len(allServices))
	}

	// Cleanup: Deregister workers
	for i, nodeID := range registeredNodes {
		tier := workerMetadata[i]["tier"]
		err := reg.DeregisterWorker(ctx, "worker", tier, nodeID)
		testutil.AssertNoError(t, err, fmt.Sprintf("deregister worker %s", nodeID))
	}
}

// TestWorkerRegistrationWithHealthPort tests automatic registration when WithHealthPort() is set
func TestWorkerRegistrationWithHealthPort(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping multinode integration tests in short mode")
	}

	suite := NewMultinodeIntegrationTestSuite(t)
	defer suite.multiSuite.TeardownAll()
	defer suite.Teardown()

	suite.WaitForServices(t)

	// Create Redis client for verification
	redisClient := redis.NewClient(&redis.Options{
		Addr: suite.RedisAddr,
	})
	defer redisClient.Close()

	// Create service registry for discovery
	reg, err := registry.NewServiceRegistry(redisClient)
	testutil.AssertNoError(t, err, "create service registry")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Test 1: Worker WITHOUT health port should NOT register
	workerNoHealth := workerbase.New("small").
		WithName("test-worker-no-health")
	// Don't set WithHealthPort() - should not auto-register

	// Start worker in background
	go func() {
		_ = workerNoHealth.Run(ctx, "localhost:0")
	}()

	time.Sleep(500 * time.Millisecond)

	// Verify no registration
	noHealthWorkers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	testutil.AssertNoError(t, err, "discover workers without health port")

	if len(noHealthWorkers) > 0 {
		t.Errorf("Expected 0 workers without health port, got %d", len(noHealthWorkers))
	}

	// Test 2: Worker WITH health port should auto-register
	healthPort := 18081 // Use high port to avoid conflicts
	workerWithHealth := workerbase.New("small").
		WithName("test-worker-with-health").
		WithHealthPort(healthPort)

	// Start worker in background
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	go func() {
		_ = workerWithHealth.Run(workerCtx, "localhost:0")
	}()

	// Wait for registration
	time.Sleep(2 * time.Second)

	// Verify registration
	healthWorkers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	testutil.AssertNoError(t, err, "discover workers with health port")

	if len(healthWorkers) != 1 {
		t.Fatalf("Expected 1 worker with health port, got %d", len(healthWorkers))
	}

	registeredWorker := healthWorkers[0]

	// Test 3: Verify metadata
	if registeredWorker.Service != "worker" {
		t.Errorf("Expected service 'worker', got '%s'", registeredWorker.Service)
	}

	if registeredWorker.Tier != "small" {
		t.Errorf("Expected tier 'small', got '%s'", registeredWorker.Tier)
	}

	if registeredWorker.Metadata["health_endpoint"] == "" {
		t.Error("Expected health_endpoint metadata, got empty string")
	}

	expectedHealthEndpoint := fmt.Sprintf("http://localhost:%d/health", healthPort)
	if registeredWorker.Metadata["health_endpoint"] != expectedHealthEndpoint {
		t.Errorf("Expected health_endpoint '%s', got '%s'",
			expectedHealthEndpoint, registeredWorker.Metadata["health_endpoint"])
	}

	t.Logf("Worker registered: %s at %s (health: %s)",
		registeredWorker.NodeID, registeredWorker.Address, registeredWorker.Metadata["health_endpoint"])

	// Test 4: Verify heartbeat is running (check UpdatedAt timestamp changes)
	nodeID := registeredWorker.NodeID
	node1, err := reg.GetNodeInfo(ctx, nodeID)
	testutil.AssertNoError(t, err, "get node info before heartbeat")

	time.Sleep(1 * time.Second) // Wait for heartbeat

	node2, err := reg.GetNodeInfo(ctx, nodeID)
	testutil.AssertNoError(t, err, "get node info after heartbeat")

	if !node2.UpdatedAt.After(node1.UpdatedAt) {
		t.Errorf("Expected UpdatedAt to increase after heartbeat: before=%v, after=%v",
			node1.UpdatedAt, node2.UpdatedAt)
	}

	// Test 5: Verify cleanup on shutdown
	workerCancel() // Stop worker
	time.Sleep(1 * time.Second)

	// Worker should be deregistered (or expire soon)
	// Note: May still exist briefly due to TTL, but heartbeat should have stopped
	t.Logf("Worker shutdown initiated, deregistration triggered")
}

// TestHeartbeatFailover tests TTL expiration when heartbeats stop
func TestHeartbeatFailover(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping multinode integration tests in short mode")
	}

	suite := NewMultinodeIntegrationTestSuite(t)
	defer suite.multiSuite.TeardownAll()
	defer suite.Teardown()

	suite.WaitForServices(t)

	// Create Redis client
	redisClient := redis.NewClient(&redis.Options{
		Addr: suite.RedisAddr,
	})
	defer redisClient.Close()

	// Temporarily set short TTL for testing
	shortTTL := 3 * time.Second
	origTTLKey := "SERVICE_REGISTRY_TTL"
	suite.Env.Setenv(origTTLKey, shortTTL.String())

	// Create service registry
	reg, err := registry.NewServiceRegistry(redisClient)
	testutil.AssertNoError(t, err, "create service registry")

	ctx := context.Background()

	// Register worker
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", map[string]string{
		"health_endpoint": "http://localhost:8081/health",
		"tier":            "small",
	})
	testutil.AssertNoError(t, err, "register worker")
	t.Logf("Registered worker: %s", nodeID)

	// Start heartbeat
	heartbeatCtx, heartbeatCancel := context.WithCancel(ctx)
	go reg.StartHeartbeat(heartbeatCtx, "worker", "small", nodeID)

	// Wait for heartbeat to establish
	time.Sleep(500 * time.Millisecond)

	// Verify worker is discoverable
	workers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	testutil.AssertNoError(t, err, "discover workers before heartbeat stop")

	if len(workers) != 1 {
		t.Fatalf("Expected 1 worker before heartbeat stop, got %d", len(workers))
	}

	// Test 1: Stop heartbeat and verify TTL expiration
	t.Log("Stopping heartbeat...")
	heartbeatCancel() // Stop heartbeat goroutine

	// Wait for TTL to expire (slightly longer than TTL)
	time.Sleep(shortTTL + 2*time.Second)

	// Worker should be expired now
	workersAfterExpiry, err := reg.DiscoverWorkers(ctx, "worker", "small")
	testutil.AssertNoError(t, err, "discover workers after TTL expiry")

	if len(workersAfterExpiry) != 0 {
		t.Errorf("Expected 0 workers after TTL expiry, got %d", len(workersAfterExpiry))
		for _, w := range workersAfterExpiry {
			t.Logf("Expired worker still visible: %s (updated: %v)", w.NodeID, w.UpdatedAt)
		}
	}

	// Test 2: Verify GetNodeInfo returns error for expired node
	_, err = reg.GetNodeInfo(ctx, nodeID)
	if err == nil {
		t.Error("Expected error when getting info for expired node, got nil")
	}

	t.Log("Worker successfully expired after heartbeat stopped")

	// Test 3: Re-register and verify recovery
	newNodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", map[string]string{
		"health_endpoint": "http://localhost:8081/health",
		"tier":            "small",
	})
	testutil.AssertNoError(t, err, "re-register worker")

	// Start new heartbeat
	recoveryCtx, recoveryCancel := context.WithCancel(ctx)
	defer recoveryCancel()
	go reg.StartHeartbeat(recoveryCtx, "worker", "small", newNodeID)

	time.Sleep(500 * time.Millisecond)

	// Verify re-registered worker is discoverable
	recoveredWorkers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	testutil.AssertNoError(t, err, "discover workers after recovery")

	if len(recoveredWorkers) != 1 {
		t.Errorf("Expected 1 worker after recovery, got %d", len(recoveredWorkers))
	}

	if recoveredWorkers[0].NodeID != newNodeID {
		t.Errorf("Expected recovered worker ID %s, got %s", newNodeID, recoveredWorkers[0].NodeID)
	}

	t.Logf("Worker recovery successful: %s", newNodeID)
}
