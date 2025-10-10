package warpstore

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestGPUScratchPoolAcquireRelease(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GPU Scratch Pool")
	pool := newGPUScratchPool("test", 128)
	logger.SectionEnd("Setup GPU Scratch Pool")

	logger.SectionStart("Acquire Lease")
	lease, ok := pool.tryAcquire(64, "unit")
	testutil.AssertTrue(t, ok, "expected acquire success")
	testutil.AssertNotNil(t, lease, "expected lease instance")
	testutil.AssertEqual(t, pool.inUse, int64(64), "expected inUse=64")
	logger.SectionEnd("Acquire Lease")

	logger.SectionStart("Release Lease")
	lease.Release()
	testutil.AssertEqual(t, pool.inUse, int64(0), "expected inUse=0 after release")
	logger.Success("GPU scratch pool acquire/release works correctly")
	logger.SectionEnd("Release Lease")
}

func TestGPUScratchPoolDeniedOnCapacity(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GPU Scratch Pool")
	pool := newGPUScratchPool("test", 64)
	logger.SectionEnd("Setup GPU Scratch Pool")

	logger.SectionStart("Test Oversubscription Denial")
	_, ok := pool.tryAcquire(96, "oversub")
	testutil.AssertFalse(t, ok, "expected acquire to fail when request exceeds capacity")
	logger.SectionEnd("Test Oversubscription Denial")

	logger.SectionStart("Acquire Full Capacity")
	lease, ok := pool.tryAcquire(64, "full")
	testutil.AssertTrue(t, ok, "expected acquire to succeed at capacity")
	testutil.AssertNotNil(t, lease, "expected lease instance")
	logger.SectionEnd("Acquire Full Capacity")

	logger.SectionStart("Test Exhausted Pool Denial")
	_, ok = pool.tryAcquire(1, "next")
	testutil.AssertFalse(t, ok, "expected acquire to fail when pool exhausted")
	logger.SectionEnd("Test Exhausted Pool Denial")

	logger.SectionStart("Release and Verify")
	lease.Release()
	testutil.AssertEqual(t, pool.inUse, int64(0), "expected pool to be empty after release")
	logger.Success("GPU scratch pool capacity management works correctly")
	logger.SectionEnd("Release and Verify")
}

func TestGPUScratchPoolHasCapacity(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup GPU Scratch Pool")
	pool := newGPUScratchPool("test", 128)
	logger.SectionEnd("Setup GPU Scratch Pool")

	logger.SectionStart("Check Initial Capacity")
	testutil.AssertTrue(t, pool.hasCapacity(64), "expected capacity available before reservations")
	logger.SectionEnd("Check Initial Capacity")

	logger.SectionStart("Occupy Full Pool")
	lease, ok := pool.tryAcquire(128, "occupy")
	testutil.AssertTrue(t, ok, "expected acquire to succeed")
	logger.SectionEnd("Occupy Full Pool")

	logger.SectionStart("Check Full Pool Capacity")
	testutil.AssertFalse(t, pool.hasCapacity(1), "expected capacity check to fail when pool is full")
	logger.SectionEnd("Check Full Pool Capacity")

	logger.SectionStart("Release and Verify Capacity Return")
	lease.Release()
	testutil.AssertTrue(t, pool.hasCapacity(64), "expected capacity to return after release")
	logger.Success("GPU scratch pool capacity checking works correctly")
	logger.SectionEnd("Release and Verify Capacity Return")
}
