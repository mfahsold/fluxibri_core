---
title: Distributed Backend Plan
summary: Steps to introduce sharding and runtime quantisation across Fluxibri workers.
updated: 2027-05-07
---

*A chorus of hummingbirds maps new air currents across distant gardens.*

### Phase 1 – Baseline observability
- Capture per-token latency, KV-cache residency and power draw per worker; extend the metrics exporter so shard placement, cache hits and quant level are recorded in Prometheus.
- Add a light-weight tracing layer around the orchestrator scheduler to note when a prompt hops between workers, storing trace IDs inside Redis stream metadata for later inspection.

### Phase 2 – Runtime quantisation controls
- Surface a quantisation controller that can downshift GGUF weights (Q8 → Q4) or KV caches (fp16 → q8_0) on demand. Default to eco mode when `ENERGY_MODE=eco`, and expose overrides via the energy manager gRPC API.
- Maintain dual copies of the most popular weights (high precision + low precision) inside the model cache. A background reconciler evicts cold variants when storage pressure exceeds the configured threshold.

### Phase 3 – Shard-aware scheduling
- Integrate vLLM’s distributed executor for tensor-parallel shards when GPU workers are available, negotiating slice assignments over the existing backchannel.
- Extend `ShardService` to dispatch attention and FFN blocks to different workers, introducing lightweight result aggregation so long-context prompts can straddle CPU and GPU pools without duplicating KV state.

### Phase 4 – Expert placement & recovery
- Persist expert-to-node assignments in the node registry; when a node drops, the orchestrator reassigns its experts and instructs surviving workers to warm caches lazily.
- Add periodic consistency checks that ensure each expert version matches the global digest, triggering re-downloads if divergence is detected.

**Takeaway:** Combining adaptive quantisation, shard-aware scheduling and resilient expert placement keeps Fluxibri’s flock nimble while scaling to heavier workloads.
