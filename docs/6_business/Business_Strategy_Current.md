---
title: "Business Strategy (Current)"
summary: Current go-to-market and focus for Fluxibri—sovereign, energy-aware AI stacks with Open WebUI/n8n/ComfyUI frontends.
updated: 2025-12-16
---

# Business Strategy (Current)

## Positioning

- **Sovereign AI stack**: 100% self-hosted by default, no public cloud runtime; Open WebUI for UX, n8n for automation, ComfyUI for multimodal.
- **Energy-aware by design**: Scheduling steers work to green/power-available nodes; dynamic node join/leave supported.
- **Operationally simple**: TUI + scripted K3s bootstrap; “git clone to RAG” in minutes.

## Target segments

1) **Mid-size orgs with data residency needs** (EU/GDPR, CLOUD Act avoidance) running on mixed CPU/GPU edge hardware.  
2) **Energy-sensitive operators** (community PV, co-ops, labs) wanting to align compute with solar/battery windows.  
3) **Automation-first teams**: want Open WebUI for prompt UX plus n8n for workflows (back-office, RAG agents, ETL).

## Offer/solution

- Pre-integrated stack: K3s + KubeAI (Ollama primary), Open WebUI, n8n, shared model cache, mesh networking (Tailscale/Headscale).
- Energy-aware scheduler (Honey Badger roadmap) + dynamic model availability per node.
- Reference architectures: single-node CPU, GPU node add-ons, shared `/models` RWX cache, optional ComfyUI for multimodal.

## Go-to-market (GTM)

- **Proof points**: fast local RAG demo, reasoning model support (DeepSeek/Qwen), Open WebUI + n8n automation flows.  
- **Bundles**:
  - Starter (CPU + micro/small models, RAG demo, Open WebUI + n8n).
  - Performance (GPU node, big tier models, energy-aware scaling pattern).
  - Sovereign Mesh (Headscale option, shared model cache, multi-node join/leave guide).
- **Services**: install/ops playbook, energy-signal integration workshop (solar/battery/grid), model curation and benchmarking.

## Near-term priorities (next 90 days)

- Ship Honey Badger v1 (local solar + grid signals surfaced to scheduler/API).
- Reasoning-ready tiers (DeepSeek-R1/Qwen2.5) with scale-to-zero GPU pattern.
- Hybrid retrieval upgrade (dense + sparse) and contextual chunking in Warp-Core pipeline.
- OpenTelemetry tracing across API → Embedder → Vector → LLM; Grafana dashboards for energy signals.
- Update marketing site + investor deck aligned to energy/sustainability + sovereignty messaging.

## Success signals

- <15 min install-to-RAG on fresh node; documented GPU scale-to-zero pattern used in field.
- At least one energy-aware deployment (solar/battery signals steering workload) live.
- n8n workflows bundled for 3–5 reference automations (back-office, RAG agent, ETL).
- Model cache reuse across ≥2 nodes; zero duplicate downloads for shared models.
