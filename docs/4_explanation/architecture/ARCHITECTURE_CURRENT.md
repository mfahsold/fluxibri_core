---
title: "Fluxibri Architecture (Current)"
summary: Sovereign, energy-aware AI stack with Open WebUI/n8n, K3s + KubeAI (Ollama-first), shared model cache, and mesh networking.
updated: 2025-12-16
---

# Fluxibri Architecture (Current)

Core idea: A self-hosted, energy-aware AI stack built on K3s + KubeAI with Open WebUI as the primary UX, n8n for automation, shared model cache, and mesh networking (Tailscale/Headscale). Ollama is the default inference backend; vLLM is optional for GPU tiers. ComfyUI is optional for multimodal.

## 1. Component Map

- **Frontend/Automation:** Open WebUI (primary UI), n8n (workflows), optional ComfyUI (multimodal).
- **API & Orchestration:** Fluxibri API server + orchestrator (routes OpenAI-compatible `/v1/*`, resolves tiers, applies energy mode).  
- **Inference:** KubeAI gateway with Ollama workers (micro/small) and optional GPU workers (big/reasoning). Scale-to-zero pattern for big GPU deployments.
- **Models:** Shared `/models` RWX cache (NFS) with prefetch jobs; dynamic model availability per node.
- **Retrieval:** Warp-Core vector store; roadmap to hybrid (dense + sparse) and contextual chunking; GraphRAG future.
- **Energy:** Telemetry (products/energy-scheduler) ingesting solar/battery/grid price; budget calculator + power profiles; Honey Badger scheduler integration (roadmap) to steer jobs to green/power-available nodes.
- **Networking:** Mesh via Tailscale (Headscale optional) for node join/leave; service mesh-lite (mTLS) optional in-cluster.
- **Observability:** Prom/Grafana (in place); OpenTelemetry tracing API→Embedder→Vector→LLM (roadmap); TUI for stack control.

## 2. Deployment View

- **Cluster:** K3s, Traefik ingress, namespaces for core (Fluxibri) and `kubeai-system`.
- **Inference Pods:** Ollama CPU pods for micro/small; optional GPU pods for big/reasoning; ComfyUI optional.  
- **Data:** RWX PVC for `/models`; Redis for state; Warp-Core storage; Open WebUI/n8n PVCs.
- **Networking:** Mesh VPN for node discovery; MagicDNS/Headscale optional. Internal services addressed by DNS, not localhost.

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
| Inference             | Ollama (CPU) micro/small; optional GPU pods          | Reasoning models (DeepSeek-R1/Qwen), scale-to-zero GPU |
| RAG                   | Warp-Core dense search                               | Hybrid dense+sparse; contextual chunking; GraphRAG     |
| Frontends             | Open WebUI, n8n; ComfyUI optional                    | Agentic workflows, bundled n8n flows                   |
| Energy                | Telemetry + budget calc (stub scheduler)             | Honey Badger scheduler, node energy labels, power capping |
| Networking            | Tailscale mesh                                       | Headscale option, service mesh-lite mTLS               |
| Observability         | Prom/Grafana dashboards                              | OpenTelemetry tracing end-to-end                       |

## 6. Interfaces (essentials)

- **OpenAI-compatible:** `/v1/chat/completions` via API server → orchestrator → KubeAI/Ollama.
- **Energy:** `/api/v1/energy/status`, `/api/v1/energy/stream` (SSE).
- **n8n/Open WebUI:** internal service DNS; model endpoint `http://kubeai.kubeai-system.svc.cluster.local/openai/v1` from in-cluster.

Keep this document aligned with the current stack; retire detailed legacy variants into archive summaries.
