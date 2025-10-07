// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import (
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

type gpuScratchPool struct {
	name     string
	capacity int64

	mu    sync.Mutex
	inUse int64
	peak  int64
}

type gpuScratchLease struct {
	pool   *gpuScratchPool
	size   int64
	label  string
	closed bool
}

func newGPUScratchPool(name string, capacityBytes int64) *gpuScratchPool {
	if capacityBytes < 0 {
		capacityBytes = 0
	}
	pool := &gpuScratchPool{
		name:     name,
		capacity: capacityBytes,
	}
	if metrics.WarpGPUScratchMaxBytes != nil {
		metrics.WarpGPUScratchMaxBytes.WithLabelValues(name).Set(float64(capacityBytes))
		metrics.WarpGPUScratchInUseBytes.WithLabelValues(name).Set(0)
		metrics.WarpGPUScratchHighWaterBytes.WithLabelValues(name).Set(0)
	}
	return pool
}

func (p *gpuScratchPool) tryAcquire(bytes int64, label string) (*gpuScratchLease, bool) {
	if p == nil {
		return nil, true
	}
	if bytes <= 0 || p.capacity == 0 {
		metrics.WarpGPUScratchRequests.WithLabelValues(p.name, label, "granted").Inc()
		return &gpuScratchLease{pool: p, size: 0, label: label}, true
	}
	if bytes > p.capacity {
		metrics.WarpGPUScratchRequests.WithLabelValues(p.name, label, "denied_request_gt_capacity").Inc()
		return nil, false
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.inUse+bytes > p.capacity {
		metrics.WarpGPUScratchRequests.WithLabelValues(p.name, label, "denied_capacity").Inc()
		return nil, false
	}

	p.inUse += bytes
	if p.inUse > p.peak {
		p.peak = p.inUse
		metrics.WarpGPUScratchHighWaterBytes.WithLabelValues(p.name).Set(float64(p.peak))
	}
	metrics.WarpGPUScratchRequests.WithLabelValues(p.name, label, "granted").Inc()
	metrics.WarpGPUScratchInUseBytes.WithLabelValues(p.name).Set(float64(p.inUse))

	return &gpuScratchLease{
		pool:  p,
		size:  bytes,
		label: label,
	}, true
}

func (p *gpuScratchPool) hasCapacity(bytes int64) bool {
	if p == nil {
		return true
	}
	if bytes <= 0 || p.capacity == 0 {
		return true
	}
	if bytes > p.capacity {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inUse+bytes <= p.capacity
}

func (l *gpuScratchLease) Release() {
	if l == nil || l.pool == nil || l.closed {
		l.closed = true
		return
	}
	if l.size == 0 {
		l.closed = true
		return
	}
	p := l.pool
	p.mu.Lock()
	p.inUse -= l.size
	if p.inUse < 0 {
		p.inUse = 0
	}
	metrics.WarpGPUScratchInUseBytes.WithLabelValues(p.name).Set(float64(p.inUse))
	p.mu.Unlock()
	l.closed = true
}
