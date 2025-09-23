// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	sched "github.com/mfahsold/llm_local/pkg/scheduler"
	"github.com/mfahsold/llm_local/pkg/workerregistry"
)

func setupRegistry(t *testing.T) (*noderegistry.NodeRegistry, *redis.Client) {
	t.Helper()
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	reg.Register("n1", "192.168.0.2", "AA:BB:CC:DD:EE:FF")
	reg.Register("n2", "192.168.0.3", "00:11:22:33:44:55")
	reg.UpdateHeartbeat("n1")
	reg.UpdateHeartbeat("n2")
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	reg.Close()
	return reg, rdb
}

func TestSelectWorkerPerformance(t *testing.T) {
	reg, rdb := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, rdb, hw, "performance")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2, got %s", node)
	}
}

func TestSelectWorkerEco(t *testing.T) {
	reg, rdb := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, rdb, hw, "eco")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectWorkerNoCPU(t *testing.T) {
	reg, rdb := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, rdb, hw, "eco")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2, got %s", node)
	}
}

func TestSelectWorkerBalanced(t *testing.T) {
	reg, rdb := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, rdb, hw, "balanced")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1, got %s", node)
	}
}

func TestSelectWorkerPerformanceNoGPU(t *testing.T) {
	reg, rdb := setupRegistry(t)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
	}
	_, err := SelectWorker(reg, rdb, hw, "performance")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestSelectWorkerFewestJobs(t *testing.T) {
	reg, rdb := setupRegistry(t)
	ctx := context.Background()
	workerregistry.Register(ctx, rdb, "n1", workerregistry.Worker{}, 0)
	workerregistry.Register(ctx, rdb, "n2", workerregistry.Worker{}, 0)
	workerregistry.IncActiveJobs(ctx, rdb, "n1")
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 2, MemoryGB: 4, HasGPU: false},
	}
	node, err := SelectWorker(reg, rdb, hw, "eco")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n2" {
		t.Fatalf("expected n2, got %s", node)
	}
}

func TestSelectWorkerAlternatesIdle(t *testing.T) {
	reg, rdb := setupRegistry(t)
	ctx := context.Background()
	workerregistry.Register(ctx, rdb, "n1", workerregistry.Worker{}, 0)
	workerregistry.Register(ctx, rdb, "n2", workerregistry.Worker{}, 0)
	atomic.StoreUint64(&rrCounter, 0)
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 2, MemoryGB: 4, HasGPU: false},
	}
	counts := map[string]int{}
	for i := 0; i < 4; i++ {
		node, err := SelectWorker(reg, rdb, hw, "eco")
		if err != nil {
			t.Fatalf("select worker: %v", err)
		}
		if node != "n1" && node != "n2" {
			t.Fatalf("unexpected node %s", node)
		}
		counts[node]++
	}
	if counts["n1"] == 0 || counts["n2"] == 0 {
		t.Fatalf("both nodes should be selected, got %+v", counts)
	}
}

func TestSelectWorkerGPUBusyFallback(t *testing.T) {
	reg, rdb := setupRegistry(t)
	ctx := context.Background()
	if err := workerregistry.Register(ctx, rdb, "n1", workerregistry.Worker{}, 0); err != nil {
		t.Fatalf("register n1: %v", err)
	}
	if err := workerregistry.Register(ctx, rdb, "n2", workerregistry.Worker{}, 0); err != nil {
		t.Fatalf("register n2: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := workerregistry.IncActiveJobs(ctx, rdb, "n2"); err != nil {
			t.Fatalf("inc jobs: %v", err)
		}
	}
	hw := map[string]sched.HardwareInfo{
		"n1": {Cores: 2, MemoryGB: 4, HasGPU: false},
		"n2": {Cores: 8, MemoryGB: 16, HasGPU: true},
	}
	node, err := SelectWorker(reg, rdb, hw, "performance")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "n1" {
		t.Fatalf("expected n1 fallback, got %s", node)
	}
}
