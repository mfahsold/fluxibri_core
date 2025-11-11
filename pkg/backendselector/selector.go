// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package backendselector

import (
	"errors"
	"fmt"
	"strings"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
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
// Selection criteria (in priority order):
//  1. Hardware requirements (GPU vs CPU based on query complexity)
//  2. Load balancing (future: select least loaded backend)
//  3. Fallback to first available backend
func (s *Selector) SelectBackend(job *pb.QueryRequest) (*config.Backend, error) {
	if s.registry == nil || len(s.registry.Backends) == 0 {
		return nil, ErrNoBackendsConfigured
	}

	// Extract query text
	queryText := job.GetQueryText()
	if queryText == "" {
		queryText = job.GetSessionId() // Fallback for empty queries
	}

	logger := logging.Logger.Sugar()

	// Strategy 1: Hardware-aware selection (GPU vs CPU)
	// Check if query suggests GPU workload (long prompts, complex reasoning)
	needsGPU := s.estimateNeedsGPU(queryText)
	if signals := job.GetEnergySignals(); signals != nil {
		mode := strings.ToLower(strings.TrimSpace(signals.GetCurrentMode()))
		battery := signals.GetBatteryPercent()
		price := signals.GetElectricityPriceEurKwh()
		solar := signals.GetSolarGenerationW()
		budget := signals.GetEnergyBudgetMws()

		downscale := (mode == "eco") ||
			(price > 0 && price >= 0.45) ||
			(battery > 0 && battery <= 20) ||
			(budget > 0 && budget <= 2000)
		upscale := (mode == "performance") ||
			(solar >= 800) ||
			(battery >= 80)

		switch {
		case downscale && !upscale:
			if needsGPU {
				logger.Infow("Energy constraints favour CPU backend",
					"mode", mode,
					"battery_percent", battery,
					"price_eur_kwh", price,
					"energy_budget_mws", budget,
					"solar_w", solar,
				)
			}
			needsGPU = false
		case upscale:
			if !needsGPU {
				logger.Infow("Energy surplus allows GPU backend",
					"mode", mode,
					"battery_percent", battery,
					"price_eur_kwh", price,
					"energy_budget_mws", budget,
					"solar_w", solar,
				)
			}
			needsGPU = true
		}
	}

	for i := range s.registry.Backends {
		backend := &s.registry.Backends[i]

		if needsGPU && strings.Contains(strings.ToLower(backend.Hardware), "gpu") {
			logger.Infow("Backend selected for GPU acceleration",
				"backend", backend.Name,
				"hardware", backend.Hardware,
				"query_length", len(queryText),
				"session_id", job.GetSessionId(),
			)
			return backend, nil
		}

		if !needsGPU && strings.Contains(strings.ToLower(backend.Hardware), "cpu") {
			logger.Infow("Backend selected for CPU efficiency",
				"backend", backend.Name,
				"hardware", backend.Hardware,
				"session_id", job.GetSessionId(),
			)
			return backend, nil
		}
	}

	// Strategy 2: Fallback to first available backend
	defaultBackend := &s.registry.Backends[0]
	logger.Infow("Backend selected as default fallback",
		"backend", defaultBackend.Name,
		"session_id", job.GetSessionId(),
	)
	return defaultBackend, nil
}

// supportsModel checks if a backend supports a specific model.
func (s *Selector) supportsModel(backend *config.Backend, model string) bool {
	if len(backend.Models) == 0 {
		// If no models specified, backend supports all models
		return true
	}

	for _, supportedModel := range backend.Models {
		// Exact match or prefix match (e.g., "llama-3" matches "llama-3-8b-instruct")
		if supportedModel == model || strings.HasPrefix(model, supportedModel) {
			return true
		}
	}
	return false
}

// estimateNeedsGPU determines if a query likely benefits from GPU acceleration.
// Heuristics:
//   - Long queries (>500 chars) → GPU
//   - Keywords suggesting complex reasoning → GPU
//   - Simple factual queries → CPU
func (s *Selector) estimateNeedsGPU(query string) bool {
	queryLower := strings.ToLower(query)

	// Long queries benefit from GPU
	if len(query) > 500 {
		return true
	}

	// Keywords suggesting complex reasoning
	complexKeywords := []string{
		"explain", "analyze", "compare", "design", "architecture",
		"algorithm", "implement", "code", "debug", "optimize",
		"strategy", "plan", "reasoning", "why", "how does",
	}

	for _, keyword := range complexKeywords {
		if strings.Contains(queryLower, keyword) {
			return true
		}
	}

	// Simple queries can use CPU
	return false
}

// GetAvailableBackends returns all registered backends.
func (s *Selector) GetAvailableBackends() []config.Backend {
	if s.registry == nil {
		return []config.Backend{}
	}
	return s.registry.Backends
}

// GetBackendByName retrieves a specific backend by name.
func (s *Selector) GetBackendByName(name string) (*config.Backend, error) {
	for i := range s.registry.Backends {
		if s.registry.Backends[i].Name == name {
			return &s.registry.Backends[i], nil
		}
	}
	return nil, fmt.Errorf("backend '%s' not found in registry", name)
}
