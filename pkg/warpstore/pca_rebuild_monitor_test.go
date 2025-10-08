package warpstore

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Monitor")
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
	logger.SectionEnd("Setup Monitor")

	logger.SectionStart("Wait for Trigger")
	time.Sleep(30 * time.Millisecond)
	monitor.stop()
	logger.SectionEnd("Wait for Trigger")

	logger.SectionStart("Validate Results")
	testutil.AssertEqual(t, 1, count, "trigger count")
	logger.Success("Monitor triggered exactly once as expected")
	logger.SectionEnd("Validate Results")
}

func TestPCARebuildMonitorUpdateSource(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Monitor")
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
	logger.SectionEnd("Setup Monitor")

	logger.SectionStart("Update Source")
	time.Sleep(20 * time.Millisecond)
	monitor.updateSource(second)
	logger.SectionEnd("Update Source")

	logger.SectionStart("Wait for Trigger")
	time.Sleep(30 * time.Millisecond)
	monitor.stop()
	logger.SectionEnd("Wait for Trigger")

	logger.SectionStart("Validate Results")
	testutil.AssertTrue(t, count > 0, "expected trigger after swapping source")
	logger.Success("Source update triggered rebuild as expected")
	logger.SectionEnd("Validate Results")
}
