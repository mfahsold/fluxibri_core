package llm_service

import (
	"strings"
	"testing"
	"time"
)

type echoSvc struct{}

func (echoSvc) Generate(p string, _ int, cb func(string) bool) error {
	for _, tok := range strings.Split(p, " ") {
		cb(tok + " ")
	}
	return nil
}
func (echoSvc) Embed(string) ([]float64, error) { return nil, nil }
func (echoSvc) Close() error                    { return nil }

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
	w := NewWorker(echoSvc{})
	w.Start()

	done := make(chan string)
	go func() { done <- w.Submit("bye") }()
	time.Sleep(1 * time.Millisecond)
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
