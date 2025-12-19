// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type echoSvc struct{}

func (echoSvc) Generate(_ context.Context, p string, _ GenerateOptions, cb func(string) bool) error {
	for _, tok := range strings.Split(p, " ") {
		cb(tok + " ")
	}
	return nil
}
func (echoSvc) Embed(string) ([]float64, error) { return nil, nil }
func (echoSvc) Close() error                    { return nil }
func (echoSvc) GetLastMetrics() *TokenMetrics   { return nil }

type echoSvcSignal struct{ startCh chan struct{} }

func (e echoSvcSignal) Generate(ctx context.Context, p string, opts GenerateOptions, cb func(string) bool) error {
	close(e.startCh)
	return echoSvc{}.Generate(ctx, p, opts, cb)
}
func (e echoSvcSignal) Embed(s string) ([]float64, error) { return nil, nil }
func (e echoSvcSignal) Close() error                      { return nil }
func (e echoSvcSignal) GetLastMetrics() *TokenMetrics     { return nil }

func TestWorkerSubmit(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create and Start Worker")
	w := NewWorker(echoSvc{})
	w.Start()
	logger.SectionEnd("Create and Start Worker")

	logger.SectionStart("Submit Work to Worker")
	res := w.Submit("hi there")
	testutil.AssertEqual(t, res, "hi there ", "worker should return echoed result")
	logger.Success("Worker processed submission correctly")
	logger.SectionEnd("Submit Work to Worker")

	logger.SectionStart("Stop Worker")
	w.Stop()
	w.Wait()
	logger.Success("Worker stopped cleanly")
	logger.SectionEnd("Stop Worker")
}

func TestWorkerStop(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Worker with Signal Service")
	startCh := make(chan struct{})
	w := NewWorker(echoSvcSignal{startCh: startCh})
	w.Start()
	logger.SectionEnd("Create Worker with Signal Service")

	logger.SectionStart("Submit Work and Stop Worker")
	done := make(chan string)
	go func() { done <- w.Submit("bye") }()
	<-startCh
	w.Stop()
	logger.SectionEnd("Submit Work and Stop Worker")

	logger.SectionStart("Verify Result Returned")
	select {
	case res := <-done:
		testutil.AssertEqual(t, res, "bye ", "worker should return result after stop")
		logger.Success("Worker returned result correctly after stop")
	case <-time.After(10 * time.Millisecond):
		testutil.AssertTrue(t, false, "worker should return result within timeout")
	}
	logger.SectionEnd("Verify Result Returned")

	logger.SectionStart("Verify Worker Goroutine Exits")
	waitDone := make(chan struct{})
	go func() { w.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
		logger.Success("Worker goroutine exited cleanly")
	case <-time.After(50 * time.Millisecond):
		testutil.AssertTrue(t, false, "worker goroutine should exit within timeout")
	}
	logger.SectionEnd("Verify Worker Goroutine Exits")
}

func TestWorkerStopWithoutStart(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Create Worker Without Starting")
	w := NewWorker(echoSvc{})
	logger.SectionEnd("Create Worker Without Starting")

	logger.SectionStart("Stop Worker Without Start")
	w.Stop()
	logger.Success("Worker stopped without error")
	logger.SectionEnd("Stop Worker Without Start")

	logger.SectionStart("Verify Worker Goroutine Exits")
	waitDone := make(chan struct{})
	go func() { w.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
		logger.Success("Worker goroutine exited cleanly")
	case <-time.After(50 * time.Millisecond):
		testutil.AssertTrue(t, false, "worker goroutine should exit within timeout")
	}
	logger.SectionEnd("Verify Worker Goroutine Exits")
}
