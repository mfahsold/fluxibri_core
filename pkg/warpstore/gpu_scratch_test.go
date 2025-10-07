package warpstore

import "testing"

func TestGPUScratchPoolAcquireRelease(t *testing.T) {
	pool := newGPUScratchPool("test", 128)

	lease, ok := pool.tryAcquire(64, "unit")
	if !ok {
		t.Fatalf("expected acquire success")
	}
	if lease == nil {
		t.Fatalf("expected lease instance")
	}
	if pool.inUse != 64 {
		t.Fatalf("expected inUse=64, got %d", pool.inUse)
	}

	lease.Release()
	if pool.inUse != 0 {
		t.Fatalf("expected inUse=0 after release, got %d", pool.inUse)
	}
}

func TestGPUScratchPoolDeniedOnCapacity(t *testing.T) {
	pool := newGPUScratchPool("test", 64)

	if _, ok := pool.tryAcquire(96, "oversub"); ok {
		t.Fatalf("expected acquire to fail when request exceeds capacity")
	}

	lease, ok := pool.tryAcquire(64, "full")
	if !ok || lease == nil {
		t.Fatalf("expected acquire to succeed at capacity")
	}

	if _, ok := pool.tryAcquire(1, "next"); ok {
		t.Fatalf("expected acquire to fail when pool exhausted")
	}

	lease.Release()
	if pool.inUse != 0 {
		t.Fatalf("expected pool to be empty after release, got %d", pool.inUse)
	}
}

func TestGPUScratchPoolHasCapacity(t *testing.T) {
	pool := newGPUScratchPool("test", 128)
	if !pool.hasCapacity(64) {
		t.Fatalf("expected capacity available before reservations")
	}
	lease, ok := pool.tryAcquire(128, "occupy")
	if !ok {
		t.Fatalf("expected acquire to succeed")
	}
	if pool.hasCapacity(1) {
		t.Fatalf("expected capacity check to fail when pool is full")
	}
	lease.Release()
	if !pool.hasCapacity(64) {
		t.Fatalf("expected capacity to return after release")
	}
}
