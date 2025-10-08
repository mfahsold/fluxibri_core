package warpstore

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestShouldUseGPUWithSignals(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Store with GPU Signals")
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
	logger.SectionEnd("Setup Store with GPU Signals")

	logger.SectionStart("Test GPU Backoff by Utilisation")
	store.UpdateEnergySignals(energy.Signals{
		Timestamp:      time.Now(),
		GPUUtilisation: 0.90,
	})
	ok, reason := store.shouldUseGPU()
	testutil.AssertFalse(t, ok, "expected GPU backoff by utilisation")
	testutil.AssertEqual(t, "gpu_util_high", reason, "expected gpu_util_high reason")
	logger.SectionEnd("Test GPU Backoff by Utilisation")

	logger.SectionStart("Test GPU Backoff by Load")
	store.UpdateEnergySignals(energy.Signals{
		Timestamp:       time.Now(),
		GPUUtilisation:  0.20,
		SystemLoadRatio: 1.10,
	})
	ok, reason = store.shouldUseGPU()
	testutil.AssertFalse(t, ok, "expected GPU backoff by load")
	testutil.AssertEqual(t, "system_load_high", reason, "expected system_load_high reason")
	logger.SectionEnd("Test GPU Backoff by Load")

	logger.SectionStart("Test Stale Signals Allow GPU")
	store.UpdateEnergySignals(energy.Signals{
		Timestamp:      time.Now().Add(-5 * time.Second),
		GPUUtilisation: 0.99,
	})
	ok, reason = store.shouldUseGPU()
	testutil.AssertTrue(t, ok, "expected stale signals to allow GPU")
	testutil.AssertEqual(t, "", reason, "expected empty reason for stale signals")
	logger.SectionEnd("Test Stale Signals Allow GPU")

	logger.SectionStart("Test Inflight Limit")
	atomic.StoreInt64(&store.gpuInFlight, 2)
	ok, reason = store.shouldUseGPU()
	testutil.AssertFalse(t, ok, "expected inflight limit to trigger")
	testutil.AssertEqual(t, "gpu_inflight_limit", reason, "expected gpu_inflight_limit reason")
	logger.Success("GPU usage decision logic works correctly")
	logger.SectionEnd("Test Inflight Limit")
}
