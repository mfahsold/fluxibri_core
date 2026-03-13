# Cluster State (March 2026)

> **Single source of truth for live node IPs, endpoints, and fleet status.**
> Never duplicate this data elsewhere — link to this file.

Last updated: **2026-03-13**

## Current Operator Status

- Canonical baseline path: `make -C deploy/k3s reconcile-config`
- Baseline verification: `scripts/ops/push-registry-config.sh --check` → `7 OK, 0 failed`
	- Cluster health gate: `kubectl get pods -A --field-selector=status.phase!=Running,status.phase!=Succeeded`
	- AI stack health gate: `make -C deploy/k3s ai-health` (calls `scripts/ops/check-ai-stack-health.sh`)
- Cognee Access Test: `scripts/diag/check-cognee-access.sh` → ✅ Resolved
- Perf connectivity audit: LiteLLM still reports `OpenAIException - Connection error` for `perf` when the tier sits at `0` replicas.
- KEDA metric audit: `sum(fluxibri_orchestrator_active_requests{tier="performance"})` and `max(fluxibri_energy_profile_active)` currently return empty vectors in Prometheus, so the live ScaledObject stays inactive.
- Current mitigation: keep the `perf` tier warm by policy (`minReplicaCount: 1` in repo) until a real LiteLLM-side request metric is exposed and scraped.

> High CPU/memory on nodes labeled `fluxibri.ai/workstation=true` is **informational** (interactive developer load), not a cluster-baseline failure.

---

## Known Non-Critical Issues (2026-03-13)

| Issue | Root Cause | Status |
| :--- | :--- | :--- |
| `kepler/kepler-exporter-*` pending (2 pods) | Port conflict with legacy `kepler-system` DaemonSet; migration in-progress | ⚠️ Legacy `kepler-system` still operational |
| `llama-box-worker-adreno` pending | `hostPort: 50051/50052` conflict on `codeai-thinkpad-t14s-gen-6` (node re-joined 2026-03-13) | ⚠️ Other RPC workers active |
| `llama-box-worker-legacy-*` pending (2 pods) | Legacy hardware nodes removed from fleet | ⚠️ Intentionally pending; no action needed |
| `mcp-git` CrashLoopBackOff | SSH credentials are placeholder values; service non-functional until real keys are provisioned | ⚠️ Configure `mcp-git-credentials` secret with valid SSH key + known_hosts |
| `twingate-connector` scaled to 0 | Missing `TWINGATE_ACCESS_TOKEN` env var; was crashing 867+ times | ⏸ Scaled down 2026-03-13; re-enable when credentials are available |

> **Resolved 2026-03-13:** `mcp-sqlite` orphaned PVC (thinkpad re-joined, path lost) → deleted + recreated; `embedding-server` stuck rolling update (CPU saturation on `codeai-fluxibriserver`) → `Recreate` strategy applied + pod cycled; `mcp-git` quota violation (`setup-git` init container missing `requests.cpu`/`requests.memory`) → resource requests added.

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

**Status: ✅ OPERATIONAL — Tiered**

| Tier | Model | Deployment | Target Hardware | Status |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | Qwen 2.5 0.5B | `llama-box-eco` | RPi5 (`pi-worker-1`) | ✅ Active |
| **Performance** | Qwen2-VL 2B | `llama-box-performance` | NVIDIA Jetson (CUDA) | ⚠️ Warm-pod policy expected; live KEDA object still inactive |
| **Distributed** | Qwen 2.5 32B | `llama-box-distributed` | AMD ROCm Head + Mesh | ✅ Standby (KEDA) |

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

| Service | Namespace | DNS / Access | Deploy Path |
| :--- | :--- | :--- | :--- |
| **Open WebUI v0.8.10** | default | `http://open-webui.default.svc:8080` | `deploy/k3s/apps/open-webui/` |
| **OpenManus Agent** | default | Internal (no public svc) | `deploy/k3s/apps/openmanus/` |
| **Cognee MCP** | default | `http://cognee-mcp.default.svc:8000` | `deploy/k3s/core/cognee/` |
| **Cognee User Proxy** | default | `http://cognee-mcp-user-proxy.default.svc:8010` | `deploy/k3s/core/cognee/` |
| **Cognee Visualizer** | default | `https://cognee.fluxibri.lan` | `deploy/k3s/core/cognee/` |
| **Embedding Server** | default | `http://embedding-server.default.svc:8080` | `deploy/k3s/core/cognee/` |
| **Ingest Status API** | default | `https://ingest.fluxibri.lan` | `deploy/k3s/core/cognee/` |
| **Ingest Watcher** | default | Background Service | `deploy/k3s/core/cognee/` |
| **Docling Service** | default | `http://docling.default.svc:5001` | `deploy/k3s/core/cognee/` |
| **SearXNG** | search | `http://searxng.search.svc:8080` | `deploy/k3s/apps/search/` |
| **LiteLLM Proxy** | llama-box-system | `http://litellm.llama-box-system.svc:4000` | `deploy/k3s/llama-box/` |
| **n8n** | llama-box-system | port-forward svc/n8n | `deploy/k3s/apps/n8n/` |
| **Grafana** | monitoring | port-forward svc/monitoring-grafana | `deploy/k3s/monitoring/` |
| **Prometheus** | monitoring | port-forward svc/prometheus-operated | `deploy/k3s/monitoring/` |
| **Registry** | registry | `registry.registry.svc.cluster.local:5000` | `deploy/k3s/core/` |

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
| **mcp-git** | stdio (kubectl exec) | — | ⚠️ CrashLoopBackOff — placeholder SSH credentials; configure `mcp-git-credentials` secret |

> **LiteLLM SSE path:** `Enduser → Open WebUI → LiteLLM → cognee-mcp-user-proxy (SSE :8010) → cognee-mcp (:8000)`
> **Direct stdio path:** `Agent → kubectl exec → mcp-pod`

---

## Benchmarks (2026-02-03)

| Tier | TTFT (s) | TPS | Reliability |
| :--- | :--- | :--- | :--- |
| **Eco (0.5B)** | 0.2s | 28.1 | 100% |
| **Performance (2B-VL)** | 0.6s | 21.1 | 100% |
| **Distributed (32B)** | 12.5s | 1.02 | 99% |

---

## Strategy Roadmap

1. **Autonomous Energy Steering**: ✅ Implemented
2. **Cross-Team API Integration (montage-ai)**: ✅ Implemented
3. **LiteLLM Unified Proxy**: ✅ Stable (10 models)
4. **Cluster Hardening**: ✅ Done (stale DaemonSets, namespaces cleaned)
5. **Cognee GraphRAG Deployment**: ✅ Done (March 2026)
6. **Zero-Trust Hardening**: ⏳ Pending — inter-namespace network policies
7. **Mesh Resilience (Netbird)**: ⏳ Pending
8. **Full GitOps**: 🔄 In Progress — repo-native reconciliation
