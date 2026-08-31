---
title: "Fluxibri Product Requirements Document"
summary: Requirements and scope for Fluxibri's sovereign, distributed, energy-aware AI infrastructure.
updated: 2026-08-30
---

## 1. Executive Summary

### Scope and evidence ownership

This PRD records product requirements and durable delivery checkpoints; it is not a live cluster dashboard. Current K3s topology, endpoints, model inventory, and workload health are owned by [`deploy/k3s/CLUSTER_STATE.md`](../../deploy/k3s/CLUSTER_STATE.md). Dated observations below are explicitly historical evidence.

The native `native-workstation` path has approved contracts, pinned assets, an operator foundation, legacy-runtime consolidation, a static local model catalog, and deterministic router/launcher source artifacts. Systemd/runtime installation, host build/model materialization, acceptance benchmarks, extensions, and safe activation remain pending.

**Product:** Fluxibri - A sovereign, distributed, energy-aware AI infrastructure platform for organizations that demand data control, sustainability, and independence from US cloud providers.

**Vision:** Enable "Hummingbird Flocks" – decentralized, energy-efficient clusters of heterogeneous hardware (Servers, Laptops, Edge Devices) that collaborate to provide production-grade AI services (RAG, Inference, Agents) offline by default or through an operator-approved network boundary. A self-hosted mesh is a planned capability, not a current platform dependency.

**Core Value Proposition:**

1. **Sovereignty:** 100% self-hosted runtime by default; Open WebUI as primary UX, n8n for automation, and ComfyUI for multimodal. Netbird-based mesh networking remains a planned requirement.
2. **Sustainability:** Energy-aware scheduling that prefers renewable power and adapts to node join/leave.
3. **Simplicity:** A clear profile-specific path from clone to verification. The time target excludes first-time large-model download, native compilation, and hardware acceptance benchmarks.
4. **Efficiency:** Shared, cluster-wide model cache; Anti-Addition-Bias design principle (minimal defaults, explicit opt-in for heavy services).
5. **Flexibility:** Two runtime families: Local (`native-workstation` and `compose-apps`) and Cluster (`cluster-k3s`).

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

The following five pillars are product architecture targets, not a live service
inventory. A checked delivery item records a bounded implementation or dated
acceptance milestone; it does not make a capability available in every runtime
profile. For current Cluster facts use `CLUSTER_STATE.md`; for the local UI
boundary use the runtime references.

The Fluxibri stack is designed around five pillars:

1.  **Compute & Inference (llama-box + LiteLLM):**
    *   **Distributed Inference:** `llama.cpp` (RPC) engine pooling consumer devices (AMD64/ARM64) into a unified cluster.
    *   **Unified Gateway:** **LiteLLM** is the intended request-routing and
        compatibility layer. Any MCP tool path requires its own accepted
        Cluster integration; it is not inferred from this product target.
    *   **Tiered Resources:** Distinct service tiers (`eco` 0.5B, `perf` 2B-VL vision, `distributed` 32B+) optimized for energy vs. capability.
    *   **Runtime Profiles:** native Pi + loopback llama.cpp for the workstation; Compose for local applications; K3s for shared fleet services.

2.  **Agency & Context (MCP Ecosystem):**
    *   **Model Context Protocol (MCP):** An integration standard under
        evaluation. There is no general local Compose user-facing MCP contract.
    *   **Potential integration paths:** direct agent-to-Cluster tools and
        server-side services may be designed and accepted independently. Tool
        injection, persistent memory, and cross-session state are not baseline
        guarantees.
    *   **Privacy-first search:** a future Cluster-owned capability requiring
        explicit security, ownership, and end-to-end acceptance evidence.

3.  **Networking & Security (Zero Trust Mesh):**
    *   **Planned Netbird Mesh:** A future self-hosted WireGuard mesh with OIDC integration should provide encrypted per-node connectivity across approved networks.
    *   **Kubernetes-Native:** K3s clustering with localized Ingress (Traefik) and internal Service discovery.

4.  **Energy & Scheduling (Kepler + Energy Steering):**
    *   **Energy Steering Controller:** Real-time PID loop reacting to Kepler (eBPF) power metrics.
    *   **Modes:** User-selectable `Eco` (solar/battery preference) vs `Performance` (grid/unbounded) modes.
    *   **Carbon Awareness:** Workload placement bias towards low-carbon windows.

5.  **Document Intelligence, Memory & Storage (Docling + Cognee):**
    *   **Document RAG:** Local Compose supports built-in document RAG through
        its health-gated embedding dependency.
    *   **Cognee / GraphRAG:** Candidate Cluster-owned technology subject to a
        fresh lifecycle, isolation, and end-to-end acceptance review. It does
        not expose local user-facing tools by default.
    *   **Enduser Surface:** Upload, parse, ingest, recall, and
        cross-document Q&A are product targets. Graph exploration is optional;
        advanced capabilities are not a mandatory local baseline.
    *   **Model Cache:** RWX shared `/models` artifact store (NFS) for "download once, run everywhere" efficiency.


## 4. Detailed Requirements & Research Context

### 4.1 Inference & Reasoning

*Context: The industry is shifting from simple "Chat" to "Reasoning" (System 2). DeepSeek-R1, [Model] 2.5-Math/Coder, and OpenAI o1 show test-time compute beats pure scale. Speculative decoding and multi-draft pipelines are now standard for latency wins.*

**Requirements:**

- [x] **llama-box Cluster:** Distributed inference engine pooling all available VRAM/RAM across the cluster.
- [x] **Claude CLI Cluster Integration:** `claude-local` routes through Cluster LiteLLM using the Anthropic-compatible API contract; it is not the native Pi path.
- [x] **Native Workstation Contracts:** Pinned Pi/llama.cpp/model assets, stable 16K profile, operator provenance, and rollback inventory are defined and tested statically.
- [ ] **Native Workstation Runtime:** User service, host build/model materialization, runtime acceptance, extensions, and `pi-safe` activation are not yet complete; committed router/launcher source artifacts are not a runnable installation.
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
- [ ] **Postgres Backend:** Migration from SQLite to Postgres with a tested rollback path in a future retrieval phase.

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

### 4.2.2 Historical PRD alignment evidence (2026-03-13)

The following table records what was observed on 2026-03-13. It is retained as historical delivery evidence and must not be used as current workload status; use `deploy/k3s/CLUSTER_STATE.md` and runtime checks for that.

| Area | PRD Target | Status | Notes |
| :--- | :--- | :--- | :--- |
| Product Surface | Open WebUI as primary enduser UX | Recorded achieved | Open WebUI was observed as the canonical K3s UI. |
| Memory Engine | Cognee GraphRAG integrated via MCP SSE | Recorded achieved | Cognee MCP and the user proxy were observed in the default namespace. |
| Ingestion | Upload -> Docling parse -> ingest -> visible status -> QA | Recorded achieved | The watcher and status API were observed providing the intended pipeline. |
| Multi-user isolation | Dataset-level access control | Recorded achieved | The access-control path was exercised in the dated acceptance. |
| Advanced graph UX | Optional interactive graph exploration | Recorded partial | The visualizer existed but was not baseline-critical. |
| Retrieval quality uplift | Contextual retrieval + hybrid rerank | Planned | Remained an open retrieval enhancement. |
| Data backend hardening | Postgres migration | Planned | Remained an open backend-hardening requirement. |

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

- [x] **K3s Cluster:** Heterogeneous AMD64 + ARM64 baseline established; current topology is owned by `deploy/k3s/CLUSTER_STATE.md`.
- [x] **Distributed Inference:** `llama.cpp` RPC replacing KubeAI/EXO.
- [x] **MCP Ecosystem:** Full implementation of Filesystem, Search, Git, and Memory servers (dual-path: stdio + SSE).
- [x] **Unified CLI:** `fluxibri` Go binary for cluster management.
- [x] **Runtime Family Contract:** Local and Cluster families have canonical ownership; Compose remains the lean local application baseline.
- [ ] **Native Local Completion:** The `native-workstation` runtime remains an in-progress Phase-2 deliverable.
- [x] **Anti-Addition-Bias:** Base/Optional service separation, curated configuration, secret externalization.
- [x] **Claude CLI Integration:** `claude-local` is the Cluster LiteLLM alias; native workstation inference belongs to `pi-local`.

### Phase 2: Operational Intelligence
*Goal: Autonomous, Energy-Aware, Production-Ready.*

- [x] **Energy Steering:** Automated PID loop using Kepler metrics to switch between Eco/Perf modes.
- [x] **Cross-Team Integration:** montage-ai namespace with LiteLLM virtual key auth and dedicated workers.
- [x] **Cluster Hardening Controls:** Declarative cleanup, placement, and health-verification paths exist; current pod state remains dynamic.
- [x] **LiteLLM Unified Proxy:** Versioned configuration and health checks exist; current model inventory remains in the dynamic cluster owner.
- [x] **Historical Component Update Cycle (Mar 2026):** The dated rollout recorded a dependency refresh; future currency must be re-verified.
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
| **Setup Time**    | < 5 min for a cached Compose core; native first build/model download and cluster bootstrap are measured separately |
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
- ❌ **Not One Monolithic Local Stack:** Native agent and Compose applications remain explicit profiles; optional application features require their declared profile.
- ❌ **Not a General Purpose K8s Distro:** We are hyper-optimized for AI workloads.

---
*The hummingbird flock manages its own nest.*
