// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package scheduler

import (
	"errors"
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

// SelectNode returns the name of a node that satisfies the requirements.
// It considers only nodes with a recent heartbeat via NodeRegistry.ActiveSince.
func SelectNode(reg *noderegistry.NodeRegistry, hw map[string]HardwareInfo, req JobRequirements) (string, error) {
	active := reg.ActiveSince(1 * time.Minute)
	for _, n := range active {
		info, ok := hw[n.Name]
		if !ok {
			continue
		}
		if info.Cores < req.MinCores {
			continue
		}
		if info.MemoryGB < req.MinMemoryGB {
			continue
		}
		if req.RequiresGPU && !info.HasGPU {
			continue
		}
		return n.Name, nil
	}
	return "", errors.New("no suitable node found")
}
