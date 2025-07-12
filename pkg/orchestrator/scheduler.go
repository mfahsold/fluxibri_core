package orchestrator

import (
	"errors"
	"time"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	sched "github.com/mfahsold/llm_local/pkg/scheduler"
)

var errNoNode = errors.New("no suitable node found")

// SelectWorker picks a node based on the energy mode.
// In performance mode a GPU node is preferred. Other modes
// try CPU nodes first and fall back to any active node.
func SelectWorker(reg *noderegistry.NodeRegistry, hw map[string]sched.HardwareInfo, mode string) (string, error) {
	active := reg.ActiveSince(1 * time.Minute)
	var best string
	bestLoad := int(^uint(0) >> 1) // max int
	check := func(name string) {
		load := reg.ActiveCount(name)
		if load < bestLoad {
			bestLoad = load
			best = name
		}
	}

	if mode == "performance" {
		found := false
		for _, n := range active {
			info, ok := hw[n.Name]
			if !ok || !info.HasGPU {
				continue
			}
			check(n.Name)
			found = true
		}
		if found {
			return best, nil
		}
		return "", errNoNode
	}

	found := false
	for _, n := range active {
		info, ok := hw[n.Name]
		if !ok || info.HasGPU {
			continue
		}
		check(n.Name)
		found = true
	}
	if found {
		return best, nil
	}
	for _, n := range active {
		check(n.Name)
		found = true
	}
	if found {
		return best, nil
	}
	return "", errNoNode
}
