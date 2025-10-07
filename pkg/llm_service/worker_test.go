// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

import (
	"context"
	"strings"
	"testing"
	"time"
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
	w := NewWorker(echoSvc{})
	w.Start()
	res := w.Submit("hi there")
	if res != "hi there " {
		t.Fatalf("unexpected result: %q", res)
	}
	w.Stop()
	// Stop already waits for shutdown, so Wait should return immediately
	w.Wait()
}

func TestWorkerStop(t *testing.T) {
	startCh := make(chan struct{})
	w := NewWorker(echoSvcSignal{startCh: startCh})
	w.Start()

	done := make(chan string)
	go func() { done <- w.Submit("bye") }()
	<-startCh
	w.Stop()

	select {
	case res := <-done:
		if res != "bye " {
			t.Fatalf("unexpected result: %q", res)
		}
	case <-time.After(10 * time.Millisecond):
		t.Fatalf("worker did not return result")
	}

	waitDone := make(chan struct{})
	go func() { w.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
	case <-time.After(50 * time.Millisecond):
		t.Fatalf("worker goroutine did not exit")
	}
}

func TestWorkerStopWithoutStart(t *testing.T) {
	w := NewWorker(echoSvc{})
	w.Stop()

	waitDone := make(chan struct{})
	go func() { w.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
	case <-time.After(50 * time.Millisecond):
		t.Fatalf("worker goroutine did not exit")
	}
}
