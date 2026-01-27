---
title: "Fluxibri Product Requirements Document"
summary: Requirements and scope for Fluxibri's sovereign, distributed, energy-aware AI infrastructure.
updated: 2026-01-27
---

## 1. Executive Summary

**Product:** Fluxibri - A sovereign, distributed, energy-aware AI infrastructure platform for organizations that demand data control, sustainability, and independence from US cloud providers.

**Vision:** Enable "Hummingbird Flocks" – decentralized, energy-efficient clusters of heterogeneous hardware (Servers, Laptops, Edge Devices) that collaborate to provide production-grade AI services (RAG, Inference, Agents) completely offline or via secure mesh networking.

**Core Value Proposition:**

1. **Sovereignty:** 100% self-hosted runtime by default; mesh networking via Tailscale initially (Headscale as an optional self-hosted control plane); Open WebUI as primary UX, n8n for automation, ComfyUI for multimodal.
2. **Sustainability:** Energy-aware scheduling that prefers renewable power and adapts to node join/leave.
3. **Simplicity:** "Git clone to RAG" in <15 minutes via TUI and automated K3s setup.
4. **Efficiency:** Shared, cluster-wide model cache so large artifacts are downloaded once and reused everywhere; dynamic model availability based on hardware presence.

## 2. Problem Statement & Market Context

**The Cloud Trap:** 97% of organizations struggle with GDPR compliance in US clouds. 70% of German data resides on US servers (CLOUD Act risk).
**The Self-Hosting Gap:** Building a production-grade AI stack (Kubernetes, Vector DB, Inference, VPN, Observability) requires expert knowledge and weeks of integration.
**The Energy Crisis:** AI consumption is skyrocketing. Organizations need tools to align compute with green energy availability.

**Fluxibri's Answer:** A pre-integrated, opinionated stack that combines the best Open Source tools (KubeAI, Headscale, Warp-Core) into a cohesive platform manageable by a generalist IT admin.

## 3. Core Architecture

The Fluxibri stack is built on five pillars:


1. **Compute & Inference (llama-box + CCR):** Distributed inference engine pooling consumer devices into a unified cluster. Includes the **Claude Code Router (CCR)**, a unified gateway that allows seamless switching between local and high-reasoning cloud models (Together AI) within the official Claude CLI.
2. **Knowledge & Retrieval (LanceDB):** High-performance, serverless vector store with native hybrid search (Dense + Sparse) and zero-copy storage. Replaces complex custom vector engines with standard, efficient tooling.
3. **Networking & Security (Netbird):** Self-hosted, kernel-level WireGuard mesh with a modern web UI and OIDC integration. Provides Zero Trust networking out of the box.
4. **Energy & Scheduling (Kepler + KEDA):** eBPF-based energy monitoring (Kepler) feeding real-time power metrics into Kubernetes autoscalers (KEDA) for true carbon-aware workload placement.
5. **Shared Storage (Model Store):** RWX shared `/models` artifact store (e.g. NFS) for GGUF and other heavy model files with prefetch jobs and dynamic availability mapping.

## 4. Detailed Requirements & Research Context

### 4.1 Inference & Reasoning

*Context: The industry is shifting from simple "Chat" to "Reasoning" (System 2). DeepSeek-R1, [Model] 2.5-Math/Coder, and OpenAI o1 show test-time compute beats pure scale. Speculative decoding and multi-draft pipelines are now standard for latency wins.*

**Requirements:**

- [x] **llama-box Cluster:** Distributed inference engine pooling all available VRAM/RAM across the cluster.
- [x] **Claude CLI Gateway (CCR):** Unified entry point for the Claude CLI to access local and cloud models im wechsel.
- [x] **Shared Model Cache:** Cluster-wide shared storage for heavy model artifacts (e.g. GGUF) so models are fetched once and reused.
- [ ] **Dynamic Partitioning:** llama-box automatically splits large models (70B+) across multiple small nodes (e.g., 3x Mac Minis) without manual sharding.
- [ ] **Reasoning Support:** First-class support for "Thinking Models" (DeepSeek-R1) running on the distributed cluster.
- [ ] **Speculative Decoding:** Native vLLM speculative decoding enabled for latency reduction on edge devices.
- [ ] **Scale-to-Zero:** llama-box nodes sleep when idle; KEDA scales down the controller based on request metrics.

### 4.2 Retrieval & Knowledge (RAG)

*Context: "Contextual Retrieval" (Anthropic), GraphRAG (Microsoft), and hybrid pipelines (Dense+Sparse+Graph) are supplanting pure semantic search.*

**Requirements:**

- [x] **LanceDB Engine:** Serverless, high-performance vector store with native hybrid search and zero-copy storage.
- [x] **Distributed Embedding:** Load-balanced embedding workers on the cluster.
- [ ] **Contextual Retrieval:** Ingestion pipeline that prepends document context to chunks (Anthropic method) before indexing in LanceDB.
- [ ] **Hybrid Search:** Native LanceDB hybrid search (Tantivy + Vector) enabled by default.
- [ ] **LightRAG:** Lightweight knowledge graph implementation for "global" questions, running on edge nodes.

### 4.3 Sovereign Networking (Zero Trust)

*Context: Traditional VPNs (Hub-and-Spoke) are bottlenecks. Mesh VPNs (Tailscale/WireGuard) provide Zero Trust networking with minimal configuration.*

**Requirements:**

- [x] **Netbird Mesh:** Self-hosted WireGuard mesh with OIDC integration and web UI. Replaces Tailscale/Headscale complexity.
- [x] **Subnet Router:** Gateway node advertises K3s cluster subnet to Netbird network.
- [ ] **MagicDNS:** Automatic DNS resolution for all nodes via Netbird hostnames.
- [ ] **Cilium Networking:** eBPF-based CNI providing mesh-less security and observability for intra-cluster traffic.

### 4.4 Energy & Sustainability

*Context: Carbon-aware scheduling is moving mainstream (GSF, cloud providers). Local solar/battery signals must drive workload placement as nodes come and go.*

**Requirements:**

- [ ] **Kepler Monitoring:** eBPF-based exporter measuring real-time container and node energy consumption (CPU/GPU/RAM).
- [ ] **Carbon-Aware Autoscaling (KEDA):** KEDA scalers triggered by Kepler metrics and grid carbon intensity (Carbon Aware SDK) to scale workloads based on energy availability.
- [ ] **Power Capping:** Dynamic TDP adjustments via NVIDIA GPU Operator, controlled by energy-aware policies.

### 4.5 Observability & Operations

*Context: eBPF allows deep visibility without sidecars. OpenTelemetry is the unified standard for traces, metrics, and logs.*

**Requirements:**

- [x] **TUI Management:** Terminal-based dashboard for stack control and basic monitoring.
- [x] **Prometheus/Grafana:** Pre-configured dashboards for KubeAI, Warp-Core, and Hardware metrics.
- [ ] **Distributed Tracing:** OpenTelemetry integration to trace a request from CLI/Open WebUI → Gateway → Embedder → Vector DB → LLM.

## 5. Roadmap

### Phase 1: Foundation (Current)

*Goal: Stable, Sovereign, Connected.*

- [x] K3s Cluster Setup & KubeAI Integration.
- [x] Shared RWX model cache ("download once, run anywhere").
- [x] Warp-Core Vector Store (Basic).
- [x] **Tailscale Mesh:** Zero Trust networking via Tailscale SaaS (Headscale as future self-hosted option).
- [ ] **Basic RAG:** End-to-end document chat with standard embeddings and contextual chunking.

### Phase 2: Intelligence & Efficiency

*Goal: Smarter Models, Greener Compute.*

- [ ] **Reasoning Models:** Integrate DeepSeek-R1 / [Model] for complex tasks.
- [ ] **Contextual Retrieval:** Upgrade indexing pipeline.
- [ ] **Honey Badger:** First version of solar-aware scheduling with local solar + grid signals; expose status to API/UI.

### Phase 3: Advanced Capabilities

*Goal: Multimodal & Agentic.*

- [ ] **Multimodal RAG:** Indexing images and charts (ColPali / ViT).
- [ ] **Agentic Workflows:** n8n integration for multi-step autonomous tasks.
- [ ] **GraphRAG:** Knowledge graph layer for deep insights.

## 6. Success Metrics (v1.0)

| Metric            | Target                                      |
| :---------------- | :------------------------------------------ |
| **Setup Time**    | < 15 min (Git clone to RAG)                 |
| **Sovereignty**   | 0 External Runtime Dependencies             |
| **Latency (P95)** | < 500ms (Retrieval), < 20ms/tok (Inference) |
| **Energy**        | > 50% Solar Self-Consumption for Batch Jobs |
| **Reliability**   | 99.9% Uptime for API Gateway                |

## 7. Anti-Goals (What we are NOT)

- ❌ **Not a SaaS Wrapper:** We don't just wrap OpenAI APIs. We run models locally.
- ❌ **Not a Cloud Hybrid:** We don't burst to AWS/Azure. We stay on your hardware.
- ❌ **Not a General Purpose K8s Distro:** We are hyper-optimized for AI workloads.

---
*The hummingbird flock manages its own nest.*
