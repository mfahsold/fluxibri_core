// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/backends"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	sched "github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	"github.com/redis/go-redis/v9"
)

var (
	ErrNoSuitableNode = errors.New("no suitable node found")
	ErrNoCandidates   = errors.New("no candidates")
)

// rrCounter ensures fair selection across equally idle workers.
var rrCounter uint64

// SelectWorker picks a node based on the energy profile and use-case role.
func SelectWorker(reg noderegistry.Registry, rdb *redis.Client, hw map[string]sched.HardwareInfo, profile energy.Profile, role, backend string) (string, error) {
	policy := policyFor(profile, role)
	if backend != "" {
		if node, err := selectWorkerWithPolicy(reg, rdb, hw, policy, backend); err == nil {
			return node, nil
		}
	}
	if node, err := selectWorkerWithPolicy(reg, rdb, hw, policy, ""); err == nil {
		return node, nil
	}
	return legacySelectWorker(reg, rdb, hw, profile)
}

type workerCandidate struct {
	name    string
	tierIdx int
	zone    string // Availability zone for zone-aware routing
}

func selectWorkerWithPolicy(reg noderegistry.Registry, rdb *redis.Client, hw map[string]sched.HardwareInfo, policy UseCasePolicy, backend string) (string, error) {
	priority := buildTierPriority(policy.AllowedTiers)
	models := toSet(policy.PreferredModels)
	candidates := collectCandidates(reg, hw, priority, models, policy.RequireWarmCache, policy, backend)
	if len(candidates) == 0 && policy.RequireWarmCache {
		candidates = collectCandidates(reg, hw, priority, models, false, policy, backend)
	}
	if len(candidates) == 0 && len(models) > 0 {
		candidates = collectCandidates(reg, hw, priority, nil, false, policy, backend)
	}
	if len(candidates) == 0 {
		return "", ErrNoSuitableNode
	}
	return chooseByLoadAndTier(candidates, rdb, policy.PreferZone)
}

func collectCandidates(reg noderegistry.Registry, hw map[string]sched.HardwareInfo, priority map[string]int, models map[string]struct{}, requireWarm bool, policy UseCasePolicy, backend string) []workerCandidate {
	active := reg.ActiveSince(time.Minute)
	var candidates []workerCandidate
	for _, entry := range active {
		info, ok := hw[entry.Name]
		if !ok {
			continue
		}
		if !meetsPolicy(info, entry, models, requireWarm, policy) {
			continue
		}
		if !supportsBackend(entry, backend) {
			continue
		}
		tier := strings.ToLower(strings.TrimSpace(entry.Tier))
		idx := 0
		if priority != nil {
			p, ok := priority[tier]
			if !ok {
				continue
			}
			idx = p
		}
		candidates = append(candidates, workerCandidate{
			name:    entry.Name,
			tierIdx: idx,
			zone:    entry.Zone,
		})
	}
	return candidates
}

func meetsPolicy(info sched.HardwareInfo, entry noderegistry.NodeEntry, models map[string]struct{}, requireWarm bool, policy UseCasePolicy) bool {
	if info.Cores < policy.MinCores {
		return false
	}
	if info.MemoryGB < policy.MinMemoryGB {
		return false
	}
	if policy.RequiresGPU && !info.HasGPU {
		return false
	}
	if requireWarm && !entry.WarmCache {
		return false
	}
	if len(models) > 0 && !modelMatch(entry.Models, models) {
		return false
	}
	return true
}

func supportsBackend(entry noderegistry.NodeEntry, backend string) bool {
	if backend == "" {
		return true
	}
	want := backends.Canonical(backend)
	if want == "" {
		return true
	}
	for _, b := range entry.Backends {
		if backends.Canonical(b) == want {
			return true
		}
	}
	return false
}

func buildTierPriority(tiers []string) map[string]int {
	if len(tiers) == 0 {
		return nil
	}
	priority := make(map[string]int, len(tiers))
	for idx, tier := range tiers {
		t := strings.ToLower(strings.TrimSpace(tier))
		if t == "" {
			continue
		}
		if _, ok := priority[t]; !ok {
			priority[t] = idx
		}
	}
	if len(priority) == 0 {
		return nil
	}
	return priority
}

func toSet(values []string) map[string]struct{} {
	if len(values) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(values))
	for _, v := range values {
		if vv := strings.ToLower(strings.TrimSpace(v)); vv != "" {
			set[vv] = struct{}{}
		}
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

func modelMatch(nodeModels []string, required map[string]struct{}) bool {
	if len(required) == 0 {
		return true
	}
	for _, m := range nodeModels {
		if _, ok := required[strings.ToLower(strings.TrimSpace(m))]; ok {
			return true
		}
	}
	return false
}

// filterByZone returns candidates in the specified zone.
func filterByZone(candidates []workerCandidate, zone string) []workerCandidate {
	var filtered []workerCandidate
	for _, c := range candidates {
		if c.zone == zone {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

func chooseByLoadAndTier(candidates []workerCandidate, rdb *redis.Client, preferZone string) (string, error) {
	if len(candidates) == 0 {
		return "", ErrNoCandidates
	}

	// Zone-aware filtering: prefer same-zone workers with cross-zone fallback
	if preferZone != "" {
		samezone := filterByZone(candidates, preferZone)
		if len(samezone) > 0 {
			candidates = samezone
		}
		// Fallback to cross-zone if same-zone unavailable (graceful degradation)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	names := make([]string, 0, len(candidates))
	for _, cand := range candidates {
		names = append(names, cand.name)
	}
	counts, err := workerregistry.ActiveJobCounts(ctx, rdb, names)
	if err != nil {
		counts = map[string]int{}
	}
	minJobs := math.MaxInt
	bestTier := math.MaxInt
	var ties []string
	for _, cand := range candidates {
		jobs, ok := counts[cand.name]
		if !ok {
			w, err := workerregistry.Info(ctx, rdb, cand.name)
			if err != nil {
				continue
			}
			jobs = w.ActiveJobs
		}
		switch {
		case jobs < minJobs:
			minJobs = jobs
			bestTier = cand.tierIdx
			ties = []string{cand.name}
		case jobs == minJobs && cand.tierIdx < bestTier:
			bestTier = cand.tierIdx
			ties = []string{cand.name}
		case jobs == minJobs && cand.tierIdx == bestTier:
			ties = append(ties, cand.name)
		}
	}
	if len(ties) == 0 {
		// workerregistry lookups failed; fall back to first candidate by tier ranking.
		sort.SliceStable(candidates, func(i, j int) bool {
			if candidates[i].tierIdx == candidates[j].tierIdx {
				return candidates[i].name < candidates[j].name
			}
			return candidates[i].tierIdx < candidates[j].tierIdx
		})
		return candidates[0].name, nil
	}
	if len(ties) == 1 {
		return ties[0], nil
	}
	sort.Strings(ties)
	idx := atomic.AddUint64(&rrCounter, 1) - 1
	return ties[idx%uint64(len(ties))], nil
}

// legacySelectWorker preserves the previous energy-mode behaviour as a fallback
// when policy filters yield no candidates.
func legacySelectWorker(reg noderegistry.Registry, rdb *redis.Client, hw map[string]sched.HardwareInfo, profile energy.Profile) (string, error) {
	active := reg.ActiveSince(time.Minute)
	var candidates []string
	gpuNodes := make([]string, 0, len(active))
	cpuNodes := make([]string, 0, len(active))
	for _, n := range active {
		info, ok := hw[n.Name]
		if !ok {
			continue
		}
		if info.HasGPU {
			gpuNodes = append(gpuNodes, n.Name)
		} else {
			cpuNodes = append(cpuNodes, n.Name)
		}
	}
	if profile.Mode == energy.Performance {
		candidates = append(candidates, gpuNodes...)
		if len(candidates) > 0 && len(cpuNodes) > 0 {
			allBusy := true
			for _, name := range candidates {
				w, err := workerregistry.Info(context.Background(), rdb, name)
				if err != nil {
					continue
				}
				if w.ActiveJobs < 5 {
					allBusy = false
					break
				}
			}
			if allBusy {
				candidates = cpuNodes
			}
		}
	} else {
		candidates = append(candidates, cpuNodes...)
		if len(candidates) == 0 {
			candidates = append(candidates, gpuNodes...)
		}
	}
	if len(candidates) == 0 {
		return "", ErrNoSuitableNode
	}
	names := make([]workerCandidate, 0, len(candidates))
	for _, name := range candidates {
		names = append(names, workerCandidate{name: name})
	}
	return chooseByLoadAndTier(names, rdb, "") // No zone preference for legacy fallback
}
