# # Fluxibri Concept Paper: Energy-Aware Local AI Orchestration

# ## Executive Summary

Fluxibri delivers a privacy-first AI orchestration platform that runs on
user-owned hardware. The system combines an energy-aware scheduler, a
multi-tier worker pool, and an optimized retrieval stack to provide
reliable inference while respecting carbon and cost constraints. The
current implementation already ships with a production-ready
orchestrator, Redis-backed job routing, llama.cpp-based workers, and
telemetry suitable for Software Carbon Intensity (SCI) reporting.
Upcoming milestones focus on extending backend diversity (vLLM, SGLang),
enriching the energy manager, and hardening multi-tenant governance.

# ## Introduction and Purpose

Global AI adoption is colliding with three macro challenges: rising data
privacy expectations, rapidly increasing inference costs, and the
environmental impact of large language models. Fluxibri addresses these
challenges by decentralizing inference to trusted local hardware and by
activating heavy workloads only when surplus renewable energy is
available. The project is open source (AGPL-3.0-or-later) and built to
be operable by small communities, SMEs, and civic institutions that
require transparent AI pipelines.

# ## Problem Landscape

Fluxibri targets four structural blockers that currently limit ethical,
cost-efficient AI adoption.

# ### Data Privacy and Trust

-   Cloud AI providers routinely store prompts and derived embeddings,
    creating uncertainty over long-term data retention.
-   Regulated industries (finance, healthcare, public sector)
    increasingly restrict the use of opaque generative services.
-   Local-only setups solve privacy but often cannot sustain model
    quality or responsiveness.

# ### Cost Fragmentation

-   Organisations juggle multiple SaaS AI subscriptions, each with their
    own hard limits and metering strategies.
-   Peak usage drives burst costs; idle time still incurs baseline
    spend.
-   Hardware purchases for on-prem LLMs can exceed €20,000 upfront,
    putting robust deployments out of reach for many teams.

# ### Environmental Impact

-   Data centre energy demand for AI workloads is projected by the IEA
    to triple between 2023 and 2026.
-   Independent solar or battery arrays frequently export surplus energy
    that could power inference locally.
-   Without orchestration, home or office clusters waste power by
    keeping GPUs online continuously.

# ### Local AI Limitations

-   Single devices often lack the RAM and VRAM necessary for 7B+
    parameter models.
-   DIY installs frequently fail because build pipelines, model layouts,
    and telemetry wiring are fragile.
-   Energy usage is unpredictable without coordinated scheduling across
    heterogeneous nodes.

# ## Solution Overview

Fluxibri Core is a distributed inference fabric composed of:

1.  **Orchestrator (Go + gRPC)** -- Routes jobs, enforces policy, and
    maintains service discovery metadata in Redis.
2.  **Worker Pool** -- Native llama.cpp workers (pico/micro/small/big
    tiers) compiled via CGO. Additional adapters for vLLM and SGLang are
    staged for 2026.
3.  **Retriever and Warp-Core Store** -- High-throughput embedding index
    (50--80% token reduction) with optional web research via SearxNG or
    Brave.
4.  **Energy Manager** -- Gathers grid, solar, and battery telemetry to
    expose an `ENERGY_MODE` that drives worker activation, Wake-on-LAN,
    and backend choices.
5.  **Latent Reasoner** -- Optional cascade logic that injects steering
    vectors for complex reasoning while keeping short prompts on the
    micro tier.
6.  **Observability Stack** -- Prometheus/Grafana ready metrics
    (`joules_per_answer`, `time_to_first_token`, `token_per_answer`) and
    structured logging across every microservice.

# ## Current Implementation Snapshot (October 2025)

  --------------------------------------------------------------------------------------------------------
  Component                   Status             Key Files
  --------------------------- ------------------ ---------------------------------------------------------
  Orchestrator (job routing,  ✅ Production      `cmd/orchestrator`, `pkg/orchestrator`
  cascade policies)           ready              

  Redis registry & service    ✅                 `pkg/discovery`, `deploy/compose/redis`
  discovery                                      

  Worker tiers                ✅                 `cmd/worker_*`, `pkg/llm_service/llama_native.go`
  (pico/micro/small/big)                         
  using llama.cpp CGO                            
  bindings                                       

  Retriever + Warp-Core index ✅                 `cmd/retriever`, `pkg/warpstore`

  Energy manager service with ✅ MVP             `cmd/energy_manager`, `pkg/warpstore/energy`
  SCI metrics export                             

  Quickstart automation       ✅                 `scripts/quickstart.sh`, `.env.example`
  (prepare/build/preflight)                      

  Multi-backend adapters      🚧 In progress     `docs/technical/architecture/Multi_Backend_Strategy.md`
  (vLLM, SGLang, PowerInfer)                     

  MCP integration             🔍 Under           `docs/FutureIdeas.md`
                              evaluation         

  Multi-tenant policy         🗓 Planned for Beta `docs/technical/architecture/Multinode_Architecture.md`
  enforcement                                    
  --------------------------------------------------------------------------------------------------------

# ## Architectural Deep Dive

# ### Orchestrator

-   **Tech Stack**: Go 1.25, gRPC, Redis Streams.
-   **Scheduling Modes**: `energy`, `latency`, and `quality` heuristics,
    selected via config or energy manager gRPC hooks.
-   **Cascade Logic**: Starts on pico/micro workers, escalates to larger
    tiers when latency or confidence thresholds are breached.
-   **Configuration**: All runtime config resolved via Viper---per
    `AGENTS.md`, `os.Getenv()` is never used in application code.

# ### Worker Tiering

-   **Backends**: llama.cpp compiled with CPU + Vulkan/OpenCL variants.
    GPU layers activated only when `ENERGY_MODE=performance`.
-   **Model Paths**: Automatically derived from `MODEL_CACHE`;
    quickstart ensures consistent layout across hosts and containers.
-   **Streaming**: Workers publish tokens via Redis Pub/Sub; CLI
    accumulates streams across tier escalations without losing partial
    output.

# ### Retrieval and Context Building

-   **Warp-Core Embeddings**: Compressed vectors stored alongside
    residuals encoded as MP4 frames for GPU-accelerated retrieval.
-   **Web Research**: Integrates SearxNG by default, with Brave API
    fallback when configured.
-   **Reranking**: Supports overlap (token overlap), RRF, ONNX
    cross-encoders, and llama.cpp rerank endpoint.

# ### Energy Manager

-   Collects signals from PV inverters, battery systems, or grid APIs.
-   Calculates Joule/answer, peak power budgets, and toggles workers
    through Wake-on-LAN.
-   Exposes `ENERGY_MODE` (`eco`, `balanced`, `performance`) and
    publishes SCI-compliant metrics (`energy_mode_seconds_total`,
    `joules_per_answer`).
-   Integrates with orchestrator through gRPC to alter backend selection
    on the fly.

# ### Observability

-   **Metrics**: Prometheus endpoints across all binaries; Grafana
    dashboards ship with the stack.
-   **Logging**: Structured Zap logger with contextual fields
    (`service`, `tier`, `job_id`).
-   **Tracing**: Jaeger/OpenTelemetry wiring is prototyped; capturing
    spans for request lifecycle is targeted for Beta.

# ## Energy Methodology

Fluxibri follows the SCI specification:

1.  **Measure Real Power** -- Worker agents read instantaneous watt draw
    via onboard sensors or smart plugs.
2.  **Determine Carbon Intensity** -- Energy manager queries
    OpenWeather, Open-Meteo, or inverter APIs for real-time grid mix and
    solar output.
3.  **Compute SCI** --
    `SCI = (Energy (kWh) × Grid Carbon Intensity (gCO₂e/kWh)) / Functional Unit (answer)`.
4.  **Actuate Policy** -- Orchestrator selects CPU-only pipelines when
    carbon intensity is high, and wakes GPU tiers when solar surplus is
    detected.

Benchmarks (see `docs/benchmarks/Local_Hardware_Performance.md`) show 4×
variance in Joules/answer between CPU micro and GPU big tiers, guiding
default policy thresholds.

# ## Implementation Approach

# ### Tooling & Developer Experience

-   **Quickstart Pipeline**: `./scripts/quickstart.sh` enforces clean
    git state, builds llama.cpp, compiles Go services, and creates
    Docker images tagged with the current commit hash.
-   **TUI Orchestration**: `./fluxibri up` provides a text UI to run
    doctor checks, ensure stack images exist, and start services.
-   **Configuration**: `.env` retains team defaults, `.env.local`
    contains machine-specific overrides, and `.env.runtime` is generated
    for container networking.

# ### Integration Layer

-   **API Compatibility**: OpenAI-compatible REST endpoints
    (`/v1/chat/completions`) with token streaming via Server-Sent
    Events.
-   **MCP**: Evaluation phase; concept envisions leveraging MCP once
    reference implementations stabilize.
-   **External Connectors**: Planned connectors include CRM systems,
    energy dashboards, and community tools (per roadmap).

# ## Roadmap & Timeline

  ------------------------------------------------------------------------
  Milestone                      Target                Scope
  ------------------------------ --------------------- -------------------
  **Alpha**                      November 2025         Energy-aware
                                                       scheduling MVP,
                                                       telemetry export,
                                                       llama.cpp worker
                                                       pool, single-tenant
                                                       orchestration

  **Beta**                       Q1 2026               Multi-tenant
                                                       isolation, policy
                                                       editor UI, MCP
                                                       adapters, Grafana
                                                       dashboards, vLLM
                                                       backend for CUDA
                                                       hardware

  **Release Candidate**          Q2 2026               Voice pipeline
                                                       (Whisper Mini),
                                                       CRM/community
                                                       connectors,
                                                       Wake-on-LAN
                                                       automation, SCI
                                                       reporting wizard

  **General Availability**       Q3 2026               Image/video
                                                       pipelines,
                                                       carbon-aware batch
                                                       scheduler, hosted
                                                       update channel
  ------------------------------------------------------------------------

# ## Budget Overview (Year 1)

  ------------------------------------------------------------------------
  Category                   Estimate                   Notes
  -------------------------- -------------------------- ------------------
  Personnel                  €150,000                   Core Go
                                                        developers, CUDA
                                                        specialists, UX
                                                        support

  Equipment & Software       €50,000                    Test rigs
                                                        (CPU/GPU), smart
                                                        meters, telemetry
                                                        hardware

  Travel & Community         €20,000                    Energy/AI
                                                        conferences,
                                                        community pilots

  Marketing & Documentation  €30,000                    Learning hub,
                                                        content,
                                                        translations

  **Total**                  **€250,000**               Covers first 12
                                                        months to GA
  ------------------------------------------------------------------------

# ## Expected Outcomes

-   **Privacy & Sovereignty**: Data remains on customer-controlled
    hardware; end users can audit the entire stack.
-   **Energy Savings**: Dynamic backend activation reduces idle GPU
    usage by up to 70% against always-on baselines.
-   **Cost Predictability**: Transparent CAPEX (hardware) and OPEX
    (energy) replace opaque SaaS metering.
-   **Community Impact**: Enables municipalities, cooperatives, and
    local enterprises to deploy AI responsibly.
-   **Open Ecosystem**: AGPL-licensed core encourages contributions
    while supporting commercial add-ons (e.g., premium energy
    forecasts).

# ## Contact

Matthias Fahsold Email: <contact@fluxibri.com> Website:
<https://www.fluxibri.com>
