package workerregistry

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Stub implementation for workerregistry package
type Registry struct{}

type Worker struct {
	ID         string
	Addr       string
	ModelClass string
	Tier       string
}

func NewRegistry() *Registry {
	return &Registry{}
}

func (r *Registry) Register(workerID string, addr string) error {
	return nil
}

func (r *Registry) Unregister(workerID string) error {
	return nil
}

func (r *Registry) GetWorkers() ([]string, error) {
	return []string{}, nil
}

func Register(ctx context.Context, client *redis.Client, workerID string, worker Worker, timeout time.Duration) error {
	// Stub implementation
	return nil
}

func ActiveIDs(ctx context.Context, client *redis.Client) ([]string, error) {
	// Stub implementation - return some dummy worker IDs
	return []string{"worker-1", "worker-2"}, nil
}
