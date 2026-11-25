// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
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

	server := &Server{
		RDB: client,
	}

	statuses := server.DependencyHealth(ctx)
	statusMap := toStatusMap(statuses)

	if !statusMap["redis"].Healthy {
		t.Fatalf("expected redis to be healthy: %#v", statuses)
	}
}

func toStatusMap(entries []DependencyStatus) map[string]DependencyStatus {
	out := make(map[string]DependencyStatus, len(entries))
	for _, entry := range entries {
		out[entry.Name] = entry
	}
	return out
}
