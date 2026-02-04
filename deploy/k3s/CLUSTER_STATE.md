# Cluster State (January 2026 - Harmonized Edition)

This file documents the current configuration of the Fluxibri K3s cluster as of 2026-01-28.

## Cluster Topology

The cluster follows a **Balanced Workstation / Inference Mesh** architecture.

| Role | Hostname | Internal IP | User | Arch | Hardware Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Control Plane** | `raspillm8850` | 192.168.1.12 | `codeai` | ARM64 | RPi5 16GB, Primary Registry Host |
| **GPU Worker** | `codeaijetson-desktop` | 192.168.1.105 | `codeaijetson` | ARM64 | NVIDIA Jetson Orin Nano 8GB (CUDA) |
| **GPU Worker** | `codeai-fluxibriserver` | 192.168.1.179 | `codeai` | AMD64 | 8 CPU, 48GB, AMD RX 7900 XTX (ROCm 6.2) |
| **Inference Worker** | `codeai-worker-amd64` | 192.168.1.37 | `codeai` | AMD64 | Dev Laptop, 4 CPU, 16GB |
| **Inference Worker** | `pi-worker-1` | 192.168.1.219 | `codeai` | ARM64 | RPi5 16GB Inference (CPU) |
| **Inference Worker** | `codeai` | 192.168.1.75 | `codeai` | AMD64 | 12 CPU, 16GB, Generic Compute |
| **Inference Worker** | `codeai-esprimo-q958` | 192.168.1.157 | `codeai` | AMD64 | 6 CPU, 8GB, Eco Compute |
| **Hybrid Workstation** | `codeai-thinkpad-t14s-gen-6` | 192.168.1.237 | `codeai` | ARM64 | Snapdragon X Elite 32GB (Adreno GPU) |

## LLM Inference Fleet (llama.box)

Status: **Operational & TIERED**

| Tier | Model | Deployment | Target Hardware | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | Qwen 2.5 0.5B | `llama-box-eco` | RPi5 (pi-worker-1) | ✅ Active |
| **Performance** | Qwen 2.5 1.5B | `llama-box-performance` | NVIDIA Jetson (CUDA) | ✅ Standby (KEDA) |
| **Distributed** | Qwen 2.5 32B | `llama-box-distributed` | AMD ROCm Head + Mesh | ✅ Standby (KEDA) |

## Hardware Optimization (February 2026)

- **Scale-to-Zero Architecture**: Performance and Distributed tiers scale to zero replicas when idle via KEDA + Prometheus.
- **Prometheus Fix (2026-02-03)**: Resolved PVC scheduling lock by removing restrictive node selectors on `codeai-worker-amd64`.
- **Jetson Performance (1.5B)**: Replaced 7B model (OOM) with 1.5B Q8_0 for ultra-fast GPU-accelerated performance on Orin Nano.
- **HugePages**: 1024 x 2Mi pages enabled cluster-wide for optimized RPC memory allocation.
- **Quality Fix**: Resolved "gGGGG" corruption by excluding Raspberry Pi (.219) from Distributed mesh.

## MCP Server Fleet (SOTA 2026 - Go Native)

All MCP servers have been migrated to the unified `fluxibri` Go binary, replacing legacy Python scripts.

| Server | Type | Transport | Status |
| :--- | :--- | :--- | :--- |
| **mcp-memory** | SQLite/Eternal | SSE (Port 8000) & Stdio | ✅ Active |
| **mcp-searxng** | Web Search | Stdio (via kubectl) | ✅ Active |
| **mcp-fetch** | Web Fetch | Stdio (via kubectl) | ✅ Active |
| **mcp-git** | Git Ops | Stdio (via kubectl) | ✅ Active |

### Workstation Policy (Thinkpad)

The `codeai-thinkpad-t14s-gen-6` node now runs the specialized **Qualcomm Adreno Worker**. To ensure zero impact on daily workstation usage, it is configured with:

- **PriorityClass**: `montage-ai-batch` (Preemptible)
- **Isolation**: Standard inference worker (CPU-only) is EXCLUDED. Only the GPU-optimized worker runs here.

## Benchmarks (2026-02-03 - SOTA)

| Tier | TTFT (s) | TPS | Reliability |
| :--- | :--- | :--- | :--- |
| **Eco (0.5B)** | 0.2s | 28.1 | 100% |
| **Performance (1.5B)** | 0.6s | 21.1 | 100% |
| **Distributed (32B)** | 12.5s | 1.02 | 99% |

## Strategy Roadmap: Phase 2 - Operational Intelligence

1. **Autonomous Energy Steering**: ✅ **IMPLEMENTED** - Real-time budget-based profiling via `energy-scheduler` service.
2. **Zero-Trust Hardening**: ⏳ Pending - Restrict inter-namespace traffic.
3. **Mesh Resilience**: ⏳ Pending - netbird integration for distributed RPC reliability.
4. **Full GitOps**: 🔄 In Progress - Moving towards Tekton-driven reconciliation.
