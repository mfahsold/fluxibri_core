// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package workerregistry

import (
	"context"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRegisterAndHeartbeat(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := context.Background()

	if err := Register(ctx, rdb, "n1", Worker{ModelClass: "phi", Addr: "1"}, time.Second); err != nil {
		t.Fatalf("register: %v", err)
	}
	w, err := Info(ctx, rdb, "n1")
	if err != nil || w.ModelClass != "phi" || w.Status != "idle" {
		t.Fatalf("info after register: %+v err=%v", w, err)
	}
	if err := Heartbeat(ctx, rdb, "n1", time.Second); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	ttl, err := rdb.TTL(ctx, "nodes:n1").Result()
	if err != nil {
		t.Fatalf("ttl: %v", err)
	}
	if ttl <= 0 {
		t.Fatalf("expected ttl >0, got %v", ttl)
	}

	if err := IncActiveJobs(ctx, rdb, "n1"); err != nil {
		t.Fatalf("inc jobs: %v", err)
	}
	w, _ = Info(ctx, rdb, "n1")
	if w.ActiveJobs != 1 {
		t.Fatalf("expected 1 job, got %d", w.ActiveJobs)
	}
	if err := DecActiveJobs(ctx, rdb, "n1"); err != nil {
		t.Fatalf("dec jobs: %v", err)
	}
	w, _ = Info(ctx, rdb, "n1")
	if w.ActiveJobs != 0 {
		t.Fatalf("expected 0 jobs, got %d", w.ActiveJobs)
	}
}
