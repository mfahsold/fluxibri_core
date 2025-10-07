package warpstore

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

func TestShouldUseGPUWithSignals(t *testing.T) {
	mem := newStubMemvid()
	mem.allowCUDA = true

	store := &Store{
		memvidUsed: true,
		memvid:     mem,
		gpuEnabled: true,
		signalsTTL: 2 * time.Second,
		cfg:        &Config{GPUMaxInFlight: 2},
	}
	store.SetEnergyProfile(energy.NewProfile(energy.Balanced))

	store.UpdateEnergySignals(energy.Signals{
		Timestamp:      time.Now(),
		GPUUtilisation: 0.90,
	})
	if ok, reason := store.shouldUseGPU(); ok || reason != "gpu_util_high" {
		t.Fatalf("expected gpu backoff by utilisation, got ok=%v reason=%q", ok, reason)
	}

	store.UpdateEnergySignals(energy.Signals{
		Timestamp:       time.Now(),
		GPUUtilisation:  0.20,
		SystemLoadRatio: 1.10,
	})
	if ok, reason := store.shouldUseGPU(); ok || reason != "system_load_high" {
		t.Fatalf("expected gpu backoff by load, got ok=%v reason=%q", ok, reason)
	}

	store.UpdateEnergySignals(energy.Signals{
		Timestamp:      time.Now().Add(-5 * time.Second),
		GPUUtilisation: 0.99,
	})
	if ok, reason := store.shouldUseGPU(); !ok || reason != "" {
		t.Fatalf("expected stale signals to allow GPU, got ok=%v reason=%q", ok, reason)
	}

	atomic.StoreInt64(&store.gpuInFlight, 2)
	if ok, reason := store.shouldUseGPU(); ok || reason != "gpu_inflight_limit" {
		t.Fatalf("expected inflight limit to trigger, got ok=%v reason=%q", ok, reason)
	}
}
