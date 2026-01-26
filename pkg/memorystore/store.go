// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memorystore

import (
	"sync"
	"time"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

type entry struct {
	docs []*pb.Document
	exp  time.Time
}

// Store keeps retrieval results in memory for quick reuse.
type Store struct {
	mu  sync.RWMutex
	ttl time.Duration
	m   map[string]entry
}

// New creates an empty Store with a default TTL.
func New(ttl time.Duration) *Store {
	return &Store{ttl: ttl, m: make(map[string]entry)}
}

// Add stores docs for query q.
func (s *Store) Add(q string, docs []*pb.Document) error {
	s.mu.Lock()
	s.m[q] = entry{docs: docs, exp: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return nil
}

// Lookup returns up to k docs for query q if present and not expired.
func (s *Store) Lookup(q string, k int) ([]*pb.Document, error) {
	s.mu.RLock()
	e, ok := s.m[q]
	s.mu.RUnlock()
	if !ok || time.Now().After(e.exp) {
		return nil, nil
	}
	if k <= 0 || k > len(e.docs) {
		k = len(e.docs)
	}
	return e.docs[:k], nil
}
