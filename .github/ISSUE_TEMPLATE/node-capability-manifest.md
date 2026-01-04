---
name: Node Capability Manifest
about: Auto-detect and advertise node hardware/software capabilities
title: 'feat: node capability manifest with auto-detection'
labels: enhancement, infrastructure, discovery
assignees: ''
---

## Problem Statement

**PRD Reference:** PRD Appendix Section 1

Currently, node capabilities (CPU, GPU, memory, network, energy telemetry) are manually documented or inferred heuristically. This leads to:
- Inefficient workload placement (GPU job scheduled on CPU-only node)
- Silent failures (Q4 quantization unsupported → fallback to FP16 → OOM)
- No topology awareness (cross-DC traffic for latency-sensitive tasks)

**User Story:**
> As a cluster scheduler, I need a structured capability manifest for each node, so that I can intelligently route workloads based on hardware availability and network proximity.

## Acceptance Criteria

- [ ] **Auto-Detection Script:** `scripts/ops/detect_node_capabilities.sh`
  - Detects: CPU arch/cores/SIMD, GPU vendor/VRAM, memory bandwidth, storage IOPS, network latency
  - Outputs: YAML manifest in `infra/hardware.yaml`
  - Runs during: `make bootstrap` or `scripts/quickstart.sh --prepare-only`
- [ ] **Manifest Schema:** See [PRD Appendix Section 1.1](../docs/6_business/PRD_Appendix_Technical_Specifications.md#11-specification-format)
  - Required fields: `node_id`, `hardware.cpu`, `hardware.memory`, `inference_engines`, `energy_telemetry`
  - Optional fields: `hardware.gpu`, `hardware.storage`, `hardware.network`, `availability`
- [ ] **Registry Integration:** Upload manifest to `noderegistry` on bootstrap
  - API: `PUT /v1/nodes/{node_id}/capabilities` (JSON body)
  - Storage: Redis hash `node:{node_id}:capabilities`
- [ ] **Scheduler Integration:** Filter nodes by capability in `pkg/scheduler/capability_filter.go`
  - Example: Route Q4 to CPU, FP16 to GPU, latency-sensitive to same-rack nodes
- [ ] **Documentation:** Update [AGENTS.md](../AGENTS.md) and [Multinode Architecture](../docs/4_explanation/architecture/Multinode_Architecture.md)

## Proposed Implementation

### Phase 1: Detection Script (Week 1)

**File:** `scripts/ops/detect_node_capabilities.sh`

```bash
#!/usr/bin/env bash
set -euo pipefail

# Detect CPU architecture and features
detect_cpu() {
    arch=$(uname -m)
    cores=$(nproc)
    features=$(grep -m1 ^flags /proc/cpuinfo | cut -d: -f2 | tr ' ' '\n' | sort -u | tr '\n' ',' | sed 's/,$//')
    
    cat <<EOF
cpu:
  architecture: $arch
  cores_physical: $cores
  cores_logical: $cores
  features: [$features]
EOF
}

# Detect GPU vendor and VRAM
detect_gpu() {
    if command -v nvidia-smi &>/dev/null; then
        vram_mb=$(nvidia-smi --query-gpu=memory.total --format=csv,noheader,nounits | head -1)
        model=$(nvidia-smi --query-gpu=name --format=csv,noheader | head -1)
        echo "  - vendor: nvidia"
        echo "    model: \"$model\""
        echo "    vram_mb: $vram_mb"
    elif command -v rocm-smi &>/dev/null; then
        # AMD ROCm detection
        echo "  - vendor: amd"
    elif [ -d /sys/class/kgsl/kgsl-3d0 ]; then
        # Qualcomm Adreno detection
        echo "  - vendor: qualcomm"
        echo "    model: \"Adreno (Qualcomm)\""
    fi
}

# Main
cat > infra/hardware.yaml <<EOF
node_id: $(hostname)
capabilities:
  hardware:
$(detect_cpu)
    memory:
      total_gb: $(free -g | awk '/^Mem:/{print $2}')
    gpu:
$(detect_gpu)
  inference_engines:
    - name: exo
      version: $(exo --version 2>/dev/null || echo "unknown")
EOF

echo "✅ Capability manifest written to infra/hardware.yaml"
```

### Phase 2: Registry API (Week 2)

**File:** `pkg/noderegistry/capabilities.go`

```go
type NodeCapabilities struct {
    NodeID   string              `json:"node_id"`
    Hardware HardwareCapabilities `json:"hardware"`
    InferenceEngines []InferenceEngine `json:"inference_engines"`
    EnergyTelemetry  EnergyCapabilities `json:"energy_telemetry"`
}

type HardwareCapabilities struct {
    CPU    CPUInfo    `json:"cpu"`
    Memory MemoryInfo `json:"memory"`
    GPU    []GPUInfo  `json:"gpu"`
}

// RegisterCapabilities uploads capability manifest to registry
func (r *Registry) RegisterCapabilities(ctx context.Context, caps NodeCapabilities) error {
    key := fmt.Sprintf("node:%s:capabilities", caps.NodeID)
    data, err := json.Marshal(caps)
    if err != nil {
        return err
    }
    return r.client.Set(ctx, key, data, 0).Err()  // No TTL (permanent)
}

// GetCapabilities retrieves manifest from registry
func (r *Registry) GetCapabilities(ctx context.Context, nodeID string) (*NodeCapabilities, error) {
    key := fmt.Sprintf("node:%s:capabilities", nodeID)
    data, err := r.client.Get(ctx, key).Bytes()
    if err != nil {
        return nil, err
    }
    var caps NodeCapabilities
    if err := json.Unmarshal(data, &caps); err != nil {
        return nil, err
    }
    return &caps, nil
}
```

### Phase 3: Scheduler Integration (Week 3)

**File:** `pkg/scheduler/capability_filter.go`

```go
type WorkloadRequirements struct {
    MinMemoryGB       int
    Quantization      string  // "q4_0", "fp16", etc.
    MaxNetworkLatency time.Duration
    RequiresGPU       bool
}

func FilterNodesByCapability(nodes []Node, req WorkloadRequirements) []Node {
    filtered := []Node{}
    for _, node := range nodes {
        caps, err := registry.GetCapabilities(context.Background(), node.ID)
        if err != nil {
            continue  // Skip nodes without capability manifest
        }
        
        // Check memory
        if caps.Hardware.Memory.TotalGB < req.MinMemoryGB {
            continue
        }
        
        // Check GPU requirement
        if req.RequiresGPU && len(caps.Hardware.GPU) == 0 {
            continue
        }
        
        // Check quantization support
        if !supportsQuantization(caps.InferenceEngines, req.Quantization) {
            continue
        }
        
        // Check network latency (if topology available)
        if latency := getNetworkLatency(node.ID); latency > req.MaxNetworkLatency {
            continue
        }
        
        filtered = append(filtered, node)
    }
    return filtered
}
```

### Phase 4: Testing (Week 4)

**File:** `scripts/tests/test_capability_detection.sh`

```bash
#!/usr/bin/env bash

# Test CPU detection
assert_file_exists "infra/hardware.yaml"
assert_contains "$(cat infra/hardware.yaml)" "cpu:"
assert_contains "$(cat infra/hardware.yaml)" "architecture:"

# Test YAML validity
yq eval '.capabilities.hardware.cpu.cores_physical' infra/hardware.yaml

# Test registry upload (requires Redis running)
if redis-cli ping &>/dev/null; then
    node_id=$(hostname)
    redis-cli GET "node:$node_id:capabilities" | jq .hardware.cpu.architecture
fi
```

## Research Questions

- [ ] Should we cache capability manifests locally, or always fetch from Redis?
- [ ] How to handle capability changes (driver updates, RAM upgrades)?
  - Proposal: Re-run detection on node reboot + hourly heartbeat
- [ ] Do we need versioning for manifest schema? (e.g., v1, v2 with breaking changes)

## Related Issues

- #TODO: Network Topology Detection (PRD Appendix Section 2)
- #TODO: Dynamic Partitioning (depends on capability manifest)
- #TODO: Secure Node Onboarding (attestation should verify capabilities)

## References

- [PRD Appendix: Node Capability Manifest](../docs/6_business/PRD_Appendix_Technical_Specifications.md#1-node-capability-manifest)
- [Multinode Architecture](../docs/4_explanation/architecture/Multinode_Architecture.md)
- [Node Registry](../pkg/noderegistry/)
