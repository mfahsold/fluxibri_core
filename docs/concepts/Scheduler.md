---
title: Concept: Scheduler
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
