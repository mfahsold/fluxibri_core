// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_pool

import (
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
)

// ServicePool holds multiple LLM services and returns them in round-robin order.
// HealthFunc evaluates whether a service is healthy.
// Returning false removes the service from the pool.
type HealthFunc func(llm_service.Service) bool

// ServicePool holds multiple LLM services and returns them in round-robin order.
type ServicePool struct {
	svcs        []llm_service.Service
	mu          sync.Mutex
	next        int
	healthCheck HealthFunc
}

// Option configures a ServicePool.
type Option func(*ServicePool)

// WithHealthCheck installs a callback that validates services before use.
// If the function returns false, the service is removed from the pool.
func WithHealthCheck(fn HealthFunc) Option {
	return func(p *ServicePool) { p.healthCheck = fn }
}

// New creates a pool from the given services and applies any options.
func New(services []llm_service.Service, opts ...Option) *ServicePool {
	p := &ServicePool{svcs: services}
	for _, o := range opts {
		o(p)
	}
	return p
}

// Next returns the next service or nil when the pool is empty.
func (p *ServicePool) Next() llm_service.Service {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.svcs) > 0 {
		if p.next >= len(p.svcs) {
			p.next = 0
		}
		svc := p.svcs[p.next]
		if p.healthCheck != nil && !p.healthCheck(svc) {
			p.svcs = append(p.svcs[:p.next], p.svcs[p.next+1:]...)
			continue
		}
		p.next++
		return svc
	}
	return nil
}

// Close closes all services and returns the first error, if any.
func (p *ServicePool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var err error
	for _, s := range p.svcs {
		if e := s.Close(); e != nil && err == nil {
			err = e
		}
	}
	return err
}

// BACKLOG: LLMPool may support health checks and dynamic scaling.
