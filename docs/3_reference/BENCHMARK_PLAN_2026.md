---
title: "Fluxibri Cluster Performance & Sustainability Benchmark Plan"
summary: "Comprehensive benchmarking strategy for hardware, network, and AI inference in a heterogeneous 2026 cluster."
updated: 2026-01-26
---

# Fluxibri Cluster Performance & Sustainability Benchmark Plan (SOTA 2026)

## 1. Overview

This plan defines the methodology for quantifying the performance and energy efficiency of the Fluxibri cluster. Given our heterogeneous architecture (ARM64/AMD64/GPU), we require a standardized yet flexible benchmarking suite that captures "Bare Metal" performance via Kubernetes abstractions.

## 2. Key Objectives

- **Quantify Hardware Baseline**: Establish reference scores for CPU, RAM, and Disk per node.
- **Network Mesh Analysis**: Detect bottlenecks in distributed inference paths (RPC).
- **Inference Efficiency**: Measure TTFT, TPS, and Energy-per-Token.
- **Sustainability Audit**: Correlate peak performance with energy consumption using Kepler.

## 3. Benchmark parameters

### 3.1 Hardware (via `node-baseline`)

| Component | Tool | Parameter | Metric |
| :--- | :--- | :--- | :--- |
| **CPU** | `sysbench` | `cpu --cpu-max-prime=20000 --threads=4` | Events/sec |
| **Memory** | `sysbench` | `memory --memory-block-size=1M --memory-total-size=10G` | MiB/sec |
| **Disk** | `fio` | `randrw, 4k, direct=1, ioengine=libaio` | Read/Write IOPS |
| **GPU** | `nvtop`/`rocm-smi` | Utilization during inference | % Load, Temp |
| **Thermals** | `lm-sensors` | `/sys/class/thermal/...` | Celsius |

### 3.2 Network (Mesh)

| Type | Tool | Method | Metric |
| :--- | :--- | :--- | :--- |
| **Bandwidth** | `iperf3` | Circular node-to-node test | Gbps |
| **Latency** | `ping` | RTT between worker and coordinator | ms |
| **Stability** | `mtr` | Trace route for mesh network health | Loss % |

### 3.3 Inference (llama-box Fleet)

| Metric | Method | Description |
| :--- | :--- | :--- |
| **TTFT** | `curl -w %{time_starttransfer}` | Time to First Token (responsiveness) |
| **TPS** | Custom Token calculator | Tokens Per Second (throughput) |
| **Energy** | `Kepler` | Milli-Joules consumed per query |

## 4. Phased Execution

### Phase 1: Idle Baseline (10 mins)

- Collect idle thermals and power consumption of all nodes.
- Verify NFS mount stability.

### Phase 2: Synthetic Hardware Stress (Sequential)

- Test nodes one by one to avoid power spikes or network congestion.
- Execution: CPU -> RAM -> Disk.

### Phase 3: Mesh Network Grid

- 1-to-1 testing between logic nodes and GPU workers.
- Focus on the `Distributed` tier's RPC backplane.

### Phase 4: Production Inference Benchmark

- Use a standard prompt (e.g., "Explain Fluxibri architecture") on all 3 tiers:
  - **Eco (0.5B)**: Single-node CPU performance.
  - **Performance (7B-VL)**: Single-node GPU throughput.
  - **Distributed (32B)**: Multi-node RPC reasoning performance.

### Phase 5: Synthesis & Reporting

- Export results to `cluster_benchmark_results.json`.
- Generate Markdown report for `docs/3_reference/status/`.

## 5. Tools & Integration

- **Orchestrator**: `scripts/test/benchmark_cluster.py` (Python 3.13)
- **Monitoring**: Prometheus (Kepler/Metrics Server)
- **Manual Verification**: `glances`, `nvtop`, `btop` inside baseline pods.

---
**Approval Status:** Pending Implementation
**Target Execution:** 2026-01-26
