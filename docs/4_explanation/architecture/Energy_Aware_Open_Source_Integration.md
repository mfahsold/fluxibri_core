---
title: "Energy Aware Open Source Integration"
summary: "Energy Aware Open Source Integration documentation for Fluxibri."
updated: 2025-12-19
---

# Energy-Aware Open Source Integration Blueprint

# # Executive Summary

Fluxibri is pivoting toward a sustainability-focused orchestration stack
that favors community-driven inference engines and dynamic energy
awareness. The revised architecture keeps the existing orchestrator core
while:

-   Swapping proprietary inference services for ollama and Ollama, both
    running on developer-controlled hardware.
-   Treating photovoltaic (PV) yield and grid CO2 intensity as
    first-class inputs for routing and scheduling.
-   Establishing an OpenUI-powered control surface that surfaces model
    health, energy budgets, and automation hooks in one place.
-   Preserving the multi-backend abstraction documented in
    `../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md` so future
    engines (e.g., OpenEMS-integrated targets) can be added without
    churn.

# # Goals and Non-Goals

-   **Goals**
    - Deliver a clear integration path for ollama and Ollama inside
        the existing multi-backend selector.
    - Normalize Victron Venus (MQTT) telemetry and prepare for OpenEMS
        ingestion.
    - Extend the scheduler to honor "green window" policies that bias
        workloads toward renewable power.
    - Provide a repeatable installer/quickstart experience that
        launches inference, energy ingest, and OpenUI together.
    - Document testing, observability, and configuration impacts so
        implementation remains compliant with `AGENTS.md` and
        `.clinerules`.
-   **Non-Goals**
    - Migrating every workload away from llama.cpp immediately
        (llama.cpp remains a supported backend).
    - Replacing the existing CLI/TUI stack; this effort complements
        the CLI-first workflow.
    - Delivering production-grade OpenEMS support now; we focus on
        architectural seams and placeholders.

# # Architecture Overview

  -----------------------------------------------------------------------
  Layer                   Components              Responsibility
  ----------------------- ----------------------- -----------------------
  Inference Plane         ollama, Ollama,        Serve models with
                          existing llama.cpp      capability metadata
                          adapter                 (quantization, GPU/CPU
                                                  modes, structured
                                                  output support).

  Energy Data Plane       Victron Venus ingest    Subscribe to PV yield
                          service, future OpenEMS and grid signals, store
                          adapter, CO2 intensity  in TimescaleDB/Influx,
                          providers               expose normalized API.

  Decision Layer          Scheduler policy        Merge workload metadata
                          engine, Prometheus      with energy signals to
                          metrics, alerting       bias routing
                                                  (green/normal/brown
                                                  modes).

  Experience Layer        W&B OpenUI dashboard,   Visualize inference
                          CLI/TUI, API gateway    state, energy windows,
                                                  manual overrides,
                                                  automation hooks.

  DevOps Layer            Docker Compose/Bake     Build, configure, and
                          extensions, quickstart  operate the new
                          scripts, Viper config   services consistently
                                                  across environments.
  -----------------------------------------------------------------------

# ## System Diagram

``` mermaid
flowchart TB
    subgraph Backends["Inference Backends"]
        ollama[ollama]
        Ollama[Ollama]
        Llama[llama.cpp]
    end

    subgraph Energy["Energy Inputs"]
        Victron[Victron MQTT]
        Forecasts[CO2 Forecast APIs]
        Timescale[TimescaleDB]
    end

    subgraph Core["Fluxibri Core"]
        Selector[Backend Selector]
        Scheduler[Energy-Aware Scheduler]
        Metrics[Prometheus Exporter]
    end

    subgraph Experience["Experience Layer"]
        CLI[CLI / TUI]
        OpenUI[OpenUI Dashboard]
    end

    ollama --> Selector
    Ollama --> Selector
    Llama --> Selector
    Selector --> Scheduler
    Victron --> Scheduler
    Forecasts --> Scheduler
    Scheduler --> Metrics
    Scheduler --> CLI
    Scheduler --> OpenUI
    Scheduler --> Timescale
    Victron --> Timescale
    Timescale --> OpenUI
```

# ## Scheduler Decision Flow

``` mermaid
flowchart LR
    Request[LLM Request] --> Assess[Assess Complexity + SLA]
    Assess --> EnergyState[Fetch Energy Snapshot]
    EnergyState --> Decision{Energy Mode?}
    Decision -- GREEN --> HighPerf[Allow high throughput backends]
    Decision -- NEUTRAL --> Balanced[Use default routing]
    Decision -- BROWN --> Conserve[Throttle jobs or delay]
    HighPerf --> Dispatch[Dispatch via Backend Selector]
    Balanced --> Dispatch
    Conserve --> Dispatch
    Dispatch --> Metrics[Record Prometheus Events]
    Dispatch --> Log[Emit structured decision logs]
```

# ## Component Details

-   **ollama Adapter**
    - Runs as a containerized backend using official releases
        (`ghcr.io/mudler/ollama`).
    - Enabled by default in the compose stack; workers connect via
        `ollama_ENDPOINT`/`FLUXIBRI_BACKEND=ollama`.
    - Registers with the multi-backend registry through a new adapter
        implementing existing capability interfaces.
    - Supports both CPU and GPU modes by reading model manifests
        defined in `config/ollama/models.yaml`.
    - Exposes health endpoints consumed by orchestrator readiness
        checks; structured logging funnels into the central
        observability stack.
-   **Ollama Adapter**
    - Used for macOS developers and lightweight inference workloads.
    - Adapter translates Fluxibri inference requests into Ollama's
        REST API, including streaming responses.
    - Model metadata cached in Redis for quick feature checks
        (vision-enabled, quantization, context window).
    - Runs inside Docker to preserve parity with ollama deployments;
        Compose profile `local-ollama` extends the default stack.
-   **Energy Ingest Service**
    - Subscribes to Victron Venus MQTT topics (`N/+/system/...`) using
        Eclipse Paho.
    - Aggregates PV output, battery state, and load curves into a
        normalized schema.
    - Writes time-series data to TimescaleDB (primary) with an
        InfluxDB compatibility endpoint for existing dashboards.
    - Offers gRPC/REST API (`/energy/v1/snapshot`,
        `/energy/v1/forecast`) with protobuf definitions under
        `proto/energy/`.
    - Future OpenEMS adapter: polls REST/JSON APIs, then feeds the
        same normalization pipeline; feature flagged until validated.
-   **Scheduler Policy Engine**
    - Consumes energy snapshots to categorize operating modes:
        - `GREEN`: PV surplus \>= configured threshold; unleash
            high-throughput inference.
        - `NEUTRAL`: PV meets demand; run baseline workloads with
            caution.
        - `BROWN`: Grid imports or high CO2 intensity; delay flexible
            jobs and set lower parallelism.
    - Policies exposed as Config-driven (Viper) structures with
        defaults defined in `pkg/config/config.go`.
    - Emits Prometheus counters (`scheduler_energy_mode`,
        `scheduler_green_window_seconds`) and structured events for
        audit.
-   **OpenUI Control Surface**
    - Wires `OpenUI` (https://github.com/wandb/openui) into the
        experience layer for a unified dashboard.
    - Embeds panels for inference queue state, backend health, PV/CO2
        metrics, and manual override controls.
    - Auth handled via existing Fluxibri API gateway (JWT); docs will
        instruct how to bind to self-hosted W&B instances when privacy
        is required.

# # Implementation Roadmap

1.  **Phase 0 - RFC and Schema Foundation**
    - Draft ADR capturing the energy-aware shift; align team on
        terminology and success metrics.
    - Extend configuration schemas (`config/*.toml`, `.env.example`)
        with ollama/Ollama endpoints and energy broker URLs.
    - Update backlog and roadmap entries; ensure `CHANGELOG.md` notes
        the architectural pivot.
2.  **Phase 1 - Backend Adapters**
    - Implement ollama and Ollama adapters adhering to `TS-002`
        (table-driven tests) and `TS-003` (parallel tests).
    - Provide mock servers for unit tests; add integration tests gated
        behind `make test-backend-ollama`.
    - Update multi-backend selector documentation and include
        capability comparison tables.
3.  **Phase 2 - Energy Data Plane**
    - Build Victron Venus ingest microservice with robust reconnection
        logic and structured logging (`OB-001`).
    - Define protobuf/gRPC services; include golden files and
        generated client stubs.
    - Provide migration notes for enabling TimescaleDB profile in
        Docker Compose.
4.  **Phase 3 - Scheduler Integration**
    - Extend orchestrator to fetch energy snapshots and adjust
        routing.
    - Add configuration toggles for policy thresholds, fallback modes,
        and manual overrides.
    - Instrument Prometheus metrics and Grafana dashboards (energy
        overlays + inference throughput).
5.  **Phase 4 - OpenUI Experience**
    - Create SPA modules for energy dashboards and workload controls.
    - Document how to run OpenUI in tandem with Fluxibri's CLI/TUI
        workflows.
    - Deliver end-to-end smoke tests that spin up ollama + energy
        ingest + OpenUI.
6.  **Phase 5 - Hardening and Future Extensions**
    - Introduce OpenEMS adapter behind feature flag, expand CO2 data
        sources (e.g., Electricity Maps API).
    - Perform chaos and load testing; capture findings in
        `docs/testing/Multi_Backend_Test_Plan.md`.
    - Document rollback procedures and operational runbooks.

# # Deployment and Operations

-   **Prerequisites**
    - Docker Engine with Compose v2, GPU drivers where applicable.
    - Victron Venus OS reachable via LAN; credentials stored via
        Viper-managed secrets (`ENERGY_VENUS_HOST`,
        `ENERGY_VENUS_TOKEN`).
    - Optional CO2 data providers (Electricity Maps, wattime)
        configured via `.env.local`.
-   **Build & Install Flow**
    - Extend `docker-bake.hcl` with `ollama` and `ollama` targets;
        quickstart script detects new profiles automatically.
    - `./scripts/quickstart.sh --prepare-only` prompts for
        ollama/Ollama settings and energy broker URLs.
    - Default quickstart run brings up inference backends, energy
        ingest, TimescaleDB, and OpenUI; use
        `--force-build --prebuild-all` when GPU libraries change.
    - Reference the detailed container setup in
        `docs/2_how-to/guides/ollama_Backend_Integration_Guide.md`.
-   **Runtime Operation**
    - Launch stack via
        `./fluxibri up --non-interactive --quick --profile energy`.
    - Monitor via `./fluxibri status` and the OpenUI dashboard.
    - Use `./fluxibri logs energy-ingest` to observe Victron
        connectivity; automatic retries back off exponentially.
    - Health endpoints:
        - ollama/Ollama: `/healthz`, `/readyz`
        - Energy ingest: `/health/live`, `/health/ready`
-   **Observability**
    - Prometheus scrapes new exporters
        (`energy_ingest_mqtt_connected`, `scheduler_energy_mode`).
    - Grafana dashboards overlay PV surplus with inference throughput.
    - Alertmanager rules fire on prolonged `BROWN` mode or backend
        saturation.

# # Testing and Validation

-   Add table-driven tests for all exported adapter functions with
    `t.Parallel()` to satisfy `.clinerules`.
-   Provide integration tests running ollama and Ollama in
    containerized CI jobs (nightly and manual triggers).
-   Include fixture datasets for Victron MQTT messages and CO2 forecasts
    to support deterministic replay tests.
-   Extend `make test-quick` to stub out GPU dependencies when running
    docs-only validations.
-   Document manual validation steps in
    `docs/testing/Energy_Aware_Test_Plan.md` (new file to be authored in
    Phase 2).

# # Risks and Open Questions

-   ollama and Ollama model parity: confirm they can run the same model
    families required by existing workloads; plan fallback to llama.cpp.
-   Energy data availability: define behavior when PV data is
    unavailable (assume `BROWN`, degrade gracefully).
-   Security posture: ensure energy APIs and dashboards respect existing
    auth; evaluate need for network segmentation.
-   Licensing: verify OSS licenses (ollama, Ollama, OpenUI) align with
    Fluxibri distribution policies.
-   Scaling: evaluate horizontal scaling strategies for energy ingest
    under large fleets (sharding MQTT subscriptions, caching).

# # References

-   `../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md` -
    foundational multi-backend design.
-   `docs/4_explanation/architecture/Worker_Architecture_Status.md` - worker
    lifecycle details relevant to scheduler changes.
-   ollama project: https://github.com/mudler/ollama
-   Ollama project: https://github.com/ollama/ollama
-   Victron Venus Grafana stack:
    https://github.com/victronenergy/venus-docker-grafana
-   OpenEMS: https://openems.io/
-   W&B OpenUI: https://github.com/wandb/openui
