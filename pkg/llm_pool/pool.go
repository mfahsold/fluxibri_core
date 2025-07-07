package llm_pool

import (
	"sync"

	"github.com/mfahsold/llm_local/pkg/llm_service"
)

// ServicePool holds multiple LLM services and returns them in round-robin order.
type ServicePool struct {
	svcs []llm_service.Service
	mu   sync.Mutex
	next int
}

// New creates a pool from the given services.
func New(services []llm_service.Service) *ServicePool {
	return &ServicePool{svcs: services}
}

// Next returns the next service or nil when the pool is empty.
func (p *ServicePool) Next() llm_service.Service {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.svcs) == 0 {
		return nil
	}
	svc := p.svcs[p.next%len(p.svcs)]
	p.next++
	return svc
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
