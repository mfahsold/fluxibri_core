package llm_pool

import "github.com/mfahsold/llm_local/pkg/llm_service"

// DummyService returns a predictable token for tests.
type DummyService struct{}

func (d *DummyService) Generate(_ string, _ int, cb func(string) bool) error {
	cb("dummy")
	return nil
}

func (d *DummyService) Embed(string) ([]float64, error) { return []float64{0}, nil }
func (d *DummyService) Close() error                    { return nil }

// NewDummy provides an llm_service.Service implementation for tests.
func NewDummy() llm_service.Service { return &DummyService{} }
