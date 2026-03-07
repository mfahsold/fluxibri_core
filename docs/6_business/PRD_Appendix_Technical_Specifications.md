---
title: "PRD Appendix: Technical Specifications"
summary: "Detailed technical requirements for node capabilities, network SLAs, and secure onboarding"
updated: 2026-01-04
---

# PRD Appendix: Technical Specifications

This document supplements the main [Product Requirements Document](Product_Requirements_Document.md) with detailed technical specifications for heterogeneous, distributed AI infrastructure.

## 1. Node Capability Manifest

### 1.1 Specification Format

Every node in the cluster MUST advertise its capabilities via a structured manifest. This enables intelligent workload placement and dynamic model partitioning.

**Format:** YAML stored in `infra/hardware.yaml` (auto-detected during bootstrap)

```yaml
node_id: laptop-worker-t14s-gen6
capabilities:
  hardware:
    cpu:
      architecture: arm64  # or amd64, riscv64
      vendor: qualcomm    # intel, amd, arm, qualcomm, apple
      model: "Snapdragon X Elite"
      cores_physical: 12
      cores_logical: 12
      features:
        - neon          # ARM SIMD
        - dotprod       # ARMv8.2-A dot product
        - i8mm          # int8 matrix multiply
        - sve           # Scalable Vector Extension (optional)
      base_frequency_mhz: 3400
      turbo_frequency_mhz: 4200

    memory:
      total_gb: 32
      type: "LPDDR5X"
      bandwidth_gbps: 136  # Memory bandwidth
      ecc_enabled: false

    gpu:
      - vendor: qualcomm
        model: "Adreno X1-85"
        vram_mb: 0  # Unified memory architecture
        compute_units: 6
        peak_tflops_fp32: 4.6
        peak_tflops_fp16: 45
        features:
          - fp16
          - int8
          - int4
        driver_version: "v615.0"
        opencl_version: "3.0"
        vulkan_version: "1.3"

    storage:
      - type: nvme
        capacity_gb: 1000
        read_mbps: 7000
        write_mbps: 5000
        iops_read: 1000000
        iops_write: 1000000
        mount_path: /models

    network:
      - interface: wlP4p1s0
        type: wifi  # ethernet, wifi, infiniband, rdma
        speed_gbps: 1.2  # WiFi 6E max
        latency_us_p50: 2000  # Typical WiFi latency
        latency_us_p99: 10000
        features:
          - tcp_offload
          - checksum_offload

  inference_engines:
    - name: llama-box
      version: "0.0.1"
      supported_formats:
        - safetensors
        - gguf
      max_context_length: 32768
      quantization_support:
        - q4_0
        - q4_1
        - q8_0
        - fp16
      specializations:
        - mobile_optimized
        - unified_memory

    - name: onnxruntime
      version: "1.17.0"
      providers:
        - cpu
        - qnn  # Qualcomm Neural Network SDK

  energy_telemetry:
    sources:
      - type: battery
        polling_interval_ms: 1000
        metrics:
          - charge_percentage
          - discharge_rate_watts
          - remaining_capacity_wh
      - type: cpu_rapl  # Intel/AMD only
        available: false
      - type: gpu_smi
        available: true
        command: "qualcomm-gpu-stats"

  availability:
    max_power_watts: 65  # TDP + peripherals
    idle_power_watts: 8
    scheduled_maintenance: []  # Cron-style maintenance windows
    mobility: mobile  # mobile, portable, stationary
    expected_uptime_pct: 85  # Mobile laptop
```

### 1.2 Auto-Detection Script

**File:** `scripts/ops/detect_node_capabilities.sh`

**Responsibilities:**
- Detect CPU architecture, cores, SIMD features (`/proc/cpuinfo`, `lscpu`)
- Query GPU via `lspci`, `nvidia-smi`, `rocm-smi`, `qualcomm-gpu-stats`
- Measure memory bandwidth via `mbw` or `sysbench`
- Probe storage IOPS via `fio`
- Test network latency to K3s master via `ping`, `iperf3`
- Generate YAML manifest

**Integration:** Called during `make bootstrap` or `scripts/quickstart.sh --prepare-only`

### 1.3 Capability-Aware Scheduling

**Scheduler Extensions:**
- **Memory Affinity:** Prefer nodes with unified memory for large context windows
- **Quantization Matching:** Route Q4 requests to CPU nodes, FP16 to GPU nodes
- **Network Topology:** Prefer low-latency paths for multi-node tensor parallelism
- **Power Budget:** Scale down on battery-powered nodes during low charge

**API Example:**
```go
// pkg/scheduler/capability_filter.go
func FilterNodesByCapability(nodes []Node, req WorkloadRequirements) []Node {
    filtered := []Node{}
    for _, node := range nodes {
        if node.Capabilities.Memory.TotalGB >= req.MinMemoryGB &&
           node.Capabilities.HasQuantization(req.Quantization) &&
           node.Capabilities.Network.LatencyP99 <= req.MaxNetworkLatencyUs {
            filtered = append(filtered, node)
        }
    }
    return filtered
}
```

---

## 2. Network SLAs & Topology Awareness

### 2.1 Performance Targets

| Tier | Latency (P95) | Bandwidth (Min) | Jitter (Max) | Use Case |
|------|---------------|-----------------|--------------|----------|
| **Tier 0: Local** | < 10µs | 50 GB/s | < 1µs | Tensor parallelism (PCIe, NVLink) |
| **Tier 1: Fast LAN** | < 200µs | 10 Gbps | < 50µs | Model sharding (same rack, Ethernet) |
| **Tier 2: Standard LAN** | < 2ms | 1 Gbps | < 500µs | Pipeline parallelism (cross-rack) |
| **Tier 3: WAN/Mesh** | < 50ms | 100 Mbps | < 10ms | Federated inference (Netbird mesh) |

**Critical:** Dynamic partitioning (llama-box) requires **Tier 1** or better. Nodes on Tier 2/3 are single-node inference only.

### 2.2 Topology Detection

**Method 1: RTT Probing (Passive)**
- Measure RTT between all node pairs during bootstrap
- Build latency matrix → classify tiers
- Store in `noderegistry` metadata

**Method 2: Bandwidth Probing (Active)**
- Run `iperf3` client→server tests during idle periods
- Cache results (TTL 1 hour)

**Method 3: Kubernetes Topology Hints**
- Use `topology.kubernetes.io/zone` labels for rack/DC awareness
- Prefer `same-zone` for sharded models

**Implementation:**
```go
// pkg/network/topology.go
type NetworkTier int

const (
    TierLocal NetworkTier = iota
    TierFastLAN
    TierStandardLAN
    TierWAN
)

func DetectNetworkTier(nodeA, nodeB string) (NetworkTier, error) {
    rtt := measureRTT(nodeA, nodeB)
    if rtt < 10*time.Microsecond {
        return TierLocal, nil
    } else if rtt < 200*time.Microsecond {
        return TierFastLAN, nil
    } else if rtt < 2*time.Millisecond {
        return TierStandardLAN, nil
    }
    return TierWAN, nil
}
```

### 2.3 Fallback Strategy

If network tier insufficient for requested workload:
1. **Downgrade Parallelism:** Use pipeline parallel instead of tensor parallel
2. **Single-Node Mode:** Run smaller quantized model on best available node
3. **Error Fast:** Return 503 Service Unavailable with explicit reason

---

## 3. Secure Node Onboarding Flow

### 3.1 Trust Model

**Assumptions:**
- Netbird mesh provides authentication (OIDC, WireGuard keys)
- New nodes are untrusted until proven secure
- Zero Trust: Verify every request, least privilege by default

### 3.2 Onboarding Steps

**Phase 1: Discovery (Unauthenticated)**
```
1. New node joins Netbird mesh → gets IP
2. Node broadcasts "hello" packet to K3s control plane (UDP multicast)
3. Control plane responds with registration URL
```

**Phase 2: Attestation (Challenge-Response)**
```
4. Node requests join token via HTTPS + client cert
5. Control plane challenges: "Prove hardware capabilities"
   - Run benchmark (CPU, GPU, memory)
   - Sign result with node's private key
6. Control plane verifies signature + benchmark consistency
7. Issue time-limited join token (JWT, 5min TTL)
```

**Phase 3: Registration (Authenticated)**
```
8. Node runs `k3s agent --token <jwt> --server <control-plane>`
9. Kubelet starts, registers node with K8s API
10. Node labels applied:
    - hardware.fluxibri.io/gpu-vendor=qualcomm
    - network.fluxibri.io/tier=standard-lan
    - energy.fluxibri.io/source=battery
11. Node reports capabilities to noderegistry via gRPC
```

**Phase 4: Continuous Verification**
```
12. Heartbeat every 30s (gRPC + Redis registry)
13. Periodic re-attestation (every 24h or on config change)
14. Revoke compromised nodes via CRL (Certificate Revocation List)
```

### 3.3 Security Controls

**Prevent Rogue Nodes:**
- Require invite code for first-time join (one-time use)
- Rate limit join attempts (max 10/hour per IP)
- Audit log all join events (syslog, SIEM integration)

**Prevent Data Exfiltration:**
- Network policies: Block egress to internet (except model downloads)
- Encrypted storage: Models encrypted at rest (LUKS, dm-crypt)
- Audit embeddings queries for PII leakage

**Prevent Resource Abuse:**
- CPU/Memory limits enforced via cgroups
- GPU time quotas per workload
- Auto-evict nodes exceeding quotas (3 strikes → 24h ban)

---

## 4. Dynamic Model Partitioning

### 4.1 Current State (llama-box)

llama-box supports automatic sharding if `model.safetensors.index.json` exists:
- **Shardable:** Llama 3.2 3B, Mistral 7B, DeepSeek-R1 14B
- **Non-Shardable:** Custom GGUF models without index

**Reference:** [deploy/k3s/llama-box/MIGRATION.md](../../deploy/k3s/llama-box/MIGRATION.md)

### 4.2 Requirements for Dynamic Partitioning

**Acceptance Criteria:**
1. **Auto-Detect Topology:** Measure VRAM/RAM on all nodes, network latency matrix
2. **Partition Algorithm:**
   - Input: Model size, layer count, available nodes
   - Output: Partition plan (layers 0-15 → Node A, 16-31 → Node B)
   - Constraint: Minimize cross-node traffic (group attention layers)
3. **Fallback:** If partitioning fails (network too slow), run on single largest node
4. **Metrics:** Expose `model_partition_success_total`, `cross_node_bandwidth_mbps`

**Research Needed:**
- Survey llama-box's partitioning algorithm (if any)
- Benchmark Llama 70B split across 3x Mac Mini M2 (16GB each)
- Measure throughput vs single RTX 4090

### 4.3 Roadmap

- **Q1 2026:** Prototype partition planner (Go library)
- **Q2 2026:** Integrate with llama-box API, add Prometheus metrics
- **Q3 2026:** Production-ready with automated failover

---

## 5. Scale-to-Zero & Preemption Semantics

### 5.1 Idle Detection

**Triggers for Scale-Down:**
- No inference requests for 5 minutes (configurable)
- Battery level < 20% on mobile nodes
- Energy signal: Grid carbon intensity > threshold

**Grace Period:** 30 seconds for in-flight requests to complete

### 5.2 Model Cache Eviction

**Policy:** LRU (Least Recently Used)
- Keep 3 most recent models in cache (shared `/models` RWX volume)
- Evict when disk usage > 80%
- Prefetch popular models during low-load periods

**Metrics:** Track cache hit rate, eviction frequency

### 5.3 Checkpointing (Future)

For long-running training jobs:
- Checkpoint every N steps to shared storage
- Resume from checkpoint after preemption
- **Not in v1.0 scope** (inference-only cluster)

---

## 6. Testing & Validation

### 6.1 Capability Detection Tests

**File:** `scripts/tests/test_capability_detection.sh`

```bash
# Test CPU detection
assert_equals "$(detect_cpu_arch)" "arm64"
assert_contains "$(detect_cpu_features)" "neon dotprod"

# Test GPU detection
assert_equals "$(detect_gpu_vendor)" "qualcomm"
assert_greater_than "$(detect_vram_mb)" 0

# Test network tier
assert_less_than "$(measure_rtt localhost <CONTROL_PLANE_IP>)" 2000  # < 2ms
```

### 6.2 Network Performance Tests

**File:** `scripts/tests/test_network_sla.sh`

```bash
# Benchmark bandwidth (requires iperf3 server on control plane)
iperf3 -c <CONTROL_PLANE_IP> -t 10 -J | jq '.end.sum_received.bits_per_second'

# Measure jitter
ping -c 100 <CONTROL_PLANE_IP> | tail -1 | awk '{print $4}' | cut -d/ -f4
```

### 6.3 Secure Join Simulation

**File:** `scripts/tests/test_secure_join.sh`

```bash
# Simulate malicious node (should be rejected)
curl -k https://control-plane:6443/api/v1/nodes \
  -H "Authorization: Bearer fake-token" \
  -X POST -d '{"kind":"Node","metadata":{"name":"evil-node"}}'

# Expect: 401 Unauthorized
```

---

## 7. Acceptance Criteria Summary

Before marking Dynamic Partitioning, Network SLAs, and Secure Join as "complete":

| Feature | Criteria |
|---------|----------|
| **Node Capability Manifest** | ✅ Auto-detect script runs on bootstrap<br>✅ YAML manifest stored in `infra/hardware.yaml`<br>✅ Scheduler uses capabilities for placement |
| **Network Topology Detection** | ✅ RTT matrix computed during bootstrap<br>✅ Nodes labeled with network tier<br>✅ Cross-tier requests fail fast with 503 |
| **Secure Onboarding** | ✅ Attestation challenge prevents rogue nodes<br>✅ Join tokens expire after 5 minutes<br>✅ Audit log captures all join events |
| **Dynamic Partitioning** | ⬜ Partition planner produces valid layer splits<br>⬜ Cross-node bandwidth > 1 Gbps validated<br>⬜ Fallback to single-node works automatically |
| **Energy Integration** | ✅ Kepler metrics exported<br>✅ KEDA scaler reacts to solar signals<br>✅ Scale-to-zero triggers on idle + low battery |

---

## 8. References

- [Main PRD](Product_Requirements_Document.md)
- [llama-box Distributed Inference](../../deploy/k3s/llama-box/MIGRATION.md)
- Multinode Architecture (see [Architecture](../../docs/4_explanation/architecture/README.md))
- [Energy Scheduler](../../products/energy-scheduler/README.md)
- Heterogeneous Swarm Design (see [Architecture](../../docs/4_explanation/architecture/README.md))

---

*Last updated: 2026-01-04*
*Maintainer: Fluxibri Core Team*
