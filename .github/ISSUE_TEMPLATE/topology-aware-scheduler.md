---
name: Topology-Aware Scheduler
about: Network-aware workload placement for latency-sensitive distributed inference
title: 'feat: topology-aware scheduler with network SLA enforcement'
labels: enhancement, scheduler, networking
assignees: ''
---

## Problem Statement

**PRD Reference:** PRD Appendix Section 2

Currently, the scheduler (Exo, KubeAI) places workloads randomly across nodes without considering network topology. This causes:
- High latency for tensor parallelism (cross-rack communication)
- Wasted bandwidth on slow links (WiFi nodes participating in sharding)
- Silent performance degradation (no SLA enforcement)

**User Story:**
> As a cluster operator, I need the scheduler to prefer low-latency, high-bandwidth nodes for distributed inference, so that cross-node communication doesn't bottleneck model sharding.

## Acceptance Criteria

- [ ] **Network Tier Classification:** Label nodes with `network.fluxibri.io/tier=<tier>`
  - Tier 0: Local (PCIe, NVLink), < 10µs latency
  - Tier 1: Fast LAN (same rack), < 200µs latency, 10+ Gbps
  - Tier 2: Standard LAN (cross-rack), < 2ms latency, 1 Gbps
  - Tier 3: WAN/Mesh (Netbird), < 50ms latency, 100 Mbps
- [ ] **RTT Probing:** Measure inter-node latency during bootstrap
  - Tool: gRPC health check with timestamp (measures RTT)
  - Storage: Redis hash `topology:latency:{nodeA}:{nodeB}` → `<latency_us>`
  - Refresh: Every 1 hour (cached)
- [ ] **Bandwidth Probing:** Optional iperf3 tests during idle periods
  - Run iperf3 client→server between node pairs
  - Cache results: `topology:bandwidth:{nodeA}:{nodeB}` → `<gbps>`
- [ ] **SLA Enforcement:** Reject workload placement if network tier insufficient
  - Example: Distributed model sharding requires Tier 1+ (< 200µs)
  - Return: HTTP 503 with error message: "Insufficient network tier for distributed inference"
- [ ] **Affinity Hints:** Kubernetes-native topology labels
  - Use `topology.kubernetes.io/zone` for rack/DC awareness
  - Prefer same-zone nodes for multi-node workloads
- [ ] **Metrics:** Expose Prometheus metrics:
  - `network_topology_latency_us{node_pair}`
  - `network_topology_bandwidth_gbps{node_pair}`
  - `scheduler_placement_failures_total{reason="network_tier_insufficient"}`

## Proposed Implementation

### Phase 1: RTT Probing (Week 1)

**File:** `pkg/network/topology.go`

```go
package network

import (
    "context"
    "time"
)

type NetworkTier int

const (
    TierLocal NetworkTier = iota      // < 10µs (PCIe, NVLink)
    TierFastLAN                        // < 200µs (same rack, 10Gbps)
    TierStandardLAN                    // < 2ms (cross-rack, 1Gbps)
    TierWAN                            // < 50ms (Netbird mesh)
)

type TopologyDetector struct {
    registry *noderegistry.Registry
    client   pb.HealthClient  // gRPC health check client
}

// ProbeLatency measures RTT between two nodes via gRPC health check
func (t *TopologyDetector) ProbeLatency(ctx context.Context, nodeA, nodeB string) (time.Duration, error) {
    start := time.Now()
    
    // Call health check on nodeB from nodeA
    _, err := t.client.Check(ctx, &pb.HealthCheckRequest{Service: "orchestrator"})
    if err != nil {
        return 0, err
    }
    
    rtt := time.Since(start)
    
    // Store in Redis
    key := fmt.Sprintf("topology:latency:%s:%s", nodeA, nodeB)
    t.registry.Set(ctx, key, rtt.Microseconds(), 1*time.Hour)  // 1h TTL
    
    return rtt, nil
}

// ClassifyTier maps RTT to network tier
func ClassifyTier(rtt time.Duration) NetworkTier {
    if rtt < 10*time.Microsecond {
        return TierLocal
    } else if rtt < 200*time.Microsecond {
        return TierFastLAN
    } else if rtt < 2*time.Millisecond {
        return TierStandardLAN
    }
    return TierWAN
}

// GetLatencyMatrix builds full NxN latency matrix for all nodes
func (t *TopologyDetector) GetLatencyMatrix(ctx context.Context, nodes []string) (map[string]map[string]time.Duration, error) {
    matrix := make(map[string]map[string]time.Duration)
    
    for _, nodeA := range nodes {
        matrix[nodeA] = make(map[string]time.Duration)
        for _, nodeB := range nodes {
            if nodeA == nodeB {
                matrix[nodeA][nodeB] = 0
                continue
            }
            
            // Check cache first
            key := fmt.Sprintf("topology:latency:%s:%s", nodeA, nodeB)
            cachedUs, err := t.registry.Get(ctx, key).Int64()
            if err == nil {
                matrix[nodeA][nodeB] = time.Duration(cachedUs) * time.Microsecond
                continue
            }
            
            // Probe if not cached
            rtt, err := t.ProbeLatency(ctx, nodeA, nodeB)
            if err != nil {
                return nil, err
            }
            matrix[nodeA][nodeB] = rtt
        }
    }
    
    return matrix, nil
}
```

### Phase 2: Kubernetes Node Labeling (Week 2)

**File:** `scripts/ops/label_network_tiers.sh`

```bash
#!/usr/bin/env bash
# Label Kubernetes nodes with network tier based on RTT probing

set -euo pipefail

# Probe latency from control plane to all nodes
CONTROL_PLANE="192.168.1.12"

for node in $(kubectl get nodes -o jsonpath='{.items[*].status.addresses[?(@.type=="InternalIP")].address}'); do
    echo "Probing $node..."
    
    # Measure RTT via gRPC health check (or fallback to ping)
    rtt_us=$(grpcurl -plaintext -d '{"service":"orchestrator"}' \
        $node:9000 grpc.health.v1.Health/Check 2>&1 | grep -oP 'time=\K[0-9]+' || echo "2000")
    
    # Classify tier
    if [ "$rtt_us" -lt 200 ]; then
        tier="fast-lan"
    elif [ "$rtt_us" -lt 2000 ]; then
        tier="standard-lan"
    else
        tier="wan"
    fi
    
    # Label node
    node_name=$(kubectl get nodes -o jsonpath="{.items[?(@.status.addresses[0].address==\"$node\")].metadata.name}")
    kubectl label node "$node_name" "network.fluxibri.io/tier=$tier" --overwrite
    
    echo "✅ Labeled $node_name: tier=$tier (RTT=${rtt_us}µs)"
done
```

### Phase 3: Scheduler Integration (Week 3)

**File:** `pkg/scheduler/topology_aware.go`

```go
type TopologyAwareScheduler struct {
    base     Scheduler
    topology *network.TopologyDetector
}

func (s *TopologyAwareScheduler) SelectNodes(ctx context.Context, req WorkloadRequirements) ([]string, error) {
    // Get base candidate nodes (filtered by capabilities)
    candidates, err := s.base.SelectNodes(ctx, req)
    if err != nil {
        return nil, err
    }
    
    // Check network tier requirement
    if req.DistributedInference {
        // Distributed inference requires Tier 1+ (< 200µs)
        filtered := []string{}
        for _, nodeID := range candidates {
            tier, err := s.topology.GetTier(ctx, nodeID)
            if err != nil {
                continue
            }
            if tier <= network.TierFastLAN {
                filtered = append(filtered, nodeID)
            }
        }
        
        if len(filtered) == 0 {
            return nil, fmt.Errorf("no nodes with sufficient network tier (requires fast-lan, < 200µs)")
        }
        
        candidates = filtered
    }
    
    // Prefer same-zone nodes (Kubernetes topology hint)
    if len(candidates) > 1 {
        candidates = preferSameZone(candidates)
    }
    
    return candidates, nil
}

func preferSameZone(nodes []string) []string {
    // Group nodes by topology.kubernetes.io/zone label
    // Return largest group (most nodes in same zone)
    zones := make(map[string][]string)
    for _, nodeID := range nodes {
        zone := getNodeZone(nodeID)
        zones[zone] = append(zones[zone], nodeID)
    }
    
    // Find largest zone
    var maxZone string
    var maxCount int
    for zone, nodeList := range zones {
        if len(nodeList) > maxCount {
            maxZone = zone
            maxCount = len(nodeList)
        }
    }
    
    return zones[maxZone]
}
```

### Phase 4: Testing & Benchmarks (Week 4)

**Test 1: RTT Probing Accuracy**
```bash
# scripts/tests/test_rtt_probing.sh

# Expected: Control plane → Pi 5 = < 200µs (Gigabit Ethernet)
actual_rtt=$(probe_latency 192.168.1.12 192.168.1.12)
assert_less_than "$actual_rtt" 200

# Expected: Control plane → Laptop WiFi = 1-3ms
actual_rtt=$(probe_latency 192.168.1.12 192.168.1.237)
assert_less_than "$actual_rtt" 3000
```

**Test 2: Scheduler SLA Enforcement**
```go
// pkg/scheduler/topology_aware_test.go

func TestSchedulerRejectsSlowNetwork(t *testing.T) {
    req := WorkloadRequirements{
        DistributedInference: true,  // Requires Tier 1 (< 200µs)
    }
    
    // Mock topology: All nodes on WiFi (Tier 2, 2ms latency)
    scheduler := NewTopologyAwareScheduler(mockTopology)
    
    nodes, err := scheduler.SelectNodes(context.Background(), req)
    
    // Expect: No suitable nodes
    assert.Error(t, err)
    assert.Contains(t, err.Error(), "insufficient network tier")
}
```

## Research Questions

- [ ] Can we use eBPF to measure inter-container latency (Cilium Hubble)?
- [ ] Should we probe bandwidth actively (iperf3) or passively (Prometheus netdev metrics)?
- [ ] How to handle asymmetric links (A→B fast, B→A slow)?

## Related Issues

- #TODO: Dynamic Partitioning (requires Tier 1+ network)
- #TODO: Node Capability Manifest (includes network interface specs)

## References

- [PRD Appendix: Network SLAs](../docs/6_business/PRD_Appendix_Technical_Specifications.md#2-network-slas--topology-awareness)
- [Multinode Architecture](../docs/4_explanation/architecture/Multinode_Architecture.md)
- [Kubernetes Topology Hints](https://kubernetes.io/docs/concepts/services-networking/topology-aware-hints/)
