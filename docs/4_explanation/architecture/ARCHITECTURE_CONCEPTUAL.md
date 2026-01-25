---
title: "Fluxibri Conceptual Architecture"
summary: "High-level overview of Fluxibri components and their relationships"
updated: 2026-01-14
---

Fluxibri is a distributed, energy-aware AI platform designed for sovereign and sustainable operations.

## 🏗️ System Overview (Conceptual)

```text
┌─────────────────────────────────────────────────────────────────┐
│              Fluxibri Distributed AI Stack (2026)               │
├─────────────────────────────────────────────────────────────────┤
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Clients (Open WebUI, n8n, CLI) ──► llama-box (C-IP)    │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              │                                     │
│                              ▼                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ AI Cluster Operations (llama.cpp RPC, Model Caching)     │    │
│  │                                                           │    │
│  │  • llama-box: Distributed RPC inference (Heterogeneous)  │    │
│  │  • Models: Shared RWX NFS cache (/models)               │    │
│  │  • Discovery: Internal ClusterDNS / static wiring        │    │
│  │  • Scheduling: Energy-aware steering (Kepler-based)      │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ AI Agent Integration (MCP Servers via stdio)            │    │
│  │                                                           │    │
│  │  Transport: stdio (JSON-RPC over pipes)                 │    │
│  │  Clients: GitHub Copilot, Claude (Cline), Cursor        │    │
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

- **Frontend/Automation:** Open WebUI (primary UI) and n8n (workflows) leverage the OpenAI-compatible **llama-box** API.
- **Inference Stack:** **llama.cpp (llama-box)** provides distributed RPC inference across heterogeneous nodes (AMD ROCm, NVIDIA CUDA, CPU), maximizing hardware utilization.
- **AI Agents:** Official Anthropic MCP servers are integrated as first-class services, enabling agents to interact with the environment via standardized tools.
- **Energy Framework:** Kepler provides real-time power metrics, which are consumed by the **Energy Steering Controller** to align compute workloads with available energy budgets.
- **Observability:** A full Prometheus/Grafana stack monitors resources and energy consumption, ensuring transparent and efficient operations.

## 🔗 Related Documents

- **Live Cluster State:** [deploy/k3s/CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) (Names, IPs, and Status)
- **Deployment Guide:** [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](../../2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- **Agent Rules:** [AGENTS.md](../../../AGENTS.md)
