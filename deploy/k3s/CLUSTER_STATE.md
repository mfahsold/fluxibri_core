# Cluster State (March 2026 - Node Harmonization Edition)

This file documents the current configuration of the Fluxibri K3s cluster as of 2026-03-09.

## Current Operator Status

- Canonical baseline path: `make -C deploy/k3s reconcile-config`
- Baseline verification: green on 2026-03-09 after registry distribution hardening and node-aware SSH reconciliation
- Registry distribution: `scripts/ops/push-registry-config.sh --check` => `7 OK, 0 failed`
- Cluster health gate: `kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded` => `No resources found`
- Doctor interpretation: high CPU or memory on nodes labeled `fluxibri.ai/workstation=true` is treated as informational interactive developer load, not as a cluster-baseline failure

## Cluster Topology

The cluster follows a **Balanced Workstation / Inference Mesh** architecture.

| Role | Hostname | Internal IP | User | Arch | Hardware Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Control Plane** | `raspillm8850` | 192.168.1.12 | `codeai` | ARM64 | RPi5 16GB, Primary Registry Host |
| **GPU Worker** | `codeaijetson-desktop` | 192.168.1.105 | `codeaijetson` | ARM64 | NVIDIA Jetson Orin Nano 8GB (CUDA) |
| **GPU Worker** | `codeai-fluxibriserver` | 192.168.1.179 | `codeai` | AMD64 | 8 CPU, 48GB, AMD RX 7900 XTX (ROCm 6.2) |
| **Inference Worker** | `codeai-worker-amd64` | 192.168.1.37 | `codeai` | AMD64 | Dev Laptop, 4 CPU, 16GB |
| **Inference Worker** | `pi-worker-1` | 192.168.1.219 | `codeai` | ARM64 | RPi5 16GB Inference (CPU) |
| **Inference Worker** | `codeai-esprimo-q958` | 192.168.1.157 | `codeai` | AMD64 | 6 CPU, 8GB, Eco Compute |
| **Hybrid Workstation** | `codeai-thinkpad-t14s-gen-6` | 192.168.1.237 | `codeai` | ARM64 | Snapdragon X Elite 32GB (Adreno GPU) |

> **Retired 2026-03-09:** `codeai` (`192.168.1.75`) was removed from active cluster inventory after remaining `NotReady` and unreachable since **2026-02-16**. This eliminates stale DaemonSet pods and phantom scheduler capacity.

## Node Harmonization Snapshot (2026-03-09)

| Node | OS | Kernel | Firmware | Harmonization Note |
| :--- | :--- | :--- | :--- | :--- |
| `raspillm8850` | Debian 13 | `6.12.62+rpt-rpi-2712` | RPi firmware managed on-device | Stable control plane |
| `pi-worker-1` | Debian 13 | `6.12.62+rpt-rpi-2712` | RPi firmware managed on-device | Stable CPU inference node |
| `codeaijetson-desktop` | Ubuntu 22.04.5 | `5.15.148-tegra` | JetPack `36.4.7` | Expected vendor-pinned Jetson stack |
| `codeai-fluxibriserver` | Ubuntu 24.04.3 | `6.17.0-14-generic` | BIOS `F8d` (`2025-09-18`) | Best-aligned dedicated AMD64/GPU node |
| `codeai-esprimo-q958` | Ubuntu 24.04.3 | `6.17.0-14-generic` | BIOS `V5.0.0.13 R1.25.0` (`2020-06-30`) | Oldest x86 firmware still in service |
| `codeai-worker-amd64` | Ubuntu 24.04.4 | `6.17.0-14-generic` | BIOS `N1MET77W` (`2024-02-15`) | Daily-driver workstation, not a good default infra target |
| `codeai-thinkpad-t14s-gen-6` | Ubuntu 25.10 | `6.19.0-13-qcom-x1e` | BIOS `N42ET38W` (`2024-05-29`) | Deliberate OS outlier for Qualcomm enablement |

### Current Stability Interpretation

- The active cluster is now **7 nodes**, with the dead `codeai` host removed from scheduling and monitoring.
- The two Raspberry Pi 5 nodes are software-aligned (`Debian 13` + `6.12` RPi kernel) and stable.
- The dedicated AMD64 servers (`codeai-fluxibriserver`, `codeai-esprimo-q958`) are the preferred landing zone for persistent infrastructure workloads.
- `codeai-worker-amd64` and `codeai-thinkpad-t14s-gen-6` are active user workstations and should only host explicitly intended workstation-safe workloads.
- Sustained high CPU on `codeai-worker-amd64` is expected when multiple coding agents or local developer workloads are active; this should not be treated as infra drift unless the same pattern appears on non-workstation nodes.
- Monitoring (`grafana`, `prometheus`) and the current Cognee PVC are still pinned to `codeai-worker-amd64` via existing `local-path` volumes. This remains the main follow-up migration item.
- The canonical migration path for those remaining node-bound claims is documented in `docs/operations/Workstation_PVC_Migration_Plan.md`.
- Operational SSH consumers now resolve per-node access from `deploy/k3s/config-global.yaml`; the Jetson exception is represented explicitly as `codeaijetson`.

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

- **Traefik**: Stabilized on `docker.io/library/traefik:3.6.0` via K3s `HelmChartConfig`; both `rancher/mirrored-library-traefik:3.5.1` and `docker.io/library/traefik:3.5.1` failed with `/entrypoint.sh` on the RPi5 control-plane node.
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

- **Deployments**: `montage-ai-web`, `montage-ai-worker`, `redis`
- **Auth**: Virtual key (`sk-uK7w...`) registered in LiteLLM DB, stored as K8s Secret in `montage-ai` namespace.
- **Burst Path**: `cgpu-server` is treated as optional cloud-burst capacity and is not required for steady-state cluster health.

### Workstation Policy

The interactive workstation nodes are treated as opt-in compute, not as the default landing zone for central services.

- `codeai-thinkpad-t14s-gen-6` runs the specialized **Qualcomm Adreno Worker** (`llama-box-worker-qualcomm`) and keeps standard CPU workers off the device.
- `codeai-worker-amd64` remains available for Intel iGPU-specific work, but should no longer attract general interactive web or monitoring workloads by default.
- `montage-ai-web` is now constrained to **non-workstation Intel iGPU nodes** via the `fluxibri.ai/workstation` exclusion label and `fluxibri.ai/gpu-type=intel-igpu` affinity.
- `mcp-fetch`, `mcp-router`, `mcp-searxng`, and `cognee-mcp-user-proxy` are now also treated as non-workstation stateless infra and should not land on workstation-labeled nodes after reconciliation.
- The standalone `render-job.yaml` was removed from the default `montage-ai` Kustomize path so routine app reconciliations no longer consume the only ROCm GPU with an ad-hoc batch job.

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
7. **Full GitOps**: 🔄 In Progress - Moving toward repo-native and cluster-native reconciliation without GitHub Actions.
