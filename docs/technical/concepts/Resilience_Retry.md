---
title: Resilience and Retry
summary: Circuit breaker design to keep requests flowing when nodes fail.
updated: 2026-12-12
---

*Even when storms shake the grid, our hummingbird strives to deliver each prompt.*

This concept outlines how the orchestrator retries failed jobs and how a simple
circuit breaker prevents flapping nodes from receiving new work.

## Circuit breaker

The breaker tracks consecutive failures for each worker. After a threshold is
reached, the node is marked unavailable for a short timeout.

```go
// New creates a breaker with failure limit and open timeout.
b := circuit.New(2, 60*time.Second)
if !b.Allow(node) {
    // skip this worker
}
```

The orchestrator records a failure when a job times out or the gRPC call
returns an error. Once the timeout passes, the node becomes eligible again.

## Retry loop

The scheduler attempts the request on a different node when the selected worker
fails. Pseudocode:

```go
for i := 0; i < maxRetries; i++ {
    node := pickNextNode()
    if !breaker.Allow(node) {
        continue
    }
    err := sendJob(node)
    if err == nil {
        breaker.Reset(node)
        return result
    }
    breaker.RecordFailure(node)
}
return errors.New("all workers failed")
```

Takeaway: with a small retry window and circuit breaker we can absorb temporary
network glitches without overwhelming healthy nodes.
