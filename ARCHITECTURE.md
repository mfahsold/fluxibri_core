---
title: "Fluxibri Architecture"
updated: 2026-03-06
---

# Fluxibri Architecture

Distributed, energy-aware AI platform for sovereign inference on heterogeneous edge hardware. Supports **local Docker** (single machine) and **K3s cluster** (8 nodes) modes.

## Overview

The primary interaction loop is: **End User -> Open WebUI -> LiteLLM -> (Models & Cognee GraphRAG/MCP)**. 
Clients (like Open WebUI, n8n, Claude CLI) connect to the **LiteLLM** proxy (port 4000) for unified routing, which automatically injects conversational context using **Cognee**.

## 3-Tier Inference

| Tier | Service | Model | Hardware | Use Case |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | `llama-box-api-eco` | Qwen 0.5B | CPU | Fast verification |
| **Performance** | `llama-box-api-performance` | Qwen 2B-VL | GPU | Coding + vision |
| **Heavy** | `llama-box-api-distributed` | Qwen 32B | Multi-node RPC | Deep reasoning |

Heavy tier uses distributed RPC inference: 32B model split across nodes via llama.cpp.

## Polyglot Design

- **Go:** Cluster tooling, `fluxibri` CLI, energy scheduling, device plugins
- **Python:** AI logic, RAG, MCP, embeddings, parsers (Docling)

Domains communicate over standard network boundaries (SSE, REST, JSON-RPC/stdio).

## MCP Integration (Model Context Protocol)

Two paths for tool access:

- **Server-Side (SSE):** LiteLLM injects tools (memory) automatically
- **Client-Side (stdio):** High-throughput agents via `kubectl exec`

## Knowledge Engine

**Cognee GraphRAG** provides persistent memory combining:
- Vector search (semantic similarity)
- Knowledge graphs (entity relationships)
- Multi-user isolation (dataset-level via `ENABLE_BACKEND_ACCESS_CONTROL`)
- Interactive visualization (cognee-graph-visualizer service)

**Security:** Row-Level Security enforced at database layer (not LLM system prompt).

## Energy Steering

**Kepler** tracks per-pod energy consumption. Prometheus + Grafana provide dashboards. Steering logic biases workload placement toward renewable power windows.

## Ingestion Loop & Resource Guardrails

Document processing follows a high-concurrency pipeline: 
1. **Upload:** File lands in shared volume.
2. **Parsing:** `docling` extracts text (8GB RAM required for textbooks).
3. **Ingestion:** `cognee` builds the knowledge graph.
4. **Feedback:** Background poller provides real-time status in the UI.

To prevent system-wide instability during heavy OCR tasks, `docling` is limited to 1 CPU and **12GB** memory with a **1200s** (20 min) processing timeout (Shadow Timeout guardrail).

## Extensibility: Hybrid UX Strategy

We strictly separate global UI modifications from chat logic to ensure update-safety:
- **Global UI (Static Mounts):** Modals, tours, and background trackers are mounted as read-only files (`loader.js`) over Open WebUI static assets.
- **Chat Layer (Tools/Functions):** Content *inside* the chat stream (like graph visualizations) is handled by native Python tools.

## Infrastructure

- K3s cluster with CoreDNS, local registry, NFS-backed model cache
- Kustomize overlays for dev/prod
- NetworkPolicies and restricted pod security

## References

- [Conceptual Architecture](docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md)
- [Live Cluster State](deploy/k3s/CLUSTER_STATE.md)
- [Developer Quickstart](DEVELOPER_QUICKSTART.md)
- [Resource Management](docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md)
