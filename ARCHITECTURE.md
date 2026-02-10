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

## AI Agent Integration

Fluxibri supports two MCP (Model Context Protocol) integration paths:

- **Server-Side (SSE)**: LiteLLM injects MCP tools (like Eternal Memory) into all proxied requests automatically.
- **Client-Side (stdio)**: High-performance agents (Claude CLI) connect directly to MCP pods via `kubectl exec`.

## Energy-Aware Scheduling

Kepler (eBPF-based) tracks per-pod energy consumption. Prometheus + Grafana provide dashboards for CPU, RAM, SLOs, and power budgets. The energy manager steers inference load based on real-time energy availability.

## Core Infrastructure

- **K3s** cluster with CoreDNS, private registry, and NFS-backed model cache
- **Kustomize** overlays for dev/prod environments
- **NetworkPolicies** and restricted PodSecurity for isolation

## Detailed Documentation

- **Conceptual Architecture:** [docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md](docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md)
- **Live Cluster State:** [deploy/k3s/CLUSTER_STATE.md](deploy/k3s/CLUSTER_STATE.md)
- **Developer Quick Reference:** [docs/2_how-to/dev/DX_Quick_Reference.md](docs/2_how-to/dev/DX_Quick_Reference.md)
- **Resource Management:** [docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md](docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md)
