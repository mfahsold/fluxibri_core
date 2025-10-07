// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage backendselector

//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backendselector

import (
	"errors"
	"fmt"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

var (
	// ErrNoBackendsConfigured is returned when the backend registry is empty.
	ErrNoBackendsConfigured = errors.New("no backends configured in the registry")
	// ErrNoSuitableBackendFound is returned when no backend matches the job requirements.
	ErrNoSuitableBackendFound = errors.New("no suitable backend found for the job")
)

// Selector provides a strategy for choosing an appropriate backend for a given job.
type Selector struct {
	registry *config.BackendRegistry
}

// New creates a new backend selector.
func New(registry *config.BackendRegistry) (*Selector, error) {
	if registry == nil || len(registry.Backends) == 0 {
		return nil, ErrNoBackendsConfigured
	}
	return &Selector{registry: registry}, nil
}

// SelectBackend chooses the best backend for the given job request.
// This is a placeholder implementation that currently returns the first available backend.
// Future implementations will incorporate more sophisticated logic based on job
// requirements (e.g., model, hardware) and backend status (e.g., load, health).
func (s *Selector) SelectBackend(job *pb.QueryRequest) (*config.Backend, error) {
	if s.registry == nil || len(s.registry.Backends) == 0 {
		return nil, ErrNoBackendsConfigured
	}

	// Placeholder logic: always select the first backend.
	// TODO: Implement actual selection logic based on job.Model, job.HardwareRequirements, etc.
	selectedBackend := s.registry.Backends[0]

	fmt.Printf("Selected backend '%s' for job %s\n", selectedBackend.Name, job.GetSessionId())

	return &selectedBackend, nil
}
