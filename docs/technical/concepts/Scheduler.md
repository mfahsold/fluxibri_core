---
title: "Concept: Scheduler"
summary: Hardware-based worker selection.
---

# Scheduler

The scheduler chooses the most appropriate worker node for each job. It uses the
`NodeRegistry` service to query available nodes and their recorded hardware
capabilities. The orchestrator passes a set of `JobRequirements` that specify
minimum CPU, memory and whether a GPU is needed. The scheduler then returns the
name of the first active node that meets those requirements.

The registry exposes hardware details via the `UpdateHardwareInfo` RPC. Workers
collect the information using `workerutil.CollectHardwareInfo()` and update the
registry on a regular schedule. The orchestrator calls `scheduler.SelectNode()`
with the current hardware map. If no matching node exists the scheduler returns
an error and the orchestrator falls back to the current energy mode.

```go
req := scheduler.JobRequirements{MinCores: 4, RequiresGPU: true}
name, err := scheduler.SelectNode(reg, hardwareMap, req)
if err != nil {
    // fall back to energy mode
}
```

The simple matching logic keeps the code flexible. Additional criteria such as
network proximity or container image availability can be added later.

## Weighted Scoring

Some deployments require a more fine-grained selection than the first matching
node. A simple approach is to assign a score to each node based on its CPU
cores, available memory and GPU capability. The scheduler multiplies these
resources with configurable weights and picks the node with the highest score
that satisfies the minimum requirements.

```
score = cores * weightCPU + memoryGB * weightMemory
if hasGPU {
    score += weightGPU
}
```

```go
weights := scheduler.Weights{CPU: 0.6, Memory: 0.3, GPU: 1.0}
node, err := scheduler.SelectWeighted(reg, hardwareMap, req, weights)
if err != nil {
    // fall back to energy mode
}
```

Tuning the weights lets operators prefer nodes with more memory or a GPU
depending on the workload.

## Energy-aware preference

Fluttering between nodes now depends on the energy manager's chosen mode. When
the mode is `performance` the orchestrator asks the scheduler for a GPU-equipped
worker. In `eco` or `balanced` modes CPU nodes are preferred and GPUs are only
selected if no CPU worker is available.

**Takeaway:** the scheduler reacts gracefully to changing power conditions.
