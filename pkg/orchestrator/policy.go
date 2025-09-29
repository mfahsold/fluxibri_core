// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"strings"

	sched "github.com/mfahsold/fluxibri_core/pkg/scheduler"
)

// UseCasePolicy is an alias used by the orchestrator to describe selection
// preferences. It maps directly to scheduler.JobRequirements.
type UseCasePolicy = sched.JobRequirements

// policyFor converts an energy mode and a high-level role into a policy that
// guides worker selection. The mapping is intentionally conservative; it
// prefers tiers but rarely hard-restricts them so the caller can fall back to
// legacy selection when needed.
func policyFor(mode, role string) UseCasePolicy {
	m := strings.ToLower(strings.TrimSpace(mode))
	r := strings.ToLower(strings.TrimSpace(role))

	// Sensible defaults
	p := UseCasePolicy{
		MinCores:         1,
		MinMemoryGB:      1,
		RequiresGPU:      false,
		AllowedTiers:     nil,
		RequireWarmCache: false,
		PreferredModels:  nil,
	}

	// Tier preference by energy mode (order matters: earlier is preferred)
	switch m {
	case "eco", "power-save", "powersave":
		p.AllowedTiers = []string{"micro", "small", "big"}
	case "performance", "perf":
		p.AllowedTiers = []string{"big", "small", "micro"}
	case "balanced", "default", "":
		p.AllowedTiers = []string{"small", "micro", "big"}
	default:
		p.AllowedTiers = []string{"small", "micro", "big"}
	}

	// Role-specific tweaks. Keep requirements modest and rely on
	// selectWorkerWithPolicy to relax warm-cache when empty.
	switch r {
	case "chat", "qa", "assistant":
		p.MinCores = max(p.MinCores, 2)
		p.MinMemoryGB = max(p.MinMemoryGB, 2)
		p.RequireWarmCache = true // prefer nodes with models already loaded
	case "embed", "embedding":
		p.MinCores = max(p.MinCores, 1)
		p.MinMemoryGB = max(p.MinMemoryGB, 1)
		p.RequireWarmCache = false
	case "science", "research", "analysis":
		p.MinCores = max(p.MinCores, 8)
		p.MinMemoryGB = max(p.MinMemoryGB, 24)
		p.RequiresGPU = true
		p.RequireWarmCache = true
		p.AllowedTiers = []string{"big", "small", "micro"}
		p.PreferredModels = []string{"research", "science"}
	case "vision", "image", "multimodal", "video":
		p.MinCores = max(p.MinCores, 4)
		p.MinMemoryGB = max(p.MinMemoryGB, 8)
		p.RequiresGPU = true
		// Prefer bigger tiers first for GPU workloads
		p.AllowedTiers = []string{"big", "small", "micro"}
	case "transcribe", "stt", "voice":
		p.MinCores = max(p.MinCores, 2)
		p.MinMemoryGB = max(p.MinMemoryGB, 2)
		// Voice pipelines benefit from cache locality to avoid first-token latency
		p.RequireWarmCache = true
	}

	return p
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
