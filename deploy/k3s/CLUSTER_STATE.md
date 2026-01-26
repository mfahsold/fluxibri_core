# Cluster State (January 2026 - Harmonized Edition)

This file documents the current configuration of the Fluxibri K3s cluster as of 2026-01-26.

## Cluster Topology

The cluster follows a strict **Inference Mesh / Workstation Separation** architecture.

| Role | Hostname | Internal IP | Architecture | Hardware Notes |
|------|----------|-------------|--------------|----------------|
| **Control Plane** | `raspillm8850` | 192.168.1.12 | ARM64 | RPi5 16GB, Primary Registry Host |
| **GPU Worker** | `codeaijetson-desktop` | 192.168.1.15 | ARM64 | NVIDIA Jetson Orin Nano (CUDA) |
| **GPU Worker** | `codeai-worker-amd64` | 192.168.1.37 | AMD64 | AMD RX 7900 XTX (ROCm 6.2) |
| **Inference Worker** | `codeai-fluxibriserver`| 192.168.1.16 | AMD64 | Main Compute Core (Shared models) |
| **Inference Worker** | `pi-worker-1` | 192.168.1.219| ARM64 | RPi5 Inference (CPU) |
| **Inference Worker** | `codeai` | 192.168.1.240| AMD64 | Generic Compute |
| **Inference Worker** | `codeai-esprimo-q958` | 192.168.1.157| AMD64 | Eco Compute |
| **Workstation** | `codeai-thinkpad-t14s-gen-6`| 192.168.1.237| ARM64 | **EXCLUDED** from inference pool |

## LLM Inference Fleet (llama.box)

Status: **Operational & TIERED**

| Tier | Model | Deployment | Target Hardware | Status |
|------|-------|------------|-----------------|--------|
| **Eco** | Qwen 2.5 0.5B | `llama-box-eco` | All workers (CPU) | ✅ Active |
| **Performance** | Llama 3 8B (VL) | `llama-box-performance`| GPU Nodes (AMD/NVIDIA) | ⏳ Scaled via KEDA |
| **Distributed** | Qwen 2.5 32B | `llama-box-distributed`| Multi-node IPC (6 Nodes) | ✅ Active (0.69 TPS) |

### KEDA Energy Steering (Phase 2 Preview)
The `Performance` tier is managed by KEDA and scales to 0 when the `fluxibri_energy_profile_active` metric is below 0.9. Currently, this prevents resource competition during background tasks.

## Benchmarks (2026-01-26)

| Tier | TTFT (s) | TPS | Reliability |
|------|----------|-----|-------------|
| **Eco (0.5B)** | 0.2s | 27.8 | 100% |
| **Performance (8B)** | 1.8s | 4.5 | 100% |
| **Distributed (32B)** | 20.1s | 0.69 | 98% (Initial init lag) |

## Strategy Roadmap: Phase 2 - Operational Intelligence

1.  **Autonomous Energy Steering**: Transition to real-time budget-based profiling (Kepler integration).
2.  **Zero-Trust Hardening**: Restrict inter-namespace traffic.
3.  **Mesh Resilience**: netbird integration for distributed RPC reliability.
4.  **Full GitOps**: Transition from `make deploy` to Tekton-driven reconciliation.
