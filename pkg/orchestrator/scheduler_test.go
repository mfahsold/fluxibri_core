// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	sched "github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type schedulerEnv struct {
	Registry noderegistry.Registry
	Redis    *redis.Client
}

func setupSchedulerEnv(t *testing.T) schedulerEnv {
	t.Helper()
	// Clean Redis keys to ensure test isolation
	cleanRedisForTest(t, "nodes:*", "result:*")

	dir := t.TempDir()
	reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
	t.Cleanup(func() {
		if err := reg.Close(); err != nil {
			t.Logf("closing node registry: %v", err)
		}
	})
	return schedulerEnv{Registry: reg, Redis: testRedisClient}
}

func TestSelectWorkerDefaultPrefersLowerTier(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: micro (4c/8GB) vs big (16c/64GB GPU)")
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 16, MemoryGB: 64, HasGPU: true},
	}

	logger.Step("Registering workers")
	if err := env.Registry.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:01", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}); err != nil {
		t.Fatalf("register micro failed: %v", err)
	}
	if err := env.Registry.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:02", noderegistry.NodeOptions{Tier: "big", WarmCache: true}); err != nil {
		t.Fatalf("register big failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("big")
	logger.Success("Registered 2 workers (micro, big)")

	logger.Step("Selecting worker with 'eco' energy profile")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "")
	testutil.AssertNoError(t, err, "SelectWorker should succeed")

	logger.Metric("selected_worker", node, "tier")
	testutil.AssertEqual(t, node, "micro", "Eco profile should prefer lower tier micro worker")
	logger.Success("Eco profile correctly selected lower tier: %s", node)
}

func TestSelectWorkerPerformancePrefersBigTier(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: micro (4c/8GB) vs big (16c/64GB GPU)")
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 16, MemoryGB: 64, HasGPU: true},
	}

	logger.Step("Registering workers")
	if err := env.Registry.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:03", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}); err != nil {
		t.Fatalf("register micro failed: %v", err)
	}
	if err := env.Registry.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:04", noderegistry.NodeOptions{Tier: "big", WarmCache: true}); err != nil {
		t.Fatalf("register big failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("big")
	logger.Success("Registered 2 workers (micro, big)")

	logger.Step("Selecting worker with 'performance' energy profile")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("performance"), "", "")
	testutil.AssertNoError(t, err, "SelectWorker should succeed")

	logger.Metric("selected_worker", node, "tier")
	testutil.AssertEqual(t, node, "big", "Performance profile should prefer bigger tier")
	logger.Success("Performance profile correctly selected higher tier: %s", node)
}

func TestSelectWorkerSciencePrefersGpuWithWarmCache(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: micro (4c/8GB) vs big (24c/64GB GPU)")
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"big":   {Cores: 24, MemoryGB: 64, HasGPU: true},
	}

	logger.Step("Registering workers with science model capability")
	if err := env.Registry.Register("micro", "192.168.1.2", "AA:BB:CC:DD:EE:13", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}); err != nil {
		t.Fatalf("register micro failed: %v", err)
	}
	if err := env.Registry.Register("big", "192.168.1.3", "AA:BB:CC:DD:EE:14", noderegistry.NodeOptions{Tier: "big", WarmCache: true, Models: []string{"science"}}); err != nil {
		t.Fatalf("register big failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("big")
	logger.Success("Registered 2 workers (micro, big with science model)")

	logger.Step("Selecting worker for 'science' model with 'balanced' energy profile")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("balanced"), "science", "")
	testutil.AssertNoError(t, err, "SelectWorker should succeed")

	logger.Metric("selected_worker", node, "tier")
	logger.Metric("model_requested", "science", "capability")
	testutil.AssertEqual(t, node, "big", "Science model should prefer GPU tier with model capability")
	logger.Success("Science job correctly routed to GPU tier: %s", node)
}

func TestSelectWorkerVoiceRequiresWarmCache(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: cold (4c/8GB) vs warm (4c/8GB)")
	hw := map[string]sched.HardwareInfo{
		"cold": {Cores: 4, MemoryGB: 8},
		"warm": {Cores: 4, MemoryGB: 8},
	}

	logger.Step("Registering workers: one cold, one warm with voice model")
	if err := env.Registry.Register("cold", "192.168.1.4", "AA:BB:CC:DD:EE:05", noderegistry.NodeOptions{Tier: "micro"}); err != nil {
		t.Fatalf("register cold failed: %v", err)
	}
	if err := env.Registry.Register("warm", "192.168.1.5", "AA:BB:CC:DD:EE:06", noderegistry.NodeOptions{Tier: "micro", WarmCache: true, Models: []string{"voice"}}); err != nil {
		t.Fatalf("register warm failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("cold")
	env.Registry.UpdateHeartbeat("warm")
	logger.Success("Registered 2 workers (cold no cache, warm with voice)")

	logger.Step("Selecting worker for 'voice' model with 'eco' energy profile")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "voice", "")
	testutil.AssertNoError(t, err, "SelectWorker should succeed")

	logger.Metric("selected_worker", node, "cache_state")
	logger.Metric("model_requested", "voice", "capability")
	testutil.AssertEqual(t, node, "warm", "Voice model requires warm cache for latency SLA")
	logger.Success("Voice job correctly routed to warm cache node: %s", node)
}

func TestSelectWorkerFallbackWhenPolicyFiltersAll(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: gpu (16c/64GB GPU)")
	hw := map[string]sched.HardwareInfo{
		"gpu": {Cores: 16, MemoryGB: 64, HasGPU: true},
	}

	logger.Step("Registering GPU worker without model capabilities")
	if err := env.Registry.Register("gpu", "192.168.1.6", "AA:BB:CC:DD:EE:07", noderegistry.NodeOptions{}); err != nil {
		t.Fatalf("register gpu failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("gpu")
	logger.Success("Registered 1 GPU worker without model capabilities")

	logger.Step("Requesting 'science' model with 'eco' profile (will trigger fallback)")
	logger.Debug("Worker has no 'science' model capability, expect fallback to succeed")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "science", "")
	testutil.AssertNoError(t, err, "SelectWorker should fallback gracefully")

	logger.Metric("selected_worker", node, "tier")
	logger.Metric("fallback_triggered", true, "bool")
	testutil.AssertEqual(t, node, "gpu", "Should fallback to available worker when policy filters all")
	logger.Success("Fallback succeeded, selected worker: %s", node)
}

func TestSelectWorkerHonoursActiveJobs(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: micro (4c/8GB), small (4c/8GB)")
	hw := map[string]sched.HardwareInfo{
		"micro": {Cores: 4, MemoryGB: 8},
		"small": {Cores: 4, MemoryGB: 8},
	}

	logger.Step("Registering workers")
	if err := env.Registry.Register("micro", "192.168.1.8", "AA:BB:CC:DD:EE:08", noderegistry.NodeOptions{Tier: "micro", WarmCache: true}); err != nil {
		t.Fatalf("register micro failed: %v", err)
	}
	if err := env.Registry.Register("small", "192.168.1.9", "AA:BB:CC:DD:EE:09", noderegistry.NodeOptions{Tier: "small", WarmCache: true}); err != nil {
		t.Fatalf("register small failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("micro")
	env.Registry.UpdateHeartbeat("small")
	logger.Success("Registered 2 workers (micro, small)")

	logger.Step("Registering workers in Redis and adding active job to micro")
	ctx := context.Background()
	if err := workerregistry.Register(ctx, env.Redis, "micro", workerregistry.Worker{}, time.Minute); err != nil {
		t.Fatalf("register micro worker failed: %v", err)
	}
	if err := workerregistry.Register(ctx, env.Redis, "small", workerregistry.Worker{}, time.Minute); err != nil {
		t.Fatalf("register small worker failed: %v", err)
	}
	if err := workerregistry.IncActiveJobs(ctx, env.Redis, "micro"); err != nil {
		t.Fatalf("inc active jobs failed: %v", err)
	}
	logger.Metric("micro_active_jobs", 1, "count")
	logger.Metric("small_active_jobs", 0, "count")

	logger.Step("Selecting worker with 'eco' profile (expect least busy)")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "")
	testutil.AssertNoError(t, err, "SelectWorker should succeed")

	logger.Metric("selected_worker", node, "tier")
	testutil.AssertEqual(t, node, "small", "Should select least busy worker (small with 0 jobs vs micro with 1)")
	logger.Success("Load balancing correctly selected least busy worker: %s", node)
}

func TestSelectWorkerRespectsBackendCapability(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Setting up scheduler environment")
	env := setupSchedulerEnv(t)

	logger.Step("Configuring hardware info: llama (6c/16GB), bitnet (8c/16GB)")
	hw := map[string]sched.HardwareInfo{
		"llama":  {Cores: 6, MemoryGB: 16},
		"bitnet": {Cores: 8, MemoryGB: 16},
	}

	logger.Step("Registering workers with different backend capabilities")
	if err := env.Registry.Register("llama", "192.168.1.10", "AA:BB:CC:DD:EE:10", noderegistry.NodeOptions{Tier: "small", WarmCache: true, Backends: []string{"llama"}}); err != nil {
		t.Fatalf("register llama failed: %v", err)
	}
	if err := env.Registry.Register("bitnet", "192.168.1.11", "AA:BB:CC:DD:EE:11", noderegistry.NodeOptions{Tier: "small", WarmCache: true, Backends: []string{"bitnet"}}); err != nil {
		t.Fatalf("register bitnet failed: %v", err)
	}
	env.Registry.UpdateHeartbeat("llama")
	env.Registry.UpdateHeartbeat("bitnet")
	logger.Success("Registered 2 workers (llama backend, bitnet backend)")

	logger.SectionStart("Test 1: Request Specific Backend")
	logger.Step("Requesting 'bitnet' backend with 'eco' profile")
	node, err := SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "bitnet")
	testutil.AssertNoError(t, err, "SelectWorker should succeed")

	logger.Metric("selected_worker", node, "backend")
	logger.Metric("backend_requested", "bitnet", "capability")
	testutil.AssertEqual(t, node, "bitnet", "Should select worker advertising requested backend")
	logger.Success("Backend routing succeeded: %s", node)
	logger.SectionEnd("Test 1: Request Specific Backend")

	logger.SectionStart("Test 2: Fallback for Unadvertised Backend")
	logger.Step("Requesting 'onnx' backend (not advertised by any worker)")
	logger.Debug("No worker advertises 'onnx', expect fallback to any available worker")
	node, err = SelectWorker(env.Registry, env.Redis, hw, energy.ParseProfile("eco"), "", "onnx")
	testutil.AssertNoError(t, err, "SelectWorker should fallback gracefully")

	logger.Metric("selected_worker", node, "fallback")
	logger.Metric("fallback_triggered", true, "bool")
	testutil.AssertTrue(t, node != "", "Should fallback to available worker when backend not found")
	logger.Success("Fallback succeeded, selected worker: %s", node)
	logger.SectionEnd("Test 2: Fallback for Unadvertised Backend")
}
