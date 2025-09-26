// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_pool

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
)

func TestRoundRobin(t *testing.T) {
	p := New([]llm_service.Service{NewDummy(), NewDummy()})
	first := p.Next()
	second := p.Next()
	if first == second {
		t.Errorf("expected rotation")
	}
}

func TestSkipUnhealthyService(t *testing.T) {
	a := NewDummy()
	b := NewDummy()
	c := NewDummy()
	unhealthy := map[llm_service.Service]bool{b: true}
	p := New([]llm_service.Service{a, b, c}, WithHealthCheck(func(s llm_service.Service) bool {
		return !unhealthy[s]
	}))

	first := p.Next()
	if first != a {
		t.Fatalf("expected first service a, got %v", first)
	}
	second := p.Next()
	if second != c {
		t.Fatalf("expected second service c, got %v", second)
	}
	third := p.Next()
	if third != a {
		t.Fatalf("expected rotation back to a, got %v", third)
	}
}

func TestAllUnhealthy(t *testing.T) {
	a := NewDummy()
	b := NewDummy()
	unhealthy := map[llm_service.Service]bool{a: true, b: true}
	p := New([]llm_service.Service{a, b}, WithHealthCheck(func(s llm_service.Service) bool {
		return !unhealthy[s]
	}))

	if svc := p.Next(); svc != nil {
		t.Fatalf("expected nil, got %v", svc)
	}
}
