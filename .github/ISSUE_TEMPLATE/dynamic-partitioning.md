---
name: Dynamic Model Partitioning
about: Implement automatic model sharding across heterogeneous nodes
title: 'feat: dynamic model partitioning for distributed inference'
labels: enhancement, inference, distributed
assignees: ''
---

## Problem Statement

**PRD Reference:** Section 4.1, Requirement: "Dynamic Partitioning"

Currently, Exo supports automatic sharding only for models with `model.safetensors.index.json`. Custom GGUF models and non-shardable formats require manual intervention or single-node fallback.

**User Story:**
> As a cluster operator, I want to run Llama 70B across 3x Mac Mini M2 (16GB each) without manually splitting the model, so that I can utilize all available VRAM/RAM dynamically.

## Acceptance Criteria

- [ ] **Auto-Detect Topology:** Measure VRAM/RAM on all nodes + network latency matrix
- [ ] **Partition Algorithm:** 
  - Input: Model size (layers), available nodes (capabilities manifest)
  - Output: Partition plan (e.g., layers 0-23 → Node A, 24-47 → Node B, 48-71 → Node C)
  - Constraint: Minimize cross-node traffic (group attention + MLP layers)
- [ ] **Network Validation:** Refuse partitioning if inter-node latency > 2ms (SLA: Tier 2+)
- [ ] **Fallback Logic:** If partitioning fails, automatically select single largest node + quantized model
- [ ] **Metrics:** Expose Prometheus metrics:
  - `model_partition_success_total{model, nodes}`
  - `model_partition_latency_seconds{model, nodes}`
  - `cross_node_bandwidth_mbps{node_pair}`
- [ ] **Documentation:** Update [Exo README](../deploy/k3s/exo/README.md) with partitioning guide

## Proposed Implementation

### Phase 1: Topology Discovery (Week 1)

**File:** `pkg/scheduler/topology.go`

```go
type NetworkTopology struct {
    Nodes       []string
    LatencyMatrix map[string]map[string]time.Duration  // node_pair → RTT
    BandwidthMatrix map[string]map[string]float64      // node_pair → Gbps
}

func DetectTopology(ctx context.Context, nodes []Node) (*NetworkTopology, error) {
    // Probe RTT via gRPC health check
    // Measure bandwidth via iperf3 (if available)
    // Return topology + tier classification (Tier 0-3)
}
```

### Phase 2: Partition Planner (Week 2)

**File:** `pkg/inference/partition_planner.go`

```go
type PartitionPlan struct {
    ModelID    string
    TotalLayers int
    Partitions  []Partition
}

type Partition struct {
    NodeID      string
    LayerRange  [2]int  // [start, end] inclusive
    EstimatedVRAM int   // MB
}

func PlanPartition(model ModelMetadata, topology *NetworkTopology) (*PartitionPlan, error) {
    // Algorithm:
    // 1. Sort nodes by available VRAM (descending)
    // 2. Assign layers greedily (balance VRAM + minimize cross-node hops)
    // 3. Validate: sum(VRAM) >= model.size, all latencies < 2ms
    // 4. Return plan or error if infeasible
}
```

### Phase 3: Exo Integration (Week 3)

**Modify:** `deploy/k3s/exo/exo-distributed.yaml`

Add init container to run partition planner before Exo starts:

```yaml
initContainers:
  - name: partition-planner
    image: fluxibri/partition-planner:latest
    command: ["/bin/partition-planner"]
    args:
      - "--model=$(MODEL_ID)"
      - "--nodes=$(NODES_COMMA_SEPARATED)"
      - "--output=/tmp/partition-plan.json"
    volumeMounts:
      - name: partition-plan
        mountPath: /tmp
```

Exo reads plan from `/tmp/partition-plan.json` and initializes shards accordingly.

### Phase 4: Testing & Benchmarks (Week 4)

**Benchmark Scenarios:**
1. **Single Node Baseline:** Llama 70B Q4 on RTX 4090 (24GB)
   - Measure: Throughput (tok/s), TTFT (ms)
2. **3-Node Distributed:** Llama 70B FP16 split across 3x Mac Mini M2
   - Measure: Throughput, TTFT, cross-node bandwidth usage
3. **Fallback Test:** Llama 70B on 2x 8GB nodes (should fail gracefully, fall back to Q4 single node)

**Expected Results:**
- Distributed throughput ≥ 80% of single-node baseline
- Cross-node bandwidth < 500 MB/s average
- Fallback latency < 5 seconds

## Research Questions

- [ ] Does Exo expose a partitioning API, or do we need to fork?
- [ ] What's the minimum bandwidth for tensor parallelism? (literature: 10 Gbps+)
- [ ] Can we prefetch next layer while current layer executes? (pipelining)

## Related Issues

- #TODO: Network SLA Validation (see PRD Appendix Section 2)
- #TODO: Node Capability Manifest (see PRD Appendix Section 1)

## References

- [PRD: Dynamic Partitioning](../docs/6_business/Product_Requirements_Document.md#41-inference--reasoning)
- [PRD Appendix: Technical Specs](../docs/6_business/PRD_Appendix_Technical_Specifications.md#4-dynamic-model-partitioning)
- [Exo GitHub](https://github.com/exo-explore/exo)
- [DeepSpeed Model Parallelism](https://www.deepspeed.ai/tutorials/pipeline/)
- [FlexGen Paper](https://arxiv.org/abs/2303.06865)
