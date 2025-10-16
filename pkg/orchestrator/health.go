// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	nr "github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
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
	statuses = append(statuses, checkRegistry(ctx, s.Registry)...)
	statuses = append(statuses, checkWorkerRegistry(ctx, s.RDB))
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

func checkRegistry(ctx context.Context, registry nodeRegistry) []DependencyStatus {
	if registry == nil {
		return []DependencyStatus{{
			Name:    "node_registry",
			Healthy: false,
			Detail:  "registry not initialised",
		}}
	}

	checkCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	if err := registry.HealthCheck(checkCtx); err != nil {
		return []DependencyStatus{{
			Name:    "node_registry",
			Healthy: false,
			Detail:  err.Error(),
		}}
	}

	ttl := config.NodeRegistryTTL()
	if ttl <= 0 {
		ttl = 45 * time.Second
	}
	active := registry.ActiveSince(ttl)
	if len(active) == 0 {
		return []DependencyStatus{{
			Name:    "node_registry",
			Healthy: false,
			Detail:  fmt.Sprintf("no heartbeats within %s", ttl),
		}}
	}

	var tiers []string
	for _, node := range active {
		tiers = append(tiers, strings.TrimSpace(node.Tier))
	}
	return []DependencyStatus{{
		Name:    "node_registry",
		Healthy: true,
		Detail:  fmt.Sprintf("active_nodes=%d tiers=%s", len(active), summarizeValues(tiers)),
	}}
}

func checkWorkerRegistry(ctx context.Context, client *redis.Client) DependencyStatus {
	if client == nil {
		return DependencyStatus{Name: "worker_registry", Healthy: false, Detail: "redis unavailable"}
	}
	ids, err := workerregistry.ActiveIDs(ctx, client)
	if err != nil {
		return DependencyStatus{Name: "worker_registry", Healthy: false, Detail: err.Error()}
	}
	if len(ids) == 0 {
		return DependencyStatus{Name: "worker_registry", Healthy: false, Detail: "no active workers"}
	}
	return DependencyStatus{Name: "worker_registry", Healthy: true, Detail: fmt.Sprintf("active_workers=%d", len(ids))}
}

func summarizeValues(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, val := range values {
		if val == "" {
			continue
		}
		normalized := strings.ToLower(val)
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		unique = append(unique, normalized)
	}
	if len(unique) == 0 {
		return "[]"
	}
	return "[" + strings.Join(unique, ",") + "]"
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

type nodeRegistry interface {
	ActiveSince(time.Duration) []nr.NodeEntry
	HealthCheck(context.Context) error
}
