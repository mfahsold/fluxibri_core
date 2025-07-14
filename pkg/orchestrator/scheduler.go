package orchestrator

import (
	"context"
	"errors"
	"math"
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
	idx := atomic.AddUint64(&rrCounter, 1) - 1
	return ties[idx%uint64(len(ties))], nil
}
