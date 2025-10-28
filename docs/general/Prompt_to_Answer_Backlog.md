*A hummingbird threads prompts into answers, one step after another.*

This backlog tracks the current epics and tasks for Fluxibri's
prompt-to-answer stack. Priorities (P0--P3) show urgency while story
points (SP) follow a Fibonacci scale.

# # Overview

The detailed setup steps live in the [Prompt-to-Answer Implementation
Plan](../technical/concepts/Prompt2Answer_Implementation_Plan.md). Use
this backlog as a quick reference for sprint planning.

# ## Clean pipeline plan

*A gentle hum guides each prompt along a streamlined path.*

1.  Launch the devstack via `fluxibri devstack --build` to start Redis,
    the retriever, the orchestrator and one worker.
2.  Configure `CTX_STORE=memvid` and `ORCHESTRATOR_HOST=localhost` in
    the `.env` so all services share the same context store.
3.  Add an integration test `TestPromptRoundTrip` that sends a prompt
    through the CLI and expects a reply within 10 seconds.
4.  Document the command sequence in the Quickstart guide and link the
    Implementation Plan for deeper context.

*Takeaway: a single command sets up the full pipeline and the new test
ensures every piece fits together.*

# # Epics and tasks

# ## E-1 Foundation

-   **Goal:** provide Redis as a central node registry for orchestrator
    and workers.
    - **T-1.1** Redis image and compose file (P0, 1 SP). Run
        `docker compose up redis` from the repository root or set
        `REDIS_CONF` to an absolute path so the file mounts correctly.
        ✅
    - **T-1.2** Base Go library for Redis access (P0, 2 SP). Wrapper
        offers `RegisterNode()`, `GetIdleWorkers()` and TTL heartbeat.
        Unit tests cover at least 90%. ✅

# ## E-2 Orchestrator v1

-   **Goal:** gRPC endpoint for prompts that calls the retriever and LLM
    worker.
    - **T-2.1** Proto definitions (P0, 1 SP). `proto/` contains
        `LLMRequest` and `LLMResponse`. ✅

    - **T-2.2** Worker selection logic (P0, 2 SP). `SelectWorker()`
        filters Redis nodes, tested with a fake Redis instance. ✅

    - **T-2.3** gRPC server with TLS (P0, 2 SP). Uses self-signed cert
        script from `scripts/`. ✅

    - **T-2.4** Redis Streams dispatch for asynchronous tasks (P1, 3
        SP). Optional fallback to gRPC. ✅

    - **T-2.5** CPU/GPU load based worker selection (P1, 2 SP). \###
        E-3 Worker Agent v1
-   **Goal:** node registers itself and answers requests.
    - **T-3.1** Model loader for Q4-GGUF with optional LoRA merge (P0,
        3 SP). Integration test loads a phantom prompt. ✅

    - **T-3.2** Heartbeat goroutine with 10 s TTL (P0, 1 SP). Key
        `node:{id}:hb` persists during runtime. ✅

    - **T-3.3** gRPC `Generate()` implementation (P0, 3 SP). Returns
        at least one token and respects a 90 s timeout. ✅

    - **T-3.4** LoRA mixer queries memvid for training snippets (P2, 2
        SP). Demo with three small adapters.

    - **T-3.5** Export GPU utilization metrics via Prometheus (P1, 2
        SP).

    - **T-3.6** Preload LoRA adapters into memory to reduce latency
        (P2, 2 SP).

    - **T-3.7** Check for existing weights in `MODEL_CACHE` before
        mounting or downloading. Document fallback to
        `MODEL_CACHE_SERVER` when local files are missing (P1, 1 SP).

    - **T-3.8** Verify `libllama.a` with `check_llama_env.sh` on
        startup and rebuild if k-quants are missing (P1, 1 SP).

    - **T-3.8** Verify `libllama.a` with `check_llama_env.sh` on
        startup and rebuild if k-quants are missing (P1, 1 SP). \### E-4
        Retriever and memvid
-   **Goal:** provide top-K context from memvid in under 100 ms.
    - **T-4.1** Embedding service using phi-mini (P1, 2 SP). Unit
        tests ensure proper encoding.
    - **T-4.2** memvid client wrapper (P1, 2 SP). Mock-based test.
    - **T-4.3** Document importer CLI seeds the MP4 store (P1, 3 SP).
    - **T-4.4** Rebuild scheduler triggers when the Energy Manager
        reports surplus power (P2, 3 SP).
    - **T-4.5** Build tag `memvid_hnsw` links optional HNSW index and
        memvid-rs FFI (P2, 3 SP).
    - **T-4.6** Fallback to RediSearch with clear CTX-23 warning when
        memvid is unavailable (P2, 1 SP).

# ## E-5 Observability

-   **Goal:** unify logging, metrics and tracing.
    - **T-5.1** Zap global logger with request-ID middleware (P0, 2
        SP).

    - **T-5.2** Prometheus integration (P1, 2 SP) tracking in-flight
        requests and latency histograms.

    - **T-5.3** Grafana dashboard seed (P2, 3 SP).

    - **T-5.4** Compose stack with Prometheus and Grafana (P2, 1 SP).

    - **T-5.5** Extend monitoring guide with stack instructions (P2, 1
        SP).

    - **T-5.6** Track memvid query latency and rebuild durations (P2,
        1 SP).

    - **T-5.7** Conky exporter for Prometheus (P2, 2 SP) collects
        local node stats. ✅

    - **T-5.8** FluxiDesk monitor tab displays Grafana dashboards (P3,
        2 SP). ✅

    - **T-5.9** systemd unit for `conky_exporter` (P2, 1 SP) runs the
        service on login. ✅

    - **T-5.10** Central health dashboard aggregates worker status
        (P2, 2 SP). \### E-6 Resilience & Retry (P1, 5 SP)
-   Retry loop with a circuit breaker. Integration test kills a worker;
    another returns the answer.
    - **T-6.1** Circuit breaker library (P1, 2 SP) marks a worker down
        after two failures for 60 s.

    - **T-6.2** Orchestrator retry loop using the breaker (P1, 3 SP).

    - **T-6.3** Persistent queue via Redis Streams ensures
        at-least-once delivery (P1, 3 SP).

    - **T-6.4** Remove workers from the pool if the heartbeat key
        expires (P0, 1 SP). \### E-7 CLI / Installer (P2, 8 SP)
-   One-line installer sets up Go, the worker binary and a systemd
    service.

# ## E-8 Security Hardening (P2, 5 SP)

-   Enable mTLS for gRPC, optional Redis TLS & ACL. Secrets stored in
    `.env` or Vault.

# ## E-9 Docs & Quickstart (P3, 5 SP)

-   Quickstart guide and demo to spin up a mini cluster in under 15
    minutes.

# ## E-10 K3s Deployment (P1, 5 SP)

-   **Goal:** orchestrator and workers run inside a lightweight
    Kubernetes cluster.
    - **T-10.1** Build multi-arch images using Docker Buildx (P1, 2
        SP).
    - **T-10.2** Helm charts for orchestrator, worker and Redis (P1, 2
        SP).
    - **T-10.3** Ingress with TLS termination (P2, 1 SP).
    - **T-10.4** Ensure the Buildx builder uses
        `--driver-opt network=host` so base images resolve inside the
        cluster (P1, 1 SP).
    - **T-10.4** Ensure the Buildx builder uses
        `--driver-opt network=host` so base images resolve inside the
        cluster (P1, 1 SP).

# ## E-11 Node Health Agents (P2, 5 SP)

-   **Goal:** maintain network stability and track hardware data.
    - **T-11.1** `net-watch` timer monitors the wireless link (P0, 1
        SP).
    - **T-11.2** `nfs-heal` service remounts shares when needed (P1, 1
        SP).
    - **T-11.3** `hardware-inventory` cron exports YAML reports (P1, 1
        SP).
    - **T-11.4** Ship logs with Promtail to the Loki stack (P2, 2 SP).

# ## E-12 Dual Back-End Pipeline (P1, 8 SP)

-   **Goal:** route prompts to CPU or GPU workers seamlessly.
    - **T-12.1** CPU back-end build and health check (P-01, 3 SP).
    - **T-12.2** Unified gRPC proto for both engines (P-02, 1 SP).
    - **T-12.3** GPU back-end container with Mixtral model (P-03, 2
        SP).
    - **T-12.4** Router heuristic chooses CPU \<1k tokens (P-04, 1
        SP).
    - **T-12.5** Redis task queues with at-least-once semantics (P-05,
        1 SP).
    - **T-12.6** Observability bundle exports backend metrics (P-06,
        0.5 SP).
-   **T-12.7** Distributed-llama proof of concept on two nodes (P-07, 3
    SP).
-   **T-12.8** MoE load test with Mixtral on A6000 GPUs (P-08, 2 SP).

# ## E-13 Build & CI Enhancements (P1, 8 SP)

-   **Goal:** speed up local builds and stabilise the pipeline.
    - **T-13.1** Pre-commit builds `check_llama_env` via
        `go build -o check_llama_env ./cmd/check_llama_env` and fails on
        errors (P1, 1 SP).
    - **T-13.2** Scripts exit early when tools like `nm` or `sysctl`
        are missing (P1, 1 SP).
    - **T-13.3** `TestChatEndpoint` polls the health endpoint with
        exponential ✅ backoff (P1, 1 SP).
    - **T-13.4** Replace Redis and DB dependencies in unit tests with
        in-memory mocks (P1, 2 SP).
    - **T-13.5** Integrate `ccache` and parallel stages to accelerate
        Go builds (P2, 1 SP).
    - **T-13.6** BuildKit caches reuse compiled `libllama.a` via
        `--cache-from` (P2, 1 SP).
    - **T-13.7** Auto-load `.env` with `godotenv` in `devstack` and
        `fluxibri` commands (P2, 1 SP).
    - **T-13.8** Short "Local CI Setup" guide lists required tools and
        a handy shell alias (P3, 1 SP).
    - **T-13.9** gRPC clients share a deadline and retry config to
        avoid `DeadlineExceeded` (P1, 1 SP).
    - **T-13.10** Scheduler uses `sync/atomic` for round-robin and
        fewest-jobs ✅ logic (P1, 2 SP).
    - **T-13.11** `check-coverage` regenerates `coverage.xml` from
        `coverage.out` before comparing timestamps (P2, 0.5 SP).
    - **T-13.12** Quickstart snippets validate automatically so the
        docs stay in sync (P2, 0.5 SP).
    - **T-13.13** Monitor Redis connection pool usage and SLOWLOG via
        Prometheus (P2, 1 SP). \### E-14 Hierarchical Context Tree (P1,
        10 SP)
-   **Goal:** reduce memory with a √N retrieval tree and measure energy
    use.
    - **T-14.1** Base `contexttree` package with `BuildTree` and
        `Retrieve` (P1, 3 SP).
    - **T-14.2** GPU decode wrapper via nvJPEG/cuFFT with CPU fallback
        (P1, 2 SP).
    - **T-14.3** `pebble-scheduler` routes decode tasks using
        NodeRegistry data (P1, 2 SP).
    - **T-14.4** Redis keys for summaries and leaves with Prometheus
        metrics (P1, 1 SP).
    - **T-14.5** Benchmark scripts track recall@10, P90 latency and
        power (P1, 2 SP).
    - **T-14.6** QoS governor adapts `MinSimilarity` to stay within
        the RAM budget (P2, 1 SP).
    - **T-14.7** NVML energy metrics exported via Prometheus (P2, 2
        SP).
    - **T-14.8** Dataset loaders for HotpotQA and NaturalQuestions
        (P1, 2 SP).
    - **T-14.9** Grafana dashboard visualises tokens per joule (P2, 1
        SP).

# ## Roadmap milestones

1.  **MVP Sprint 1** -- E-1, E-2, E-3
2.  **Sprint 2** -- E-4, E-5
3.  **Sprint 3** -- E-6, E-7
4.  **Hardening Release** -- E-8, E-9
5.  **Cluster Rollout** -- E-10, E-11
6.  **Dual Back-End Pipeline** -- E-12

# ## Further reading

-   gRPC streaming performance guide:
    <https://grpc.io/docs/guides/performance/>
-   llama.cpp CPU tuning notes:
    <https://github.com/ggerganov/llama.cpp#cpu-performance-tuning>
