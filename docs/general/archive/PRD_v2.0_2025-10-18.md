---
**⚠️ DEPRECATED - ARCHIVED VERSION**

**Status**: This PRD describes the "v2.0 Backend Provider Vision" (October 18, 2025).

**Current PRD**: See [Product Requirements Document](../Product_Requirements_Document.md) for the **authoritative llm-d distributed architecture** (updated October 28, 2025).

**Why Archived**: 
- Architecture shift: "OpenAI-compatible backend provider" → "llm-d distributed inference with Kubernetes-native worker pools"
- Phase 3 llm-d integration completed (Oct 27-28, 2025): Gateway layer, distributed embedding (4× throughput), energy-aware scheduling
- Phase 14 Warp-Core optimizations added (Oct 28, 2025): Adaptive epsilon, PQ codebook cache
- Phase 17 production observability added (Oct 28, 2025): Prometheus metrics, Grafana dashboards

**Archived**: October 28, 2025

**Changelog Reference**: See CHANGELOG.md DOC-LLMD-01 for complete documentation update details.

---

# Fluxibri -- Product Requirements Document (PRD)

**Date**: October 18, 2025 -- Hamburg, Germany **Product**: Fluxibri --
Energy‑aware AI Platform for Cooperative Edge Computing

**Document Status**: ✅ **Production-Validated** (92% latency
improvement, Latent Phase 1 complete, Multi-Backend architecture
operational)

# # Executive Summary

-   **Product stance**: Fluxibri v2.0 operates as an **OpenAI-compatible
    backend provider** for Open Web UI---comparable to Ollama or
    LocalAI---but adds renewable-aware orchestration behind the scenes.
-   **User promise**: *Invisible Intelligence*. End users stay inside
    Open Web UI, select Fluxibri as a backend, and simply notice
    greener, faster answers plus a subtle energy badge.
-   **Platform focus**: Ship `/v1/chat/completions`, `/v1/models`,
    `/v1/embeddings`, and energy-aware scheduling that auto-discovers
    workers via mDNS, exposes energy insight through an overlay, and
    surfaces admin controls via lightweight Go templates.
-   **Organisational simplification**: Retire bespoke frontends, CLI
    tooling, and heavy permission stacks so teams can concentrate on
    backend reliability, energy intelligence, and deployment ergonomics.
-   **MLP guardrails**: The Minimal Lovable Product is defined by Open
    Web UI-first workflows, zero-config worker onboarding,
    renewable-biased scheduling, and measurable energy transparency
    rather than UI innovation.
-   **Operational refresh (Oct 2025)**: Query classification now
    recognises multi-clause reasoning, symbolic math, and developer
    prompts with reduced false positives; interactive previews degrade
    gracefully when worker pools are saturated, preserving Stage 1 UX
    even in constrained environments.

# # 1. Vision & Scope

# ## Vision

Fluxibri promises **local, private, energy-efficient AI services**
powered by renewable energy and adaptive intelligence. Each node
operates like a little colibri: local, agile, and solar-powered,
dynamically adjusting its "metabolic rate" to match available energy
while maintaining quality. The mantra for v2.0 is *Invisible
Intelligence*---Fluxibri should be felt through faster, greener results,
not seen as yet another interface to learn.

# ### v2.0 Architectural Direction (October 2025 Update)

We are pivoting from a standalone user interface to a backend-provider
posture that embraces the thriving Open Web UI ecosystem. The guiding
principle: **Fluxibri focuses on energy-aware intelligence; Open Web UI
delivers the familiar chat UX**.

**Paradigm Shift**

    v1.x  (Standalone)             v2.0  (Backend Provider)
    ┌───────────────┐              ┌──────────────┐
    │ Fluxibri Web  │              │ Open Web UI  │
    │ (custom UI)   │              │ (trusted UX) │
    └──────▲────────┘              └──────▲───────┘
           │                               │
           ▼                               ▼
    ┌───────────────┐              ┌──────────────┐
    │ Fluxibri API  │◄────────────►│ Fluxibri API │  (OpenAI-compatible)
    └──────▲────────┘              └──────▲───────┘
           │                               │
           ▼                               ▼
    ┌───────────────┐              ┌──────────────┐
    │ Workers       │              │ Workers       │
    └───────────────┘              └──────────────┘

**v2.0 highlights**

-   **OpenAI API compatibility** (ship-ready endpoints):
    `POST /v1/chat/completions`, `GET /v1/models`, `POST /v1/embeddings`
-   **Zero-friction adoption**: Open Web UI treats Fluxibri like
    Ollama/LocalAI, unlocking installs, docs, and community familiarity.
-   **Energy telemetry overlay**: A lightweight widget surfaces battery
    %, PV production, and energy mode without obstructing chats.
-   **Automatic worker discovery**: Edge workers broadcast availability
    via mDNS; the orchestrator registers them without manual config.
-   **Streamlined admin experience**: We replace the in-house SPA with
    Go templates powered by the existing backend, keeping the stack
    simple and auditable.

These priorities re-center engineering investment on orchestration,
energy-awareness, and reliability while letting Open Web UI deliver the
"face" of Fluxibri.

# ### Guiding Objectives (Idea → MLP Execution)

-   **Product Idea -- Invisible Intelligence:** Fluxibri should
    disappear behind Open Web UI and only surface as a trusted energy
    badge (battery %, solar feed-in, savings). The user's mental model:
    "I selected Fluxibri as my backend and everything else just works."
-   **Technical Goal:** Ship an OpenAI-compatible API with energy-aware
    scheduling, automatic worker discovery, and lightweight
    observability that plugs into Open Web UI out of the box. The
    detailed interface contract is tracked in
    `docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md`.
-   **Experience Goal:** Keep all end-user interaction inside Open Web
    UI. Provide a minimal overlay widget and per-response energy
    metadata so energy orchestration stays transparent but unobtrusive.
-   **Organisational Goal:** Focus teams on backend quality, energy
    intelligence, and operational simplicity. Drop bespoke frontends and
    CLI maintenance; prefer declarative Go templates and mDNS automation
    to lower support burden.

# ### Change Log v1.x → v2.0

-   **Removed (Simplification)**: custom Svelte UI, complex user-facing
    REST API, end-user CLI, user-permission stack, bespoke chat surface.
-   **Added (Focused Features)**: OpenAI API compatibility layer, Open
    Web UI backend integration, minimal energy overlay widget, Go
    template admin console, automatic worker discovery, energy source
    management UI.
-   **Preserved (Core Differentiators)**: energy-aware scheduling
    engine, worker orchestration, energy manager integrations,
    observability stack, resilience patterns.

  -------------------------------------------------------------------------
  Removed (v1.x)        Added/Refined (v2.0)         Preserved Core
  --------------------- ---------------------------- ----------------------
  Custom Svelte Web UI  Open Web UI backend-provider Energy-aware scheduler
                        integration                  

  Custom user-facing    OpenAI-compatible endpoints  Worker orchestration &
  REST mix              (`/v1/chat/completions`,     cascade routing
                        `/v1/models`,                
                        `/v1/embeddings`)            

  CLI focus for end     Fluxibri energy overlay      Energy manager
  users                 widget + Go template admin   integrations (OpenEMS,
                        pages                        Victron, Tibber)

  Manual worker         mDNS auto-discovery +        Observability stack
  registration          self-registration            (Prometheus/Grafana,
                                                     logging, tracing)

  Complex permission    Lightweight admin auth       Resilience patterns,
  model                 (Basic Auth), Open Web UI    warm cache, latent
                        handles user identity        steering roadmap
  -------------------------------------------------------------------------

> **Reference:** The granular architecture, API shapes, and dashboard
> mockups live in
> `docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md`.
> The PRD summarises intent and success criteria; implementation details
> should stay DRY by linking back to the architecture document.

The platform embodies **four converging 2025 research trends** that
define the future of edge AI:

# ### 1. Test-Time Compute Scaling

Following recent advances in budget-aware test-time scaling
([arXiv:2510.14913](https://arxiv.org/abs/2510.14913)), Fluxibri's Honey
Badger orchestrator dynamically allocates "thinking budget": - **Simple
queries**: Instant micro-tier answers (\~9s validated latency) -
**Complex reasoning**: Multi-stage verification with critic feedback
loops when energy permits - **Adaptive planning**: Budget adjusts based
on solar forecast and battery state

# ### 2. Energy-Aware Multi-Backend Orchestration

Unlike monolithic cloud AI, Fluxibri **selects optimal inference
backends** based on: - Query complexity (0.0-1.0 normalized score) -
Hardware availability (CPU/CUDA/Vulkan/OpenCL) - Real-time energy budget
(mW·s) - Task requirements (voice latency, structured output, air-gap
constraints)

Research foundation (HotCarbon 2024): No single engine dominates across
all workloads.

**Validated performance** (October 2025): - **92% latency reduction**:
123s (original) → 33s (classification) → **9.4s** (event-based
cleanup) - **70%+ lightweight routing**: Micro/small tiers handle FAQs,
translations, simple math - **57-60% warm cache speedup**: 22.7s (cold)
→ 9s (warm) with llama.cpp KV cache

Supported backends: - **LocalAI** (Phase 1, CPU-first container runtime
with Vulkan/CUDA optional acceleration) - **Ollama** (Phase 1, macOS
developer experience and quick prototyping) - **llama.cpp** (baseline,
CPU/Vulkan/OpenCL/CUDA) - **vLLM** (Phase 2, FlashInfer: 29-69% latency
reduction) - **SGLang** (Phase 3, RadixAttention: 6.4× throughput) -
**PowerInfer** (Phase 4, hybrid CPU-GPU: 11.69× speedup) -
**Tokasaurus** (Phase 4, prefix sharing: 2-3× throughput) -
**Bitnet.cpp** (Phase 4+, 1-bit ternary: 6.25× speedup, ultra-low-power)

LocalAI is the default runtime for the base Fluxibri deployment, while
Ollama and llama.cpp remain readily available for specialized workloads
and offline scenarios.

Phase 1 (Q4 2025) adds LocalAI and Ollama adapters alongside a
Victron-powered energy ingest service, enabling the orchestrator to bias
routing toward renewables while supporting developers who prefer open
source inference stacks.

# ### 3. Federated Cooperative AI

Drawing from agentic multi-system research ([Helmsman
arXiv:2510.14512](https://arxiv.org/abs/2510.14512)), the long-term
vision is a **cooperative network of solar-powered nodes** that share: -
Models and LoRA adapters - Warp-Core context indices - Capacity credits
and energy surplus - Resilience strategies (Ragnarok disaster recovery
drills)

Each household or makerspace becomes a **"micro data center"** in a
resilient, community-governed AI commons (SCE cooperative model).

# ### 4. Privacy-Preserving Edge Intelligence (NEW)

Inspired by recent distributed systems research ([arXiv:2510.14151 -
Privacy-Preserving Blockchain
Interoperability](https://arxiv.org/abs/2510.14151), [arXiv:2510.14126 -
Cortex Workflow-Aware Scheduling](https://arxiv.org/abs/2510.14126)): -
**Zero-knowledge execution**: Optional AES-256 encrypted logging with
\<5% latency overhead - **Local-first architecture**: Core features work
100% offline (inference, retrieval, energy management) - **Data
sovereignty**: No telemetry leaves device by default; external APIs
require explicit opt-in - **Audit trails**: Flight recorder captures
compliance traces for regulators without exposing prompts

**Reference**: Fluxibri aligns with emerging EU AI Act requirements
(subject roles, risk categorization) while maintaining user sovereignty
through cooperative governance structures.

# ## Current Status (October 2025)

**Production validation complete**: - ✅ **LocalAI/Ollama Backend
Integration** (October 21, 2025): **Phase 1 COMPLETE** - LocalAI
adapter: OpenAI-compatible REST API with streaming support (SSE) -
Ollama adapter: REST API for curated model management and prototyping -
Docker Compose services: Health checks, resource limits, GPU support
(optional) - E2E test suite: 3 test functions, 7 subtests (health,
generation, streaming, capabilities) - Quickstart integration: Model
validation, backend registry checks, service health waits -
Configuration: 32 new environment variables (LOCALAI\_*, OLLAMA\_*,
WORKER\_\*\_BACKEND) - Documentation: User Guide (300+ lines), CHANGELOG
entry, troubleshooting section - **Status**: COMPLETE - ready for
production use - ✅ **Worker Cascade MVP**: 92% improvement validated
(9.4s avg latency) - ✅ **Latent Steering Phase 1**: Foundation deployed
(158 papers, llama.cpp integration) - ✅ **Multi-Backend Architecture**:
Designed and tested (85% unit test pass rate, backends.yaml
operational) - ✅ **Status Streaming**: Redis PubSub operational (tier
selection visibility) - ✅ **Warm Cache**: 57-60% speedup validated
(LLAMA_CACHE_PROMPT=1) - 🚧 **Phase 2 Backends** (Q1 2026): vLLM
integration planned (FlashInfer, 29-69% latency reduction target)

The system is **real, running, and improving daily**. The question is no
longer "Can it work?" but "What delights users most?"

------------------------------------------------------------------------

# # 2. Minimal Lovable Product (MLP) Definition

# ## What Makes Fluxibri "Lovable"?

Users must **love** (not just tolerate) these core experiences:

# ### Zero-Effort User Journey (Open Web UI First)

1.  Select Fluxibri as backend inside Open Web UI (same UX as choosing
    Ollama/LocalAI).
2.  Start chatting immediately; responses stream via the
    OpenAI-compatible API.
3.  Glance at the Fluxibri energy widget (battery %, solar production,
    renewable share) when curious.
4.  Receive answers annotated with optional "Powered by Fluxibri --
    energy saved" metadata.
5.  Administrators dip into the Fluxibri admin dashboard only when
    infrastructure, energy sources, or worker policies need adjustments.

This journey keeps Open Web UI as the single pane of glass while
grounding Fluxibri's value in visible, low-friction energy transparency.

# ### 1. Zero-Config Local AI with Privacy Guarantee

-   **One-command setup**: `docker compose up -d` (Open Web UI +
    Fluxibri backend) → first chat in \<10 minutes
-   **Trusted UI**: Admins reuse the familiar Open Web UI experience;
    Fluxibri auto-registers itself as an OpenAI-compatible provider.
-   **No cloud dependency**: Core features work offline (inference,
    retrieval, energy management)
-   **Visible privacy**: Status HUD shows "All data stays on device"
    confirmation, mirrored inside Open Web UI's model info drawer
-   **Easy model management**: `fluxibri pull gemma-7b` with SHA-256
    verification (Fluxibri backend) and model selection from the Open
    Web UI dropdown

**Exit criteria**: ≥90% users complete setup without support, privacy
trust score \>4.5/5

# ### 2. Visible Energy Awareness

-   **Fluxibri overlay widget** inside Open Web UI: battery percentage,
    PV watts, energy mode (Eco/Balanced/Performance) with minimal
    footprint
-   **Mode switching**: \<2s transition (user-triggered or Honey Badger
    automatic)
-   **Energy savings telemetry**: "Saved 47% energy today (7.2 kWh
    solar)"
-   **Transparent costs**: "This query cost 0.8 Wh (≈€0.0002 at grid
    rates)" surfaced both in widget and admin dashboard

**Exit criteria**: Energy mode visible in the Open Web UI overlay and
admin dashboard, mode switching \<2s, users understand energy/cost
tradeoff

# ### 3. Fast Answers for Common Queries

-   **P95 latency \<15s**: 95% of simple queries complete in \<15s
-   **Warm cache advantage**: Second identical query 57-60% faster
-   **Tier transparency**: Status shows "micro tier (0.90 confidence, no
    escalation needed)"
-   **Progressive loading**: First token \<2s, full answer streams
    incrementally

**Exit criteria**: P95 \<15s for simple queries, warm cache speedup
\>50%, user-perceived "instant" feel

# ### 4. Transparent Reasoning (Status Streaming)

-   **Live pipeline visibility**: Cascade decisions, retrieval progress,
    and latent reasoning events stream through the overlay metadata and
    admin dashboard.
-   **Event types**: `CASCADE_START`, `CASCADE_CONFIDENCE`,
    `WARP_SEARCH_START`, `LATENT_COT_THINKING`
-   **Compact surface**: Energy widget badge + admin timeline summarise
    status updates without requiring a bespoke CLI.
-   **Explainability**: "Escalated to small tier (confidence 0.68 \<
    0.70 threshold)" remains visible so operators understand trade-offs.

**Exit criteria**: All pipeline stages visible in HUD, \<5ms event
publishing overhead, users understand why decisions made

# ### 5. Offline-First Reliability

-   **Core features offline**: Inference, Warp-Core retrieval, energy
    management work without Internet
-   **Optional online modules**: Web research (Brave Search), external
    plugins (Office 365) require explicit opt-in
-   **Graceful degradation**: Offline queries fall back to cached
    context, no failures
-   **Resilience testing**: Ragnarok drills validate recovery from grid
    loss, network partition

**Exit criteria**: Core features 100% offline, graceful degradation
tested, MTR (Mean Time to Resilience) \<15 minutes

# ## MLP Scope (Q1 2026 Release Target)

**In Scope** (Ship or Die): - OpenAI-compatible Fluxibri API powering
Open Web UI integrations (chat/completions, embeddings, model
discovery) - Zero-touch worker onboarding (mDNS auto-discovery,
registration health checks, Docker Compose baseline) - Energy-aware
scheduling and cascade orchestration (validated 92% latency improvement,
renewable-aware routing across LocalAI/Ollama/llama.cpp) - Fluxibri
overlay widget + response metadata exposing energy usage, savings, and
worker attribution - Lightweight Go template admin dashboard for
workers, energy sources, and policy tuning - Warp-Core retrieval with
fail-safe chain (Warp → Memvid → RediSearch) - Warm cache speedup
(llama.cpp KV cache) and self-signed TLS for local gRPC/HTTP security

**Out of Scope** (Future Enhancements): - Multi-backend beyond llama.cpp
(vLLM, SGLang planned Phase 2-3) - Latent Steering beyond Phase 1
foundation (Phase 2-3 roadmap exists) - Voice-first kiosk (Speakeasy
integration prototyped, not MLP-critical) - Dedicated FluxiDesk web UI
(Open Web UI is the canonical frontend) - Federated cooperative network
(2026-2030 strategic horizon) - Advanced agentic workflows
(LangGraph/CrewAI behind feature flags)

**Success Metrics (MLP Exit Criteria)**: - User satisfaction: \>80%
users rate experience 4+/5 - Setup success rate: \>90% complete setup
without support - P95 latency: \<15s for simple queries (current: 9.4s
avg ✅) - Energy mode visibility: 100% users understand the overlay
widget status (mode indicator, renewable share) - Offline reliability:
Core features 100% functional without Internet - Cache effectiveness:
\>50% speedup on warm requests (validated: 57-60% ✅)

------------------------------------------------------------------------

# # 3. Success Criteria & Key Performance Indicators

# ## Performance & Quality Metrics

# ### Latency (Validated October 2025)

-   **P50 (Median) Latency**: \<10s per query on typical hardware
    (validated: 9.4s avg)
-   **P90 Latency**: \<15s (90th percentile) for simple/medium queries
-   **P95 Latency**: \<30s (95th percentile) including complex queries
    with escalation
-   **First Token Latency**: \<2s (streaming begins within 2 seconds)

**Context**: Original PRD claimed P90 \<200ms---this was unrealistic for
LLM inference. Revised targets reflect production validation.

# ### Accuracy & Retrieval Quality

-   **Recall@10**: ≥0.85 (Warp-Core + fallback chain)
-   **Precision@10**: ≥0.80 (focus mode + cross-encoder reranking when
    enabled)
-   **MRR (Mean Reciprocal Rank)**: ≥0.75 (first relevant result
    typically in top 3)
-   **Escalation accuracy**: ≥90% of escalations improve answer quality
    (measured via critic feedback)

**Benchmarks**: HotpotQA, Natural Questions, MS MARCO V1, curated chat
transcripts

# ### Energy Efficiency (Research-Based Targets)

-   **Tokens per Joule (TPJ)**: Target ≥30 tokens/joule (cloud baseline:
    \~20 tokens/joule)
-   **Energy per Token**: ≤300 mW/token average across cascade (micro:
    80-150, small: 200-400, big: 800-1200)
-   **Renewable Energy Usage**: ≥70% of node energy from local
    solar/battery (deployment-dependent)
-   **Energy Budget Adherence**: \>95% of queries respect user-defined
    mW·s caps

**Current Status**: Measurement infrastructure operational (NVML
telemetry), baseline metrics pending field deployment

# ### Warm Cache Speedup (Validated)

-   **KV Cache Hit Rate**: \>70% for conversational queries (same
    session)
-   **Speedup on Warm Requests**: 50-70% faster (validated: 57-60%)
-   **Model Keep-Alive**: Workers keep models loaded for 15+ minutes
    idle (`LLAMA_KEEP_ALIVE=-1`)

**Configuration**: `LLAMA_CACHE_PROMPT=1`, `LLAMA_KEEP_ALIVE=-1`,
`LLAMA_N_PARALLEL=4`

# ## User Experience Metrics

# ### Onboarding & Setup

-   **Time to First Query**: \<10 minutes from `git clone` to first
    answer
-   **Setup Success Rate**: \>90% users complete setup without support
    tickets
-   **Error Recovery**: Graceful fallbacks for missing dependencies,
    clear error messages

# ### Transparency & Trust

-   **Energy Mode Visibility**: 100% users see current mode
    (Eco/Balanced/Performance)
-   **Status Streaming Coverage**: All pipeline stages emit progress
    events
-   **Privacy Trust Score**: \>4.5/5 (user survey: "I trust my data
    stays local")

# ### Reliability & Resilience

-   **Uptime**: \>99% for core inference (excluding planned maintenance)
-   **Mean Time to Resilience (MTR)**: \<15 minutes recovery from grid
    loss, network partition
-   **Offline Feature Parity**: Core features 100% functional without
    Internet

# ## Energy & Privacy Metrics

# ### Energy Management

-   **Renewable Energy Usage**: ≥70% self-supply target (PV + battery)
-   **Energy Budget Adherence**: User-defined power_budget_mJ respected
    \>95% of time
-   **Mode Switching Latency**: \<2s (user-triggered or Honey Badger
    automatic)

**Measurement**: NVML/Level Zero telemetry, Honey Badger logs, battery
SoC monitoring

# ### Privacy & Security

-   **Zero-Knowledge Mode**: Optional AES-256 encrypted logging (\<5%
    latency overhead)
-   **Data Boundaries**: Default: no data leaves device, external APIs
    require explicit opt-in
-   **TLS Everywhere**: All network communication encrypted (TLS 1.2+
    for gRPC/HTTP)
-   **Audit Trails**: Flight recorder captures compliance traces for
    regulators (encrypted exports)

# ## Release Gates

**Metrics deemed release-blocking** (ship gates): - P95 latency \>30s:
BLOCK release (indicates performance regression) - Recall@10 \<0.85:
BLOCK release (retrieval quality below threshold) - Energy efficiency
\<80% of target: BLOCK release (not meeting efficiency promise) - Setup
success rate \<85%: BLOCK release (onboarding too difficult)

**Benchmark frequency**: Weekly automated runs on HotpotQA, Natural
Questions, MS MARCO

------------------------------------------------------------------------

# # 4. Architecture Alignment (v2.0 Summary)

Fluxibri exposes a single user-facing surface---the OpenAI-compatible
API consumed by Open Web UI---while every other component remains an
operational backbone. Implementation specifics (payloads, diagrams,
admin mockups, deployment manifests) live in
`docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md`;
this section pinpoints the contractual expectations for product &
engineering.

# ## Key Capabilities

-   **OpenAI API layer**: `/v1/chat/completions`, `/v1/models`,
    `/v1/embeddings`, `/v1/completions`, and `/health` mirror the OpenAI
    semantics that Open Web UI and existing SDKs expect. Streaming,
    usage accounting, and Fluxibri metadata are emitted exactly as
    described in the architecture doc.
-   **Worker orchestration**: Workers self-advertise via mDNS
    (`_fluxibri-worker._tcp`), register with the orchestrator, and are
    scheduled through the energy-aware cascade (micro → small → big
    tiers). Manual worker registration is an exception, not the norm.
-   **Energy intelligence**: OpenEMS, Victron, and Tibber integrations
    feed the scheduler and overlay. Policies are configurable but
    default to renewable-first behaviour with safe battery thresholds.
-   **User surfaces**: A minimal energy widget inside Open Web UI plus a
    Go-template admin console (workers, energy, policies, health). No
    bespoke Fluxibri frontends or end-user CLI flows are in scope.
-   **Observability & deployment**: Prometheus/Grafana, structured logs,
    optional tracing, containerised delivery (Docker Compose for dev,
    Helm/K3s for production). Optional extras (NATS, etcd, mTLS) remain
    feature flags.

# ## Validated Learnings (carry over from v1.x)

-   **Cascade performance**: 92 % latency improvement (123 s ➝ 9.4 s)
    after classification fixes, cancellation hygiene, and tier routing.
    Warm cache cuts repeat queries to \~9 s (≈60 % faster).
-   **Retrieval quality**: Warp-Core's YCbCr compression delivers \~60 %
    memory savings with \<2 % recall impact, backed by the Warp → Memvid
    → RediSearch fallback chain.
-   **Operational telemetry**: Redis-backed status streaming gives
    real-time insight into cascade events (`CASCADE_START`,
    `LATENT_COT_THINKING`) and underpins the Open Web UI metadata
    badges.

> **Implementation note:** Every technical detail, from API structs to
> overlay plugin snippets, belongs in
> `docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md`.
> The PRD stays DRY by only capturing intent and success constraints.

------------------------------------------------------------------------

# # 5. Roadmap & Milestones

# ## v2.0 Transition Plan (Q1--Q3 2026)

**Phase 1 -- Backend Provider MVP (≈200-300h, \~2 months)** - OpenAI API
compatibility layer (chat completions, embeddings, models) - Worker
agent with mDNS discovery + zero-config registration - Round-robin
scheduler baseline and Open Web UI connection flow - Go template admin
dashboard (energy summary, worker list) - Docker Compose bundle
(Fluxibri API + Open Web UI + worker)

**Phase 2 -- Energy Awareness Enhancements (≈150-250h, \~2 months)** -
Energy-aware routing policies and forecasting hooks (OpenEMS, Victron) -
Battery health telemetry, PV forecasting input, and alerting - Fluxibri
overlay widget shipped as Open Web UI tool (battery %, PV, mode) -
Expanded scheduling policies (Eco/Balanced/Performance auto-switching)

**Phase 3 -- Production Hardening (≈200-300h, \~2 months)** - K3s/Helm
deployment manifests and GitOps automation - Comprehensive load,
resilience, and security testing - mTLS optionality for worker to
orchestrator links - Performance tuning (latency budgets, token/J
benchmarks)

**Total investment**: 550-850 engineering hours (\~3-5 developer months)
aligned with the user's strategic target.

# ## Near-Term Roadmap (Q4 2025 -- Q1 2026)

# ### Completed Milestones (October 2025)

✅ **Worker Cascade MVP** (Q4 2025) - 92% latency reduction validated
(123s → 9.4s) - Tier-based routing: micro (70%+), small (20%), big
(10%) - Status streaming operational (Redis PubSub) - Warm cache speedup
validated (57-60%)

✅ **Latent Steering Phase 1** (Oct 2025) - Foundation deployed: 158
papers surveyed, vector loading (3 formats) - llama.cpp integration via
`llama_sampler_chain_add_steering` API - gRPC protocol extended with
`SteeringVector` message - 12-stage enhanced logging operational - TLS
fix for latent reasoner service (mTLS)

✅ **Multi-Backend Architecture** (Oct 2025) - Backend registry schema
designed (`backends.yaml.example`) - Selector logic implemented (85%
unit test pass rate) - Energy-aware filtering validated - Fallback chain
resolution tested

# ### In-Progress (Q4 2025)

🚧 **Latent Steering Phase 2** (2-3 hours) - Wire steering through gRPC
(orchestrator → worker transmission) - Test end-to-end latent reasoning
with CoT vectors - Validate energy savings vs text CoT baseline

🚧 **Warp-Core Regression Gates** - Codify recall/precision thresholds
for production deployment - Wire variance drift monitors (alert when Y
component \<90%) - Enable Warp-Core as default retriever (Phase-ready)

# ### Planned (Q1 2026)

📋 **Multi-Backend Phase 2: vLLM Integration** - Docker service for vLLM
with FlashInfer - Orchestrator routing to vLLM for medium-complexity
queries - Benchmark vs llama.cpp baseline (target: 29-69% latency
reduction)

📋 **Latent Steering Phase 3: Production Benchmarking** - Test with
production CoT vectors (math, logic, code tasks) - Measure token
reduction (target: ≥20%) and energy savings (target: ≥10%) - QoS
policies ingesting latent self-evaluation scores

📋 **Agentic Research Experiments** (Behind Feature Flags) -
LangGraph/CrewAI integration for multi-step planning - Budget-aware
test-time scaling (arXiv:2510.14913) - Critic-based verification
(existing in orchestrator, expand scope)

📋 **MLP Release (Target: Q1 2026 End)** - All MLP features validated
(see Section 2) - User satisfaction \>80% (4+/5 rating) - Setup success
rate \>90% - P95 latency \<15s for simple queries

# ## Mid-Term Roadmap (Q2-Q4 2026)

# ### Phase 3: SGLang & Specialized Backends

📋 **SGLang Integration** (Q2 2026) - RadixAttention KV-cache reuse
(6.4× throughput target) - Structured output support (JSON schemas,
constrained decode) - Benchmark on complex queries with structured
requirements

📋 **PowerInfer for Hybrid CPU-GPU** (Q3 2026) - "Hot" neurons on GPU,
"cold" on CPU (11.69× speedup target) - Consumer hardware optimization
(RTX 4090, RX 7900 XTX) - Energy profiling vs llama.cpp baseline

📋 **Bitnet.cpp for Ultra-Low-Power** (Q4 2026) - Ternary 1-bit model
support (6.25× speedup target) - CPU-only deployment for edge devices
(Pi 5, Jetson Nano) - Energy measurement on solar kiosk deployments

# ### Phase 4: Voice & Federated Features

📋 **Voice-First Kiosk MVP** (Q3 2026) - Speakeasy STT/TTS integration
complete - WebRTC streaming with \<1.5s P90 latency - Offline voice
flows tested on Pi 5 hardware

📋 **Cooperative Pilot Network** (Q4 2026) - 10-50 nodes in
Hamburg/Berlin maker community - FluxShare model cache operational -
Honey Badger energy auctions tested - SCE cooperative governance
framework piloted

# ## Long-Range Horizon (2027-2030)

**2027: Federated Scale** - 100-300 nodes across European cooperatives -
Energy markets integration (SMARD, ENTSO-E APIs) - Hybrid cognition
routing (Warp-Core + graph-based agents) - Flight recorder compliance
packs validated

**2028-2030: Cooperative Commons** - 1000+ nodes with shared FluxShare
caches - Peer energy auctions operational - Automated demand response
(grid integration) - Quarterly Ragnarok resilience drills - Community
impact metrics: Tokens/Joule, MTR, cooperative participation

------------------------------------------------------------------------

# # 6. Testing & Validation Strategy

# ## Automated Testing (CI/CD)

**Unit Tests** (pkg/orchestrator, pkg/warpstore, pkg/backends): - 80%+
coverage required (enforced in CI) - Table-driven tests for exported
functions - Parallel execution (`t.Parallel()` required)

**Integration Tests** (tests/, scripts/tests/): - End-to-end pipeline:
retrieval → cascade → streaming - Multi-backend selection logic (21
tests in Multi_Backend_Test_Plan.md) - Energy budget simulation (edge
device scenarios)

**Benchmark Tests** (weekly automated): - HotpotQA, Natural Questions,
MS MARCO V1 - Recall@10, Precision@10, MRR tracking - Regression alerts
if metrics drop \>5%

# ## Manual Validation

**Field Deployments**: - Solar kiosk (Pi 5 + Adreno GPU) - Desktop
workstation (Ryzen 9 + RTX 4090) - Edge laptop (Intel i7 + Iris Xe)

**Ragnarok Disaster Recovery Drills** (quarterly): - Grid loss
simulation - Network partition testing - Battery exhaustion scenarios -
Recovery time measurement (MTR target: \<15 minutes)

# ## User Acceptance Testing

**Beta Program** (Q1 2026): - 20-50 early adopters - Usability surveys
(System Usability Scale: target \>70) - Privacy trust score (target
\>4.5/5) - Feature prioritization feedback

------------------------------------------------------------------------

# # 7. Research Integration (2025 Trends)

# ## Test-Time Compute Scaling

**Reference**: [Budget-aware Test-time Scaling
(arXiv:2510.14913)](https://arxiv.org/abs/2510.14913)

**Fluxibri Implementation**: - **Honey Badger execution tiers**:
cheap/balanced/max_fidelity - **Adaptive planning**: Simple queries skip
verification, complex queries invoke critic loops - **Energy
awareness**: Test-time budget scales with solar forecast

**Exit Criteria**: - Latency penalty \<30% for max_fidelity vs cheap -
Answer quality improvement \>15% (measured via critic feedback) - Energy
cost documented per tier (target: cheap \<200 mW·s, max_fidelity \<2000
mW·s)

# ## Agentic Multi-System Collaboration

**References**: - [Helmsman: Federated Learning Synthesis
(arXiv:2510.14512)](https://arxiv.org/abs/2510.14512) - [Multi-Agent
NL2SQL Cost Reduction
(arXiv:2510.14808)](https://arxiv.org/abs/2510.14808) - [Cortex:
Workflow-Aware Resource Pooling
(arXiv:2510.14126)](https://arxiv.org/abs/2510.14126)

**Fluxibri Roadmap**: - **Phase 1** (Q1 2026): Planner→Executor→Critic
workflow (behind feature flag) - **Phase 2** (Q2 2026): Multi-agent task
decomposition (LangGraph integration) - **Phase 3** (Q3 2026): Federated
model sharing (FluxShare cooperative cache)

**Current Status**: Critic-based verification implemented in
orchestrator, planner telemetry operational

# ## Privacy-Preserving Distributed Computing

**References**: - [Privacy-Preserving Cross-Domain Blockchain
(arXiv:2510.14151)](https://arxiv.org/abs/2510.14151) - [Incentive-Based
Federated Learning
(arXiv:2510.14208)](https://arxiv.org/abs/2510.14208) - [Service-Level
Energy Modeling (arXiv:2510.13447)](https://arxiv.org/abs/2510.13447)

**Fluxibri Alignment**: - **Zero-knowledge logging**: Encrypted audit
trails for compliance without data exposure - **Incentive structures**:
Energy credit system for cooperative node participation -
**Service-level energy accounting**: Per-query mW·s tracking with
transparent cost display

**Pilot Opportunity**: Partner with Hamburg cooperative housing projects
(SCE model) for energy-aware community AI deployment

# ## Programmatic Representation Learning

**Reference**: [LEAPR: Programmatic Representation
(arXiv:2510.14825)](https://arxiv.org/abs/2510.14825)

**Potential Integration**: - Code-driven latent space transformations -
Warp-Core embedding optimization via learned programs - Energy-aware
representation selection (Y-only vs Y+CbCr)

**Status**: Research exploration only (not roadmap-committed)

# ## Edge Computing & Decentralized Systems

**References**: - [xLLM: Distributed Training Coordination
(arXiv:2510.14686)](https://arxiv.org/abs/2510.14686) - [Opportunistic
GPU Clusters (arXiv:2510.14024)](https://arxiv.org/abs/2510.14024) -
[Decentralized Microservice Scheduling
(arXiv:2510.11189)](https://arxiv.org/abs/2510.11189)

**Fluxibri Contributions**: - **Heterogeneous resource pooling**:
CPU/GPU/Vulkan/OpenCL workload placement - **Opportunistic compute**:
Energy-aware scheduling with solar/grid price signals - **Service mesh
integration**: Future gRPC gateway for cooperative inter-node routing

**Long-Term Vision**: Transform household solar nodes into peer-to-peer
inference market (2027-2030 horizon)

------------------------------------------------------------------------

# # 6. Operating Model & Ownership

-   **Backend & Core Platform** -- maintain the OpenAI API layer,
    cascade scheduler, worker registry, and admin console templates;
    uphold latency/energy SLAs and regression gates.
-   **Energy & Integrations** -- own data contracts with OpenEMS,
    Victron, Tibber (or equivalents), validate forecasts, and keep
    overlay metrics accurate.
-   **DevEx & Deployment** -- provide reproducible Docker Compose + Helm
    bundles, observability baselines, and automated smoke/perf tests for
    the provider API.
-   **Docs & Enablement** -- curate
    `docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md`,
    this PRD, and onboarding guides (`V2_START_HERE.md`,
    `V2_QUICK_REFERENCE.md`) so contributors stay aligned without
    duplicating detail.
-   **Product & DX** -- facilitate decision reviews (weekly architecture
    sync, quarterly roadmap checkpoint) to keep the PRD, backlog, and
    architecture document in lockstep.

# # 7. Risks & Open Questions

-   **Energy data availability** -- OpenEMS/Victron APIs must stay
    reachable and trusted; plan fallbacks for degraded telemetry and
    document overlay behaviour when signals drop.
-   **Overlay adoption in Open Web UI** -- UX must remain unobtrusive;
    monitor plugin performance and be ready to iterate on polling rates
    or visual density.
-   **Network discovery** -- mDNS auto-registration assumes layer-2
    visibility; provide guidance (and tests) for segmented networks or
    multi-site deployments.
-   **Security posture** -- Admin basic auth and optional mTLS satisfy
    current scope, but we should track demand for SSO, audit export
    encryption, and per-worker credentials.
-   **Backend expansion** -- vLLM/SGLang integration introduces higher
    GPU demand; capture energy/latency trade-offs before promoting to
    default tiers.

# # 8. Target Users & Use Cases

# ## Primary User Groups

# ### 1. Makers & Prosumers

**Profile**: Tech-savvy individuals running AI at home with DIY solar
setups **Motivations**: Privacy sovereignty, energy autonomy, renewable
integration **Key Needs**: Zero-config setup, visible energy awareness,
offline reliability

# ### 2. SMB IT & Edge Developers

**Profile**: Small companies/labs needing local AI for data privacy
**Motivations**: Regulatory compliance (GDPR, HIPAA), cost reduction vs
cloud APIs **Key Needs**: Multi-backend flexibility, audit trails, fast
common queries

# ### 3. Researchers & Educators

**Profile**: Academia experimenting with energy-efficient AI systems
**Motivations**: Reproducible research, offline datasets, sustainable
computing **Key Needs**: Transparent reasoning, benchmark tools,
cooperative sharing

# ### 4. Cooperative Community Networks (NEW)

**Profile**: Makerspaces, housing cooperatives, municipal energy groups
**Motivations**: Community self-sufficiency, shared infrastructure,
climate action **Key Needs**: Federated capacity sharing, energy credit
systems, resilience drills

# ## Jobs-to-be-Done

# ### Core Workflows (MLP Priority)

1.  **Open Web UI Energy-Aware Chat**: Users select Fluxibri as backend,
    receive answers via the OpenAI API, and see energy metadata inline.
2.  **Renewable-First Scheduling**: Scheduler chooses workers based on
    energy availability, policy weights, and model capability
    (zero-operator touch).
3.  **Zero-Config Worker Operations**: Operators rely on mDNS discovery
    and the admin dashboard to onboard, inspect, and manage workers
    without manual registration.
4.  **Local RAG Assistant**: Query private knowledge bases with
    citations while keeping data on device; Warp-Core retrieval remains
    the default path.

# ### Advanced Workflows (Post-MLP)

5.  **Privacy-First Inference Extensions**: Cross-node policy controls,
    encrypted audit exports, and federated sharing.
6.  **Distributed MoE Inference**: Multi-device coordination with energy
    budget enforcement.
7.  **Batch Processing**: Document classification, data extraction with
    energy/time savings metrics.
8.  **Voice-First Interaction**: Offline STT/TTS or kiosk experiences
    layered on top of the backend provider model.

# ## User Success Criteria

  User Group         Primary Metric                 MLP Target
  ------------------ ------------------------------ -----------------------
  **Makers**         Setup success rate             \>90% without support
  **SMBs**           P95 latency (simple queries)   \<15s
  **Researchers**    Energy efficiency              ≥30 tokens/joule
  **Cooperatives**   MTR (resilience)               \<15 min recovery

------------------------------------------------------------------------

# # 9. References & Supporting Artefacts

-   `docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md`
    -- canonical architecture blueprint (API contracts, diagrams,
    overlay/plugin reference).
-   `V2_START_HERE.md` & `V2_QUICK_REFERENCE.md` -- contributor
    onboarding checklists aligned with this PRD.
-   `V2_STATUS_DASHBOARD.md` -- live progress tracker for roadmap phases
    and success metrics.
-   `ARCHITECTURE_V2_MIGRATION_STRATEGY.md` -- guidance for
    transitioning existing v1.x deployments.
-   `EXECUTIVE_MEMO_V2_DECISION.md` -- executive rationale underpinning
    the v2.0 pivot.
-   `docs/technical/guides/LocalAI_Backend_Integration_Guide.md`,
    `LocalAI_ADAPTER_STRATEGY.md` -- backend-specific runbooks
    referenced by the scheduler.

# # 10. Conclusion & Next Steps

Fluxibri is **not vaporware**---it's a working system with validated 92%
performance improvements, deployed infrastructure, and a clear path to a
Minimal Lovable Product. The vision is ambitious but grounded in
research, production testing, and user-centric design.

**Next Steps**: 1. Complete Latent Steering Phase 2 (wire gRPC steering)
2. Launch MLP beta program (20-50 early adopters) 3. Integrate vLLM
backend (Phase 2, Q1 2026) 4. Measure field deployment energy savings 5.
Publish cooperative pilot results (Q4 2026)

The hummingbird is ready to fly. Use this PRD for direction and success
criteria, track execution via the roadmap dashboards, and rely on
`docs/technical/architecture/Fluxibri_Software_Architecture_v2.0.md` for
canonical schematics, API payloads, and UI mockups.
