---
title: "Fluxibri Architecture (Current)"
summary: "Sovereign, energy-aware AI stack with Open WebUI/n8n, K3s + Exo (distributed P2P), multi-GPU heterogeneous, MCP protocol integration, local-first with optional cloud burst."
updated: 2026-01-06
---

# Fluxibri Architecture (Current - January 2026)

Core idea: A self-hosted, energy-aware AI stack built on K3s + **Exo** (distributed P2P inference) with Open WebUI as primary UX, n8n for automation, shared model cache, and MCP protocol integration. Multi-GPU heterogeneous (NVIDIA + AMD + Qualcomm) support. Local-first architecture with optional cloud burst (cgpu) for scale.

## 1. Component Map

- **Frontend/Automation:** Open WebUI (primary UI), n8n (workflows), optional ComfyUI (multimodal).
- **API & Orchestration:** Fluxibri API server + orchestrator (routes OpenAI-compatible `/v1/*` via Exo).  
- **Inference:** **Exo** DaemonSet for distributed P2P inference across multi-GPU heterogeneous cluster (NVIDIA CUDA/ROCm, AMD ROCm, Qualcomm Adreno, Apple Metal).
- **Models:** Shared `/models` RWX cache (NFS) with prefetch jobs; dynamic model availability per node.
- **Retrieval:** LanceDB (in-process vector embeddings); roadmap to hybrid (dense + sparse) and contextual chunking; GraphRAG future.
- **AI Agents:** Official Anthropic MCP servers (filesystem, fetch, git, sqlite, puppeteer) as first-class cluster services; stdio transport via kubectl exec.
- **Energy:** Kepler eBPF energy tracking (per-pod power attribution); bare metal 6-layer optimization (CPU isolation, power mgmt, network tuning).
- **Networking:** Netbird (private mesh) for node discovery; optional zrok for public ingress; no forced cloud dependency.
- **Observability:** Prometheus + Grafana (metrics), **Loki + Promtail** (log aggregation, JSON parsing); TUI for stack control.

## 2. Deployment View

- **Cluster:** K3s v1.34.3+k3s1, 7 nodes (1 control-plane, 6 workers), Traefik ingress, single namespace `default` (flat topology).
- **Inference:** Exo DaemonSet (all nodes) for distributed P2P inference; scale-free, no manual pod management.
- **MCP Servers:** 5 official Anthropic MCP services (filesystem 2×, fetch 3×, git 2×, sqlite 1×, puppeteer 1×) with stdio transport.
- **Data:** RWX PVC for `/models` (NFS-backed shared cache); Prometheus PVC; Loki PVC (10Gi, 7-day retention); Open WebUI/n8n PVCs.
- **Networking:** Netbird mesh for node discovery; service DNS internal; optional zrok for public ingress. No cloud dependency.

## 3. Dynamic Hardware & Model Availability

- Nodes can join/leave; KubeAI/Orchestrator should refresh model availability per node.  
- Big-tier GPU models use scale-to-zero (`0→1→0`) to avoid idle VRAM burn; document operational pattern.
- Shared cache prevents duplicate downloads; prefetch jobs warm `/models` before enabling deployments.

## 4. Energy-Aware Operation

- Telemetry polls PV/battery/grid price (see `docs/2_how-to/ops/PV_Energy_Integration.md`).  
- API server exposes `/api/v1/energy/status|stream`.  
- Scheduler roadmap: annotate nodes with energy cost, delay batch jobs to green windows, and adjust big-tier scaling based on budget.

## 5. Current vs Roadmap

| Area                  | Current                                               | Roadmap                                                |
|-----------------------|-------------------------------------------------------|--------------------------------------------------------|
| Inference             | **Exo P2P** multi-GPU heterogeneous (NVIDIA/AMD/Qualcomm) | Cloud burst (cgpu integration), Llama 3.2 1B edge     |
| RAG                   | LanceDB in-process embeddings                        | Hybrid dense+sparse, contextual chunking, GraphRAG     |
| AI Agents             | **MCP servers** (Official Anthropic v0.6.3)          | Extended MCP ecosystem, Firecrawler web scraping       |
| Frontends             | Open WebUI, n8n; ComfyUI optional                    | Agentic workflows, bundled n8n flows                   |
| Energy                | **Kepler eBPF** energy tracking (6-layer optimization) | Carbon-aware scheduling, cloud burst ROI optimization  |
| Logging               | **Loki + Promtail** (JSON parsing, 7d retention)     | Alert rules (error rate, latency P95), audit logging    |
| Networking            | **Netbird mesh** (node discovery)                    | Cloudflare tunnel integration, service mesh (Cilium)   |
| Observability         | **Prometheus/Grafana** metrics + **Loki** logs       | OpenTelemetry tracing end-to-end, SLO monitoring       |

## 6. Interfaces (essentials)

- **OpenAI-compatible:** `/v1/chat/completions` via Exo API (ClusterIP `exo-api.default.svc.cluster.local:8000`).
- **Energy:** Kepler metrics (port 8888); energy-aware pod scheduling annotations.
- **MCP Agents:** stdio transport via `kubectl exec -i deployment/mcp-* -- [server command]`; supported by GitHub Copilot, Claude (Cline), Cursor.
- **Logging:** Loki logs at `loki.logging.svc.cluster.local:3100`; Grafana datasource auto-configured; JSON log parsing for structured queries.
- **n8n/Open WebUI:** internal service DNS; model endpoint via Exo API (local, no external dependency, <2ms latency).

Keep this document aligned with the current stack; retire detailed legacy variants into archive summaries.
