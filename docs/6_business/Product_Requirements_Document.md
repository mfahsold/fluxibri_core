---
title: "Fluxibri Product Requirements Document"
summary: Requirements and scope for Fluxibri's sovereign, distributed, energy-aware AI infrastructure.
updated: 2025-12-16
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


1. **Compute & Inference (KubeAI):** Kubernetes-native orchestration of inference servers (Ollama primary, vLLM optional) with multi-tier routing (Micro/Small/Big/Reasoning) and scale-to-zero for large GPU models; Open WebUI as the default UI.
2. **Knowledge & Retrieval (Warp-Core):** High-performance vector store with GPU-accelerated decoding and advanced compression (Adaptive Epsilon, PQ Cache).
3. **Networking & Security (Tailscale → Headscale):** Mesh networking via Tailscale initially; Headscale as the self-hosted control plane option for full sovereignty.
4. **Energy & Scheduling (Honey Badger):** Intelligent workload placement based on real-time grid carbon intensity and local solar production; dynamic node awareness (join/leave, capacity shifts).
5. **Shared Storage (Model Store):** RWX shared `/models` artifact store (e.g. NFS) for GGUF and other heavy model files with prefetch jobs and dynamic availability mapping into KubeAI.

## 4. Detailed Requirements & Research Context

### 4.1 Inference & Reasoning

*Context: The industry is shifting from simple "Chat" to "Reasoning" (System 2). DeepSeek-R1, Qwen 2.5-Math/Coder, and OpenAI o1 show test-time compute beats pure scale. Speculative decoding and multi-draft pipelines are now standard for latency wins.*

**Requirements:**

- [x] **KubeAI Gateway:** OpenAI-compatible endpoint aggregating all worker tiers.
- [x] **Multi-Tier Routing:** Automatic routing based on task complexity (Micro for chat, Big for reasoning).
- [x] **Shared Model Cache:** Cluster-wide shared storage for heavy model artifacts (e.g. GGUF) so models are fetched once and reused.
- [x] **Prefetch Workflow:** A repeatable way to pre-download large models into the shared cache (Job-based) before enabling an inference deployment.
- [ ] **Dynamic Resource Adaptation:** Routing and scheduling react gracefully as CPU/GPU workers appear/disappear (health, registration, capacity changes); model availability auto-updates per node.
- [ ] **Tier Baselines:**
  - **Small (CPU):** Always-on default model available everywhere (Ollama).
  - **Mid (Multimodal):** Runs on Jetson-capable nodes or larger CPU workers; ComfyUI optional.
  - **Big (GPU):** Requires ~20GB VRAM-class GPUs; enabled on-demand; scale-to-zero pattern documented.
- [ ] **Scale-to-Zero Big Models:** A documented operational pattern to scale big GPU model deployments `0→1` (and back) to avoid idle GPU burn and to prevent VRAM contention.
- [ ] **Reasoning Support:** First-class support for "Thinking Models" (DeepSeek-R1, Qwen-2.5-Math/Coder) with extended output token limits and reasoning-mode routing.
- [ ] **Speculative Decoding:** Draft models (Micro) accelerating target models (Small/Big) to reduce latency (multi-draft, short-mformers).
- [ ] **Petals Integration:** Optional swarm routing for running 70B+ models on consumer hardware.

### 4.2 Retrieval & Knowledge (RAG)

*Context: "Contextual Retrieval" (Anthropic), GraphRAG (Microsoft), and hybrid pipelines (Dense+Sparse+Graph) are supplanting pure semantic search.*

**Requirements:**

- [x] **Warp-Core Engine:** MP4-encoded embeddings with Adaptive Epsilon search (Phase 14).
- [x] **Distributed Embedding:** Load-balanced embedding workers on the cluster.
- [ ] **Contextual Indexing:** Pre-processing pipeline (via `langchaingo` custom transformer) that prepends document context to chunks; reranker aware of headings/sections.
- [ ] **Hybrid Search:** Dense + Sparse (BM25/Splade) retrieval with score fusion; configurable per collection.
- [ ] **GraphRAG (Future):** Knowledge graph extraction for answering "global" questions across the corpus; graph-aware reranker.

### 4.3 Sovereign Networking (Zero Trust)

*Context: Traditional VPNs (Hub-and-Spoke) are bottlenecks. Mesh VPNs (Tailscale/WireGuard) provide Zero Trust networking with minimal configuration.*

**Requirements:**

- [x] **Tailscale Mesh:** SaaS-managed WireGuard mesh for secure node connectivity (free tier: 3 users/100 devices).
- [x] **Subnet Router:** Gateway node advertises K3s cluster subnet to Tailscale network.
- [ ] **MagicDNS:** Automatic DNS resolution for all nodes via Tailscale hostnames.
- [ ] **Exit Nodes:** Designate specific nodes as secure internet gateways if needed.
- [ ] **Headscale (Future):** Self-hosted control plane for full sovereignty when required.
- [ ] **Service Mesh Lite:** Document a minimal mTLS pattern for intra-cluster services when mesh VPN is unavailable.

### 4.4 Energy & Sustainability

*Context: Carbon-aware scheduling is moving mainstream (GSF, cloud providers). Local solar/battery signals must drive workload placement as nodes come and go.*

**Requirements:**

- [ ] **Honey Badger Service:** Ingests real-time data from local solar inverters (Modbus/MQTT) and grid APIs (e.g., ElectricityMaps/WattTime); exposes status to scheduler and API server.
- [ ] **Carbon-Aware Scheduler:** K8s scheduler plugin (kube-green inspired) that delays batch jobs to green windows; integrates node energy cost metadata.
- [ ] **Power Capping:** Dynamic TDP/clock adjustments on GPUs/CPUs based on available power budget; ties into KubeAI scaling for Big tiers.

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

### Phase 2: Intelligence & Efficiency (Q1 2026)

*Goal: Smarter Models, Greener Compute.*

- [ ] **Reasoning Models:** Integrate DeepSeek-R1 / Qwen-Coder for complex tasks.
- [ ] **Contextual Retrieval:** Upgrade indexing pipeline.
- [ ] **Honey Badger:** First version of solar-aware scheduling with local solar + grid signals; expose status to API/UI.

### Phase 3: Advanced Capabilities (Q2 2026)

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
