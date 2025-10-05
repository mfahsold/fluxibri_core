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
	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	sched "github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
)

type schedulerEnv struct {
	Registry noderegistry.Registry
	Redis    *redis.Client
}

func setupSchedulerEnv(t *testing.T) schedulerEnv {
	t.Helper()
	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		reg.Close()
		rdb.Close()
		mr.Close()
	})
	return schedulerEnv{Registry: reg, Redis: rdb}
}

func TestSelectWorkerDefaultPrefersLowerTier(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 16, MemoryGB: 64, HasGPU: true},
	}
	env.Registry.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:01", noderegistry.NodeOptions{Tier: "micro", WarmCache: true})
	env.Registry.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:02", noderegistry.NodeOptions{Tier: "big", WarmCache: true})
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("big")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "micro" {
		t.Fatalf("expected micro tier, got %s", node)
	}
}

func TestSelectWorkerPerformancePrefersBigTier(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 16, MemoryGB: 64, HasGPU: true},
	}
	env.Registry.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:03", noderegistry.NodeOptions{Tier: "micro", WarmCache: true})
	env.Registry.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:04", noderegistry.NodeOptions{Tier: "big", WarmCache: true})
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("big")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("performance"), "", "")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "big" {
		t.Fatalf("expected big tier, got %s", node)
	}
}

func TestSelectWorkerSciencePrefersGpuWithWarmCache(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 24, MemoryGB: 64, HasGPU: true},
	}
	env.Registry.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:13", noderegistry.NodeOptions{Tier: "micro", WarmCache: true})
	env.Registry.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:14", noderegistry.NodeOptions{Tier: "big", WarmCache: true, Models: []string{"science"}})
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("big")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("balanced"), "science", "")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "big" {
		t.Fatalf("expected science job on gpu tier, got %s", node)
	}
}

func TestSelectWorkerVoiceRequiresWarmCache(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"cold": {Cores: 4, MemoryGB: 8},
		"warm": {Cores: 4, MemoryGB: 8},
	}
	env.Registry.Register("cold", "192.168.1.4", "AA:BB:CC:DD:EE:05", noderegistry.NodeOptions{Tier: "micro"})
	env.Registry.Register("warm", "192.168.1.5", "AA:BB:CC:DD:EE:06", noderegistry.NodeOptions{Tier: "micro", WarmCache: true, Models: []string{"voice"}})
	env.Registry.UpdateHeartbeat("cold")
	env.Registry.UpdateHeartbeat("warm")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "voice", "")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "warm" {
		t.Fatalf("expected warm node, got %s", node)
	}
}

func TestSelectWorkerFallbackWhenPolicyFiltersAll(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"gpu": {Cores: 16, MemoryGB: 64, HasGPU: true},
	}
	env.Registry.Register("gpu", "192.168.1.6", "AA:BB:CC:DD:EE:07", noderegistry.NodeOptions{})
	env.Registry.UpdateHeartbeat("gpu")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "science", "")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "gpu" {
		t.Fatalf("expected fallback node, got %s", node)
	}
}

func TestSelectWorkerHonoursActiveJobs(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"small": {Cores: 4, MemoryGB: 8},
	}
	env.Registry.Register("micro", "192.168.1.8", "AA:BB:CC:DD:EE:08", noderegistry.NodeOptions{Tier: "micro", WarmCache: true})
	env.Registry.Register("small", "192.168.1.9", "AA:BB:CC:DD:EE:09", noderegistry.NodeOptions{Tier: "small", WarmCache: true})
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("small")
	ctx := context.Background()
	workerregistry.Register(ctx, env.Redis, "micro", workerregistry.Worker{}, time.Minute)
	workerregistry.Register(ctx, env.Redis, "small", workerregistry.Worker{}, time.Minute)
	workerregistry.IncActiveJobs(ctx, env.Redis, "micro")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "small" {
		t.Fatalf("expected least busy node, got %s", node)
	}
}

func TestSelectWorkerRespectsBackendCapability(t *testing.T) {
	env := setupSchedulerEnv(t)
	hw := map[string]sched.HardwareInfo{
		"llama":  {Cores: 6, MemoryGB: 16},
		"bitnet": {Cores: 8, MemoryGB: 16},
	}
	env.Registry.Register("llama", "192.168.1.10", "AA:BB:CC:DD:EE:10", noderegistry.NodeOptions{Tier: "small", WarmCache: true, Backends: []string{"llama"}})
	env.Registry.Register("bitnet", "192.168.1.11", "AA:BB:CC:DD:EE:11", noderegistry.NodeOptions{Tier: "small", WarmCache: true, Backends: []string{"bitnet"}})
	env.Registry.UpdateHeartbeat("llama")
	env.Registry.UpdateHeartbeat("bitnet")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "bitnet")
	if err != nil {
		t.Fatalf("select worker: %v", err)
	}
	if node != "bitnet" {
		t.Fatalf("expected bitnet backend node, got %s", node)
	}
	// request a backend that no node advertises; expect fallback to succeed
	node, err = SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "onnx")
	if err != nil {
		t.Fatalf("select worker fallback: %v", err)
	}
	if node == "" {
		t.Fatalf("expected fallback node, got empty")
	}
}
