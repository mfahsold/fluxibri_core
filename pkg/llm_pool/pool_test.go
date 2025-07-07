package llm_pool

import (
	"testing"

	"github.com/mfahsold/llm_local/pkg/llm_service"
)

func TestRoundRobin(t *testing.T) {
	p := New([]llm_service.Service{NewDummy(), NewDummy()})
	first := p.Next()
	second := p.Next()
	if first == second {
		t.Errorf("expected rotation")
	}
}
