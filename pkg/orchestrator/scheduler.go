package orchestrator

import (
	"context"
	"errors"
	"time"

	"github.com/mfahsold/llm_local/pkg/noderegistry"
	sched "github.com/mfahsold/llm_local/pkg/scheduler"
	"github.com/mfahsold/llm_local/pkg/workerregistry"
	"github.com/redis/go-redis/v9"
)

// SelectWorker picks a node based on the energy mode.
// In performance mode a GPU node is preferred. Other modes
// try CPU nodes first and fall back to any active node.
func SelectWorker(reg *noderegistry.NodeRegistry, rdb *redis.Client, hw map[string]sched.HardwareInfo, mode string) (string, error) {
	active := reg.ActiveSince(1 * time.Minute)
	var candidates []string
	if mode == "performance" {
		for _, n := range active {
			info, ok := hw[n.Name]
			if !ok || !info.HasGPU {
				continue
			}
			candidates = append(candidates, n.Name)
		}
	} else {
		for _, n := range active {
			info, ok := hw[n.Name]
			if ok && !info.HasGPU {
				candidates = append(candidates, n.Name)
			}
		}
		if len(candidates) == 0 {
			for _, n := range active {
				if _, ok := hw[n.Name]; ok {
					candidates = append(candidates, n.Name)
				}
			}
		}
	}
	if len(candidates) == 0 {
		return "", errors.New("no suitable node found")
	}
	selected := candidates[0]
	minJobs := int(^uint(0) >> 1)
	for _, name := range candidates {
		w, err := workerregistry.Info(context.Background(), rdb, name)
		if err == nil && w.ActiveJobs < minJobs {
			minJobs = w.ActiveJobs
			selected = name
		}
	}
	return selected, nil
}
