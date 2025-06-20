package orchestrator

import (
	"time"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	sched "github.com/mfahsold/llm_local/pkg/scheduler"
)

// SelectWorker picks a node based on the energy mode.
// In performance mode a GPU node is preferred. Other modes
// try CPU nodes first and fall back to any active node.
func SelectWorker(reg *noderegistry.NodeRegistry, hw map[string]sched.HardwareInfo, mode string) (string, error) {
	if mode == "performance" {
		return sched.SelectNode(reg, hw, sched.JobRequirements{RequiresGPU: true})
	}
	active := reg.ActiveSince(1 * time.Minute)
	for _, n := range active {
		info, ok := hw[n.Name]
		if !ok || info.HasGPU {
			continue
		}
		return n.Name, nil
	}
	return sched.SelectNode(reg, hw, sched.JobRequirements{})
}
