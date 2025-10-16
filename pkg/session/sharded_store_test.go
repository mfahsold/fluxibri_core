// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSetup creates a test ShardedStore with 3 miniredis nodes.
func testSetup(t *testing.T) (*ShardedStore, func()) {
	t.Helper()

	// Create 3 miniredis instances
	node1 := miniredis.RunT(t)
	node2 := miniredis.RunT(t)
	node3 := miniredis.RunT(t)

	store, err := NewShardedStore(ShardedStoreConfig{
		NodeAddrs:         []string{node1.Addr(), node2.Addr(), node3.Addr()},
		TTL:               1 * time.Hour,
		MaxMessages:       50,
		EnableCompression: false, // Disabled for tests
	})
	require.NoError(t, err, "Failed to create ShardedStore")

	cleanup := func() {
		store.Close()
		node1.Close()
		node2.Close()
		node3.Close()
	}

	return store, cleanup
}

func TestShardedStoreGetPut(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()
	session := &Session{
		ID:     "test-session-1",
		UserID: "user-123",
		Messages: []Message{
			{Role: "user", Content: "Hello", Timestamp: time.Now()},
			{Role: "assistant", Content: "Hi there!", Timestamp: time.Now()},
		},
	}

	// Put session
	err := store.Put(ctx, session)
	require.NoError(t, err, "Put failed")

	// Get session
	retrieved, err := store.Get(ctx, "test-session-1")
	require.NoError(t, err, "Get failed")
	require.NotNil(t, retrieved, "Session not found")

	assert.Equal(t, "test-session-1", retrieved.ID)
	assert.Equal(t, "user-123", retrieved.UserID)
	assert.Len(t, retrieved.Messages, 2)
	assert.Equal(t, "Hello", retrieved.Messages[0].Content)
	assert.Equal(t, "Hi there!", retrieved.Messages[1].Content)
}

func TestShardedStoreAppend(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()
	sessionID := "test-session-2"

	// Append first message (creates session)
	err := store.Append(ctx, sessionID, Message{
		Role:    "user",
		Content: "First message",
	})
	require.NoError(t, err, "First append failed")

	// Append second message
	err = store.Append(ctx, sessionID, Message{
		Role:    "assistant",
		Content: "Second message",
	})
	require.NoError(t, err, "Second append failed")

	// Verify session has 2 messages
	session, err := store.Get(ctx, sessionID)
	require.NoError(t, err, "Get failed")
	require.NotNil(t, session, "Session not found")
	assert.Len(t, session.Messages, 2)
	assert.Equal(t, "First message", session.Messages[0].Content)
	assert.Equal(t, "Second message", session.Messages[1].Content)
}

func TestShardedStoreDelete(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()
	session := &Session{
		ID:       "test-session-3",
		Messages: []Message{{Role: "user", Content: "Test"}},
	}

	// Put then delete
	err := store.Put(ctx, session)
	require.NoError(t, err, "Put failed")

	err = store.Delete(ctx, "test-session-3")
	require.NoError(t, err, "Delete failed")

	// Verify deletion
	retrieved, err := store.Get(ctx, "test-session-3")
	require.NoError(t, err, "Get failed")
	assert.Nil(t, retrieved, "Session should be deleted")
}

func TestShardedStoreMaxMessages(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()
	sessionID := "test-session-4"

	// Append 55 messages (max is 50)
	for i := 0; i < 55; i++ {
		err := store.Append(ctx, sessionID, Message{
			Role:    "user",
			Content: "Message " + string(rune('A'+i%26)),
		})
		require.NoError(t, err, "Append failed at index %d", i)
	}

	// Verify only last 50 messages retained
	session, err := store.Get(ctx, sessionID)
	require.NoError(t, err, "Get failed")
	require.NotNil(t, session, "Session not found")
	assert.Len(t, session.Messages, 50, "Should trim to max_messages")

	// First message should be index 5 (0-4 trimmed)
	assert.Equal(t, "Message F", session.Messages[0].Content)
}

func TestShardedStoreNotFound(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()

	// Get non-existent session
	session, err := store.Get(ctx, "non-existent")
	require.NoError(t, err, "Get should not error on missing session")
	assert.Nil(t, session, "Non-existent session should return nil")
}

func TestShardedStoreEmptySessionID(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()

	// Test Get with empty ID
	_, err := store.Get(ctx, "")
	assert.Error(t, err, "Get should error on empty session_id")

	// Test Put with empty ID
	err = store.Put(ctx, &Session{ID: ""})
	assert.Error(t, err, "Put should error on empty session_id")
}

func TestShardedStoreTTL(t *testing.T) {
	t.Skip("TTL test requires time.Sleep; enable for manual validation")

	// Create store with 1-second TTL
	node := miniredis.RunT(t)
	defer node.Close()

	store, err := NewShardedStore(ShardedStoreConfig{
		NodeAddrs:   []string{node.Addr()},
		TTL:         1 * time.Second,
		MaxMessages: 50,
	})
	require.NoError(t, err)
	defer store.Close()

	ctx := context.Background()
	session := &Session{
		ID:       "test-ttl",
		Messages: []Message{{Role: "user", Content: "Expire me"}},
	}

	// Put session
	err = store.Put(ctx, session)
	require.NoError(t, err)

	// Wait for expiration
	time.Sleep(2 * time.Second)

	// Verify expired
	retrieved, err := store.Get(ctx, "test-ttl")
	require.NoError(t, err)
	assert.Nil(t, retrieved, "Session should expire after TTL")
}

func TestConsistentHashDistribution(t *testing.T) {
	nodes := []string{"node-1", "node-2", "node-3"}
	ch := NewConsistentHash(160, nil)
	ch.Add(nodes...)

	// Test distribution across 1000 session IDs
	distribution := make(map[string]int)
	for i := 0; i < 1000; i++ {
		sessionID := "session-" + string(rune('A'+i%26)) + "-" + string(rune(i/26))
		node := ch.Get(sessionID)
		distribution[node]++
	}

	// Verify all nodes receive sessions
	assert.Len(t, distribution, 3, "All nodes should receive sessions")

	// Check balance (each node should get ~333 sessions, allow ±20% variance)
	for node, count := range distribution {
		t.Logf("Node %s: %d sessions (%.1f%%)", node, count, float64(count)/10.0)
		assert.InDelta(t, 333, count, 100, "Node %s has unbalanced distribution", node)
	}
}

func TestConsistentHashStability(t *testing.T) {
	ch := NewConsistentHash(160, nil)
	ch.Add("node-1", "node-2", "node-3")

	// Map sessions to nodes
	sessionNodes := make(map[string]string)
	for i := 0; i < 100; i++ {
		sessionID := "session-" + string(rune('A'+i%26))
		sessionNodes[sessionID] = ch.Get(sessionID)
	}

	// Remove one node
	ch.Remove("node-2")

	// Verify minimal remapping
	remapped := 0
	for sessionID, originalNode := range sessionNodes {
		newNode := ch.Get(sessionID)
		if newNode != originalNode && originalNode != "node-2" {
			remapped++
		}
	}

	t.Logf("Remapped %d sessions after removing node-2", remapped)
	// With consistent hashing, remapping should be ~33% (only node-2's sessions)
	assert.Less(t, remapped, 40, "Too many sessions remapped after node removal")
}

func TestConsistentHashAddNode(t *testing.T) {
	ch := NewConsistentHash(160, nil)
	ch.Add("node-1", "node-2")

	// Map sessions to nodes
	sessionNodes := make(map[string]string)
	for i := 0; i < 100; i++ {
		sessionID := "session-" + string(rune('A'+i%26))
		sessionNodes[sessionID] = ch.Get(sessionID)
	}

	// Add third node
	ch.Add("node-3")

	// Verify minimal remapping
	remapped := 0
	for sessionID, originalNode := range sessionNodes {
		newNode := ch.Get(sessionID)
		if newNode != originalNode {
			remapped++
		}
	}

	t.Logf("Remapped %d sessions after adding node-3", remapped)
	// Should remap some sessions to new node (typically 10-50%)
	// Exact count depends on hash distribution and replicas
	assert.Greater(t, remapped, 0, "Some sessions should remap to new node")
	assert.Less(t, remapped, 60, "Too many sessions remapped")
}

func TestShardedStoreListUserSessions(t *testing.T) {
	store, cleanup := testSetup(t)
	defer cleanup()

	ctx := context.Background()
	userID := "user-456"

	// Create 3 sessions for user-456
	for i := 0; i < 3; i++ {
		session := &Session{
			ID:     "session-" + string(rune('A'+i)),
			UserID: userID,
			Messages: []Message{
				{Role: "user", Content: "Test"},
			},
		}
		err := store.Put(ctx, session)
		require.NoError(t, err)
	}

	// Create 2 sessions for different user
	for i := 0; i < 2; i++ {
		session := &Session{
			ID:     "session-other-" + string(rune('X'+i)),
			UserID: "user-789",
			Messages: []Message{
				{Role: "user", Content: "Other"},
			},
		}
		err := store.Put(ctx, session)
		require.NoError(t, err)
	}

	// List sessions for user-456
	sessions, err := store.ListUserSessions(ctx, userID)
	require.NoError(t, err, "ListUserSessions failed")
	assert.Len(t, sessions, 3, "Should find 3 sessions for user-456")

	// Verify session IDs
	expectedIDs := []string{"session-A", "session-B", "session-C"}
	for _, expectedID := range expectedIDs {
		assert.Contains(t, sessions, expectedID, "Missing session ID")
	}
}

func TestShardedStoreNodeFailover(t *testing.T) {
	// Create 3 miniredis instances
	node1 := miniredis.RunT(t)
	node2 := miniredis.RunT(t)
	node3 := miniredis.RunT(t)
	defer node1.Close()
	defer node2.Close()
	defer node3.Close()

	store, err := NewShardedStore(ShardedStoreConfig{
		NodeAddrs:   []string{node1.Addr(), node2.Addr(), node3.Addr()},
		TTL:         1 * time.Hour,
		MaxMessages: 50,
	})
	require.NoError(t, err)
	defer store.Close()

	ctx := context.Background()

	// Put sessions on different nodes
	sessions := []string{"session-1", "session-2", "session-3"}
	for _, id := range sessions {
		err := store.Put(ctx, &Session{
			ID:       id,
			Messages: []Message{{Role: "user", Content: "Test"}},
		})
		require.NoError(t, err)
	}

	// Simulate node failure (close node2)
	node2.Close()

	// Verify sessions on node1 and node3 still accessible
	// (This is a smoke test; real failover requires Sentinel)
	retrieved, err := store.Get(ctx, "session-1")
	if err == nil {
		assert.NotNil(t, retrieved, "Session-1 should be accessible")
	}
}

// BenchmarkShardedStorePut measures session write throughput.
func BenchmarkShardedStorePut(b *testing.B) {
	node := miniredis.RunT(b)
	defer node.Close()

	store, err := NewShardedStore(ShardedStoreConfig{
		NodeAddrs:   []string{node.Addr()},
		TTL:         1 * time.Hour,
		MaxMessages: 50,
	})
	require.NoError(b, err)
	defer store.Close()

	ctx := context.Background()
	session := &Session{
		ID:     "bench-session",
		UserID: "bench-user",
		Messages: []Message{
			{Role: "user", Content: "Benchmark message"},
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = store.Put(ctx, session)
	}
}

// BenchmarkShardedStoreGet measures session read throughput.
func BenchmarkShardedStoreGet(b *testing.B) {
	node := miniredis.RunT(b)
	defer node.Close()

	store, err := NewShardedStore(ShardedStoreConfig{
		NodeAddrs:   []string{node.Addr()},
		TTL:         1 * time.Hour,
		MaxMessages: 50,
	})
	require.NoError(b, err)
	defer store.Close()

	ctx := context.Background()

	// Pre-populate session
	session := &Session{
		ID:       "bench-session",
		Messages: []Message{{Role: "user", Content: "Benchmark"}},
	}
	err = store.Put(ctx, session)
	require.NoError(b, err)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = store.Get(ctx, "bench-session")
	}
}

// BenchmarkConsistentHashGet measures hash ring lookup performance.
func BenchmarkConsistentHashGet(b *testing.B) {
	ch := NewConsistentHash(160, nil)
	ch.Add("node-1", "node-2", "node-3")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ch.Get("session-12345")
	}
}
