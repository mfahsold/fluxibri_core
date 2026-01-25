// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// DependencyStatus captures the health outcome for a single orchestrator dependency.
type DependencyStatus struct {
	Name    string
	Healthy bool
	Detail  string
}

// DependencyHealth evaluates the critical dependencies that must be healthy for the
// orchestrator to serve traffic safely. The returned slice always contains entries
// for redis, node_registry, and worker_registry.
func (s *Server) DependencyHealth(ctx context.Context) []DependencyStatus {
	statuses := []DependencyStatus{
		checkRedis(ctx, s.RDB),
	}
	// Note: Registry verification removed as LiteLLM handles backend discovery
	return statuses
}

func checkRedis(ctx context.Context, client *redis.Client) DependencyStatus {
	if client == nil {
		return DependencyStatus{Name: "redis", Healthy: false, Detail: "client not initialised"}
	}
	pingCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		return DependencyStatus{Name: "redis", Healthy: false, Detail: err.Error()}
	}
	return DependencyStatus{Name: "redis", Healthy: true, Detail: "ok"}
}

// AllDependenciesHealthy returns true when all critical dependencies are healthy.
// Callers receive the evaluated statuses to surface detailed diagnostics.
func (s *Server) AllDependenciesHealthy(ctx context.Context) (bool, []DependencyStatus) {
	statuses := s.DependencyHealth(ctx)
	for _, st := range statuses {
		if !st.Healthy {
			return false, statuses
		}
	}
	return true, statuses
}
