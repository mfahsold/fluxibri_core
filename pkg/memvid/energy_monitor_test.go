// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memvid

import (
	"errors"
	"math"
	"testing"
	"time"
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
	if span == nil {
		t.Fatalf("expected span, got nil")
	}
	time.Sleep(5 * time.Millisecond)
	span.end("ok")
	if !gotCalled {
		t.Fatalf("reporter not invoked")
	}
	if gotOp != "build" || gotStatus != "ok" {
		t.Fatalf("unexpected reporter data: op=%s status=%s", gotOp, gotStatus)
	}
	want := float64(60) / 1_000_000.0
	if math.Abs(gotEnergy-want) > 1e-9 {
		t.Fatalf("energy mismatch: want %.9f got %.9f", want, gotEnergy)
	}
	if gotElapsed <= 0 {
		t.Fatalf("expected positive duration, got %v", gotElapsed)
	}
}

func TestEnergyMonitorHandlesWrap(t *testing.T) {
	sampler := &scriptedSampler{seq: []sampleResult{{value: 950}, {value: 20}}}
	var energy float64
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, func(_, _ string, e float64, _ time.Duration) {
		energy = e
	})
	span := monitor.begin("load")
	if span == nil {
		t.Fatalf("expected span, got nil")
	}
	span.end("ok")
	want := float64(70) / 1_000_000.0
	if math.Abs(energy-want) > 1e-9 {
		t.Fatalf("energy mismatch: want %.9f got %.9f", want, energy)
	}
}

func TestEnergyMonitorDisablesOnSamplerError(t *testing.T) {
	sampler := &scriptedSampler{seq: []sampleResult{{err: errors.New("boom")}}}
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, nil)
	if span := monitor.begin("search"); span != nil {
		t.Fatalf("expected nil span on sampler error")
	}
	if monitor.enabled.Load() {
		t.Fatalf("monitor should be disabled after sampler error")
	}
}

func TestEnergyMonitorStopsOnEndError(t *testing.T) {
	sampler := &scriptedSampler{seq: []sampleResult{{value: 10}, {err: errors.New("fail")}}}
	called := false
	monitor := newEnergyMonitorWithSampler(sampler.next, 1000, func(string, string, float64, time.Duration) {
		called = true
	})
	span := monitor.begin("search")
	if span == nil {
		t.Fatalf("expected span, got nil")
	}
	span.end("ok")
	if called {
		t.Fatalf("reporter should not run when sampler fails")
	}
	if monitor.enabled.Load() {
		t.Fatalf("monitor should be disabled after sampler failure")
	}
}
