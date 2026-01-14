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
│  │ Clients (Open WebUI, n8n, CLI) ──► Exo API (ClusterIP)  │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              │                                     │
│                              ▼                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ AI Cluster Operations (Exo P2P, Shared Model Cache)     │    │
│  │                                                           │    │
│  │  • Exo: Distributed sharded inference (Heterogeneous)    │    │
│  │  • Models: Shared RWX NFS cache (/models)               │    │
│  │  • Discovery: Netbird Mesh Networking                    │    │
│  │  • Scheduling: Energy-aware steering (Kepler-based)      │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ AI Agent Integration (MCP Servers via stdio)            │    │
│  │                                                           │    │
│  │  Transport: stdio (JSON-RPC over pipes)                 │    │
│  │  Clients: VSCode Copilot, Claude (Cline), Cursor        │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Monitoring & Energy (Prometheus, Grafana, Kepler)       │    │
│  │                                                           │    │
│  │  • Prometheus: 15-day retention, all endpoints scraped   │    │
│  │  • Grafana: Dashboards (CPU, RAM, disk, power)          │    │
│  │  • Kepler: Per-pod energy tracking (eBPF)               │    │
│  │  • Energy Steering: Real-time budget vs actual drain     │    │
│  └─────────────────────────────────────────────────────────┘    │
│                              ▲                                     │
│                              │                                     │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Core Infrastructure (K3s, Networking, Storage)          │    │
│  │                                                           │    │
│  │  • CoreDNS: Cluster DNS                                 │    │
│  │  • Registry: Private (registry.registry.svc.cluster.local)│    │
│  │  • PersistentVolumes: NFS (models cache, data)          │    │
│  │  • Security: Restricted PodSecurity, RBAC               │    │
│  └─────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────┘
```

## 🏗️ Key Components

- **Frontend/Automation:** Open WebUI (primary UI) and n8n (workflows) leverage the OpenAI-compatible Exo API.
- **Inference Stack:** **Exo** provides distributed P2P inference across heterogeneous nodes (NVIDIA, AMD, Qualcomm, etc.), maximizing hardware utilization.
- **AI Agents:** Official Anthropic MCP servers are integrated as first-class services, enabling agents to interact with the environment via standardized tools.
- **Energy Framework:** Kepler provides real-time power metrics, which are consumed by the **Energy Scheduler/Steering Controller** to align compute workloads with available energy budgets.
- **Observability:** A full Prometheus/Grafana stack monitors resources and energy consumption, ensuring transparent and efficient operations.

## 🔗 Related Documents

- **Live Cluster State:** [deploy/k3s/CLUSTER_STATE.md](../../../deploy/k3s/CLUSTER_STATE.md) (Names, IPs, and Status)
- **Deployment Guide:** [docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md](../../2_how-to/deploy/CANONICAL_DEPLOYMENT.md)
- **Agent Rules:** [AGENTS.md](../../../AGENTS.md)
