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

func TestActiveJobCounts(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := context.Background()

	if err := Register(ctx, rdb, "n1", Worker{ModelClass: "phi", Addr: "1"}, 0); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := Register(ctx, rdb, "n2", Worker{ModelClass: "phi", Addr: "2"}, 0); err != nil {
		t.Fatalf("register n2: %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := IncActiveJobs(ctx, rdb, "n1"); err != nil {
			t.Fatalf("inc n1: %v", err)
		}
	}
	if err := IncActiveJobs(ctx, rdb, "n2"); err != nil {
		t.Fatalf("inc n2: %v", err)
	}
	if err := DecActiveJobs(ctx, rdb, "n2"); err != nil {
		t.Fatalf("dec n2: %v", err)
	}

	counts, err := ActiveJobCounts(ctx, rdb, []string{"n1", "n2", "missing"})
	if err != nil {
		t.Fatalf("active job counts: %v", err)
	}
	if counts["n1"] != 3 {
		t.Fatalf("expected n1=3, got %d", counts["n1"])
	}
	if val, ok := counts["n2"]; !ok || val != 0 {
		t.Fatalf("expected n2=0 present, got %d (present=%v)", val, ok)
	}
	if _, ok := counts["missing"]; ok {
		t.Fatalf("expected missing worker to be absent, got %v", counts["missing"])
	}
}
