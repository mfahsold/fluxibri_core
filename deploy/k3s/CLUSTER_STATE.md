# Cluster State (March 2026)

> **Single source of truth for live node IPs, endpoints, and fleet status.**
> Never duplicate this data elsewhere — link to this file.

Last updated: **2026-03-19**

> **Observation 2026-11-25 (workstation, macOS):** none of the four node
> addresses in the topology below answered a ping, and no kubeconfig exists on
> that machine. The plan is that only the Jetson stays powered. Treat the
> topology, the health gates, and the "resolved" notes below as the last
> recorded state, not as live facts.

## Current Operator Status

- Canonical baseline path: `make -C deploy/k3s reconcile-config`
- Baseline verification: `scripts/ops/push-registry-config.sh --check` → `7 OK, 0 failed`
	- Cluster health gate: `kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded`
	- AI stack health gate: `make -C deploy/k3s ai-health` (calls `scripts/ops/check-ai-stack-health.sh`)
- Cognee Access: ✅ Fixed ingress conflict
- Model Tier Selection: ✅ ConfigMap-driven (see `docs/2_how-to/guides/Model_Tier_Selection.md`)

> High CPU/memory on nodes labeled `fluxibri.ai/workstation=true` is **informational** (interactive developer load), not a cluster-baseline failure.

---

## Known Non-Critical Issues (2026-03-18)

No active non-critical pod scheduling issues at this snapshot. Current anomaly baseline check:

```bash
kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded
# No resources found
```

> **Resolved 2026-03-18:** `ingest-watcher` stale Pending pod after restart. Deployment now uses `strategy: Recreate` and keeps a single healthy replica during watcher updates.
> **Resolved 2026-03-18:** `llama-box-worker-cpu` stale Pending pod. CPU worker affinity now excludes GPU-typed ARM nodes, reducing DaemonSet desired replicas to the single valid CPU ARM node.
> **Resolved 2026-03-18:** orphan `debug-ux` Pending pod removed from `default` namespace.

> **Resolved 2026-03-13:** `mcp-sqlite` orphaned PVC (thinkpad re-joined, path lost) → deleted + recreated; `embedding-server` stuck rolling update (CPU saturation on `codeai-fluxibriserver`) → `Recreate` strategy applied + pod cycled; `mcp-git` quota violation (`setup-git` init container missing `requests.cpu`/`requests.memory`) → resource requests added; `mcp-git` CrashLoopBackOff → switched to keepalive stdio pod pattern and provisioned live SSH key + known_hosts secret; `kepler` migration completed by removing legacy `kepler-system` DaemonSet; duplicate `llama-box-worker-adreno` and `llama-box-worker-legacy` DaemonSets removed in favor of the healthy `llama-box-worker-qualcomm` fleet.

---

## Cluster Topology

| Role | Hostname | Internal IP | User | Arch | Hardware Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Control Plane** | `raspillm8850` | 192.168.1.12 | `codeai` | ARM64 | RPi5 16GB, Primary Registry Host |
| **GPU Worker** | `codeaijetson-desktop` | 192.168.1.105 | `codeaijetson` | ARM64 | NVIDIA Jetson Orin Nano 8GB (CUDA) |
| **GPU Worker** | `codeai-fluxibriserver` | 192.168.1.179 | `codeai` | AMD64 | 8 CPU, 48GB, AMD RX 7900 XTX (ROCm 6.2) |
| **Inference Worker** | `codeai-worker-amd64` | 192.168.1.37 | `codeai` | AMD64 | 4 CPU, 16GB — also daily-driver workstation |
| **Inference Worker** | `pi-worker-1` | 192.168.1.219 | `codeai` | ARM64 | RPi5 16GB CPU inference |
| **Eco Compute** | `codeai-esprimo-q958` | 192.168.1.157 | `codeai` | AMD64 | 6 CPU, 6GB — low-power node |
| **Workstation** | `codeai-thinkpad-t14s-gen-6` | 192.168.1.237 | `codeai` | ARM64 | Snapdragon X Elite 32GB (Adreno GPU) |

> **Retired 2026-03-09:** `codeai` (`192.168.1.75`) removed from cluster inventory — unreachable since 2026-02-16.

### Node Policy
- `codeai-fluxibriserver` and `codeai-esprimo-q958` are the **preferred landing zone** for persistent infra workloads.
- `codeai-worker-amd64` and `codeai-thinkpad-t14s-gen-6` are **workstation-safe only** — tagged `fluxibri.ai/workstation=true`.

---

---

## Networking & DNS Architecture (SOTA 2026)

**To remove friction and ambiguity:** the network layer relies on the **UniFi Cloud Gateway Ultra (UCG Ultra)**, which serves as the physical router (usually `192.168.1.1`).

**DNS Resolution (`*.fluxibri.lan`):**
DNS is **NOT** solved by individual `/etc/hosts` files or a local `dnsmasq` on Kubernetes nodes. It is resolved centrally by UniFi.
- **UniFi Local DNS routing:** Configured under `Settings -> Routing -> DNS -> DNS Records`.
- **Target:** A Wildcard `A Record` for `*.fluxibri.lan` points to `192.168.1.12` (the `raspillm8850` control-plane/Ingress node).
- By routing `*.fluxibri.lan` to `192.168.1.12`, all subdomains (e.g. `openwebui.fluxibri.lan`, `cognee.fluxibri.lan`) automatically reach the Traefik Ingress Controller in K3s.

> 🚨 **Developer Warning**: Do NOT install `dnsmasq` or manual DNS overrides on the K3s cluster nodes (e.g., `codeai-thinkpad-t14s-gen-6` or `raspillm8850`), as this conflicts with the K3s `node-cache` (Port 53) and breaks intra-cluster resolving. Just rely on the centralized UniFi DNS.

## Node Harmonization Snapshot (2026-03-13)

| Node | OS | Kernel | Harmonization Note |
| :--- | :--- | :--- | :--- |
| `raspillm8850` | Debian 13 | `6.12.62+rpt-rpi-2712` | Stable control plane |
| `pi-worker-1` | Debian 13 | `6.12.62+rpt-rpi-2712` | Stable CPU inference node |
| `codeaijetson-desktop` | Ubuntu 22.04.5 | `5.15.148-tegra` | Vendor-pinned JetPack `36.4.7` |
| `codeai-fluxibriserver` | Ubuntu 24.04.3 | `6.17.0-14-generic` | Best-aligned AMD64/GPU node |
| `codeai-esprimo-q958` | Ubuntu 24.04.3 | `6.17.0-14-generic` | Eco compute |
| `codeai-worker-amd64` | Ubuntu 24.04.4 | `6.17.0-14-generic` | Daily-driver, avoid for infra |
| `codeai-thinkpad-t14s-gen-6` | Ubuntu 25.10 | `6.16.0-27-qcom-x1e` | Qualcomm enablement; re-joined 2026-03-13 |

---

## LLM Inference Fleet (llama.box)

**Status: ✅ OPERATIONAL — Tiered (Updated 2026-03-16)**

| Tier | Model | Deployment | Target Hardware | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | Qwen 2.5 0.5B | `llama-box-eco` | RPi5 (`pi-worker-1`) | ✅ Active |
| **Performance** | Qwen2-VL 2B | `llama-box-performance` | NVIDIA Jetson (CUDA) | ⚠️ Warm-pod policy expected; live KEDA object still inactive |
| **Heavy** | Qwen 2.5 7B Q4 | `llama-box-distributed` | AMD ROCm (fluxibriserver) | ✅ Active (Q4 model loaded) |

**Model Selection Rationale:**
- **Eco:** 0.5B CPU-only — max viable for 16GB RAM nodes
- **Performance:** 2B-VL vision-capable — needs GPU
- **Heavy:** 7B Q4 — retained for the cluster route validated by the dated acceptance below

> **Historical tool-calling observation (2026-03-16):** Qwen3-30B-A3B failed through the then-current llama.cpp Cognee `cognify`/tool route, while Qwen2.5-7B-Q4 performed better in that specific acceptance. This is not a blanket result for Qwen3, newer llama.cpp parsers, or the native workstation path.
> **Critical fix (2026-03-16):** Model config key must match model-registry.yaml (`eco-qwen2.5-7b` not `eco-qwen2.5-7b-q4`)

**Access (in-cluster):**

| Endpoint | Service DNS |
| :--- | :--- |
| Eco | `http://llama-box-api-eco.llama-box-system.svc:8080` |
| Performance | `http://llama-box-api-performance.llama-box-system.svc:8080` |
| Distributed | `http://llama-box-api-distributed.llama-box-system.svc:8080` |
| **LiteLLM (unified)** | `http://litellm.llama-box-system.svc:4000` |

> **Operator note:** as of 2026-03-12, the `perf` tier endpoint is present in LiteLLM model discovery but can still be unreachable until the warm replica policy is re-applied to the live cluster.

## Worker DaemonSets

| DaemonSet | Node Selector | Nodes | Purpose |
| :--- | :--- | :--- | :--- |
| `llama-box-worker-cpu` | (none) | pi-worker-1 | CPU-only RPC worker |
| `llama-box-worker-intel` | `fluxibri.ai/gpu-type=intel-igpu` | esprimo, worker-amd64 | Intel iGPU compute |
| `llama-box-worker-qualcomm` | `fluxibri.ai/gpu-type=qualcomm-adreno` | thinkpad-t14s | Qualcomm Adreno GPU |
| `llama-box-worker-rocm` | `fluxibri.ai/gpu-type=amd-rocm` | fluxibriserver | AMD ROCm (RX 7900 XTX) |
| `llama-box-worker-tegra` | `fluxibri.ai/gpu-type=nvidia-tegra` | jetson-desktop | NVIDIA Jetson CUDA |

---

## Application Stack (March 2026)

| Service | Version | Namespace | DNS / Access | Deploy Path |
| :--- | :--- | :--- | :--- | :--- |
| **Open WebUI** | v0.8.10 | default | `http://open-webui.default.svc:8080` | `deploy/k3s/apps/open-webui/` |
| **LiteLLM Proxy** | v1.82.0-stable | llama-box-system | `http://litellm.llama-box-system.svc:4000` | `deploy/k3s/llama-box/` |
| **llama.cpp** | b8373 | llama-box-system | per tier | `deploy/k3s/llama-box/` |
| **OpenManus Agent** | latest | default | Internal (no public svc) | `deploy/k3s/apps/openmanus/` |
| **Cognee MCP** | main | default | `http://cognee-mcp.default.svc:8000` | `deploy/k3s/core/cognee/` |
| **Cognee REST API** | main | default | `http://cognee-api.default.svc:8011` | `deploy/k3s/core/cognee/` |
| **Cognee User Proxy** | main | default | `http://cognee-mcp-user-proxy.default.svc:8010` | `deploy/k3s/core/cognee/` |
| **Cognee Visualizer** | latest | default | `https://cognee.fluxibri.lan` | `deploy/k3s/core/cognee/` |
| **Embedding Server** | latest | default | `http://embedding-server.default.svc:8080` | `deploy/k3s/core/cognee/` |
| **Ingest Status API** | latest | default | `https://ingest.fluxibri.lan` | `deploy/k3s/core/cognee/` |
| **Ingest Watcher** | latest | default | Background Service | `deploy/k3s/core/cognee/` |
| **Docling Service** | latest | default | `http://docling.default.svc:5001` | `deploy/k3s/core/cognee/` |
| **SearXNG** | latest | search | `http://searxng.search.svc:8080` | `deploy/k3s/apps/search/` |
| **n8n** | latest | llama-box-system | port-forward svc/n8n | `deploy/k3s/apps/n8n/` |
| **Grafana** | 11.4.0 | monitoring | port-forward svc/monitoring-grafana | `deploy/k3s/monitoring/` |
| **Prometheus** | v3.10.0 | monitoring | port-forward svc/prometheus-operated | `deploy/k3s/monitoring/` |
| **KEDA** | v2.19.0 | keda | Autoscaling | Helm |
| **Traefik** | v3.6.10 | kube-system | Ingress | `deploy/k3s/core/traefik/` |
| **Registry** | latest | registry | `registry.registry.svc.cluster.local:5000` | `deploy/k3s/core/` |

---

## MCP Server Fleet (March 2026)

| Server | Transport | Port | Status |
| :--- | :--- | :--- | :--- |
| **cognee-mcp-user-proxy** | SSE (LiteLLM injection) | 8010 | ✅ Active |
| **mcp-filesystem** | stdio (kubectl exec) | — | ✅ Active (2 replicas) |
| **mcp-fetch** | stdio (kubectl exec) | — | ✅ Active (3 replicas) |
| **mcp-searxng** | stdio (kubectl exec) | — | ✅ Active (2 replicas) |
| **mcp-sqlite** | stdio (kubectl exec) | — | ✅ Active |
| **mcp-router** | stdio (kubectl exec) | — | ✅ Active |
| **mcp-git** | stdio (kubectl exec) | — | ✅ Active (2 replicas) |

> **LiteLLM SSE path:** `Enduser → Open WebUI → LiteLLM → cognee-mcp-user-proxy (SSE :8010) → cognee-mcp (:8000)`
> **Direct stdio path:** `Agent → kubectl exec → mcp-pod`

---

## Benchmarks (2026-03-16)

| Tier | Model | TTFT (s) | TPS | Tool-Calling | Reliability |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Eco (0.5B)** | Qwen2.5-0.5B | 0.2s | 40.66 | ❌ No | 100% |
| **Performance (2B)** | Qwen2-VL-2B | 0.6s | 45.23 | ⚠️ Weak | 100% |
| **Heavy (7B Q4)** | Qwen2.5-7B-Q4 | 0.8s | 35.0 | ✅ Yes (0.753 F1) | 100% |

> **Note:** Model tier selection is now ConfigMap-driven. See `docs/2_how-to/guides/Model_Tier_Selection.md`

---

## Strategy Roadmap

1. **Autonomous Energy Steering**: ✅ Implemented
2. **Cross-Team API Integration (montage-ai)**: ✅ Implemented
3. **LiteLLM Unified Proxy**: ✅ Stable (v1.82.0, 10 models)
4. **Cluster Hardening**: ✅ Done (stale DaemonSets, namespaces cleaned)
5. **Cognee GraphRAG Deployment**: ✅ Done
6. **Third-Party Updates**: ✅ Done (KEDA 2.19.0, llama.cpp b8373, Traefik v3.6.10, Prometheus v3.10.0)
7. **Tool-Calling Optimization**: ✅ Done (Qwen2.5-7B-Q4 for heavy tier)
8. **Zero-Trust Hardening**: ⏳ Pending — inter-namespace network policies
9. **Mesh Resilience (Netbird)**: ⏳ Pending
