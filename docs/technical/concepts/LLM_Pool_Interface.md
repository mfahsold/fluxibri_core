---
title: LLM Pool Interface
summary: Round-robin service pool for local and remote LLM backends.
updated: 2026-10-08
---

# LLM Pool Interface

*Swift rotations keep our hummingbird balanced in the air.*

The `llm_pool` package groups multiple `llm_service.Service` implementations and
returns them in round-robin order. A tiny `DummyService` streams the token
"dummy" and provides predictable embeddings for tests.

## Files

- `pkg/llm_pool/pool.go` – core `ServicePool` type
- `pkg/llm_pool/dummy_service.go` – dummy implementation for unit tests
- `pkg/llm_pool/pool_test.go` – verifies the rotation logic

## Usage example

```go
svcA := llm_pool.NewDummy()
svcB := llm_pool.NewDummy()
pool := llm_pool.New(
    []llm_service.Service{svcA, svcB},
    llm_pool.WithHealthCheck(func(s llm_service.Service) bool { return true }),
)
next := pool.Next()
_ = next.Generate("hi", 0, func(tok string) bool { return true })
```

`ServicePool` holds the services and a mutex. `Next` locks the pool, returns the
next service and advances a counter. `Close` iterates all services to release
resources. A new `WithHealthCheck` option removes backends when a callback
returns `false` so unhealthy workers do not stall rotation. The interface
remains small so further worker registration logic can evolve incrementally.

## Backlog

`// BACKLOG: LLMPool may support health checks and dynamic scaling.` appears in
`pool.go`. Follow-up tasks include distributing heavy models across machines.

## Takeaway

ServicePool rotates requests predictably, letting a flock of small models share the workload.
