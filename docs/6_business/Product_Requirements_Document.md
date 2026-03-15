---
title: "Fluxibri Product Requirements Document"
summary: Requirements and scope for Fluxibri's sovereign, distributed, energy-aware AI infrastructure.
updated: 2026-03-13
---

## 1. Executive Summary

### Status Update (2026-03-13)

- Open WebUI + Cognee stack is operational in K3s production mode (`open-webui`, `cognee-mcp`, `cognee-mcp-user-proxy`, `docling`, `embedding-server`, `ingest-status-api`, `ingest-watcher`).
- Dual-path memory/tool routing is active and stabilized: stdio MCP pods for agent throughput plus SSE injection via LiteLLM for persistent memory.
- Core enduser baseline is confirmed: upload -> parse -> ingest -> recall -> cross-document Q&A.
- Recent blockers affecting Open WebUI/Cognee reliability (Ollama loop, connectivity, mcp-git quota, mcp-sqlite PVC) were resolved in the March hardening cycle.
- Remaining gap items for Retrieval Phase 2 are unchanged: contextual retrieval, native hybrid reranking, and Postgres backend migration.

**Product:** Fluxibri - A sovereign, distributed, energy-aware AI infrastructure platform for organizations that demand data control, sustainability, and independence from US cloud providers.

**Vision:** Enable "Hummingbird Flocks" – decentralized, energy-efficient clusters of heterogeneous hardware (Servers, Laptops, Edge Devices) that collaborate to provide production-grade AI services (RAG, Inference, Agents) completely offline or via secure mesh networking.

**Core Value Proposition:**

1. **Sovereignty:** 100% self-hosted runtime by default; mesh networking via Netbird; Open WebUI as primary UX, n8n for automation, ComfyUI for multimodal.
2. **Sustainability:** Energy-aware scheduling that prefers renewable power and adapts to node join/leave.
3. **Simplicity:** "Git clone to inference" in <15 minutes for local mode, cluster deployment via unified CLI.
4. **Efficiency:** Shared, cluster-wide model cache; Anti-Addition-Bias design principle (minimal defaults, explicit opt-in for heavy services).
5. **Flexibility:** Dual-runtime support - K3s cluster (primary) for production, Docker Compose (lean baseline) for development.

**Platform Policy Clarification:**

- Cluster configuration remains centralized in `deploy/k3s/config-global.yaml`.
- K3s changes are expected to pass a canonical preflight and baseline-reconcile path before broader rollout work.
- Stateless central services and KEDA control-plane components are intentionally kept off workstation nodes unless explicitly documented otherwise.
- Drift in labels, placement, and baseline control-plane behavior is treated as platform debt to eliminate, not background noise to accept.

## 2. Problem Statement & Market Context

**The Cloud Trap:** 97% of organizations struggle with GDPR compliance in US clouds. 70% of German data resides on US servers (CLOUD Act risk).
**The Self-Hosting Gap:** Building a production-grade AI stack (Kubernetes, Vector DB, Inference, VPN, Observability) requires expert knowledge and weeks of integration.
**The Energy Crisis:** AI consumption is skyrocketing. Organizations need tools to align compute with green energy availability.

**Fluxibri's Answer:** A pre-integrated, opinionated stack that combines the best Open Source tools (llama.cpp, Cognee, Docling, LiteLLM, Open WebUI) into a cohesive platform manageable by a generalist IT admin.

## 3. Core Architecture

The Fluxibri stack is built on five pillars, updated for the 2026 SOTA architecture:

1.  **Compute & Inference (llama-box + LiteLLM):**
    *   **Distributed Inference:** `llama.cpp` (RPC) engine pooling consumer devices (AMD64/ARM64) into a unified cluster.
    *   **Unified Gateway:** **LiteLLM** handles request routing, MCP tool injection (SSE) for "Eternal Memory", and Anthropic-compatible API.
    *   **Tiered Resources:** Distinct service tiers (`eco` 0.5B, `perf` 2B-VL vision, `distributed` 32B+) optimized for energy vs. capability.
    *   **Dual-Runtime:** K3s cluster (primary, full features) + Docker Compose (lean baseline, development only).

2.  **Agency & Context (MCP Ecosystem):**
    *   **Model Context Protocol (MCP):** Full implementation of Anthropic's open standard.
    *   **Dual-Path Integration:**
        *   **Direct (stdio):** Agents (Claude Code, VS Code) connect directly to tool pods (`mcp-filesystem`, `mcp-git`, `mcp-searxng`) via `kubectl exec` for high-throughput Interactive sessions.
        *   **Server-Side (SSE):** LiteLLM injects "Memory" and "Search" tools into *every* model call via persistent connections to MCP servers, enabling cross-session state ("Eternal Memory").
    *   **Privacy-First Search:** `mcp-searxng` provides locally-hosted, anonymized web research.

3.  **Networking & Security (Zero Trust Mesh):**
    *   **Netbird Mesh:** Self-hosted WireGuard mesh with OIDC integration. Provides flat, encrypted per-node connectivity across LAN, Wi-Fi, and Cloud.
    *   **Kubernetes-Native:** K3s clustering with localized Ingress (Traefik) and internal Service discovery.

4.  **Energy & Scheduling (Kepler + Energy Steering):**
    *   **Energy Steering Controller:** Real-time PID loop reacting to Kepler (eBPF) power metrics.
    *   **Modes:** User-selectable `Eco` (solar/battery preference) vs `Performance` (grid/unbounded) modes.
    *   **Carbon Awareness:** Workload placement bias towards low-carbon windows.

5.  **Document Intelligence, Memory & Storage (Docling + Cognee):**
    *   **Docling:** Extracts structure and text from uploaded documents so endusers can ask questions against PDFs and office files instead of raw blobs.
    *   **Cognee:** Battle-proven OSS GraphRAG engine (13k+ GitHub stars, peer-reviewed arXiv:2505.24478) combining vector search + knowledge graphs. Provides enterprise multi-user mode (dataset-level isolation, granular permissions) integrated into Open WebUI via MCP SSE protocol.
    *   **Enduser Surface:** The rounded Phase-1 feature set is upload -> parse -> ingest -> recall -> cross-document Q&A -> source-backed answers. Graph exploration is a useful extension, but not the mandatory product baseline.
    *   **Model Cache:** RWX shared `/models` artifact store (NFS) for "download once, run everywhere" efficiency.


## 4. Detailed Requirements & Research Context

### 4.1 Inference & Reasoning

*Context: The industry is shifting from simple "Chat" to "Reasoning" (System 2). DeepSeek-R1, [Model] 2.5-Math/Coder, and OpenAI o1 show test-time compute beats pure scale. Speculative decoding and multi-draft pipelines are now standard for latency wins.*

**Requirements:**

- [x] **llama-box Cluster:** Distributed inference engine pooling all available VRAM/RAM across the cluster.
- [x] **Claude CLI Local Integration:** Native `claude-local` alias using ANTHROPIC_BASE_URL for seamless local/cloud switching.
- [x] **Shared Model Cache:** Cluster-wide shared storage for heavy model artifacts (e.g. GGUF) so models are fetched once and reused.
- [ ] **Dynamic Partitioning:** llama-box automatically splits large models (70B+) across multiple small nodes (e.g., 3x Mac Minis) without manual sharding.
- [ ] **Reasoning Support:** First-class support for "Thinking Models" (DeepSeek-R1) running on the distributed cluster.
- [ ] **Speculative Decoding:** Native vLLM speculative decoding enabled for latency reduction on edge devices.
- [x] **Scale-to-Zero:** Performance and Distributed tiers scale to zero when idle via KEDA + Prometheus.

### 4.2 Retrieval & Knowledge (RAG)

*Context: "Contextual Retrieval" (Anthropic), GraphRAG (Microsoft), and hybrid pipelines (Dense+Sparse+Graph) are supplanting pure semantic search.*

**Requirements:**

- [x] **Docling Ingestion:** Documents are parsed into structured text as the canonical first step of the ingest path.
- [x] **Cognee GraphRAG:** Vector search + knowledge graph engine with production-grade multi-user mode (v0.5.0+).
- [x] **Multi-User Isolation:** Dataset-level isolation enforced at database layer via `ENABLE_BACKEND_ACCESS_CONTROL`.
- [x] **Dual-Path MCP:** Direct stdio (high-throughput) + SSE server-side injection (persistent memory).
- [x] **Rounded Enduser Flow:** Endusers can upload documents, wait for visible ingestion progress, ask questions across multiple files, and reuse remembered context in later chats.
- [ ] **Interactive Graph UI:** Optional graph exploration for advanced users; not a release blocker for the core enduser experience.
- [ ] **Contextual Retrieval:** Ingestion pipeline that prepends document context to chunks (Anthropic method) before cognifying.
- [ ] **Hybrid Search:** Cognee's native hybrid search (GraphRAG + Vector) with configurable reranking.
- [ ] **Postgres Backend:** Migration from SQLite to Postgres for production-grade performance (Phase 2 Q2 2026).

### 4.2.1 Persona-complete feature boundary

The project needs a clear stop line for the current product surface:

- **Enduser:** can upload, parse, ingest, ask, compare, and recall. They should not need to understand Cognee internals or operate a separate graph workbench.
- **Developer:** gets one canonical ingestion and memory path instead of parallel RAG experiments.
- **Operator:** monitors one document-to-memory pipeline with clear health and status signals, and now also gets one canonical baseline-reconcile path before rollout work.

Explicit stop for the current phase:

- no standalone graph-editing product surface
- no promise of graph-first navigation as primary UX
- no extra workflow builder around Docling/Cognee
- no additional feature families until upload -> answer -> recall is stable and documented

### 4.2.2 PRD Alignment Snapshot (2026-03-13)

Current implementation status for Open WebUI + Cognee relative to this PRD:

| Area | PRD Target | Status | Notes |
| :--- | :--- | :--- | :--- |
| Product Surface | Open WebUI as primary enduser UX | ✅ Achieved | Open WebUI is live as the canonical UI in K3s. |
| Memory Engine | Cognee GraphRAG integrated via MCP SSE | ✅ Achieved | Cognee MCP + user proxy are operational in default namespace. |
| Ingestion | Upload -> Docling parse -> ingest -> visible status -> QA | ✅ Achieved | Ingest watcher + status API provide the canonical pipeline and visibility. |
| Multi-user isolation | Dataset-level access control | ✅ Achieved | `ENABLE_BACKEND_ACCESS_CONTROL` path is active in production stack. |
| Advanced graph UX | Optional interactive graph exploration | 🟡 Partial | Visualizer exists; still optional and not baseline-critical. |
| Retrieval quality uplift | Contextual retrieval + hybrid rerank | ⏳ Planned | Explicitly tracked as open Phase-2 retrieval enhancements. |
| Data backend hardening | Postgres migration | ⏳ Planned | Still planned for Phase 2 (Q2 2026 target). |

Priority order for closing remaining retrieval gaps:

1. Contextual retrieval pre-chunk enrichment in ingestion path.
2. Hybrid search with configurable reranking defaults.
3. Postgres backend migration with production rollback playbook.

### 4.3 Sovereign Networking (Zero Trust)

*Context: Traditional VPNs (Hub-and-Spoke) are bottlenecks. Mesh VPNs (Tailscale/WireGuard) provide Zero Trust networking with minimal configuration.*

**Requirements:**

- [ ] **Netbird Mesh:** Self-hosted WireGuard mesh with OIDC integration and web UI. Replaces Tailscale/Headscale complexity.
- [ ] **Subnet Router:** Gateway node advertises K3s cluster subnet to Netbird network.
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
- [x] **Prometheus/Grafana:** Pre-configured dashboards for llama.cpp, Cluster Hardware, and basic pgvector metrics.
- [x] **Canonical Cluster Baseline Reconcile:** Operators have one idempotent entrypoint (`make -C deploy/k3s reconcile-config`) that validates preconditions, detects drift, and reapplies baseline scheduling/control-plane expectations.
- [ ] **Distributed Tracing:** OpenTelemetry integration to trace a request from CLI/Open WebUI → Gateway → Embedder → Vector DB → LLM.

## 5. Roadmap

### Phase 1: Foundation (Completed - Mar 2026)
*Goal: Stable, Sovereign, Distributed.*

- [x] **K3s Cluster:** Heterogeneous cluster baseline established (AMD64 + ARM64); active footprint currently 7 nodes after planned node retirement.
- [x] **Distributed Inference:** `llama.cpp` RPC replacing KubeAI/EXO.
- [x] **MCP Ecosystem:** Full implementation of Filesystem, Search, Git, and Memory servers (dual-path: stdio + SSE).
- [x] **Unified CLI:** `fluxibri` Go binary for cluster management.
- [x] **Dual-Runtime Support:** Docker Compose lean baseline for local development alongside K3s production mode.
- [x] **Anti-Addition-Bias:** Base/Optional service separation, curated configuration, secret externalization.
- [x] **Claude CLI Integration:** Native `claude-local` alias for local inference without proxy complexity.

### Phase 2: Operational Intelligence (Current - Q1 2026)
*Goal: Autonomous, Energy-Aware, Production-Ready.*

- [x] **Energy Steering:** Automated PID loop using Kepler metrics to switch between Eco/Perf modes.
- [x] **Cross-Team Integration:** montage-ai namespace with LiteLLM virtual key auth and dedicated workers.
- [x] **Cluster Hardening:** Cleanup of duplicate DaemonSets, stuck services, stale namespaces; 0 problem pods.
- [x] **LiteLLM Unified Proxy:** Stable 10-model configuration with validated config schema and health checks.
- [x] **Component Update Cycle (Mar 2026):** Active requirement files and runtime dependencies upgraded to latest stable versions; local rollout validated.
- [x] **Baseline Reconcile Path:** Canonical preflight + baseline reconciliation introduced for labels, KEDA placement, and stateless core service placement.
- [ ] **Resilient Mesh:** Netbird integration for peer-to-peer RPC reliability (replacing standard K3s networking where needed).
- [ ] **GitOps:** Tekton pipelines for automated multi-arch builds.

### Phase 3: Advanced Hardening
*Goal: Secure, Zero-Trust.*

- [ ] **Network Policies:** `defaultDeny` enforcement across all namespaces.
- [ ] **Secret Management:** Automated rotation and vault integration.
- [ ] **Cloud Bursting:** Seamless overflow to cloud GPUs for peak loads.

## 6. Success Metrics (v1.0)

| Metric            | Target                                      |
| :---------------- | :------------------------------------------ |
| **Setup Time**    | < 5 min (Local Compose), < 15 min (Cluster) |
| **Sovereignty**   | 0 External Runtime Dependencies             |
| **Latency (P95)** | < 500ms (Retrieval), < 20ms/tok (Inference) |
| **Energy**        | > 50% Solar Self-Consumption for Batch Jobs |
| **Reliability**   | 99.9% Uptime for API Gateway                |

## 7. Design Principles

**Anti-Addition-Bias (Klotz et al., Nature 2021):**
Systematic preference for simplification over addition. Default to minimal baselines, explicit opt-in for heavy features.

**Examples:**
- Local mode: LiteLLM + 1 backend (not full cluster replication)
- Cluster apps: Base (storage, search) vs Optional (webui, n8n, comfyui)
- Configuration: 100-line `.env` (not 1400+ legacy variables)

## 8. Anti-Goals (What we are NOT)

- ❌ **Not a SaaS Wrapper:** We don't just wrap OpenAI APIs. We run models locally.
- ❌ **Not Feature-Complete Locally:** Local mode is intentionally minimal - use cluster for full capabilities.
- ❌ **Not a General Purpose K8s Distro:** We are hyper-optimized for AI workloads.

---
*The hummingbird flock manages its own nest.*
