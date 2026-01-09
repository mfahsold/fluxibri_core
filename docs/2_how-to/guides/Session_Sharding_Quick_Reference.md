---
title: "Session Sharding Quick Reference"
updated: 2026-01-09
---

# Session Sharding Quick Reference

# # Installation

``` go
import "github.com/mfahsold/fluxibri_core/pkg/session"
```

# # Basic Usage

# ## 1. Create Store

``` go
store, err := session.NewShardedStore(session.ShardedStoreConfig{
    NodeAddrs: []string{
        "localhost:6379",
        "localhost:6380",
        "localhost:6381",
    },
    TTL:         24 * time.Hour,
    MaxMessages: 50,
})
if err != nil {
    log.Fatal(err)
}
defer store.Close()
```

# ## 2. Save Chat Message

``` go
err = store.Append(ctx, "session-abc123", session.Message{
    Role:    "user",
    Content: "What is the capital of France?",
})
```

# ## 3. Retrieve Session

``` go
sess, err := store.Get(ctx, "session-abc123")
if err != nil {
    return err
}
if sess == nil {
    log.Println("Session not found or expired")
    return
}

// Print chat history
for _, msg := range sess.Messages {
    fmt.Printf("%s: %s\n", msg.Role, msg.Content)
}
```

# ## 4. Full Conversation Example

``` go
sessionID := "session-user456"

// Turn 1: User asks
store.Append(ctx, sessionID, session.Message{
    Role:    "user",
    Content: "What is 7 * 8?",
})

// Turn 1: Assistant responds
store.Append(ctx, sessionID, session.Message{
    Role:    "assistant",
    Content: "56",
})

// Turn 2: User asks follow-up
store.Append(ctx, sessionID, session.Message{
    Role:    "user",
    Content: "Multiply that by 2",
})

// Retrieve full history
sess, _ := store.Get(ctx, sessionID)
// sess.Messages = [
//   {role: "user", content: "What is 7 * 8?"},
//   {role: "assistant", content: "56"},
//   {role: "user", content: "Multiply that by 2"}
// ]
```

# # Configuration Options

# ## Minimal (1 Node)

``` go
store, err := session.NewShardedStore(session.ShardedStoreConfig{
    NodeAddrs: []string{"localhost:6379"},
})
```

# ## Production (3 Nodes + Compression)

``` go
warpStore := warpstore.New(/* config */)

store, err := session.NewShardedStore(session.ShardedStoreConfig{
    NodeAddrs: []string{
        "redis-master:6379",
        "redis-replica-1:6380",
        "redis-replica-2:6381",
    },
    TTL:               24 * time.Hour,
    MaxMessages:       50,
    EnableCompression: true,
    WarpStore:         warpStore,  // Phase 2.3
    Replicas:          160,        // Consistent hash virtual nodes
})
```

# # API Reference

# ## ShardedStore.Get(ctx, sessionID) → \*Session

Returns session or `nil` if not found.

``` go
sess, err := store.Get(ctx, "session-xyz")
if err != nil {
    // Redis error
}
if sess == nil {
    // Not found or expired
}
```

# ## ShardedStore.Put(ctx, session) → error

Saves session with TTL.

``` go
err = store.Put(ctx, &session.Session{
    ID:     "session-xyz",
    UserID: "user-123",
    Messages: []session.Message{
        {Role: "user", Content: "Hello"},
    },
})
```

# ## ShardedStore.Append(ctx, sessionID, message) → error

Adds message to session (creates if missing).

``` go
err = store.Append(ctx, "session-xyz", session.Message{
    Role:    "user",
    Content: "Continue",
})
```

# ## ShardedStore.Delete(ctx, sessionID) → error

Removes session.

``` go
err = store.Delete(ctx, "session-xyz")
```

# ## ShardedStore.ListUserSessions(ctx, userID) → \[\]string

Returns all session IDs for user (expensive, scans all shards).

``` go
sessions, err := store.ListUserSessions(ctx, "user-123")
// sessions = ["session-A", "session-B", "session-C"]
```

# # Performance Characteristics

  Operation     Latency   Throughput      Memory
  ------------- --------- --------------- -------------
  Get           20.4µs    59K ops/sec     1297 B/op
  Put           20.2µs    60K ops/sec     1988 B/op
  Append        20.2µs    60K ops/sec     1988 B/op
  Delete        \~20µs    \~60K ops/sec   \~1500 B/op
  Hash Lookup   45ns      25M ops/sec     16 B/op

# # Error Handling

``` go
sess, err := store.Get(ctx, sessionID)
if err != nil {
    if errors.Is(err, redis.Nil) {
        // Session not found (expired or never created)
    } else {
        // Redis connection error
        log.Printf("Redis error: %v", err)
    }
}

err = store.Put(ctx, session)
if err != nil {
    // Save failed (network, auth, or serialization error)
}
```

# # TTL and Expiration

``` go
// Sessions expire after TTL (default: 24 hours)
store, _ := session.NewShardedStore(session.ShardedStoreConfig{
    NodeAddrs: []string{"localhost:6379"},
    TTL:       1 * time.Hour,  // Expire after 1 hour
})

// Every Put() or Append() resets the TTL
store.Append(ctx, "session-xyz", msg)  // TTL reset to 1 hour
```

# # Message Limits

``` go
// Sessions auto-trim to maxMessages (default: 50)
store, _ := session.NewShardedStore(session.ShardedStoreConfig{
    NodeAddrs:   []string{"localhost:6379"},
    MaxMessages: 20,  // Keep only last 20 messages
})

// After 25 appends, oldest 5 messages are discarded
```

# # Testing

# ## Unit Tests

``` bash
go test -v ./pkg/session/...
```

# ## Benchmarks

``` bash
go test -bench=. -benchmem ./pkg/session/...
```

# ## Integration Test

``` go
func TestSessionPersistence(t *testing.T) {
    store, cleanup := testSetup(t)
    defer cleanup()

    ctx := context.Background()
    sessionID := "test-session"

    // Write messages
    store.Append(ctx, sessionID, session.Message{Role: "user", Content: "Test"})

    // Read back
    sess, err := store.Get(ctx, sessionID)
    require.NoError(t, err)
    assert.Len(t, sess.Messages, 1)
}
```

# # Common Pitfalls

# ## 1. Missing Context

``` go
// ❌ Wrong
sess, err := store.Get(nil, sessionID)

// ✅ Correct
ctx := context.Background()
sess, err := store.Get(ctx, sessionID)
```

# ## 2. Ignoring nil Session

``` go
// ❌ Wrong
sess, _ := store.Get(ctx, sessionID)
for _, msg := range sess.Messages {  // Panic if sess == nil
    fmt.Println(msg)
}

// ✅ Correct
sess, err := store.Get(ctx, sessionID)
if err != nil || sess == nil {
    return errors.New("session not found")
}
```

# ## 3. ListUserSessions in Hot Path

``` go
// ❌ Wrong (expensive, scans all shards)
func (api *Server) handleRequest(userID string) {
    sessions, _ := store.ListUserSessions(ctx, userID)  // O(total_keys)
}

// ✅ Correct (track active session separately)
func (api *Server) handleRequest(userID, sessionID string) {
    sess, _ := store.Get(ctx, sessionID)  // O(1)
}
```

# # Next Steps

-   **Phase 2.3**: Warp-Core compression (50-80% memory reduction)
-   **Phase 3.1**: Prometheus metrics (`session_operations_total`)
-   **Phase 4**: API server integration (`persistChatTurn`,
    `buildHistoryPrompt`)

# # References

-   **Full Documentation**: `PHASE2_SESSION_SHARDING_SUMMARY.md`
-   **Architecture**:
    `docs/4_explanation/architecture/Multinode_Architecture.md`
-   **Tests**: `pkg/session/sharded_store_test.go`
-   **CHANGELOG**: `CHANGELOG.md` (Phase 2.2 entry)
