// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package discovery

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Registry defines the interface for service instance storage and retrieval.
// Implementations must be thread-safe.
type Registry interface {
	// Register inserts or updates a service instance with TTL.
	Register(ctx context.Context, inst Instance) error

	// Heartbeat refreshes the TTL for an existing registration.
	Heartbeat(ctx context.Context, service, id string) error

	// Deregister removes a service instance entry.
	Deregister(ctx context.Context, service, id string) error

	// Instances returns all active registrations for a service.
	// The returned slice is sorted by LastSeen descending (freshest first).
	Instances(ctx context.Context, service string) ([]Instance, error)

	// ResolveAddr returns the freshest instance address for the given service.
	// Returns redis.Nil if no instances available.
	ResolveAddr(ctx context.Context, service string) (string, error)
}

// LoadBalanceStrategy defines the algorithm for selecting backend instances.
type LoadBalanceStrategy int

const (
	// RoundRobin distributes requests evenly across all healthy instances.
	// Best for stateless services with uniform request costs.
	RoundRobin LoadBalanceStrategy = iota

	// Random selects a random healthy instance for each request.
	// Simple and effective for load distribution without state tracking.
	Random

	// LeastConnections routes to the instance with fewest active connections.
	// Requires external connection tracking (e.g., via metrics).
	// Note: Current implementation falls back to Random (TODO: implement connection tracking)
	LeastConnections

	// PreferFreshest always returns the most recently seen instance.
	// Useful for cache warmth or avoiding stale backends.
	PreferFreshest

	// PreferZone filters instances by zone preference before selecting.
	// Uses node metadata "zone" to prefer instances in the same zone as caller.
	PreferZone
)

// Client provides dynamic service discovery with configurable load balancing.
// It queries the RedisRegistry for available instances and selects one
// based on the configured strategy.
//
// Research Foundation:
// - Kubernetes Service Discovery: https://kubernetes.io/docs/concepts/services-networking/service/
// - gRPC Name Resolution: https://github.com/grpc/grpc-go/blob/master/examples/features/name_resolving/README.md
// - Consistent Hashing: https://en.wikipedia.org/wiki/Consistent_hashing (future work)
//
// Example Usage:
//
//	registry := discovery.NewRedisRegistry(rdb, 30*time.Second)
//	client := discovery.NewClient(registry, "orchestrator", discovery.RoundRobin)
//	addr, err := client.GetAddress(ctx)
//	if err != nil {
//	    return fmt.Errorf("resolve orchestrator: %w", err)
//	}
//	conn, err := grpc.Dial(addr, ...)
type Client struct {
	registry      Registry
	service       string
	strategy      LoadBalanceStrategy
	preferredZone string // Preferred zone for PreferZone strategy

	mu       sync.Mutex
	rrIndex  int // Round-robin counter
	lastSeen time.Time
}

// NewClient creates a discovery client for the given service.
// The strategy parameter controls load balancing behavior.
func NewClient(registry Registry, service string, strategy LoadBalanceStrategy) *Client {
	return &Client{
		registry:      registry,
		service:       service,
		strategy:      strategy,
		preferredZone: "", // Can be set via SetPreferredZone
		rrIndex:       0,
	}
}

// SetPreferredZone sets the preferred zone for PreferZone strategy.
// This allows zone-aware routing when multiple zones are available.
func (c *Client) SetPreferredZone(zone string) {
	c.preferredZone = zone
}

// GetAddress returns the address of a selected service instance.
// Returns redis.Nil if no healthy instances are available.
//
// Thread-safe: Multiple goroutines can call GetAddress concurrently.
func (c *Client) GetAddress(ctx context.Context) (string, error) {
	instances, err := c.registry.Instances(ctx, c.service)
	if err != nil {
		return "", fmt.Errorf("query registry: %w", err)
	}
	if len(instances) == 0 {
		return "", redis.Nil
	}

	// Filter expired instances (instances with TTL expired in Redis)
	healthy := c.filterHealthy(instances)
	if len(healthy) == 0 {
		return "", fmt.Errorf("no healthy instances for service %q", c.service)
	}

	// Select instance based on strategy
	instance := c.selectInstance(healthy)
	return instance.Addr, nil
}

// GetAllAddresses returns all healthy instance addresses for the service.
// Useful for client-side load balancing (e.g., gRPC resolver).
func (c *Client) GetAllAddresses(ctx context.Context) ([]string, error) {
	instances, err := c.registry.Instances(ctx, c.service)
	if err != nil {
		return nil, fmt.Errorf("query registry: %w", err)
	}
	if len(instances) == 0 {
		return nil, redis.Nil
	}

	healthy := c.filterHealthy(instances)
	addrs := make([]string, len(healthy))
	for i, inst := range healthy {
		addrs[i] = inst.Addr
	}
	return addrs, nil
}

// Watch monitors service instance changes and calls the callback on updates.
// Returns a channel that can be closed to stop watching.
//
// Example:
//
//	stop := client.Watch(ctx, func(addrs []string) {
//	    log.Printf("instances updated: %v", addrs)
//	})
//	defer close(stop)
//
// Note: This is a simple polling implementation. For production, consider
// Redis Pub/Sub or Keyspace Notifications for lower latency.
func (c *Client) Watch(ctx context.Context, interval time.Duration, callback func([]string)) chan struct{} {
	stop := make(chan struct{})
	ticker := time.NewTicker(interval)

	var lastAddrs []string

	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				addrs, err := c.GetAllAddresses(ctx)
				if err != nil {
					continue
				}
				if !equalSlices(lastAddrs, addrs) {
					lastAddrs = addrs
					callback(addrs)
				}
			}
		}
	}()

	return stop
}

// filterHealthy removes instances with stale LastSeen timestamps.
// An instance is considered healthy if LastSeen is within the registry TTL.
func (c *Client) filterHealthy(instances []Instance) []Instance {
	now := time.Now()
	healthy := make([]Instance, 0, len(instances))
	for _, inst := range instances {
		// If LastSeen is zero, assume healthy (just registered)
		if inst.LastSeen.IsZero() || now.Sub(inst.LastSeen) < 60*time.Second {
			healthy = append(healthy, inst)
		}
	}
	return healthy
}

// selectInstance chooses one instance based on the configured strategy.
func (c *Client) selectInstance(instances []Instance) Instance {
	if len(instances) == 0 {
		panic("selectInstance called with empty instances slice")
	}

	switch c.strategy {
	case RoundRobin:
		return c.selectRoundRobin(instances)
	case Random:
		return c.selectRandom(instances)
	case LeastConnections:
		// TODO: Implement connection tracking via Prometheus metrics
		// For now, fall back to Random
		return c.selectRandom(instances)
	case PreferFreshest:
		return instances[0] // Instances are sorted by LastSeen descending
	case PreferZone:
		return c.selectZone(instances)
	default:
		return instances[0]
	}
}

// selectRoundRobin distributes requests evenly across instances.
func (c *Client) selectRoundRobin(instances []Instance) Instance {
	c.mu.Lock()
	defer c.mu.Unlock()

	idx := c.rrIndex % len(instances)
	c.rrIndex++
	return instances[idx]
}

// selectRandom picks a random instance.
func (c *Client) selectRandom(instances []Instance) Instance {
	idx := rand.Intn(len(instances))
	return instances[idx]
}

// selectZone prefers instances in the same zone as the caller.
// If no preferred zone set, or no instances in preferred zone, falls back to PreferFreshest.
func (c *Client) selectZone(instances []Instance) Instance {
	// If no preferred zone set, use PreferFreshest strategy
	if c.preferredZone == "" {
		return instances[0] // PreferFreshest behavior
	}

	// First, try to find instances with matching zones in metadata
	var zoneMatches []Instance
	for _, inst := range instances {
		// Look for zone metadata - check various possible metadata keys
		if zone, exists := inst.Metadata["zone"]; exists && zone == c.preferredZone {
			zoneMatches = append(zoneMatches, inst)
		}
	}

	// If we found zone matches, prefer the freshest among them
	if len(zoneMatches) > 0 {
		return zoneMatches[0] // Already sorted by LastSeen descending
	}

	// No zone matches found - fall back to PreferFreshest among all instances
	return instances[0]
}

// equalSlices compares two string slices for equality (order-independent).
func equalSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int)
	for _, s := range a {
		counts[s]++
	}
	for _, s := range b {
		counts[s]--
		if counts[s] < 0 {
			return false
		}
	}
	for _, c := range counts {
		if c != 0 {
			return false
		}
	}
	return true
}

// HealthCheck verifies that at least one healthy instance exists.
// Returns an error if the service is unavailable.
func (c *Client) HealthCheck(ctx context.Context) error {
	_, err := c.GetAddress(ctx)
	if errors.Is(err, redis.Nil) {
		return fmt.Errorf("service %q has no available instances", c.service)
	}
	return err
}
