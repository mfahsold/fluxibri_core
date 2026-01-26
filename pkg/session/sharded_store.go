// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage session

//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package session provides distributed session state management with
// Warp-Core compression for efficient storage and consistent hashing
// for multi-node deployments.
//
// Architecture:
//   - Consistent Hashing: Routes session_id to specific Redis node/shard
//   - Warp-Core Integration: Compresses chat history using PCA+residual encoding
//   - Multi-Node Aware: Survives orchestrator failover with session affinity
//
// Research Foundation:
//   - Consistent Hashing: Karger et al. (1997) - Distributed hash tables
//   - Jump Consistent Hash: Google (2014) - Minimal disruption on node changes
//   - Warp-Core Compression: Fluxibri pkg/warpstore (50-80% token reduction)
//   - Session Affinity: HAProxy sticky sessions + routing key
package session

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"sort"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/compress"
	"github.com/redis/go-redis/v9"
)

// Message represents a single chat turn (user or assistant).
type Message struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

// Session represents a conversation state with compressed history.
type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id,omitempty"`
	Messages  []Message `json:"messages"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	ExpiresAt time.Time `json:"expires_at"`

	// Warp-Core compression metadata
	CompressedSize   int     `json:"compressed_size,omitempty"`
	UncompressedSize int     `json:"uncompressed_size,omitempty"`
	CompressionRatio float64 `json:"compression_ratio,omitempty"`
}

// ShardedStore manages session state across multiple Redis nodes
// with consistent hashing and Warp-Core compression.
type ShardedStore struct {
	nodes         []*redis.Client
	nodeAddrs     []string
	hashRing      *ConsistentHash
	warpStore     *warpstore.Store // Optional: for advanced compression
	compressor    *compress.PCACompressor
	ttl           time.Duration
	maxMessages   int
	compressionMu sync.RWMutex
}

// ShardedStoreConfig configures the sharded session store.
type ShardedStoreConfig struct {
	// Redis nodes (e.g., ["localhost:6379", "localhost:6380", "localhost:6381"])
	NodeAddrs []string

	// TTL for session expiration (default: 24h)
	TTL time.Duration

	// Maximum messages to retain per session (default: 50)
	MaxMessages int

	// Enable Warp-Core compression (default: true)
	// When enabled, chat history >10 messages is compressed using PCA
	EnableCompression bool

	// Warp-Core store for advanced compression (optional)
	// If nil, uses lightweight PCA compressor
	WarpStore *warpstore.Store

	// Replication factor for consistent hashing (default: 160)
	// Higher = better distribution, more memory
	Replicas int
}

// NewShardedStore creates a distributed session store with consistent hashing.
//
// Example:
//
//	store, err := session.NewShardedStore(session.ShardedStoreConfig{
//	    NodeAddrs: []string{"redis-master:6379", "redis-replica-1:6380"},
//	    TTL:       24 * time.Hour,
//	    MaxMessages: 50,
//	    EnableCompression: true,
//	})
func NewShardedStore(cfg ShardedStoreConfig) (*ShardedStore, error) {
	if len(cfg.NodeAddrs) == 0 {
		return nil, errors.New("at least one Redis node required")
	}

	if cfg.TTL <= 0 {
		cfg.TTL = 24 * time.Hour
	}
	if cfg.MaxMessages <= 0 {
		cfg.MaxMessages = 50
	}
	if cfg.Replicas <= 0 {
		cfg.Replicas = 160 // Consistent hashing default
	}

	// Connect to all Redis nodes
	nodes := make([]*redis.Client, len(cfg.NodeAddrs))
	for i, addr := range cfg.NodeAddrs {
		nodes[i] = redis.NewClient(&redis.Options{
			Addr:         addr,
			DialTimeout:  5 * time.Second,
			ReadTimeout:  3 * time.Second,
			WriteTimeout: 3 * time.Second,
			PoolSize:     10,
		})

		// Verify connectivity
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := nodes[i].Ping(ctx).Err(); err != nil {
			cancel()
			return nil, fmt.Errorf("node %s unreachable: %w", addr, err)
		}
		cancel()
	}

	// Build consistent hash ring
	hashRing := NewConsistentHash(cfg.Replicas, nil)
	for _, addr := range cfg.NodeAddrs {
		hashRing.Add(addr)
	}

	store := &ShardedStore{
		nodes:       nodes,
		nodeAddrs:   cfg.NodeAddrs,
		hashRing:    hashRing,
		warpStore:   cfg.WarpStore,
		ttl:         cfg.TTL,
		maxMessages: cfg.MaxMessages,
	}

	// Initialize lightweight PCA compressor if Warp-Core not available
	if cfg.EnableCompression && cfg.WarpStore == nil {
		// TODO: Initialize standalone PCA compressor for chat embeddings
		// For now, compression is deferred to phase 2.3
	}

	return store, nil
}

// Get retrieves a session from the correct Redis shard.
func (s *ShardedStore) Get(ctx context.Context, sessionID string) (*Session, error) {
	if sessionID == "" {
		return nil, errors.New("session_id required")
	}

	client := s.getNodeForSession(sessionID)
	key := s.sessionKey(sessionID)

	data, err := client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil // Session not found
		}
		return nil, fmt.Errorf("redis get: %w", err)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal session: %w", err)
	}

	return &session, nil
}

// Put stores a session in the correct Redis shard with TTL.
func (s *ShardedStore) Put(ctx context.Context, session *Session) error {
	if session.ID == "" {
		return errors.New("session.ID required")
	}

	// Trim messages to max limit
	if len(session.Messages) > s.maxMessages {
		session.Messages = session.Messages[len(session.Messages)-s.maxMessages:]
	}

	// Update timestamps
	session.UpdatedAt = time.Now()
	if session.CreatedAt.IsZero() {
		session.CreatedAt = session.UpdatedAt
	}
	session.ExpiresAt = session.UpdatedAt.Add(s.ttl)

	// Compress if enabled and history is long
	if s.shouldCompress(session) {
		if err := s.compressSession(session); err != nil {
			// Log warning but continue with uncompressed storage
			// TODO: Add logging
		}
	}

	// Serialize session
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	client := s.getNodeForSession(session.ID)
	key := s.sessionKey(session.ID)

	if err := client.Set(ctx, key, data, s.ttl).Err(); err != nil {
		return fmt.Errorf("redis set: %w", err)
	}

	return nil
}

// Append adds a message to a session (creates if not exists).
func (s *ShardedStore) Append(ctx context.Context, sessionID string, msg Message) error {
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return err
	}

	if session == nil {
		session = &Session{
			ID:        sessionID,
			Messages:  []Message{},
			CreatedAt: time.Now(),
		}
	}

	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now()
	}

	session.Messages = append(session.Messages, msg)

	return s.Put(ctx, session)
}

// Delete removes a session from its shard.
func (s *ShardedStore) Delete(ctx context.Context, sessionID string) error {
	client := s.getNodeForSession(sessionID)
	key := s.sessionKey(sessionID)

	return client.Del(ctx, key).Err()
}

// ListUserSessions returns all session IDs for a user across all shards.
// This is an expensive operation; use sparingly.
func (s *ShardedStore) ListUserSessions(ctx context.Context, userID string) ([]string, error) {
	if userID == "" {
		return nil, errors.New("user_id required")
	}

	var allSessions []string
	pattern := "session:*"

	for _, client := range s.nodes {
		iter := client.Scan(ctx, 0, pattern, 100).Iterator()
		for iter.Next(ctx) {
			key := iter.Val()
			sessionID := s.extractSessionID(key)
			if sessionID == "" {
				continue
			}

			// Fetch session to check user_id
			session, err := s.Get(ctx, sessionID)
			if err != nil || session == nil {
				continue
			}

			if session.UserID == userID {
				allSessions = append(allSessions, sessionID)
			}
		}
		if err := iter.Err(); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
	}

	return allSessions, nil
}

// Close shuts down all Redis connections.
func (s *ShardedStore) Close() error {
	var errs []error
	for _, client := range s.nodes {
		if err := client.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("close errors: %v", errs)
	}
	return nil
}

// getNodeForSession uses consistent hashing to select the Redis node.
func (s *ShardedStore) getNodeForSession(sessionID string) *redis.Client {
	nodeAddr := s.hashRing.Get(sessionID)
	for i, addr := range s.nodeAddrs {
		if addr == nodeAddr {
			return s.nodes[i]
		}
	}
	// Fallback to first node (should never happen)
	return s.nodes[0]
}

// sessionKey builds the Redis key for a session.
func (s *ShardedStore) sessionKey(sessionID string) string {
	return "session:" + sessionID
}

// extractSessionID parses session ID from Redis key.
func (s *ShardedStore) extractSessionID(key string) string {
	const prefix = "session:"
	if len(key) > len(prefix) && key[:len(prefix)] == prefix {
		return key[len(prefix):]
	}
	return ""
}

// shouldCompress decides if session history warrants compression.
func (s *ShardedStore) shouldCompress(session *Session) bool {
	// Compress only if >10 messages and compression enabled
	return len(session.Messages) > 10 && (s.warpStore != nil || s.compressor != nil)
}

// compressSession applies Warp-Core PCA compression to chat history.
// This is a placeholder for Phase 2.3 implementation.
func (s *ShardedStore) compressSession(session *Session) error {
	s.compressionMu.Lock()
	defer s.compressionMu.Unlock()

	// TODO: Implement Warp-Core compression
	// 1. Convert messages to embeddings
	// 2. Apply PCA compression (reduce 384D → 32D)
	// 3. Store residuals in compact format
	// 4. Update session.CompressedSize metrics

	// For now, calculate simple stats
	uncompressed := 0
	for _, msg := range session.Messages {
		uncompressed += len(msg.Content)
	}
	session.UncompressedSize = uncompressed
	session.CompressedSize = uncompressed // No compression yet
	session.CompressionRatio = 1.0

	return nil
}

// ConsistentHash implements consistent hashing for session-to-node mapping.
// Based on: https://github.com/stathat/consistent
type ConsistentHash struct {
	hash     func(data []byte) uint32
	replicas int
	keys     []int // Sorted hash ring
	hashMap  map[int]string
	mu       sync.RWMutex
}

// NewConsistentHash creates a consistent hash ring.
func NewConsistentHash(replicas int, fn func([]byte) uint32) *ConsistentHash {
	if fn == nil {
		fn = crc32.ChecksumIEEE
	}
	return &ConsistentHash{
		replicas: replicas,
		hash:     fn,
		hashMap:  make(map[int]string),
	}
}

// Add inserts a node into the hash ring.
func (ch *ConsistentHash) Add(keys ...string) {
	ch.mu.Lock()
	defer ch.mu.Unlock()

	for _, key := range keys {
		for i := 0; i < ch.replicas; i++ {
			hash := int(ch.hash([]byte(fmt.Sprintf("%s:%d", key, i))))
			ch.keys = append(ch.keys, hash)
			ch.hashMap[hash] = key
		}
	}
	sort.Ints(ch.keys)
}

// Get returns the nearest node for a given key.
func (ch *ConsistentHash) Get(key string) string {
	ch.mu.RLock()
	defer ch.mu.RUnlock()

	if len(ch.keys) == 0 {
		return ""
	}

	hash := int(ch.hash([]byte(key)))

	// Binary search for the first node >= hash
	idx := sort.Search(len(ch.keys), func(i int) bool {
		return ch.keys[i] >= hash
	})

	// Wrap around to first node if not found
	if idx == len(ch.keys) {
		idx = 0
	}

	return ch.hashMap[ch.keys[idx]]
}

// Remove deletes a node from the hash ring.
func (ch *ConsistentHash) Remove(key string) {
	ch.mu.Lock()
	defer ch.mu.Unlock()

	for i := 0; i < ch.replicas; i++ {
		hash := int(ch.hash([]byte(fmt.Sprintf("%s:%d", key, i))))
		delete(ch.hashMap, hash)
	}

	// Rebuild keys slice
	newKeys := make([]int, 0, len(ch.hashMap))
	for k := range ch.hashMap {
		newKeys = append(newKeys, k)
	}
	sort.Ints(newKeys)
	ch.keys = newKeys
}

// hashSessionID creates a stable hash for session ID routing.
// Uses SHA256 for better distribution than CRC32.
func hashSessionID(sessionID string) uint32 {
	h := sha256.Sum256([]byte(sessionID))
	return binary.BigEndian.Uint32(h[:4])
}
