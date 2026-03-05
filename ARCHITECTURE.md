---
title: "Fluxibri Architecture"
updated: 2026-02-10
---

# Fluxibri Architecture

Fluxibri is a distributed, energy-aware AI platform designed for sovereign and sustainable inference on heterogeneous edge hardware. It runs on a K3s cluster spanning ARM and x86 nodes.

## System Overview

Clients (Open WebUI, n8n, Claude CLI) connect to a **LiteLLM** proxy (port 4000) that provides a unified OpenAI-compatible API. LiteLLM routes requests to the appropriate inference tier based on model name.

## 3-Tier LLM Inference

| Tier | Service | Model | Hardware | Use Case |
| :--- | :--- | :--- | :--- | :--- |
| **Eco** | `llama-box-api-eco` | Qwen 0.5B | Single node (CPU/GPU) | Fast verification, simple edits |
| **Performance** | `llama-box-api-performance` | Qwen 2B-VL | Single node (GPU) | Coding, vision-capable reasoning |
| **Heavy** | `llama-box-api-distributed` | Qwen 32B | Multi-node RPC | Architecture, complex logic, deep research |

The Heavy tier uses **distributed RPC inference** via llama-box: the 32B model is split across multiple nodes using llama.cpp's RPC backend, enabling large models on commodity hardware.


## Language & Microservice Boundaries (SOTA Polyglot Design)

Fluxibri explicitly embraces a separated polyglot architecture to minimize technical debt and satisfy the "Anti-Addition-Bias" (use the right native ecosystem):

*   **Go (Infrastructure & Control Plane):** 
    All core cluster tooling, the `fluxibri` CLI, energy scheduling, device plugins, and system-level operators are written in Go. Go provides static binaries, millisecond startups, low RAM footprint, and is the undisputed native tongue of Kubernetes.
    *Location:* `cmd/`, `pkg/`, `internal/`
*   **Python (AI, Data, & Open Brain Plane):** 
    All data parsing, embedding generation, RAG, and complex Model Context Protocol (MCP) logic is written in Python. SOTA Hybrid Multi-Tenant RAG is powered by PostgreSQL/pgvector connected via FastMCP (`mcp-open-brain`). Python dominates the ML/AI ecosystem (`litellm`, `fastmcp`, `docling`). Forcing this logic into Go would require heavy boilerplate, unstable C-bindings, and massive technical debt.

These domains do not mix in code. They communicate exclusively over standard network boundaries (SSE, REST, JSON-RPC via stdio).

## AI Agent Integration

Fluxibri supports two MCP (Model Context Protocol) integration paths:

- **Server-Side (SSE)**: LiteLLM injects MCP tools (like Eternal Memory) into all proxied requests automatically.
- **Client-Side (stdio)**: High-performance agents (Claude CLI) connect directly to MCP pods via `kubectl exec`.


## Open Brain (Secure Multi-Tenancy & RAG)

The cognitive core of the system is the **Open Brain** (Python FastMCP + PostgreSQL `pgvector`). 
It provides an "Eternal Memory" for all agents and models connected to the system.

**Bulletproof Row-Level Security (RLS)**
To enable safe Multi-Tenancy (e.g., Alice and Bob inside "Acme Corp"), Fluxibri DOES NOT rely on injecting permissions via the LLM's system prompt to avoid Prompt-Injection.
Instead, it uses **Server-Side Context Injection**:
1. Users log into Open WebUI.
2. The model calls the standard `search_knowledge(query)` tool.
3. Open WebUI natively intercepts the action and injects the cryptographically validated `__user__` Identity (User ID + Group ID) directly into the Python backend.
4. The backend runs the Postgres search with strict `WHERE org_id = X AND (is_public = TRUE OR user_id = Y)`.

This guarantees that Bob can never retrieve Alice's private vectors, completely bypassing the LLM's autonomy in security decisions.


## Open Brain (Secure Multi-Tenancy & RAG)

The cognitive core of the system is the **Open Brain** (Python FastMCP + PostgreSQL `pgvector`). 
It provides an "Eternal Memory" for all agents and models connected to the system.

**Bulletproof Row-Level Security (RLS)**
To enable safe Multi-Tenancy (e.g., Alice and Bob inside "Acme Corp"), Fluxibri DOES NOT rely on injecting permissions via the LLM's system prompt to avoid Prompt-Injection.
Instead, it uses **Server-Side Context Injection**:
1. Users log into Open WebUI.
2. The model calls the standard `search_knowledge(query)` tool.
3. Open WebUI natively intercepts the action and injects the cryptographically validated `__user__` Identity (User ID + Group ID) directly into the Python backend.
4. The backend runs the Postgres search with strict `WHERE org_id = X AND (is_public = TRUE OR user_id = Y)`.

This guarantees that Bob can never retrieve Alice's private vectors, completely bypassing the LLM's autonomy in security decisions.

## Energy-Aware Scheduling

Kepler (eBPF-based) tracks per-pod energy consumption. Prometheus + Grafana provide dashboards for CPU, RAM, SLOs, and power budgets. The energy manager steers inference load based on real-time energy availability.

## Core Infrastructure

- **K3s** cluster with CoreDNS, private registry, and NFS-backed model cache
- **Kustomize** overlays for dev/prod environments
- **NetworkPolicies** and restricted PodSecurity for isolation

## Detailed Documentation

- **Conceptual Architecture:** [docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md](docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md)
- **Live Cluster State:** [deploy/k3s/CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)
- **Developer Quick Reference:** [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md)
- **Resource Management:** [docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md](docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md)
