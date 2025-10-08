// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type scriptedSampler struct {
	seq []sampleResult
	idx int
}

type sampleResult struct {
	value uint64
	err   error
}

func (s *scriptedSampler) next() (uint64, error) {
	if s.idx >= len(s.seq) {
		return 0, errors.New("no more samples")
	}
	res := s.seq[s.idx]
	s.idx++
	return res.value, res.err
}

func TestEnergyMonitorReportsValues(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	sampler := &scriptedSampler{seq: []sampleResult{{value: 10}, {value: 70}}}
	var (
		gotOp      string
		gotStatus  string
		gotEnergy  float64
		gotCalled  bool
		gotElapsed time.Duration
	)
	reporter := func(op, status string, energy float64, dur time.Duration) {
		gotCalled = true
		gotOp = op
		gotStatus = status
		gotEnergy = energy
		gotElapsed = dur
	}
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, reporter)
	span := monitor.begin("build")
	testutil.AssertTrue(t, span != nil, "expected span, got nil")
	time.Sleep(5 * time.Millisecond)
	span.end("ok")
	testutil.AssertTrue(t, gotCalled, "reporter not invoked")
	testutil.AssertEqual(t, gotOp, "build", "unexpected op")
	testutil.AssertEqual(t, gotStatus, "ok", "unexpected status")
	want := float64(60) / 1_000_000.0
	testutil.AssertTrue(t, math.Abs(gotEnergy-want) <= 1e-9, "energy mismatch")
	testutil.AssertTrue(t, gotElapsed > 0, "expected positive duration")
}

func TestEnergyMonitorHandlesWrap(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	sampler := &scriptedSampler{seq: []sampleResult{{value: 950}, {value: 20}}}
	var energy float64
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, func(_, _ string, e float64, _ time.Duration) {
		energy = e
	})
	span := monitor.begin("load")
	testutil.AssertTrue(t, span != nil, "expected span, got nil")
	span.end("ok")
	want := float64(70) / 1_000_000.0
	testutil.AssertTrue(t, math.Abs(energy-want) <= 1e-9, "energy mismatch")
}

func TestEnergyMonitorDisablesOnSamplerError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	sampler := &scriptedSampler{seq: []sampleResult{{err: errors.New("boom")}}}
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, nil)
	span := monitor.begin("search")
	testutil.AssertTrue(t, span == nil, "expected nil span on sampler error")
	testutil.AssertTrue(t, !monitor.enabled.Load(), "monitor should be disabled after sampler error")
}

func TestEnergyMonitorStopsOnEndError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	sampler := &scriptedSampler{seq: []sampleResult{{value: 10}, {err: errors.New("fail")}}}
	called := false
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, func(string, string, float64, time.Duration) {
		called = true
	})
	span := monitor.begin("search")
	testutil.AssertTrue(t, span != nil, "expected span, got nil")
	span.end("ok")
	testutil.AssertTrue(t, !called, "reporter should not run when sampler fails")
	testutil.AssertTrue(t, !monitor.enabled.Load(), "monitor should be disabled after sampler failure")
}
