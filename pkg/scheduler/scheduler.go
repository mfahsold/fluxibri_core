// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"errors"
	"math"
	"time"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
)

// HardwareInfo describes available resources for a node.
type HardwareInfo struct {
	Cores    int
	MemoryGB int
	HasGPU   bool
}

// JobRequirements represents minimal resources for a job.
type JobRequirements struct {
	MinCores    int
	MinMemoryGB int
	RequiresGPU bool
}

const heartbeatWindow = time.Minute

// SelectNode returns the name of a node that satisfies the requirements.
// It considers only nodes with a recent heartbeat via NodeRegistry.ActiveSince
// and scores candidates so jobs land on the most suitable machine.
func SelectNode(reg *noderegistry.NodeRegistry, hw map[string]HardwareInfo, req JobRequirements) (string, error) {
	active := reg.ActiveSince(heartbeatWindow)
	if len(active) == 0 {
		return "", errors.New("no suitable node found")
	}
	var bestName string
	bestScore := math.Inf(-1)
	now := time.Now().UnixMilli()
	windowMs := heartbeatWindow.Milliseconds()
	for _, n := range active {
		info, ok := hw[n.Name]
		if !ok || !meetsRequirements(info, req) {
			continue
		}
		score := suitabilityScore(info, req)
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
