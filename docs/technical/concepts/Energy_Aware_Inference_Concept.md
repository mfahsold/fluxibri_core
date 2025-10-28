# Energy-Aware Inference Concept Paper

# # Purpose

This concept paper articulates how Fluxibri's orchestrator will evolve
during Phase 1 to embrace open source inference backends and
renewable-aware scheduling. It translates the high-level vision from
`docs/technical/architecture/Energy_Aware_Open_Source_Integration.md`
into actionable product language for engineering, product, and
operations teams.

# # Strategic Motivation

-   **OSS Parity**: LocalAI and Ollama offer transparent,
    community-driven releases that mirror enterprise proprietary
    platforms without vendor lock-in.
-   **Energy Accountability**: Integrating Victron Venus telemetry
    enables the orchestrator to align workloads with PV surplus or grid
    CO2 intensity.
-   **Experience Alignment**: OpenUI provides an extensible control
    surface that matches Fluxibri's CLI-first ethos while offering a
    unified UX.
-   **Sustainability Promise**: Fluxibri positions itself as the go-to
    platform for energy-aware edge AI by making renewables a first-class
    orchestration signal.

# # Phase 1 Objectives

1.  **Backend Adapters**
    - Implement LocalAI and Ollama adapters using the existing
        multi-backend abstraction.
    - Provide capability descriptors (models supported, tokenizer
        compatibility, quant formats, max context).
    - Create table-driven, parallelized test suites with mock servers
        and embed them in `make test-backend`.
2.  **Energy Data Ingest**
    - Stand up a Victron Venus MQTT ingest microservice that
        normalizes PV, load, and storage data.
    - Stage TimescaleDB support (Docker profile) and design proto
        contracts for `/energy.v1`.
    - Define failure modes and brownout behavior (defaults to
        conservative scheduler policy).
3.  **Scheduler Hooks**
    - Extend the orchestrator's policy engine to consume energy
        signals.
    - Publish Prometheus counters for energy modes; expose
        configuration toggles via Viper defaults.
    - Wire decision logs into structured logging to satisfy `OB-001`.
4.  **Observability and UX**
    - Integrate OpenUI with Fluxibri APIs for dashboards covering
        inference queues, PV yield, CO2 intensity, and manual overrides.
    - Keep CLI and TUI workflows primary; document how OpenUI augments
        them without becoming a dependency.

# # Architecture Overview

``` mermaid
flowchart LR
    subgraph InferencePlane["Inference Plane"]
        LocalAI[LocalAI Adapter]
        Ollama[Ollama Adapter]
        Llama[llama.cpp Adapter]
    end

    subgraph EnergyData["Energy Data Plane"]
        Victron[Victron Venus MQTT Ingest]
        Timescale[TimescaleDB / Influx Gateway]
        CO2[CO2 Providers]
    end

    subgraph DecisionLayer["Decision Layer"]
        Scheduler[Scheduler Policy Engine]
        Metrics[Prometheus Exporter]
    end

    subgraph Experience["Experience Layer"]
        CLI[CLI / TUI]
        OpenUI[OpenUI Dashboard]
    end

    LocalAI --> Scheduler
    Ollama --> Scheduler
    Llama --> Scheduler
    Victron --> Scheduler
    CO2 --> Scheduler
    Scheduler --> Metrics
    Scheduler --> CLI
    Scheduler --> OpenUI
    Timescale --> OpenUI
    Victron --> Timescale
```

# ## Backend Adapter Detail

``` mermaid
sequenceDiagram
    participant Orchestrator
    participant Selector as Backend Selector
    participant Adapter as LocalAI Adapter
    participant Service as LocalAI Service

    Orchestrator->>Selector: Evaluate capabilities (model, latency budget, energy mode)
    Selector->>Adapter: Route LLMRequest (with energy policy tag)
    Adapter->>Service: REST /v1/completions (stream)
    Service-->>Adapter: Token stream
    Adapter-->>Orchestrator: Structured response + backend metrics
    Orchestrator-->>Selector: Update rolling success/latency stats
```

# # Deliverables

-   **Code**
    - Adapter implementations in `pkg/backend/localai` and
        `pkg/backend/ollama`.
    - Scheduler updates in `pkg/orchestrator/policy`.
    - Energy ingest service under `cmd/energy-ingest` with shared
        proto definitions in `proto/energy`.
-   **Documentation**
    - Updated PRD and roadmap entries referencing LocalAI/Ollama and
        energy-aware policies.
    - Operational runbook sections detailing deployment profiles and
        health checks.
    - Manual validation guide describing mock energy scenarios.
    - LocalAI container setup reference
        (`docs/technical/guides/LocalAI_Backend_Integration_Guide.md`).
-   **Tooling**
    - Docker profiles (`localai`, `ollama`, `energy`) baked into
        `docker-bake.hcl`.
    - Makefile targets: `make test-backend-localai`,
        `make test-energy-ingest`.
    - CI pipeline hooks for optional adapter smoke tests (nightly).

# # Testing Strategy

-   **Unit Tests**: Table-driven tests covering happy path, error
    propagation, timeout handling, and energy policy negotiation.
-   **Integration Tests**: Dockerized tests that spin up LocalAI/Ollama
    containers and replay captured requests; skip in quick runs,
    required in nightly CI.
-   **Energy Simulation**: Replay Victron MQTT fixtures and CO2 datasets
    to validate scheduler transitions between GREEN/NEUTRAL/BROWN modes.
-   **Observability Checks**: Validate Prometheus metrics and OpenUI
    widgets using snapshot tests or cypress-based smoke tests where
    applicable.

# # Risks and Mitigations

  ------------------------------------------------------------------------
  Risk              Impact            Likelihood        Mitigation
  ----------------- ----------------- ----------------- ------------------
  Model feature     Inconsistent      Medium            Maintain fallback
  mismatch between  behavior vs                         routing logic;
  adapters          llama.cpp                           document
                                                        unsupported
                                                        features
                                                        explicitly.

  MQTT connectivity Scheduler may     Medium            Implement
  instability       misclassify                         reconnect with
                    energy mode                         exponential
                                                        backoff and
                                                        conservative
                                                        fallback to BROWN
                                                        mode.

  Additional        Increased         Medium            Provide
  operational       deployment                          profile-specific
  burden            complexity                          quickstart scripts
                                                        and concise
                                                        runbooks; leverage
                                                        docker-bake
                                                        targets.

  Licensing clarity Compliance issues Low               Track OSS licenses
                                                        in NOTICE, perform
                                                        legal review
                                                        before GA.
  ------------------------------------------------------------------------

# # Open Questions

1.  Should the energy ingest service own long-term storage, or should we
    lean on existing observability databases?
2.  Do we need an abstraction for additional adapters (vLLM, SGLang)
    before expanding beyond LocalAI/Ollama?
3.  What level of UI polish is expected for OpenUI prior to MLP release?
4.  How should we surface energy-aware controls in headless environments
    (automation, CLI flags)?

# # Next Steps

1.  Finalize adapter API definitions and proto updates; circulate for
    review.
2.  Prototype LocalAI adapter with the qwen2.5-coder model to establish
    parity benchmarks.
3.  Develop Victron MQTT fixture library and energy mode simulation
    harness.
4.  Draft operational SOP for running energy-aware profiles in staging
    and production.
