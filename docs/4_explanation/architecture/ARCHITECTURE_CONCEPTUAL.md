---
title: "Fluxibri Conceptual Architecture"
summary: "High-level overview of Fluxibri components and their relationships"
updated: 2026-02-11
---

Fluxibri is a distributed, energy-aware AI platform designed for sovereign and sustainable operations.

## 🏗️ System Overview (Conceptual)

```text
┌─────────────────────────────────────────────────────────────────┐
│              Fluxibri Distributed AI Stack (2026)               │
├─────────────────────────────────────────────────────────────────┤
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Clients (Open WebUI, n8n, CLI) ──► LiteLLM Proxy (4000) │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              │                                     │
│                              ▼                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ AI Cluster Operations (llama.cpp RPC, Model Caching)     │    │
│  │                                                           │    │
│  │  • LiteLLM: Unified Model Access & Routing               │    │
│  │  • MCP Gateway (SSE): Central Tool Injection             │    │
│  │  • llama-box: Distributed RPC inference (Heterogeneous)  │    │
│  │  • Models: Shared RWX NFS cache (/models)               │    │
│  │  • Discovery: Internal ClusterDNS / static wiring        │    │
│  │  • Scheduling: Energy-aware steering (Kepler-based)      │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ AI Agent Integration (Dual Routing Path)                │    │
│  │                                                           │    │
│  │  1. Server-Side (SSE): LiteLLM -> MCP Servers           │    │
│  │  2. Client-Side (stdio): Agent -> kubectl exec -> MCP   │    │
│  │                                                           │    │
│  │  Clients: GitHub Copilot, Claude CLI, Cline, Cursor     │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Monitoring & Energy (Prometheus, Grafana, Kepler)       │    │
│  │                                                           │    │
│  │  • Prometheus: 15-day retention, all endpoints scraped   │    │
│  │  • Grafana: Dashboards (CPU, RAM, SLOs, power, Kepler)  │    │
│  │  • Kepler: Per-pod energy tracking (eBPF)               │    │
│  │  • Energy Steering: Real-time budget vs actual drain     │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Core Infrastructure (K3s, Networking, Storage)          │    │
│  │                                                           │    │
│  │  • CoreDNS: Cluster DNS / dnsmasq (Wildcards)           │    │
│  │  • Registry: Private (registry.registry.svc.cluster.local)│    │
│  │  • PersistentVolumes: localsync / local-path / NFS      │    │
│  │  • Security: Restricted PodSecurity, RBAC               │    │
│  └─────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────┘
```

## 🏗️ Key Components

- **Frontend/Automation:** Open WebUI (primary UI) and n8n (workflows) leverage the OpenAI-compatible **LiteLLM** proxy for unified model access.
- **Unified Proxy:** **LiteLLM** (Port 4000) acts as an abstraction layer, providing load balancing, fallback routing, and a consistent API for all tiers.
- **Inference Stack:** **llama.cpp (llama-box)** provides distributed RPC inference across heterogeneous nodes (AMD ROCm, NVIDIA CUDA, CPU), maximizing hardware utilization.
- **AI Agents**: Fluxibri supports two integration paths for Model Context Protocol (MCP):
  - **Server-Side Injection (SSE)**: LiteLLM maintains a persistent HTTP connection to core MCP servers (like `cognee-mcp-user-proxy`). It injects these tools automatically into the system prompt of all proxied models. This ensures **"Eternal Memory"** is available regardless of which client is used.
  - **Client-Side Binding (stdio)**: High-performance agents (like Claude CLI/Claude Code) connect directly to MCP pods via `kubectl exec`. This is used for data-intensive tools like filesystem access and local git operations.
- **Eternal Memory**: A SOTA persistent knowledge layer using vector embeddings (NumPy) and SQLite, enabling agents to retrieve long-term context across the entire cluster.
- **Claude Plugins & Skills**: Fluxibri integrates Anthropic's plugin architecture, allowing specialized agents and procedural "Skills" to be loaded into the environment directly.

## 🔗 Related Documents

- **Live Cluster State:** [deploy/k3s/CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) (Names, IPs, and Status)
- **Deployment Guide:** [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](../../2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- **Agent Rules:** [AGENTS.md](../../../AGENTS.md)
