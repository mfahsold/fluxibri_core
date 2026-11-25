// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package circuit

import (
	"sync"
	"time"
)

// Breaker tracks failing nodes and temporarily marks them unavailable.
type Breaker struct {
	mu        sync.Mutex
	failures  map[string]int
	openUntil map[string]time.Time
	limit     int
	timeout   time.Duration
}

// New returns a Breaker that opens after limit failures for the given timeout.
func New(limit int, timeout time.Duration) *Breaker {
	return &Breaker{
		failures:  make(map[string]int),
		openUntil: make(map[string]time.Time),
		limit:     limit,
		timeout:   timeout,
	}
}

// Allow reports whether the node may receive work.
func (b *Breaker) Allow(node string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if until, ok := b.openUntil[node]; ok {
		if time.Now().Before(until) {
			return false
		}
		delete(b.openUntil, node)
	}
	return true
}

// RecordFailure increments the failure count and opens the breaker when needed.
func (b *Breaker) RecordFailure(node string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures[node]++
	if b.failures[node] >= b.limit {
		b.openUntil[node] = time.Now().Add(b.timeout)
		b.failures[node] = 0
	}
}

// Reset clears failure state for the node.
func (b *Breaker) Reset(node string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.failures, node)
	delete(b.openUntil, node)
}
