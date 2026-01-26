// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package registry provides Redis-backed service discovery and registration.
//
// Design Philosophy:
//   - TTL-based registration: Services auto-expire if heartbeats stop
//   - Metrics integration: All operations tracked for observability
//   - Graceful degradation: Registry failures don't crash services
//   - Backward compatible: Optional - services work without registry
//
// Architecture:
//   - Redis keys: "fluxibri:registry:{service}:{tier}:{nodeID}"
//   - TTL-based expiry: ServiceRegistryTTL() (default: 30s)
//   - Heartbeat refresh: ServiceRegistryHeartbeatInterval() (default: TTL/3)
//   - Discovery timeout: ServiceRegistryDiscoverTimeout() (default: 2s)
//
// Usage:
//
//	// Register worker with automatic heartbeats
//	ctx := context.Background()
//	reg, err := registry.NewServiceRegistry(redisClient)
//	if err != nil {
//		log.Printf("Registry unavailable: %v", err)
//		// Continue without registry
//	}
//
//	// Register service
//	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", map[string]string{
//		"health_endpoint": "http://localhost:8081/health",
//		"version": "1.0.0",
//	})
//	if err != nil {
//		log.Printf("Registration failed: %v", err)
//	}
//
//	// Start heartbeat goroutine
//	reg.StartHeartbeat(ctx, "worker", "small", nodeID)
//
//	// Discover peers
//	workers, err := reg.DiscoverWorkers(ctx, "worker", "small")
//	for _, w := range workers {
//		log.Printf("Found worker: %s at %s", w.NodeID, w.Address)
//	}
//
//	// Cleanup on shutdown
//	defer reg.DeregisterWorker(ctx, "worker", "small", nodeID)
//
// Research Foundation:
//   - Kubernetes Service Discovery: DNS + API-based discovery patterns
//   - Consul Service Mesh: Health checks, TTL-based registration
//   - Redis Cluster: Gossip protocol for node discovery
//   - HAProxy Service Discovery: Backend health tracking patterns
//
// Observability:
//   - metrics.RecordNodeRegistration(): Track service joins
//   - metrics.RecordHeartbeat(): Monitor keepalive success
//   - metrics.RecordDiscoveryEvent(): Track discovery latency
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/redis/go-redis/v9"
)

// ServiceNode represents a registered service instance.
type ServiceNode struct {
	NodeID    string            `json:"node_id"`    // Unique instance identifier
	Service   string            `json:"service"`    // Service name (e.g., "worker", "orchestrator")
	Tier      string            `json:"tier"`       // Service tier (e.g., "small", "big", empty for non-tiered)
	Address   string            `json:"address"`    // Network address (e.g., "localhost:8081")
	Metadata  map[string]string `json:"metadata"`   // Additional metadata (health endpoint, version, etc.)
	UpdatedAt time.Time         `json:"updated_at"` // Last heartbeat timestamp
}

// discoveryCacheEntry represents a cached discovery result with TTL
type discoveryCacheEntry struct {
	nodes    []ServiceNode
	cachedAt time.Time
}

// ServiceRegistry manages service registration and discovery via Redis.
type ServiceRegistry struct {
	redis        *redis.Client
	ttl          time.Duration
	heartbeatInt time.Duration
	discoverTOut time.Duration
	enabled      bool

	// Discovery cache: reduces Redis load for frequent discoveries
	// TTL: 1s (faster than service TTL refresh cycles)
	discoveryCache map[string]discoveryCacheEntry // key: "service:tier"
	cacheMutex     sync.RWMutex
}

// NewServiceRegistry creates a new service registry instance.
//
// Parameters:
//   - redisClient: Redis client for backend storage
//
// Returns:
//   - *ServiceRegistry: Configured registry instance
//   - error: Error if configuration is invalid
//
// Configuration (via Viper):
//   - SERVICE_REGISTRY_ENABLED: Enable/disable registry (default: true)
//   - SERVICE_REGISTRY_TTL: TTL for registry entries (default: 30s)
//   - SERVICE_REGISTRY_HEARTBEAT_INTERVAL: Heartbeat frequency (default: TTL/3)
//   - SERVICE_REGISTRY_DISCOVER_TIMEOUT: Discovery timeout (default: 2s)
func NewServiceRegistry(redisClient *redis.Client) (*ServiceRegistry, error) {
	if redisClient == nil {
		return nil, fmt.Errorf("redis client is required")
	}

	enabled := config.ServiceRegistryEnabled()
	if !enabled {
		logging.Logger.Info("Service registry disabled by configuration")
		return &ServiceRegistry{
			redis:   redisClient,
			enabled: false,
		}, nil
	}

	ttl := config.ServiceRegistryTTL()
	heartbeatInt := config.ServiceRegistryHeartbeatInterval()
	discoverTOut := config.ServiceRegistryDiscoverTimeout()

	logging.Logger.Sugar().Infow("Service registry initialized",
		"ttl", ttl,
		"heartbeat_interval", heartbeatInt,
		"discover_timeout", discoverTOut,
	)

	return &ServiceRegistry{
		redis:          redisClient,
		ttl:            ttl,
		heartbeatInt:   heartbeatInt,
		discoverTOut:   discoverTOut,
		enabled:        true,
		discoveryCache: make(map[string]discoveryCacheEntry),
	}, nil
}

// RegisterWorker registers a worker service instance.
//
// Parameters:
//   - ctx: Context for cancellation
//   - service: Service name (e.g., "worker")
//   - tier: Worker tier (e.g., "small", "big")
//   - address: Network address (e.g., "localhost:8081")
//   - metadata: Additional metadata (health endpoint, version, etc.)
//
// Returns:
//   - string: Generated node ID
//   - error: Registration error
//
// Redis Key Format: "fluxibri:registry:{service}:{tier}:{nodeID}"
// TTL: ServiceRegistryTTL() (default: 30s)
//
// Example:
//
//	nodeID, err := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", map[string]string{
//	    "health_endpoint": "http://localhost:8081/health",
//	    "version": "1.0.0",
//	})
func (sr *ServiceRegistry) RegisterWorker(ctx context.Context, service, tier, address string, metadata map[string]string) (string, error) {
	if !sr.enabled {
		return "", fmt.Errorf("service registry is disabled")
	}

	// Generate unique node ID (timestamp + random suffix for uniqueness)
	nodeID := fmt.Sprintf("%s-%s-%d", service, tier, time.Now().UnixNano())

	node := ServiceNode{
		NodeID:    nodeID,
		Service:   service,
		Tier:      tier,
		Address:   address,
		Metadata:  metadata,
		UpdatedAt: time.Now(),
	}

	data, err := json.Marshal(node)
	if err != nil {
		return "", fmt.Errorf("failed to marshal node data: %w", err)
	}

	key := sr.buildKey(service, tier, nodeID)
	err = sr.redis.Set(ctx, key, data, sr.ttl).Err()
	if err != nil {
		metrics.RecordDiscoveryError(service, "registration_failed")
		return "", fmt.Errorf("failed to register service=%s tier=%s at key=%s: %w", service, tier, key, err)
	}

	// Record metrics
	metrics.RecordNodeRegistration(service, tier)

	logging.Logger.Sugar().Infow("Service registered",
		"service", service,
		"tier", tier,
		"node_id", nodeID,
		"address", address,
		"ttl", sr.ttl,
	)

	return nodeID, nil
}

// StartHeartbeat starts a background goroutine that refreshes the service registration.
//
// Parameters:
//   - ctx: Context for cancellation (canceling stops heartbeats)
//   - service: Service name
//   - tier: Service tier
//   - nodeID: Node ID from RegisterWorker()
//
// Behavior:
//   - Runs in background until ctx is canceled
//   - Refreshes TTL at heartbeatInterval (default: TTL/3) with random jitter
//   - Jitter prevents thundering herd when multiple workers start simultaneously
//   - Records heartbeat metrics (success/failure)
//   - Logs errors but doesn't crash on failure
//
// Example:
//
//	nodeID, _ := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
//	go reg.StartHeartbeat(ctx, "worker", "small", nodeID)
func (sr *ServiceRegistry) StartHeartbeat(ctx context.Context, service, tier, nodeID string) {
	if !sr.enabled {
		return
	}

	// Add jitter (±10%) to prevent thundering herd
	// Equal Jitter pattern: 50% deterministic (node ID hash) + 50% random
	// Reference: AWS Architecture Blog, Consul anti-entropy periodic sync
	interval := CalculateHeartbeatJitter(sr.heartbeatInt, nodeID)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logging.Logger.Sugar().Infow("Starting heartbeat goroutine",
		"service", service,
		"tier", tier,
		"node_id", nodeID,
		"base_interval", sr.heartbeatInt,
		"jittered_interval", interval,
		"jitter_offset", interval-sr.heartbeatInt,
	)

	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Infow("Heartbeat stopped",
				"service", service,
				"node_id", nodeID,
				"reason", ctx.Err(),
			)
			return
		case <-ticker.C:
			start := time.Now()
			err := sr.refreshTTL(ctx, service, tier, nodeID)
			duration := time.Since(start)

			if err != nil {
				logging.Logger.Sugar().Errorw("Heartbeat failed",
					"service", service,
					"node_id", nodeID,
					"error", err,
				)
				metrics.RecordHeartbeat(service, false, duration)
				metrics.RecordHeartbeatMiss(service)
			} else {
				metrics.RecordHeartbeat(service, true, duration)
			}
		}
	}
}

// refreshTTL refreshes the TTL of a registered service node.
func (sr *ServiceRegistry) refreshTTL(ctx context.Context, service, tier, nodeID string) error {
	key := sr.buildKey(service, tier, nodeID)

	// Check if key exists
	exists, err := sr.redis.Exists(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("failed to check key existence: %w", err)
	}

	if exists == 0 {
		return fmt.Errorf("node %s not found in registry (expired or never registered)", nodeID)
	}

	// Refresh TTL
	err = sr.redis.Expire(ctx, key, sr.ttl).Err()
	if err != nil {
		return fmt.Errorf("failed to refresh TTL: %w", err)
	}

	// Update timestamp in node data
	data, err := sr.redis.Get(ctx, key).Result()
	if err != nil {
		// Non-critical error, TTL was still refreshed
		logging.Logger.Sugar().Warnw("Failed to update timestamp",
			"key", key,
			"error", err,
		)
		return nil
	}

	var node ServiceNode
	if err := json.Unmarshal([]byte(data), &node); err != nil {
		// Non-critical error
		return nil
	}

	node.UpdatedAt = time.Now()
	updatedData, err := json.Marshal(node)
	if err != nil {
		return nil
	}

	sr.redis.Set(ctx, key, updatedData, sr.ttl)
	return nil
}

// DeregisterWorker removes a service registration.
//
// Parameters:
//   - ctx: Context for cancellation
//   - service: Service name
//   - tier: Service tier
//   - nodeID: Node ID from RegisterWorker()
//
// Returns:
//   - error: Deregistration error
//
// Should be called on graceful shutdown (defer after RegisterWorker).
//
// Example:
//
//	nodeID, _ := reg.RegisterWorker(ctx, "worker", "small", "localhost:8081", nil)
//	defer reg.DeregisterWorker(ctx, "worker", "small", nodeID)
func (sr *ServiceRegistry) DeregisterWorker(ctx context.Context, service, tier, nodeID string) error {
	if !sr.enabled {
		return nil
	}

	key := sr.buildKey(service, tier, nodeID)
	err := sr.redis.Del(ctx, key).Err()
	if err != nil {
		return fmt.Errorf("failed to deregister service=%s tier=%s nodeID=%s: %w", service, tier, nodeID, err)
	}

	// Record metrics
	metrics.RecordNodeDeregistration(service, tier)

	logging.Logger.Sugar().Infow("Service deregistered",
		"service", service,
		"tier", tier,
		"node_id", nodeID,
	)

	return nil
}

// DiscoverWorkers discovers all registered workers of a specific tier.
//
// Parameters:
//   - ctx: Context with timeout (use context.WithTimeout)
//   - service: Service name (e.g., "worker")
//   - tier: Worker tier (e.g., "small", "big")
//
// Returns:
//   - []ServiceNode: List of discovered workers
//   - error: Discovery error
//
// Example:
//
//	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
//	defer cancel()
//	workers, err := reg.DiscoverWorkers(ctx, "worker", "small")
//	for _, w := range workers {
//	    fmt.Printf("Worker: %s at %s\n", w.NodeID, w.Address)
//	}
func (sr *ServiceRegistry) DiscoverWorkers(ctx context.Context, service, tier string) ([]ServiceNode, error) {
	if !sr.enabled {
		return nil, fmt.Errorf("service registry is disabled")
	}

	start := time.Now()
	defer func() {
		duration := time.Since(start)
		metrics.RecordDiscoveryEvent(service, true, duration)
	}()

	cacheKey := fmt.Sprintf("%s:%s", service, tier)

	// Check cache first (TTL: 1s)
	sr.cacheMutex.RLock()
	if entry, exists := sr.discoveryCache[cacheKey]; exists && time.Since(entry.cachedAt) < time.Second {
		nodes := make([]ServiceNode, len(entry.nodes))
		copy(nodes, entry.nodes)
		sr.cacheMutex.RUnlock()

		logging.Logger.Sugar().Debugw("Service discovery cache hit",
			"service", service,
			"tier", tier,
			"nodes_found", len(nodes),
			"cache_age", time.Since(entry.cachedAt),
		)
		return nodes, nil
	}
	sr.cacheMutex.RUnlock()

	// Apply discovery timeout if not already set
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, sr.discoverTOut)
		defer cancel()
	}

	// Scan for all keys matching pattern
	pattern := sr.buildKeyPattern(service, tier)
	keys, err := sr.redis.Keys(ctx, pattern).Result()
	if err != nil {
		metrics.RecordDiscoveryError(service, "scan_failed")
		return nil, fmt.Errorf("failed to scan registry keys for service=%s tier=%s pattern=%s: %w", service, tier, pattern, err)
	}

	// Fetch all node data
	nodes := make([]ServiceNode, 0, len(keys))
	for _, key := range keys {
		data, err := sr.redis.Get(ctx, key).Result()
		if err != nil {
			// Skip expired/deleted keys
			continue
		}

		var node ServiceNode
		if err := json.Unmarshal([]byte(data), &node); err != nil {
			logging.Logger.Sugar().Warnw("Failed to unmarshal node data",
				"key", key,
				"error", err,
			)
			continue
		}

		nodes = append(nodes, node)
	}

	// Cache the result (1s TTL)
	sr.cacheMutex.Lock()
	entry := discoveryCacheEntry{
		nodes:    make([]ServiceNode, len(nodes)),
		cachedAt: time.Now(),
	}
	copy(entry.nodes, nodes)
	sr.discoveryCache[cacheKey] = entry
	sr.cacheMutex.Unlock()

	logging.Logger.Sugar().Infow("Service discovery completed",
		"service", service,
		"tier", tier,
		"nodes_found", len(nodes),
		"duration", time.Since(start),
	)

	return nodes, nil
}

// DiscoverAll discovers all registered services (across all types and tiers).
//
// Parameters:
//   - ctx: Context with timeout
//
// Returns:
//   - []ServiceNode: All discovered services
//   - error: Discovery error
//
// Useful for health dashboards and cluster overview.
func (sr *ServiceRegistry) DiscoverAll(ctx context.Context) ([]ServiceNode, error) {
	if !sr.enabled {
		return nil, fmt.Errorf("service registry is disabled")
	}

	start := time.Now()

	// Apply discovery timeout if not already set
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, sr.discoverTOut)
		defer cancel()
	}

	// Scan for all registry keys
	pattern := "fluxibri:registry:*"
	keys, err := sr.redis.Keys(ctx, pattern).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to scan registry keys: %w", err)
	}

	// Fetch all node data
	nodes := make([]ServiceNode, 0, len(keys))
	for _, key := range keys {
		data, err := sr.redis.Get(ctx, key).Result()
		if err != nil {
			continue
		}

		var node ServiceNode
		if err := json.Unmarshal([]byte(data), &node); err != nil {
			continue
		}

		nodes = append(nodes, node)
	}

	logging.Logger.Sugar().Infow("Full service discovery completed",
		"total_nodes", len(nodes),
		"duration", time.Since(start),
	)

	return nodes, nil
}

// buildKey constructs the Redis key for a service node.
// Format: "fluxibri:registry:{service}:{tier}:{nodeID}"
func (sr *ServiceRegistry) buildKey(service, tier, nodeID string) string {
	if tier == "" {
		return fmt.Sprintf("fluxibri:registry:%s::%s", service, nodeID)
	}
	return fmt.Sprintf("fluxibri:registry:%s:%s:%s", service, tier, nodeID)
}

// buildKeyPattern constructs a Redis key pattern for discovery.
// Format: "fluxibri:registry:{service}:{tier}:*"
func (sr *ServiceRegistry) buildKeyPattern(service, tier string) string {
	if tier == "" {
		return fmt.Sprintf("fluxibri:registry:%s::*", service)
	}
	return fmt.Sprintf("fluxibri:registry:%s:%s:*", service, tier)
}

// GetNodeInfo retrieves detailed information about a specific node.
//
// Parameters:
//   - ctx: Context for cancellation
//   - nodeID: Node ID from RegisterWorker()
//
// Returns:
//   - *ServiceNode: Node information
//   - error: Retrieval error
//
// Useful for health checks and debugging.
func (sr *ServiceRegistry) GetNodeInfo(ctx context.Context, nodeID string) (*ServiceNode, error) {
	if !sr.enabled {
		return nil, fmt.Errorf("service registry is disabled")
	}

	// Extract service/tier from nodeID (format: {service}-{tier}-{timestamp})
	parts := strings.Split(nodeID, "-")
	if len(parts) < 2 {
		return nil, fmt.Errorf("invalid node ID format: %s", nodeID)
	}

	service := parts[0]
	tier := ""
	if len(parts) >= 2 {
		tier = parts[1]
	}

	key := sr.buildKey(service, tier, nodeID)
	data, err := sr.redis.Get(ctx, key).Result()
	if err == redis.Nil {
		return nil, fmt.Errorf("node %s not found in registry", nodeID)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve node info: %w", err)
	}

	var node ServiceNode
	if err := json.Unmarshal([]byte(data), &node); err != nil {
		return nil, fmt.Errorf("failed to unmarshal node data: %w", err)
	}

	return &node, nil
}
