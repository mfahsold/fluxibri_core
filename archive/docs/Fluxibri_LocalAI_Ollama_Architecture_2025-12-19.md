---
title: "Fluxibri LocalAI Ollama Architecture (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# Fluxibri ollama + Ollama Architecture

# # 1. Motivation and Scope

Fluxibri is pivoting to an OSS-first inference stack anchored by
[ollama v3.6.0](https://github.com/mudler/ollama/releases/tag/v3.6.0)
and [Ollama
v0.12.6](https://github.com/ollama/ollama/releases/tag/v0.12.6). ollama
provides broad model coverage (LLMs, vision, audio) with automatic
backend detection and gallery management, while Ollama contributes
curated model packaging, tooling support, and high-performance attention
kernels (Flash Attention enabled by default for Gemma 3 in v0.12.6).

This document outlines a comprehensive architecture for Fluxibri built
entirely atop these two runtimes, with an energy-aware orchestrator that
routes workloads according to policy, model capability, and resource
usage. The legacy in-process `llama.cpp` backend is deprecated in this
design.

# # 2. High-Level Architecture

``` mermaid
flowchart LR
    subgraph Clients
        CLI["fluxibri CLI/TUI"]
        API["External API Consumers"]
    end

    subgraph ControlPlane["Control Plane"]
        Orchestrator
        EnergyMgr["Energy Policy Engine"]
        Scheduler["Multi-backend Scheduler"]
        Metrics["Telemetry & Observability"]
    end

    subgraph DataPlane["Inference Plane"]
        ollama["ollama Service"]
        Ollama["Ollama Service"]
        Embeddings["Embedding Service (ollama)"]
    end

    subgraph Storage["Shared Storage"]
        Models["Model Cache (/models)"]
        Registry["Model Registry (ollama gallery, Ollama library)"]
    end

    CLI --> Orchestrator
    API --> Orchestrator
    Orchestrator --> Scheduler
    Scheduler --> ollama
    Scheduler --> Ollama
    EnergyMgr --> Scheduler
    ollama --> Models
    Ollama --> Models
    Metrics -->|Prometheus/OTel| ControlPlane
    ollama --> Embeddings
```

# # 3. Component Details

# ## 3.1 Orchestrator & Scheduler

-   **Job Routing:** The orchestrator evaluates request metadata
    (latency SLA, modality, size) and consults the energy policy engine
    to choose between ollama and Ollama. ollama is the default for
    general-purpose workloads; Ollama is used for large curated models,
    tool-enabled tasks, and workloads benefiting from Flash Attention or
    native GPU scheduling.
-   **Energy Policies:** Policies use renewable availability and CO₂
    signals. In GREEN mode, both ollama and Ollama operate at full
    capacity. In BROWN mode, Ollama jobs are deferred or throttled,
    while ollama switches to low-power models or reduced concurrency.
-   **Load-balancing:** Sticky routing is achieved via capability tags
    (language, modality, 8-bit vs 4-bit quant, streaming support).
    Scheduler maintains health/latency metrics from Prometheus to select
    the lowest-cost backend.

# ## 3.2 ollama Service

-   **Model Management:** ollama v3.6.0 exposes a model gallery with
    automatic backend detection and supports YAML-based configuration
    for templates, tool calling, and sampling defaults. It ships a
    launcher for CPU and multiple GPU backends and integrates with
    ggml/vLLM/whisper updates via frequent upstream syncs.
-   **Backends and Features:** Supports `llama.cpp`, MLX, diffusers,
    audio (faster-whisper), VLLM, rerankers, and the new MCP
    tool-calling APIs. Backend selection is automatic when downloading
    models from the gallery.
-   **Deployment:** Runs as a container service with `/models` volume
    mount. Configuration includes `ollama_API_KEY`,
    `ollama_STARTUP_MODEL`, and `ollama_EXTRA_ARGS` for runtime
    tuning. Health endpoints: `/readyz`, `/livez`.
-   **Observability:** Exposes Prometheus metrics at `/metrics` (enable
    with `--enable-metrics`). The architecture assumes scraping via
    Prometheus and dashboards overlaying energy modes, throughput, and
    queue length.

# ## 3.3 Ollama Service

-   **Model Packaging:** Supports portable model bundles with
    quantization and tokenizer metadata. v0.12.6 adds improved search
    for tool-capable models (DeepSeek-V3.1, Qwen3) and fixes
    `qwen3-embedding` accuracy.
-   **Performance Enhancements:** Flash attention is enabled by default
    for Gemma 3 (better latency & memory) and the release introduces
    experimental Vulkan support (AMD/Intel GPUs).
-   **Runtime Configuration:** Deployed as `ollama` container with GPU
    access (`--gpus all` or Vulkan environment). Models are pulled via
    `ollama pull` or mounted from host. REST endpoints include
    `/api/generate`, `/api/chat`, `/api/embeddings`, and `/api/tags`.
-   **Eviction:** v0.12.6 ensures models are evicted correctly when
    `num_gpu` limits are set; architecture should include auto-eviction
    to avoid GPU OOM scenarios.

# ## 3.4 Supporting Services

-   **Embedding Service:** For semantic search, reuse ollama's
    embedding API or configure a dedicated ollama instance serving
    `text-embedding` models.
-   **Telemetry:** Prometheus + Grafana for metrics, Loki for logs.
    Alerting on backend health, queue length, energy mode transitions.
-   **Secrets & Config:** All secrets (API keys, HF tokens) stored via
    Viper-managed env vars. Consider Vault/Sealed Secrets for
    production.

# # 4. Deployment Topology

  -----------------------------------------------------------------------------------------
  Component         Container                  Ports             Notes
  ----------------- -------------------------- ----------------- --------------------------
  ollama           `ollama/ollama:latest`   8080              Mount `/models`, configure
                                                                 `ollama_API_KEY`,
                                                                 `ollama_STARTUP_MODEL`.

  Ollama            `ollama/ollama:latest` or  11434             GPU access, persistent
                    `ollama/ollama:gpu`                          model cache under
                                                                 `/ollama`.

  Orchestrator      `fluxibri-orchestrator`    9000 gRPC         Talks to ollama/Ollama
                                                                 via HTTP clients.

  Energy Policy     `fluxibri-energy`          9106              Aggregates Victron/OpenEMS
                                                                 metrics and publishes
                                                                 policy events.

  Embedding         `ollama/ollama:latest`   8081              Optional dedicated
                    (profile)                                    instance for embeddings.

  Telemetry         Prometheus, Grafana, Loki  Var               Standard observability
                                                                 stack.
  -----------------------------------------------------------------------------------------

**Profiles:** Compose defaults boot ollama and Ollama. Optional
profiles allow disabling Ollama (`--profile no-ollama`) or running
multi-node setups.

# # 5. Configuration Summary

  -----------------------------------------------------------------------------
  Variable                      Default                 Purpose
  ----------------------------- ----------------------- -----------------------
  `FLUXIBRI_BACKEND`            `ollama`               Default backend for
                                                        orchestrator.

  `ollama_ENDPOINT`            `http://ollama:8080`   REST endpoint for
                                                        ollama.

  `ollama_STARTUP_MODEL`       `phi-2`                 Model loaded when
                                                        ollama starts.

  `ollama_API_KEY`             *(empty)*               Bearer token for
                                                        ollama.

  `OLLAMA_ENDPOINT`             `http://ollama:11434`   REST endpoint for
                                                        Ollama.

  `OLLAMA_MODELS`               `_`                     Optional list of models
                                                        to pre-pull.

  `ENERGY_MODE`                 `auto`                  Scheduler policy (eco,
                                                        balanced, performance).

  `ENERGY_GREEN_THRESHOLD`      `0.75`                  PV surplus threshold
                                                        for GREEN mode.

  `ENERGY_BROWN_THRESHOLD`      `0.25`                  Grid import / high CO₂
                                                        threshold.

  `ORCHESTRATOR_ROUTE_POLICY`   `auto`                  ollama-first; fall
                                                        back to Ollama if
                                                        constraints fail.
  -----------------------------------------------------------------------------

# # 6. Best Practices & Operational Guidance

-   **Model Lifecycle:** Use ollama's gallery config to pin models;
    define YAML manifests with sampling defaults and function-calling
    templates. For Ollama, maintain a `models.yaml` manifest and a CI
    job that validates checksums.
-   **Cache Management:** Mount `/models` and `/ollama` from fast SSD
    storage. Run nightly pruning jobs based on usage metrics to reclaim
    disk space.
-   **Resource Isolation:** Use Docker runtime constraints
    (`deploy.resources`) to limit CPU/memory. For GPUs, use
    `deviceRequests` in Compose or `docker compose --profile gpu`.
-   **Security:** Front ollama/Ollama with mTLS (Envoy or Traefik).
    Keep API tokens in secrets manager. Restrict network ingress to
    orchestrator.
-   **Testing:** Provide integration tests that spin up ollama & Ollama
    containers (nightly) and run smoke prompts, embedding requests,
    tool-calling flows.
-   **Upgrades:** Monitor ollama/Ollama release notes for dependency
    bumps (e.g., ggml, whisper, Flash Attention). Stage upgrades in a
    testing environment before promoting to production.

# # 7. Energy-Aware Scheduling

1.  Energy signals ingested from Victron/OpenEMS.
2.  Policy engine evaluates mode:
    - **GREEN:** ollama handles high concurrency; Ollama processes
        large models; long-running tasks allowed.
    - **BALANCED:** ollama handles most traffic; Ollama limited to
        priority jobs.
    - **BROWN:** ollama switches to low-power models (e.g., 4-bit
        quant); Ollama queue paused or rescheduled.
3.  Scheduler emits events to telemetry and writes job decisions for
    audit.

# # 8. Observability & Telemetry

-   **Metrics:** Collect tokens/sec, latency, queue depth, energy mode,
    backend health. ollama `/metrics` and Ollama stats (via
    `/api/tags`, `/api/generate` instrumentation) feed Prometheus.
-   **Logs:** Structured JSON logs shipped to Loki or ELK. Include job
    ID, backend, duration, energy mode.
-   **Dashboards:** Grafana board with:
    - Backend latencies (ollama vs Ollama).
    - Energy mode timeline.
    - Model usage heatmap.
    - Queue depth / throughput.
-   **Alerts:** Trigger when:
    - ollama/Ollama health checks fail.
    - Energy mode stays in BROWN \> X minutes.
    - Token latency exceeds SLA.

# # 9. Migration Checklist

1.  Update configuration defaults (`FLUXIBRI_BACKEND=ollama`) and
    remove llama.cpp build steps from CI.
2.  Add ollama/Ollama services to Compose defaults; ensure volumes and
    ports are configured.
3.  Remove llama.cpp adapter from `pkg/llm_service` and replace with
    ollama/Ollama HTTP clients.
4.  Adjust scheduler logic to handle new routing heuristics and energy
    policies.
5.  Refresh tests and documentation to reflect new architecture.
6.  Run full integration test suite; validate energy-aware scheduling.
7.  Monitor production rollout, capture metrics, and adjust policies.

# # 10. References

-   ollama v3.6.0 Release Notes (October 2025) -- auto-scan, MCP
    orchestration, launcher improvements, backend management.
-   Ollama v0.12.6 Release Notes (October 2025) -- tool search, Flash
    Attention defaults, Vulkan experimental support, eviction fixes.
