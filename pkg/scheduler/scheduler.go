package scheduler

import (
    "time"

    "github.com/mfahsold/llm_local/pkg/noderegistry"
)

// JobRequirements captures resource needs for a task.
type JobRequirements struct {
    MinMemoryGB float64
    RequiresGPU bool
}

// SelectNode returns the name of a suitable node.
// TODO: implement actual scheduling logic based on hardware info.
func SelectNode(reg *noderegistry.NodeRegistry, req JobRequirements) string {
    active := reg.ActiveSince(5 * time.Minute)
    for _, n := range active {
        info, ok := reg.GetHardwareInfo(n.Name)
        if !ok || info == nil {
            continue
        }
        if req.RequiresGPU && len(info.Gpu) == 0 {
            continue
        }
        if req.MinMemoryGB > 0 && info.TotalMemoryGb < req.MinMemoryGB {
            continue
        }
        return n.Name
    }
    return ""
}

