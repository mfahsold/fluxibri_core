package llm_service

import (
	"strings"
	"testing"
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
}
