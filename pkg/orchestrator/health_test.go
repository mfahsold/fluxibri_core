// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	nr "github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	"github.com/redis/go-redis/v9"
)

func TestDependencyHealthStatuses(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.NewMiniRedis()
	if err := mr.Start(); err != nil {
		t.Fatalf("start miniredis: %v", err)
	}
	defer mr.Close()

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() {
		if err := client.Close(); err != nil {
			t.Logf("closing redis client: %v", err)
		}
	}()

	tmp := t.TempDir()
	registry := nr.NewWithHardware(filepath.Join(tmp, "nodes.yaml"), filepath.Join(tmp, "hardware.yaml"))
	defer func() {
		if err := registry.Close(); err != nil {
			t.Logf("closing node registry: %v", err)
		}
	}()

	server := &Server{
		RDB:      client,
		Registry: registry,
	}

	statuses := server.DependencyHealth(ctx)
	statusMap := toStatusMap(statuses)

	if !statusMap["redis"].Healthy {
		t.Fatalf("expected redis to be healthy: %#v", statuses)
	}
	if statusMap["node_registry"].Healthy {
		t.Fatalf("expected node_registry to be unhealthy when no nodes registered")
	}
	if statusMap["worker_registry"].Healthy {
		t.Fatalf("expected worker_registry to be unhealthy when no workers registered")
	}

	// Register a node and send its heartbeat so ActiveSince returns it.
	if err := registry.Register("node-small", "10.10.0.11", "", nr.NodeOptions{Tier: "small"}); err != nil {
		t.Fatalf("register node: %v", err)
	}
	if ok := registry.UpdateHeartbeat("node-small"); !ok {
		t.Fatalf("expected heartbeat update to succeed")
	}

	// Register matching worker inside Redis-backed registry.
	if err := workerregistry.Register(ctx, client, "worker-small", workerregistry.Worker{
		ModelClass: "llama",
		Addr:       "10.10.0.11:9100",
		Tier:       "small",
	}, time.Minute); err != nil {
		t.Fatalf("register worker: %v", err)
	}

	statuses = server.DependencyHealth(ctx)
	statusMap = toStatusMap(statuses)

	for name, entry := range statusMap {
		if !entry.Healthy {
			t.Fatalf("expected %s to be healthy after registration: %+v", name, statuses)
		}
	}
}

func toStatusMap(entries []DependencyStatus) map[string]DependencyStatus {
	out := make(map[string]DependencyStatus, len(entries))
	for _, entry := range entries {
		out[entry.Name] = entry
	}
	return out
}
