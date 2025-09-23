// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"errors"
	"math"
	"sort"
	"sync/atomic"
	"time"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	sched "github.com/mfahsold/llm_local/pkg/scheduler"
	"github.com/mfahsold/llm_local/pkg/workerregistry"
	"github.com/redis/go-redis/v9"
)

// rrCounter ensures fair selection across equally idle workers.
var rrCounter uint64

// SelectWorker picks a node based on the energy mode.
// In performance mode a GPU node is preferred. Other modes
// try CPU nodes first and fall back to any active node.
func SelectWorker(reg *noderegistry.NodeRegistry, rdb *redis.Client, hw map[string]sched.HardwareInfo, mode string) (string, error) {
	active := reg.ActiveSince(1 * time.Minute)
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

	if mode == "performance" {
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
		return "", errors.New("no suitable node found")
	}
	minJobs := math.MaxInt
	var ties []string
	for _, name := range candidates {
		w, err := workerregistry.Info(context.Background(), rdb, name)
		if err != nil {
			continue
		}
		switch {
		case w.ActiveJobs < minJobs:
			minJobs = w.ActiveJobs
			ties = []string{name}
		case w.ActiveJobs == minJobs:
			ties = append(ties, name)
		}
	}
	if len(ties) == 0 {
		return candidates[0], nil
	}
	if len(ties) == 1 {
		return ties[0], nil
	}
	sort.Strings(ties)
	idx := atomic.AddUint64(&rrCounter, 1) - 1
	return ties[idx%uint64(len(ties))], nil
}
