# Cluster State (March 2026 - Post-Cleanup Edition)

This file documents the current configuration of the Fluxibri K3s cluster as of 2026-03-09.

## Cluster Topology

The cluster follows a **Balanced Workstation / Inference Mesh** architecture.

| Role | Hostname | Internal IP | User | Arch | Hardware Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Control Plane** | `raspillm8850` | 192.168.1.12 | `codeai` | ARM64 | RPi5 16GB, Primary Registry Host |
| **GPU Worker** | `codeaijetson-desktop` | 192.168.1.105 | `codeaijetson` | ARM64 | NVIDIA Jetson Orin Nano 8GB (CUDA) |
| **GPU Worker** | `codeai-fluxibriserver` | 192.168.1.179 | `codeai` | AMD64 | 8 CPU, 48GB, AMD RX 7900 XTX (ROCm 6.2) |
| **Inference Worker** | `codeai-worker-amd64` | 192.168.1.37 | `codeai` | AMD64 | Dev Laptop, 4 CPU, 16GB |
| **Inference Worker** | `pi-worker-1` | 192.168.1.219 | `codeai` | ARM64 | RPi5 16GB Inference (CPU) |
| **Inference Worker** | `codeai` | 192.168.1.75 | `codeai` | AMD64 | 12 CPU, 16GB, CPU-only Compute |
| **Inference Worker** | `codeai-esprimo-q958` | 192.168.1.157 | `codeai` | AMD64 | 6 CPU, 8GB, Eco Compute |
| **Hybrid Workstation** | `codeai-thinkpad-t14s-gen-6` | 192.168.1.237 | `codeai` | ARM64 | Snapdragon X Elite 32GB (Adreno GPU) |

## LLM Inference Fleet (llama.box)

Status: **Operational & TIERED**

| Tier | Model | Deployment | Target Hardware | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | Qwen 2.5 0.5B | `llama-box-eco` | RPi5 (pi-worker-1) | ✅ Active |
| **Performance** | Qwen2-VL 2B | `llama-box-performance` | NVIDIA Jetson (CUDA) | ✅ Standby (KEDA) |
| **Distributed** | Qwen 2.5 32B | `llama-box-distributed` | AMD ROCm Head + Mesh | ✅ Standby (KEDA) |

## Worker Fleet (DaemonSets)

| DaemonSet | Node Selector | Nodes | Purpose |
| :--- | :--- | :--- | :--- |
| `llama-box-worker-cpu` | (none) | pi-worker-1 | CPU-only RPC worker |
| `llama-box-worker-intel` | `fluxibri.ai/gpu-type=intel-igpu` | codeai-esprimo-q958, codeai-worker-amd64 | Intel iGPU compute |
| `llama-box-worker-qualcomm` | `fluxibri.ai/gpu-type=qualcomm-adreno` | codeai-thinkpad-t14s-gen-6 | Qualcomm Adreno GPU |
| `llama-box-worker-rocm` | `fluxibri.ai/gpu-type=amd-rocm` | codeai-fluxibriserver | AMD ROCm (RX 7900 XTX) |
| `llama-box-worker-tegra` | `fluxibri.ai/gpu-type=nvidia-tegra` | codeaijetson-desktop | NVIDIA Jetson CUDA |

> **Removed (2026-02-11):** `llama-box-worker-adreno` (duplicate of worker-qualcomm) and `llama-box-worker-legacy` (replaced by specialized workers) were deleted during cluster cleanup.

## Hardware Optimization (February 2026)

- **Scale-to-Zero Architecture**: Performance and Distributed tiers scale to zero replicas when idle via KEDA + Prometheus.
- **Prometheus Fix (2026-02-03)**: Resolved PVC scheduling lock by removing restrictive node selectors on `codeai-worker-amd64`.
- **Jetson Performance (2B-VL)**: Replaced 7B model (OOM) with 2B-VL Q4_K_M for GPU-accelerated vision performance on Orin Nano.
- **HugePages**: 1024 x 2Mi pages enabled cluster-wide for optimized RPC memory allocation.
- **Quality Fix**: Resolved "gGGGG" corruption by excluding Raspberry Pi (.219) from Distributed mesh.
- **LiteLLM Config Fix (2026-02-11)**: Moved `health_check_interval` from `router_settings` to `general_settings`, resolving CrashLoopBackOff ([#3350](https://github.com/mfahsold/fluxibri_core/issues/3350)).

## Cluster Cleanup (2026-02-11)

Actions taken to reduce operational debt and stabilize central services:

- **Traefik**: Reverted to `traefik:v2.10.7` (ARM64-compatible); `rancher/mirrored-library-traefik:3.5.1` fails on RPi5.
- **Grafana**: Removed mismatched `nodeSelector`; PV affinity now drives scheduling.
- **n8n**: Rolled back stuck deployment (`ProgressDeadlineExceeded`).
- **Alertmanager**: Added missing `requests.cpu: 50m` for ResourceQuota compliance.
- **Node Labels**: Removed `fluxibri.ai/gpu-type` from `codeai` node (no hugepages available).
- **Namespaces**: Deleted stale `montage-ai-test`.
- **DaemonSets**: Removed `worker-adreno` and `worker-legacy` (see Worker Fleet above).
- **Result**: 0 problem pods, ~105 Running across 15 namespaces.

## MCP Server Fleet (SOTA 2026 - Go Native)

All MCP servers have been migrated to the unified `fluxibri` Go binary, replacing legacy Python scripts.

| Server | Type | Transport | Status |
| :--- | :--- | :--- | :--- |
| **cognee-mcp-user-proxy** | GraphRAG / Eternal Memory | SSE (Port 8010) | ✅ Active |
| **mcp-searxng** | Web Search | Stdio (via kubectl) | ✅ Active |
| **mcp-fetch** | Web Fetch | Stdio (via kubectl) | ✅ Active |
| **mcp-git** | Git Ops | Stdio (via kubectl) | ✅ Active |

### Cross-Team Integration (montage-ai)

The `montage-ai` namespace is fully operational with LiteLLM API access ([#3351](https://github.com/mfahsold/fluxibri_core/issues/3351)):

- **Deployments**: `montage-ai-web`, `montage-ai-worker` (3 replicas), `cgpu-server`, `redis`
- **Auth**: Virtual key (`sk-uK7w...`) registered in LiteLLM DB, stored as K8s Secret in `montage-ai` namespace.

### Workstation Policy (Thinkpad)

The `codeai-thinkpad-t14s-gen-6` node runs the specialized **Qualcomm Adreno Worker** (`llama-box-worker-qualcomm`). To ensure zero impact on daily workstation usage, it is configured with:

- **PriorityClass**: `montage-ai-batch` (Preemptible)
- **Isolation**: Only the Qualcomm GPU-optimized worker runs here; standard CPU workers are excluded.

## Benchmarks (2026-02-03 - SOTA)

| Tier | TTFT (s) | TPS | Reliability |
| :--- | :--- | :--- | :--- |
| **Eco (0.5B)** | 0.2s | 28.1 | 100% |
| **Performance (2B-VL)** | 0.6s | 21.1 | 100% |
| **Distributed (32B)** | 12.5s | 1.02 | 99% |

## Strategy Roadmap: Phase 2 - Operational Intelligence

1. **Autonomous Energy Steering**: ✅ **IMPLEMENTED** - Real-time budget-based profiling via `energy-scheduler` service.
2. **Cross-Team API Integration**: ✅ **IMPLEMENTED** - montage-ai integrated with LiteLLM virtual keys.
3. **LiteLLM Unified Proxy**: ✅ **STABLE** - 10 models, health checks, config schema validated.
4. **Cluster Hardening**: ✅ **DONE** - Cleanup of stale DaemonSets, stuck services, and dead namespaces.
5. **Zero-Trust Hardening**: ⏳ Pending - Restrict inter-namespace traffic.
6. **Mesh Resilience**: ⏳ Pending - netbird integration for distributed RPC reliability.
7. **Full GitOps**: 🔄 In Progress - Moving towards Tekton-driven reconciliation.
