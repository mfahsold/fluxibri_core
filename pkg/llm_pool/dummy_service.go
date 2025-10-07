// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_pool

import (
	"context"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
)

// DummyService returns predictable output for tests.
// The struct carries an id so each instance has a unique address.
type DummyService struct{ id int }

var (
	dummyMu sync.Mutex
	dummyID int
)

func (d *DummyService) Generate(_ context.Context, _ string, _ llm_service.GenerateOptions, cb func(string) bool) error {
	cb("dummy")
	return nil
}

func (d *DummyService) Embed(string) ([]float64, error)           { return []float64{0}, nil }
func (d *DummyService) Close() error                              { return nil }
func (d *DummyService) GetLastMetrics() *llm_service.TokenMetrics { return nil }

// NewDummy provides an llm_service.Service implementation for tests.
// Each call returns a distinct instance so round-robin tests work reliably.
func NewDummy() llm_service.Service {
	dummyMu.Lock()
	defer dummyMu.Unlock()
	dummyID++
	return &DummyService{id: dummyID}
}
