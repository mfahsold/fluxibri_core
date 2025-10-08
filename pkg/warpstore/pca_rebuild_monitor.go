// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"context"
	"sync"
	"time"
)

type pcaSource interface {
	ShouldSuggestRebuild(minDuration time.Duration) bool
	Stats() StreamingPCAStats
}

type pcaRebuildMonitor struct {
	mu        sync.RWMutex
	source    pcaSource
	minSpan   time.Duration
	interval  time.Duration
	cooldown  time.Duration
	onSuggest func(context.Context, StreamingPCAStats)

	cancel context.CancelFunc
	done   chan struct{}

	triggerMu   sync.Mutex
	triggering  bool
	lastTrigger time.Time
}

func newPCARebuildMonitor(source pcaSource, minSpan, interval, cooldown time.Duration, onSuggest func(context.Context, StreamingPCAStats)) *pcaRebuildMonitor {
	if minSpan <= 0 {
		minSpan = 15 * time.Minute
	}
	if interval <= 0 {
		interval = time.Minute
	}
	if cooldown <= 0 {
		cooldown = 3 * time.Hour
	}
	if onSuggest == nil {
		onSuggest = func(context.Context, StreamingPCAStats) {}
	}
	return &pcaRebuildMonitor{
		source:    source,
		minSpan:   minSpan,
		interval:  interval,
		cooldown:  cooldown,
		onSuggest: onSuggest,
	}
}

func (m *pcaRebuildMonitor) start(parent context.Context) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	m.done = make(chan struct{})
	m.mu.Unlock()

	go m.loop(ctx)
}

func (m *pcaRebuildMonitor) stop() {
	if m == nil {
		return
	}
	m.mu.Lock()
	cancel := m.cancel
	done := m.done
	m.cancel = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}

	m.mu.Lock()
	if m.done == done {
		m.done = nil
	}
	m.mu.Unlock()
}

func (m *pcaRebuildMonitor) updateSource(src pcaSource) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.source = src
	m.mu.Unlock()
}

func (m *pcaRebuildMonitor) loop(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer func() {
		ticker.Stop()
		var done chan struct{}
		m.mu.Lock()
		done = m.done
		m.mu.Unlock()
		if done != nil {
			close(done)
		}
	}()

	for {
		select {
		case <-ticker.C:
			m.evaluate(ctx)
		case <-ctx.Done():
			return
		}
	}
}

func (m *pcaRebuildMonitor) evaluate(ctx context.Context) {
	src := m.currentSource()
	if src == nil {
		return
	}
	if !src.ShouldSuggestRebuild(m.minSpan) {
		return
	}

	stats := src.Stats()

	m.triggerMu.Lock()
	if m.triggering {
		m.triggerMu.Unlock()
		return
	}
	if !m.lastTrigger.IsZero() && time.Since(m.lastTrigger) < m.cooldown {
		m.triggerMu.Unlock()
		return
	}
	m.triggering = true
	m.triggerMu.Unlock()

	go m.fire(ctx, stats)
}

func (m *pcaRebuildMonitor) fire(ctx context.Context, stats StreamingPCAStats) {
	defer func() {
		now := time.Now()
		m.triggerMu.Lock()
		m.triggering = false
		m.lastTrigger = now
		m.triggerMu.Unlock()
	}()

	m.onSuggest(ctx, stats)
}

func (m *pcaRebuildMonitor) currentSource() pcaSource {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.source
}
