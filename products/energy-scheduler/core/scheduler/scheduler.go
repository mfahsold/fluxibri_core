
// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
)

// HardwareInfo describes available resources for a node.
type HardwareInfo struct {
	Cores    int
	MemoryGB int
	HasGPU   bool
}

// JobRequirements represents minimal resources for a job.
type JobRequirements struct {
	MinCores         int
	MinMemoryGB      int
	RequiresGPU      bool
	AllowedTiers     []string
	RequireWarmCache bool
	PreferredModels  []string
	PreferZone       string // Preferred availability zone for zone-aware routing (e.g., "zone-1", "us-east-1a")
}

const heartbeatWindow = time.Minute

// SelectNode returns the name of a node that satisfies the requirements.
// It considers only nodes with a recent heartbeat via NodeRegistry.ActiveSince
// and scores candidates so jobs land on the most suitable machine.
func SelectNode(reg noderegistry.Registry, hw map[string]HardwareInfo, req JobRequirements) (string, error) {
	active := reg.ActiveSince(heartbeatWindow)
	if len(active) == 0 {
		return "", errors.New("no suitable node found")
	}
	tierMap := buildTierPriority(req.AllowedTiers)
	models := normalizeList(req.PreferredModels)
	var bestName string
	bestScore := math.Inf(-1)
	now := time.Now().UnixMilli()
	windowMs := heartbeatWindow.Milliseconds()
	for _, n := range active {
		tier := strings.ToLower(strings.TrimSpace(n.Tier))
		if len(tierMap) > 0 {
			if _, ok := tierMap[tier]; !ok {
				continue
			}
		}
		if req.RequireWarmCache && !n.WarmCache {
			continue
		}
		if len(models) > 0 && !hasModelOverlap(n.Models, models) {
			continue
		}
		info, ok := hw[n.Name]
		if !ok || !meetsRequirements(info, req) {
			continue
		}
		score := suitabilityScore(info, req)
		if len(tierMap) > 0 {
			score += tierBonus(tierMap, tier)
		}
		if !req.RequireWarmCache && n.WarmCache {
			score += 0.05
		}
		if windowMs > 0 {
			score += recencyBonus(n.LastSeen, now, windowMs)
		}
		if score > bestScore {
			bestScore = score
			bestName = n.Name
		}
	}
	if bestName == "" {
		return "", errors.New("no suitable node found")
	}
	return bestName, nil
}

func meetsRequirements(info HardwareInfo, req JobRequirements) bool {
	if info.Cores < req.MinCores {
		return false
	}
	if info.MemoryGB < req.MinMemoryGB {
		return false
	}
	if req.RequiresGPU && !info.HasGPU {
		return false
	}
	return true
}

func suitabilityScore(info HardwareInfo, req JobRequirements) float64 {
	coreScore := ratioScore(info.Cores, req.MinCores)
	memScore := ratioScore(info.MemoryGB, req.MinMemoryGB)
	score := 0.6*coreScore + 0.3*memScore
	if req.RequiresGPU {
		if info.HasGPU {
			score += 2
		}
	} else if info.HasGPU {
		// Prefer to keep GPU nodes available for GPU workloads when possible.
		score -= 0.2
	}
	return score
}

func ratioScore(value, required int) float64 {
	if required <= 0 {
		return math.Log1p(float64(value))
	}
	ratio := float64(value) / float64(required)
	if ratio > 2 {
		ratio = 2
	}
	return ratio
}

func recencyBonus(lastSeen, now int64, windowMs int64) float64 {
	since := now - lastSeen
	if since <= 0 {
		return 0.1
	}
	if since > windowMs {
		since = windowMs
	}
	ratio := 1 - float64(since)/float64(windowMs)
	if ratio < 0 {
		ratio = 0
	}
	return 0.1 * ratio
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
		if _, exists := priority[t]; !exists {
			priority[t] = idx
		}
	}
	if len(priority) == 0 {
		return nil
	}
	return priority
}

func tierBonus(priority map[string]int, tier string) float64 {
	if priority == nil {
		return 0
	}
	idx, ok := priority[tier]
	if !ok {
		return 0
	}
	return float64(len(priority)-idx) * 0.05
}

func normalizeList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if vv := strings.ToLower(strings.TrimSpace(v)); vv != "" {
			if _, ok := seen[vv]; ok {
				continue
			}
			seen[vv] = struct{}{}
			out = append(out, vv)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func hasModelOverlap(nodeModels []string, required []string) bool {
	if len(required) == 0 {
		return true
	}
	if len(nodeModels) == 0 {
		return false
	}
	set := make(map[string]struct{}, len(nodeModels))
	for _, m := range nodeModels {
		mm := strings.ToLower(strings.TrimSpace(m))
		if mm != "" {
			set[mm] = struct{}{}
		}
	}
	if len(set) == 0 {
		return false
	}
	for _, req := range required {
		if _, ok := set[req]; ok {
			return true
		}
	}
	return false
}
