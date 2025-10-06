package warpstore

import (
	"context"
	"sync"
	"testing"
	"time"
)

type fakePCA struct {
	mu      sync.Mutex
	suggest bool
	stats   StreamingPCAStats
}

func (f *fakePCA) ShouldSuggestRebuild(time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.suggest
}

func (f *fakePCA) Stats() StreamingPCAStats {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stats
}

func (f *fakePCA) setSuggest(v bool) {
	f.mu.Lock()
	f.suggest = v
	f.mu.Unlock()
}

func TestPCARebuildMonitorTriggersOnceWithCooldown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	src := &fakePCA{suggest: true}
	var mu sync.Mutex
	count := 0

	monitor := newPCARebuildMonitor(src, 0, 5*time.Millisecond, 200*time.Millisecond, func(context.Context, StreamingPCAStats) {
		mu.Lock()
		count++
		mu.Unlock()
		src.setSuggest(false)
	})
	monitor.start(ctx)
	time.Sleep(30 * time.Millisecond)
	monitor.stop()

	if count != 1 {
		t.Fatalf("expected single trigger, got %d", count)
	}
}

func TestPCARebuildMonitorUpdateSource(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := &fakePCA{suggest: false}
	second := &fakePCA{suggest: true, stats: StreamingPCAStats{YVarianceRatio: 0.7}}

	var mu sync.Mutex
	count := 0

	monitor := newPCARebuildMonitor(first, 0, 5*time.Millisecond, 200*time.Millisecond, func(context.Context, StreamingPCAStats) {
		mu.Lock()
		count++
		mu.Unlock()
	})
	monitor.start(ctx)

	time.Sleep(20 * time.Millisecond)
	monitor.updateSource(second)

	time.Sleep(30 * time.Millisecond)
	monitor.stop()

	if count == 0 {
		t.Fatalf("expected trigger after swapping source")
	}
}
