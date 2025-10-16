// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package discovery

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientRoundRobin(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	// Register 3 orchestrator instances
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "orchestrator",
		ID:      "orch-1",
		Addr:    "localhost:9001",
	}))
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "orchestrator",
		ID:      "orch-2",
		Addr:    "localhost:9002",
	}))
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "orchestrator",
		ID:      "orch-3",
		Addr:    "localhost:9003",
	}))

	client := NewClient(reg, "orchestrator", RoundRobin)

	// Verify round-robin distribution
	addr1, err := client.GetAddress(ctx)
	require.NoError(t, err)
	addr2, err := client.GetAddress(ctx)
	require.NoError(t, err)
	addr3, err := client.GetAddress(ctx)
	require.NoError(t, err)
	addr4, err := client.GetAddress(ctx) // Should wrap around to first
	require.NoError(t, err)

	// All addresses should be different
	assert.NotEqual(t, addr1, addr2)
	assert.NotEqual(t, addr2, addr3)

	// Fourth request should cycle back
	assert.Equal(t, addr1, addr4, "round-robin should cycle back to first instance")
}

func TestClientRandom(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	// Register 2 instances
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "api_server",
		ID:      "api-1",
		Addr:    "localhost:8101",
	}))
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "api_server",
		ID:      "api-2",
		Addr:    "localhost:8102",
	}))

	client := NewClient(reg, "api_server", Random)

	// Get 10 addresses, should see both instances
	seen := make(map[string]bool)
	for i := 0; i < 10; i++ {
		addr, err := client.GetAddress(ctx)
		require.NoError(t, err)
		seen[addr] = true
	}

	// With 10 random selections, very likely to see both instances
	assert.Len(t, seen, 2, "random strategy should hit both instances")
}

func TestClientPreferFreshest(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	// Register old instance
	require.NoError(t, reg.Register(ctx, Instance{
		Service:  "retriever",
		ID:       "retriever-old",
		Addr:     "localhost:9001",
		LastSeen: time.Now().Add(-1 * time.Minute),
	}))

	time.Sleep(10 * time.Millisecond) // Ensure timestamp difference

	// Register new instance
	require.NoError(t, reg.Register(ctx, Instance{
		Service:  "retriever",
		ID:       "retriever-new",
		Addr:     "localhost:9002",
		LastSeen: time.Now(),
	}))

	client := NewClient(reg, "retriever", PreferFreshest)

	// Should always return newest instance
	for i := 0; i < 5; i++ {
		addr, err := client.GetAddress(ctx)
		require.NoError(t, err)
		assert.Equal(t, "localhost:9002", addr, "should prefer freshest instance")
	}
}

func TestClientNoInstances(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	client := NewClient(reg, "missing_service", RoundRobin)

	addr, err := client.GetAddress(ctx)
	assert.Empty(t, addr)
	assert.Error(t, err)
	assert.ErrorIs(t, err, redis.Nil)
}

func TestClientGetAllAddresses(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	// Register 3 workers
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "worker_micro",
		ID:      "worker-1",
		Addr:    "worker-1:50051",
	}))
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "worker_micro",
		ID:      "worker-2",
		Addr:    "worker-2:50051",
	}))
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "worker_micro",
		ID:      "worker-3",
		Addr:    "worker-3:50051",
	}))

	client := NewClient(reg, "worker_micro", RoundRobin)

	addrs, err := client.GetAllAddresses(ctx)
	require.NoError(t, err)
	assert.Len(t, addrs, 3)
	assert.Contains(t, addrs, "worker-1:50051")
	assert.Contains(t, addrs, "worker-2:50051")
	assert.Contains(t, addrs, "worker-3:50051")
}

func TestClientHealthCheck(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	client := NewClient(reg, "orchestrator", RoundRobin)

	// No instances yet - should fail
	err := client.HealthCheck(ctx)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no available instances")

	// Register instance
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "orchestrator",
		ID:      "orch-1",
		Addr:    "localhost:9000",
	}))

	// Now health check should pass
	err = client.HealthCheck(ctx)
	assert.NoError(t, err)
}

func TestClientWatch(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	client := NewClient(reg, "orchestrator", RoundRobin)

	updates := make(chan []string, 5)
	stop := client.Watch(ctx, 50*time.Millisecond, func(addrs []string) {
		updates <- addrs
	})
	defer close(stop)

	// Register first instance
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "orchestrator",
		ID:      "orch-1",
		Addr:    "localhost:9001",
	}))

	// Wait for update
	select {
	case addrs := <-updates:
		assert.Len(t, addrs, 1)
		assert.Contains(t, addrs, "localhost:9001")
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timeout waiting for first update")
	}

	// Register second instance
	require.NoError(t, reg.Register(ctx, Instance{
		Service: "orchestrator",
		ID:      "orch-2",
		Addr:    "localhost:9002",
	}))

	// Wait for update
	select {
	case addrs := <-updates:
		assert.Len(t, addrs, 2)
		assert.Contains(t, addrs, "localhost:9001")
		assert.Contains(t, addrs, "localhost:9002")
	case <-time.After(200 * time.Millisecond):
		t.Fatal("timeout waiting for second update")
	}
}

func TestClientFilterHealthy(t *testing.T) {
	client := NewClient(nil, "test", RoundRobin)

	now := time.Now()
	instances := []Instance{
		{ID: "fresh", Addr: "localhost:9001", LastSeen: now},
		{ID: "stale", Addr: "localhost:9002", LastSeen: now.Add(-2 * time.Minute)},
		{ID: "zero", Addr: "localhost:9003", LastSeen: time.Time{}}, // Zero is healthy
	}

	healthy := client.filterHealthy(instances)

	assert.Len(t, healthy, 2, "should filter out stale instance")
	assert.Equal(t, "fresh", healthy[0].ID)
	assert.Equal(t, "zero", healthy[1].ID)
}

// Benchmark load balancing strategies
func BenchmarkClientRoundRobin(b *testing.B) {
	mr := miniredis.RunT(b)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	// Register 5 instances
	for i := 1; i <= 5; i++ {
		_ = reg.Register(ctx, Instance{
			Service: "orchestrator",
			ID:      string(rune(i)),
			Addr:    "localhost:900" + string(rune('0'+i)),
		})
	}

	client := NewClient(reg, "orchestrator", RoundRobin)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.GetAddress(ctx)
	}
}

func BenchmarkClientRandom(b *testing.B) {
	mr := miniredis.RunT(b)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	reg := NewRedisRegistry(rdb, 30*time.Second)
	ctx := context.Background()

	// Register 5 instances
	for i := 1; i <= 5; i++ {
		_ = reg.Register(ctx, Instance{
			Service: "orchestrator",
			ID:      string(rune(i)),
			Addr:    "localhost:900" + string(rune('0'+i)),
		})
	}

	client := NewClient(reg, "orchestrator", Random)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = client.GetAddress(ctx)
	}
}
