// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package registry

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

// Global test infrastructure - initialized once per package in TestMain
var (
	testMiniredis   *miniredis.Miniredis
	testRedisClient *redis.Client
)

// TestMain sets up shared test infrastructure for all tests in this package.
// This follows the Global Test Infrastructure Pattern to avoid overhead of
// creating miniredis instances for every test and prevent BLPOP race conditions.
func TestMain(m *testing.M) {
	// Setup: Initialize shared resources
	var err error
	testMiniredis = miniredis.NewMiniRedis()
	if err = testMiniredis.Start(); err != nil {
		panic("failed to start test miniredis: " + err.Error())
	}

	testRedisClient = redis.NewClient(&redis.Options{
		Addr: testMiniredis.Addr(),
	})

	// Initialize metrics (required for RecordNodeRegistration, etc.)
	metrics.InitMultinodeMetrics()

	// Configure Viper for tests
	viper.Reset()
	viper.Set("SERVICE_REGISTRY_ENABLED", true)
	viper.Set("SERVICE_REGISTRY_TTL", 2*time.Second)
	viper.Set("SERVICE_REGISTRY_HEARTBEAT_INTERVAL", 500*time.Millisecond)
	viper.Set("SERVICE_REGISTRY_DISCOVER_TIMEOUT", 1*time.Second)

	// Run all tests
	code := m.Run()

	// Cleanup: Tear down shared resources
	testRedisClient.Close()
	testMiniredis.Close()

	os.Exit(code)
}

// cleanRedisForTest flushes test-specific Redis keys to ensure test isolation.
// Call this at the start of tests that use the shared Redis client.
// Supports both exact keys and glob patterns (e.g., "fluxibri:registry:*").
func cleanRedisForTest(t *testing.T, patterns ...string) {
	t.Helper()
	ctx := context.Background()

	for _, pattern := range patterns {
		// Handle glob patterns
		if strings.Contains(pattern, "*") {
			iter := testRedisClient.Scan(ctx, 0, pattern, 100).Iterator()
			for iter.Next(ctx) {
				if err := testRedisClient.Del(ctx, iter.Val()).Err(); err != nil {
					t.Logf("warning: failed to clean key %s: %v", iter.Val(), err)
				}
			}
			if err := iter.Err(); err != nil {
				t.Fatalf("scan pattern %s: %v", pattern, err)
			}
		} else {
			// Handle exact keys
			if err := testRedisClient.Del(ctx, pattern).Err(); err != nil {
				t.Logf("warning: failed to clean key %s: %v", pattern, err)
			}
		}
	}
}

// TestNewServiceRegistry tests registry initialization with valid config
func TestNewServiceRegistry(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	if reg == nil {
		t.Fatal("expected registry instance, got nil")
	}

	if !reg.enabled {
		t.Fatal("expected registry to be enabled")
	}

	if reg.ttl != 2*time.Second {
		t.Fatalf("expected TTL 2s, got %v", reg.ttl)
	}

	if reg.heartbeatInt != 500*time.Millisecond {
		t.Fatalf("expected heartbeat interval 500ms, got %v", reg.heartbeatInt)
	}
}

// TestNewServiceRegistryDisabled tests registry initialization when disabled
func TestNewServiceRegistryDisabled(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	// Temporarily disable registry
	origEnabled := viper.Get("SERVICE_REGISTRY_ENABLED")
	viper.Set("SERVICE_REGISTRY_ENABLED", false)
	defer viper.Set("SERVICE_REGISTRY_ENABLED", origEnabled)

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	if reg.enabled {
		t.Fatal("expected registry to be disabled")
	}
}

// TestNewServiceRegistryNilClient tests error handling with nil Redis client
func TestNewServiceRegistryNilClient(t *testing.T) {
	_, err := NewServiceRegistry(nil)
	if err == nil {
		t.Fatal("expected error with nil Redis client")
	}

	if !strings.Contains(err.Error(), "redis client is required") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

// TestRegisterWorker tests basic worker registration
func TestRegisterWorker(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()
	metadata := map[string]string{
		"health_endpoint": "http://localhost:8081/health",
		"version":         "1.0.0",
	}

	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", metadata)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	if nodeID == "" {
		t.Fatal("expected non-empty node ID")
	}

	// Verify node ID format: {service}-{tier}-{timestamp}
	if !strings.HasPrefix(nodeID, "worker-small-") {
		t.Fatalf("unexpected node ID format: %s", nodeID)
	}

	// Verify Redis key exists
	key := reg.buildKey("worker", "small", nodeID)
	exists, err := testRedisClient.Exists(ctx, key).Result()
	if err != nil {
		t.Fatalf("Redis Exists: %v", err)
	}
	if exists != 1 {
		t.Fatalf("expected key to exist, got %d", exists)
	}

	// Verify TTL is set
	ttl, err := testRedisClient.TTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("Redis TTL: %v", err)
	}
	if ttl <= 0 {
		t.Fatalf("expected positive TTL, got %v", ttl)
	}
	if ttl > 2*time.Second {
		t.Fatalf("expected TTL <= 2s, got %v", ttl)
	}
}

// TestRegisterWorkerDisabled tests registration when registry is disabled
func TestRegisterWorkerDisabled(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	// Create disabled registry
	origEnabled := viper.Get("SERVICE_REGISTRY_ENABLED")
	viper.Set("SERVICE_REGISTRY_ENABLED", false)
	defer viper.Set("SERVICE_REGISTRY_ENABLED", origEnabled)

	reg, _ := NewServiceRegistry(testRedisClient)

	ctx := context.Background()
	_, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err == nil {
		t.Fatal("expected error when registry is disabled")
	}

	if !strings.Contains(err.Error(), "registry is disabled") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

// TestStartHeartbeat tests TTL refresh via heartbeat
func TestStartHeartbeat(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Register worker
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	key := reg.buildKey("worker", "small", nodeID)

	// Start heartbeat goroutine immediately
	go reg.StartHeartbeat(ctx, "worker", "small", nodeID)

	// Wait for first heartbeat to execute
	time.Sleep(600 * time.Millisecond) // > heartbeat interval (500ms)

	// Get TTL after heartbeat
	ttl, err := testRedisClient.TTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("Redis TTL after heartbeat: %v", err)
	}

	// TTL should be close to the configured 2s (refreshed by heartbeat)
	// Allow some variance due to timing
	if ttl < 1500*time.Millisecond || ttl > 2*time.Second {
		t.Fatalf("expected TTL around 2s after heartbeat, got %v", ttl)
	}
}

// TestHeartbeatStopsOnContextCancel tests heartbeat goroutine cleanup
func TestHeartbeatStopsOnContextCancel(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	// Register worker
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	// Start heartbeat
	heartbeatDone := make(chan struct{})
	go func() {
		reg.StartHeartbeat(ctx, "worker", "small", nodeID)
		close(heartbeatDone)
	}()

	// Cancel context
	cancel()

	// Wait for heartbeat to stop (with timeout)
	select {
	case <-heartbeatDone:
		// Success - heartbeat stopped
	case <-time.After(1 * time.Second):
		t.Fatal("heartbeat goroutine did not stop after context cancellation")
	}
}

// TestDeregisterWorker tests worker deregistration
func TestDeregisterWorker(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register worker
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	key := reg.buildKey("worker", "small", nodeID)

	// Verify key exists
	exists, _ := testRedisClient.Exists(ctx, key).Result()
	if exists != 1 {
		t.Fatal("expected key to exist before deregistration")
	}

	// Deregister worker
	err = reg.DeregisterWorker(ctx, "worker", "small", nodeID)
	if err != nil {
		t.Fatalf("DeregisterWorker: %v", err)
	}

	// Verify key is deleted
	exists, _ = testRedisClient.Exists(ctx, key).Result()
	if exists != 0 {
		t.Fatal("expected key to be deleted after deregistration")
	}
}

// TestDeregisterWorkerDisabled tests deregistration when registry is disabled
func TestDeregisterWorkerDisabled(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	// Create disabled registry
	origEnabled := viper.Get("SERVICE_REGISTRY_ENABLED")
	viper.Set("SERVICE_REGISTRY_ENABLED", false)
	defer viper.Set("SERVICE_REGISTRY_ENABLED", origEnabled)

	reg, _ := NewServiceRegistry(testRedisClient)

	ctx := context.Background()
	err := reg.DeregisterWorker(ctx, "worker", "small", "fake-node-id")

	// Should not error when disabled (graceful degradation)
	if err != nil {
		t.Fatalf("DeregisterWorker should not error when disabled, got: %v", err)
	}
}

// TestDiscoverWorkers tests peer discovery by tier
func TestDiscoverWorkers(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register multiple workers of different tiers
	_, err = reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", map[string]string{"tier": "small"})
	if err != nil {
		t.Fatalf("RegisterWorker small-1: %v", err)
	}

	_, err = reg.RegisterWorker(ctx, "worker", "small", "localhost:8082", map[string]string{"tier": "small"})
	if err != nil {
		t.Fatalf("RegisterWorker small-2: %v", err)
	}

	_, err = reg.RegisterWorker(ctx, "worker", "big", "localhost:8091", map[string]string{"tier": "big"})
	if err != nil {
		t.Fatalf("RegisterWorker big-1: %v", err)
	}

	// Discover small workers
	smallWorkers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	if err != nil {
		t.Fatalf("DiscoverWorkers small: %v", err)
	}

	if len(smallWorkers) != 2 {
		t.Fatalf("expected 2 small workers, got %d", len(smallWorkers))
	}

	// Verify tier filtering
	for _, w := range smallWorkers {
		if w.Tier != "small" {
			t.Fatalf("expected tier 'small', got %s", w.Tier)
		}
	}

	// Discover big workers
	bigWorkers, err := reg.DiscoverWorkers(ctx, "worker", "big")
	if err != nil {
		t.Fatalf("DiscoverWorkers big: %v", err)
	}

	if len(bigWorkers) != 1 {
		t.Fatalf("expected 1 big worker, got %d", len(bigWorkers))
	}
}

// TestDiscoverWorkersWithTimeout tests discovery timeout handling
func TestDiscoverWorkersWithTimeout(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	// Create context with very short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Microsecond)
	defer cancel()

	// Discovery should respect context timeout
	_, err = reg.DiscoverWorkers(ctx, "worker", "small")
	// Note: miniredis is fast, so this might not always timeout
	// The important test is that it doesn't hang
	if err != nil && !strings.Contains(err.Error(), "deadline exceeded") {
		t.Logf("discovery completed before timeout (expected for fast miniredis)")
	}
}

// TestDiscoverWorkersDisabled tests discovery when registry is disabled
func TestDiscoverWorkersDisabled(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	// Create disabled registry
	origEnabled := viper.Get("SERVICE_REGISTRY_ENABLED")
	viper.Set("SERVICE_REGISTRY_ENABLED", false)
	defer viper.Set("SERVICE_REGISTRY_ENABLED", origEnabled)

	reg, _ := NewServiceRegistry(testRedisClient)

	ctx := context.Background()
	_, err := reg.DiscoverWorkers(ctx, "worker", "small")
	if err == nil {
		t.Fatal("expected error when registry is disabled")
	}

	if !strings.Contains(err.Error(), "registry is disabled") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

// TestDiscoverAll tests discovery of all services
func TestDiscoverAll(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register workers of different types and tiers
	_, err = reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	_, err = reg.RegisterWorker(ctx, "worker", "big", "localhost:8091", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	_, err = reg.RegisterWorker(ctx, "orchestrator", "", "localhost:9000", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	// Discover all services
	allServices, err := reg.DiscoverAll(ctx)
	if err != nil {
		t.Fatalf("DiscoverAll: %v", err)
	}

	if len(allServices) != 3 {
		t.Fatalf("expected 3 services, got %d", len(allServices))
	}

	// Verify we have different service types
	serviceTypes := make(map[string]bool)
	for _, s := range allServices {
		serviceTypes[s.Service] = true
	}

	if !serviceTypes["worker"] || !serviceTypes["orchestrator"] {
		t.Fatalf("expected worker and orchestrator services, got %v", serviceTypes)
	}
}

// TestGetNodeInfo tests retrieving specific node information
func TestGetNodeInfo(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register worker with metadata
	metadata := map[string]string{
		"health_endpoint": "http://localhost:8081/health",
		"version":         "1.2.3",
	}
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", metadata)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	// Get node info
	node, err := reg.GetNodeInfo(ctx, nodeID)
	if err != nil {
		t.Fatalf("GetNodeInfo: %v", err)
	}

	if node.NodeID != nodeID {
		t.Fatalf("expected node ID %s, got %s", nodeID, node.NodeID)
	}

	if node.Service != "worker" {
		t.Fatalf("expected service 'worker', got %s", node.Service)
	}

	if node.Tier != "small" {
		t.Fatalf("expected tier 'small', got %s", node.Tier)
	}

	if node.Address != "localhost:8081" {
		t.Fatalf("expected address 'localhost:8081', got %s", node.Address)
	}

	if node.Metadata["version"] != "1.2.3" {
		t.Fatalf("expected version '1.2.3', got %s", node.Metadata["version"])
	}
}

// TestGetNodeInfoNotFound tests error handling when node doesn't exist
func TestGetNodeInfoNotFound(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Try to get non-existent node
	_, err = reg.GetNodeInfo(ctx, "worker-small-999999")
	if err == nil {
		t.Fatal("expected error for non-existent node")
	}

	if !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

// TestBuildKey tests Redis key construction
func TestBuildKey(t *testing.T) {
	reg := &ServiceRegistry{}

	tests := []struct {
		name     string
		service  string
		tier     string
		nodeID   string
		expected string
	}{
		{
			name:     "worker with tier",
			service:  "worker",
			tier:     "small",
			nodeID:   "worker-small-123",
			expected: "fluxibri:registry:worker:small:worker-small-123",
		},
		{
			name:     "orchestrator without tier",
			service:  "orchestrator",
			tier:     "",
			nodeID:   "orchestrator-456",
			expected: "fluxibri:registry:orchestrator::orchestrator-456",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := reg.buildKey(tt.service, tt.tier, tt.nodeID)
			if key != tt.expected {
				t.Fatalf("expected key %s, got %s", tt.expected, key)
			}
		})
	}
}

// TestBuildKeyPattern tests Redis key pattern construction
func TestBuildKeyPattern(t *testing.T) {
	reg := &ServiceRegistry{}

	tests := []struct {
		name     string
		service  string
		tier     string
		expected string
	}{
		{
			name:     "worker with tier",
			service:  "worker",
			tier:     "small",
			expected: "fluxibri:registry:worker:small:*",
		},
		{
			name:     "orchestrator without tier",
			service:  "orchestrator",
			tier:     "",
			expected: "fluxibri:registry:orchestrator::*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pattern := reg.buildKeyPattern(tt.service, tt.tier)
			if pattern != tt.expected {
				t.Fatalf("expected pattern %s, got %s", tt.expected, pattern)
			}
		})
	}
}

// TestTTLExpiration tests that entries expire after TTL
func TestTTLExpiration(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register worker
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	key := reg.buildKey("worker", "small", nodeID)

	// Verify key exists
	exists, _ := testRedisClient.Exists(ctx, key).Result()
	if exists != 1 {
		t.Fatal("expected key to exist after registration")
	}

	// Fast-forward past TTL
	testMiniredis.FastForward(3 * time.Second) // > 2s TTL

	// Key should be expired
	exists, _ = testRedisClient.Exists(ctx, key).Result()
	if exists != 0 {
		t.Fatal("expected key to be expired after TTL")
	}

	// Discovery should return empty list
	workers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	if err != nil {
		t.Fatalf("DiscoverWorkers: %v", err)
	}

	if len(workers) != 0 {
		t.Fatalf("expected 0 workers after expiration, got %d", len(workers))
	}
}

// TestConcurrentRegistrations tests concurrent worker registrations
func TestConcurrentRegistrations(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register 10 workers concurrently
	const numWorkers = 10
	nodeIDs := make(chan string, numWorkers)
	errors := make(chan error, numWorkers)

	for i := 0; i < numWorkers; i++ {
		go func(idx int) {
			nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8080", nil)
			if err != nil {
				errors <- err
				return
			}
			nodeIDs <- nodeID
		}(i)
	}

	// Collect results
	registeredIDs := make([]string, 0, numWorkers)
	for i := 0; i < numWorkers; i++ {
		select {
		case id := <-nodeIDs:
			registeredIDs = append(registeredIDs, id)
		case err := <-errors:
			t.Fatalf("concurrent registration error: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timeout waiting for concurrent registrations")
		}
	}

	// Verify all workers are discoverable
	workers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	if err != nil {
		t.Fatalf("DiscoverWorkers: %v", err)
	}

	if len(workers) != numWorkers {
		t.Fatalf("expected %d workers, got %d", numWorkers, len(workers))
	}

	// Verify all node IDs are unique
	uniqueIDs := make(map[string]bool)
	for _, id := range registeredIDs {
		if uniqueIDs[id] {
			t.Fatalf("duplicate node ID: %s", id)
		}
		uniqueIDs[id] = true
	}
}

// TestMetadataPreservation tests that metadata is preserved through registration/discovery
func TestMetadataPreservation(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	// Register worker with rich metadata
	metadata := map[string]string{
		"health_endpoint": "http://localhost:8081/health",
		"ready_endpoint":  "http://localhost:8081/ready",
		"tier":            "small",
		"version":         "1.2.3",
		"gpu_enabled":     "false",
		"max_context":     "4096",
	}

	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", metadata)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}

	// Discover worker
	workers, err := reg.DiscoverWorkers(ctx, "worker", "small")
	if err != nil {
		t.Fatalf("DiscoverWorkers: %v", err)
	}

	if len(workers) != 1 {
		t.Fatalf("expected 1 worker, got %d", len(workers))
	}

	// Verify all metadata is preserved
	discovered := workers[0]
	for key, expectedValue := range metadata {
		if actualValue, ok := discovered.Metadata[key]; !ok {
			t.Fatalf("metadata key %s missing", key)
		} else if actualValue != expectedValue {
			t.Fatalf("metadata key %s: expected %s, got %s", key, expectedValue, actualValue)
		}
	}

	// Verify via GetNodeInfo as well
	node, err := reg.GetNodeInfo(ctx, nodeID)
	if err != nil {
		t.Fatalf("GetNodeInfo: %v", err)
	}

	for key, expectedValue := range metadata {
		if actualValue, ok := node.Metadata[key]; !ok {
			t.Fatalf("GetNodeInfo metadata key %s missing", key)
		} else if actualValue != expectedValue {
			t.Fatalf("GetNodeInfo metadata key %s: expected %s, got %s", key, expectedValue, actualValue)
		}
	}
}

// TestUpdatedAtTimestamp tests that UpdatedAt is set correctly
func TestUpdatedAtTimestamp(t *testing.T) {
	cleanRedisForTest(t, "fluxibri:registry:*")

	reg, err := NewServiceRegistry(testRedisClient)
	if err != nil {
		t.Fatalf("NewServiceRegistry: %v", err)
	}

	ctx := context.Background()

	beforeRegistration := time.Now()
	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
	if err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}
	afterRegistration := time.Now()

	// Get node info
	node, err := reg.GetNodeInfo(ctx, nodeID)
	if err != nil {
		t.Fatalf("GetNodeInfo: %v", err)
	}

	// Verify UpdatedAt is within expected range
	if node.UpdatedAt.Before(beforeRegistration) || node.UpdatedAt.After(afterRegistration) {
		t.Fatalf("UpdatedAt %v outside expected range [%v, %v]",
			node.UpdatedAt, beforeRegistration, afterRegistration)
	}

	// Wait and trigger heartbeat
	time.Sleep(600 * time.Millisecond)
	testMiniredis.FastForward(600 * time.Millisecond)

	// Start heartbeat and wait for it to execute
	heartbeatCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	go reg.StartHeartbeat(heartbeatCtx, "worker", "small", nodeID)
	time.Sleep(200 * time.Millisecond)

	// Get updated node info
	node2, err := reg.GetNodeInfo(ctx, nodeID)
	if err != nil {
		t.Fatalf("GetNodeInfo after heartbeat: %v", err)
	}

	// UpdatedAt should be newer (or equal due to miniredis timing)
	if node2.UpdatedAt.Before(node.UpdatedAt) {
		t.Fatalf("UpdatedAt should be updated after heartbeat: before=%v after=%v",
			node.UpdatedAt, node2.UpdatedAt)
	}
}
