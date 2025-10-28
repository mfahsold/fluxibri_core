Older backlog entries are preserved here to keep the main backlog lean.

# ## Backlog cleanup 2025-10-04

-   ✔ CLI status command story (`fluxibri status <job_id>`) archived
    after shipping the ticker flow.
-   ✔ Documentation sync items DOC-13 and DOC-14 (Quickstart and
    SmokeTests updates) now live in the docs set.
-   ✔ Latent panel persistence (ROB-07) moved out of the backlog after
    Redis hydration landed.
-   ✔ Voice/TUI performance fixes (PERF-12...PERF-15, PERF-14
    partial-delta copy) tracked historically here.
-   ✔ Context/Prompt polish (CTX-24, PROMPT-10) folded into the main
    planning materials.
-   ✔ Warp-Core GPU milestone bullets (GPU abstraction, Vulkan backend,
    activation, compression, adaptive thresholds, retriever integration,
    documentation, environment config, Adreno-specific setup, detection,
    and monitoring) archived as the initiative completed.
-   ✔ Vulkan/Adreno detection checklist (ICD scanning, GPU info, setup
    automation, environment defaults, unified interface, auto-detection,
    fallback, monitoring) captured for reference.
-   ✔ Misc licensing and onboarding polish (LICENSE clarity, README
    refresh, Quickstart 5-minute demo path, Config TUI defaults)
    relocated to keep the backlog focused on open work.
-   ✔ Long-tail research epics (distributed cluster phases
    CLSTR-01...06, inference acceleration INF-10...13, prompt
    architecture PROMPT-07...12, scheduling/model optimisation
    SCHED-01/02 and MODEL-05...07, queue/throughput/test expansions)
    moved here until priorities shift.

# ## Legacy llama.cpp setup (archived 2026-10-08)

The old guide instructed contributors to run
`scripts/setup_llama_cpp.sh` manually:

``` bash
scripts/setup_llama_cpp.sh --verbose
```

It built `libllama.a` and ensured submodules were initialised. This
workflow is now replaced by `fluxibri devstack --build`, but the snippet
remains for historical reference.

# ## Backlog cleanup 2026-10-08

-   ✔ Add `.env` variables `MULTIMODAL_MODEL_REPO` and
    `LLAMA_SERVER_MODEL`.
-   ✔ Split guides into beginner and advanced tracks so new users only
    see the minimal steps required. Added `technical/guides/README.md`
    for orientation.
-   ✔ Short pointer to [Xgo Cross
    Compile](../../technical/guides/Xgo_Cross_Compile.md) so newcomers
    find cross-platform build steps quickly.
-   ✔ `fluxibri up` now picks free ports for the orchestrator and
    retriever. Set `ORCHESTRATOR_GRPC_PORT` or `RETRIEVER_PORT` to
    override. See the [Retriever
    guide](../../technical/guides/Retriever.md) for details.
-   ✔ Added examples for using a remote registry such as GHCR with
    authentication.
-   ✔ Note IPv6 issues: buildx may fail pushing to `localhost`. Document
    using `127.0.0.1` and add a check in `build_everything.sh`.
-   ✔ Enable Buildx layer caching via `.buildx-cache` to speed up
    repeated builds.
-   ✔ `CACHE_DIR` overrides the cache location so multiple projects can
    share it.
-   ✔ `build_everything.sh` runs `go vet` and `staticcheck` by default.
    Set `RUN_TESTS=1` to execute the Go tests.
-   ✔ Added `test_fluxi_chain.sh` for a dry-run check of `fluxibri up`
    so script regressions surface early.
-   ✔ Added `fluxibri deinstall` to wipe BuildKit caches and reset
    Docker.
-   ✔ Unified environment variable name to LLAMA_SERVER_ENDPOINT.
-   ✔ Reimplemented `scripts/gen_doc_index.py`, `hardware_inventory.py`,
    `osv_scan.py` and `download_models_env.py` in Go.
-   ✔ Removed Python test suite and the generated gRPC stubs. Go tests
    now cover all scenarios.
-   ✔ Convert `tests/` to use Go's testing package and drop pytest.
    Introduce [Testify](https://github.com/stretchr/testify) for
    assertions.
-   ✔ Remove `poetry` and clean up Python config once all code is
    ported.
-   ✔ Explore structured logging with
    [Zap](https://github.com/uber-go/zap) and keep the standard library
    as fallback.
-   ✔ Introduce [Testify](https://github.com/stretchr/testify) for new
    Go tests to reduce boilerplate.
-   ✔ Document the existing Cobra CLI and Go-Redis integration for
    contributors.
-   ✔ Add integration tests for the Go retriever service using a real
    Redis setup
-   ✔ The environment now starts correctly. `fluxibri devstack` passes
    `GOTOOLCHAIN` via `env`, fixing the previous build failure.
-   ✔ Extended System Requirements with verification commands for each
    prerequisite.
-   ✔ Consolidated Quickstart into its own guide for easier onboarding.
-   ✔ Integrate `go test ./...` into `scripts/build_everything.sh` for
    automated verification before multi-arch builds.
-   ✔ Added `ActiveSince` RPC to the NodeRegistry service and documented
    usage.
-   ✔ Add a pre-commit hook that checks Markdown files for English text,
    skipping `docs/business/nerdtime`.
-   ✔ Document Conky setup and add a helper script for Raspberry Pi
    nodes.
-   ✔ Refine Conky config to auto-detect network interfaces and show
    battery stats.
-   ✔ Conky writes metrics to /tmp/fluxi_metrics.json for the
    orchestrator.
-   ✔ NodeRegistry now hot-reloads `nodes.yaml` when modified and logs
    each reload.
-   ✔ Invalid IP or MAC addresses are logged with the file path when
    loading `nodes.yaml`.
-   ✔ Remove Python energy manager tests after migrating functionality
    to Go
-   ✔ Remove remaining references to the old `fluxibri.energy` package
    from Python tests
-   ✔ Consolidate marketing notes into a single playbook, removing
    duplicate unique selling points and logo docs.
-   ✔ Add a **Projects** section in the documentation navigation and
    move Nerdtime under it.
-   ✔ Document independent offline-LLM startups like Ollama, LocalAI and
    GPT4All for comparison.
-   ✔ Document a consistent reference style for web citations.
-   ✔ Added `scripts/make_citation.sh` to fetch snippets and generate
    IDs. (removed in July 2025 in favor of plain `curl` and direct URLs)
-   ✔ Extended smoke test guide with docs_index check and note that
    images are unnecessary before running.
-   ✔ Create Instagram carousel text snippets from the German draft.
-   ✔ Remove the German draft after migrating its key points.
-   ✔ Added `scripts/validate_nodes.go` to check `infra/nodes.yaml` for
    duplicate IP or MAC entries before deploying.

# ## Backlog cleanup 2026-10-15

A quick hover this season moved finished work out of the active queue.

-   ✔ RET-03 --- Mini-corpus and query examples under
    `context_builder/documents/`.
-   ✔ Upgrade to five-tier prompt playbook with audit tier and compact
    parameter notes.
-   ✔ Swap Miniredis for a Redis container in integration tests.
-   ✔ Provide VS Code tasks for `scripts/quickstart.sh` and
    `make check-prereqs`.
-   ✔ Harden `scripts/start_redis_stack.sh` so it reads `.env` before
    `set -u`.
-   ✔ Document manual `llama.cpp` builds under `build/arm64` with
    `cmake --install .`.
-   ✔ Mention
    `export PKG_CONFIG_PATH="$(pwd)/third_party/llama.cpp/build/arm64/install/lib/pkgconfig:$PKG_CONFIG_PATH"`
    in the Quickstart.
-   ✔ Outline extended model downloads using `curl -m 600` or
    `hf_transfer` when `context deadline exceeded` appears.
-   ✔ Document troubleshooting steps when the `redis-stack` container
    reports `unhealthy` and introduced `scripts/wait_for_redis.sh`.
-   ✔ Summarise `net_watch.log` failures into Prometheus metrics via the
    textfile exporter.
-   ✔ Summarise monitoring setups from related projects and draft a
    Prometheus & Grafana starter example.
-   ✔ Switch `devstack` to start a `redis/redis-stack-server` container
    when the binary is absent and document `REDIS_USE_DOCKER=1`.
-   ✔ Provide `fluxibri check` alongside
    `scripts/setup_buildx_builder.sh` for multi-arch Buildx validation
    and cache setup.
-   ✔ Summarise documentation-management research and align with the
    docs-as-code workflow.
-   ✔ Replace the temporary token history vector with a ring buffer for
    lower memory in the worker path.
-   ✔ Future feature note on local-first model loading routed through
    `scripts/mount_model_cache.sh`.
-   ✔ Consolidate script prerequisites and ensure
    `scripts/quickstart.sh` fetches `third_party/llama.cpp`
    automatically.
-   ✔ Prototype √N retrieval tree follow-up, including the KISS review
    and Phase 1 contexttree implementation.
-   ✔ Summarise key changes in Go 1.25 and evaluate the toolchain
    upgrade impact.
-   ✔ Use Redis pipelines in `handleJob` for streaming tokens with lower
    latency.
-   ✔ Summarise insights from llama.cpp, Ollama and vLLM in
    `Model_Pull_Best_Practices.md`.
-   ✔ Summarise the multi-node architecture in
    `technical/concepts/Prompt2Answer_Pipeline.md`.
-   ✔ Register workers in Redis with `status`/`modelClass`, fetch
    context from memvid, and ensure Redis Stack health before starting
    the retriever.
-   ✔ Hook `scripts/run_smoke_tests.sh` into `fluxibri devstack` and
    trigger `setup_rs_index` automatically on first boot.
    - ✔ Document cross-compiling with
        [xgo](https://github.com/karalabe/xgo#readme) so Go binaries
        build for ARM64 on x86 hosts. Added
        [Xgo_Cross_Compile.md](../../technical/guides/Xgo_Cross_Compile.md).
    - ✔ FreeBSD cross builds documented. See [FreeBSD
        Builds](../../technical/guides/Xgo_Cross_Compile.md#5-freebsd-builds)
        for the toolchain and target triple.
    - ✔ Provide an example `ENG_PV_FORECAST_URL` using
        OpenWeatherMap's Solar Radiation API and document the JSON
        fields.
    - ✔ Add `ENG_TARIFF_URL` and price thresholds to control the mode
        based on dynamic electricity rates.
    - ✔ Schedule periodic hardware inventory updates via
        `go run ./cmd/hardware_inventory` on each node.
    - ✔ Prototype a scheduler that selects workers based on the stored
        hardware information.
    - ✔ Documented the scheduler concept and explored weighted scoring
        for GPU and memory.
    - ✔ The simple worker now defaults to `runtime.NumCPU()` threads
        when `WORKER_THREADS` is unset.
    - ✔ The big worker now defaults to `runtime.NumCPU()` threads when
        `WORKER_THREADS` is unset.
    - ✔ Add a pre-flight check to `fluxibri devstack` to verify Go is
        installed and provide guidance if missing. `fluxibri up` now
        aborts early when `go` is unavailable.
    - ✔ Removed the `poetry` pre-flight check from `fluxibri devstack`
        since documentation generation no longer depends on Python
        tooling.
    - ✔ `fluxibri devstack` now checks `SMALL_MODEL_PATH` and
        `BIG_MODEL_PATH` and aborts when the models are missing.
    - ✔ Create helper script `download_models_env.py` to fetch models
        defined in `.env` (now `./fluxibri model env`).
    - ✔ `fluxibri devstack` lädt jetzt `.env` automatisch, wenn
        vorhanden.
    - ✔ cleanup_dev_stack.sh beendet verwaiste Prozesse, bevor der
        Stack neu startet.
    - ✔ Evaluated **Gemma-3n E2B** as the default micro worker model.
        The 2 GB GGUF is stable. Benchmarks and further quantisation
        tests are pending.
    - ✔ Document the llama.cpp API change
        (llama_load_model_from_file + llama_new_context_with_model) and
        update the Go bindings accordingly.
    - ✔ Add a Makefile target that rebuilds libllama.a after pulling
        the updated submodule.
    - ✔ Add `verify_models.py` to check SHA256 sums of downloaded GGUF
        files.
    - ✔ `fluxibri devstack` builds `libllama.a` when missing and
        exports `CGO_LDFLAGS` automatically.
    - ✔ `fluxibri devstack` validates the GGUF header and aborts when
        the model architecture is unknown.
    - ✔ `fluxibri devstack` fetches `llama.cpp` automatically before
        verifying models.
    - ✔ fluxibri devstack --build fetches `llama.cpp` and copies
        `common.h` when missing so local builds work offline.
    - ✔ fetch_llama_cpp.sh verifies snapshot SHA256 when
        `LLAMA_CPP_SHA256` is set.
    - ✔ setup_redisearch.sh validates `redisearch.so` via
        `REDISEARCH_SHA256`.
    - ✔ Fixed the workflow so `fluxibri devstack` runs
        `setup_rs_index` after Redis starts. The previous order failed
        with `connection refused` and left retrieval empty.
    - ✔ Created `check_rs_index.sh` with a basic Redis check to verify
        the `emb_idx` schema after Redis starts. Mentioned in the
        Troubleshooting guide.
    - ✔ Unified `llama_compat.go` as the single CGO wrapper and added
        Make targets `test-binding`, `static`, `orchestrator-tests` and
        `smoke` for local checks.
    - ✔ Mention `SMALL_MODEL_REPO` and `BIG_MODEL_REPO` variables in
        the Quickstart.
    - ✔ Outline gRPC backchannel loops in the docs and finalise a
        minimal Go stub for dynamic context requests. See [Backchannel
        How-To](../../technical/concepts/Backchannel.md) and roadmap
        task **CTX-18**.
    - ✔ Prototype the Ragnarök benchmark to evaluate retrieval and
        generation quality reproducibly. Documented usage in
        [Ragnarok_Benchmark.md](../../technical/guides/Ragnarok_Benchmark.md).
    - ✔ Initial Sponge adapter stub so conversation memory can be
        stored via the Memvid backend. The older `FileAdapter` remains
        for generic usage and will be merged once write support is
        implemented.
    - ✔ Micro worker for Raspberry Pi 4 that runs 4‑bit models and
        integrates via Docker routing.
    - ✔ Document using a network share for model files and show
        `mount_model_cache.sh` mounting the share.
    - ✔ Installer now defaults to `/mnt/fluxibri-models` when
        MODEL_CACHE is unset.
    - ✔ `mount_model_cache.sh` now creates the mountpoint with `sudo`
        when needed.
    - ✔ `mount_model_cache.sh` logs actions with timestamps in
        `logs/mount_cache.log`.
    - ✔ Provide a Chaos-Monkey cron example that kills random workers
        to test resilience. The service now uses
        `scripts/chaos_monkey.sh` (see
        [tests/README.md](../../technical/tests/README.md))
    - ✔ Document how to run `go run ./cmd/osv_scan` so developers can
        check third-party dependencies with
        [OSV-Scanner](https://github.com/google/osv-scanner). The tool
        writes `osv-report.json` for further analysis.
    - ✔ Add a short note in the CLI Quickstart explaining how to
        enable the gRPC backchannel with `ENABLE_BACKCHANNEL=true` and
        how to trigger a context request.
    - ✔ Document troubleshooting in the CLI Quickstart: rerun
        `setup_rs_index` when the retriever logs "Unknown Index name"
        and set `PROM_PORT` to avoid metrics port clashes in the API
        server.
    - ✔ Summarised the Kolibri/Fluxkompensator theme in a "Brand
        Vision" doc and adopted the playful tone across README and
        guides.
    - ✔ Create a stub web interface as its own service. The UI runs
        locally and stays isolated from other components. Provides basic
        start/stop endpoints and a placeholder page.
    - ✔ Outline minimal functions for the local web interface:
        start/stop the stack, load model weights and show basic service
        status.
    - ✔ Reused the neon "Nerdtime 1" color palette for a consistent
        mood and adapted the docs theme to the Fluxibri colours.
    - ✔ Flesh out the retro design in the web UI with a simple header
        and accent colour. Include a placeholder logo slot so the
        interface is ready once graphics are available.
    - ✔ Draft the Fluxibri logo: a tech-inspired neon hummingbird that
        looks friendly and helpful.
    - ✔ Link `fluxibri up` with the web UI service via the `--webui`
        flag or run `go run ./cmd/webui` after startup.
    - ✔ Warn when `ko` or `k3s` are missing in
        `bootstrap_worker_node.sh` so admins know which tools still need
        manual installation.
    - ✔ Detect the Hugging Face token saved by `huggingface-cli login`
        so `./fluxibri model env` works without setting `HF_TOKEN`
        manually.
    - ✔ Convert existing binary test data to a text-based format like
        Base64 so repository diffs remain reviewable.
    - ✔ Document advanced Git LFS options such as
        `GIT_LFS_SKIP_SMUDGE` and pruning commands for large
        repositories. See [Git LFS
        Tips](../../technical/guides/Git_LFS_Tips.md)
    - ✔ Add troubleshooting notes about CPU flags and "illegal
        instruction" errors when building for different architectures.
    - ✔ Documented CPU/GPU interplay. Energy-aware scheduling is now
        integrated into the Energy Manager.
    - ✔ Energy mode can be overridden via gRPC. The scheduler switches
        between CPU and GPU workers accordingly; see [Energy
        Manager](../../technical/concepts/EnergyManager.md#manual-override-via-rpc).
    - ✔ Basic ONNX runtime backend added (build tag `onnx`); capture
        INT4 benchmarks later. See [ONNX Runtime
        INT4](../../technical/concepts/ONNX_Runtime_Notes.md).
    - ✔ `worker_small` supports a `--backend` flag to override
        `FLUXIBRI_BACKEND` at startup.

# ## Backlog cleanup 2026-10-12

-   ✔ Documented the Compose profiles in more detail for common
    development workflows.
-   ✔ Formalised commit message rules in the docs and referenced them
    from CONTRIBUTING. See [Commit
    Guidelines](../../contributing/Commit_Guidelines.md).
-   ✔ Document that the Buildx builder needs
    `--driver-opt env.HOME="$HOME" --driver-opt network=host` to reach a
    local registry and keep caches stable. See [LocalContainerRegistry
    guide](../../technical/guides/LocalContainerRegistry.md) for the
    final steps.
-   ✔ Removed remaining Python dependencies and migrated helper scripts
    and tests to Go. No `.py` files remain.
-   ✔ Added per-request correlation IDs via gRPC interceptors. See
    `docker-compose.logging.yml` for the optional Loki stack.
-   ✔ Provide a small Loki + Promtail compose setup so each service can
    push logs to a central container during development.
-   ✔ Integrate `scripts/check_symlinks.sh` into CI to prevent broken
    docs links.
-   ✔ Switched config handling to
    [Viper](https://github.com/spf13/viper) with validation for required
    keys like `REDIS_ADDR`.
-   ✔ Extended the marketing playbook with updated **800`\u2`{=tex}02fW
    balcony PV** numbers and deeper competitor research.
-   ✔ Summarize balcony PV regulations across key markets (DE/EU/US) for
    bundling guidance.
-   ✔ Capture empathy maps for the Solar-savvy Freelancer, Tech-savvy
    Teacher and Coworking Host personas.
-   ✔ Map core Jobs-to-be-Done from the marketing playbook to existing
    features and note gaps.
-   ✔ Draft a short customer journey for the Tech-savvy Teacher showing
    discovery, installation and classroom use.
-   ✔ Removed remaining duplicate concept, guide, status and test docs.
    A single set of documents remains.
-   ✔ Updated READMEs to reference the `docs/business` folder as the
    location for the Marketing Playbook.
-   ✔ Summarized the cooperative founding plan in
    `Fluxibri_Cooperative.md`.
-   ✔ Researched the combination of **SCE** and **DAO** as a hybrid
    legal structure for cross-border projects.
-   ✔ Added further references about SCE formation, cooperative
    principles and DAO risks to strengthen the investor pitch.
-   ✔ Expanded the investor pitch with a budget table showing initial
    capital needs.
-   ✔ Created a 24-month financial plan to refine the investor pitch.
-   ✔ Revised community space rent to €30k per year in the investor
    financial plan.
-   ✔ Expanded `Fluxibri_Cooperative.md` with reasons why a cooperative
    is advantageous over a GmbH.
-   ✔ Raised the funding requirement to €300k--350k to cover additional
    staff and legal counsel.
-   ✔ Added a dedicated business backlog and vision document with
    short-, medium- and long-term goals.
-   ✔ Quarterly finance template to track plan vs actual numbers. See
    [finance overview](../../business/finance/README.md).
-   ✔ Finance overview now appears in the Business / Marketing section
    of the site navigation.
-   ✔ Summarised purpose-driven startup capital case studies for the
    investor docs.
-   ✔ `fluxibri devstack` regenerates `docs_index.json` via
    `go run ./cmd/gen_doc_index` before invoking `fluxibri up`.
-   ✔ Added `fluxibri devstack` and `run_smoke_tests.sh` for manual and
    automated startup checks.
-   ✔ Plan Nerdtime channel rollout. Medium first, then blog cross-post,
    followed by Instagram, LinkedIn and Dev.to snippets.
-   ✔ Cross-posted the Medium debut article to the project blog with the
    canonical link. See
    [`Debut_Channel_EN.md`](../../business/nerdtime/Debut_Channel_EN.md).
-   ✔ Remind contributors to consult the
    [cross‑posting](../../business/marketing/Marketing_Playbook.md#cross‑posting)
    section whenever they cross-post an article.
-   ✔ Review the automatic English translation for accuracy and tone.
-   ✔ Document the new translation fallback in the [Retriever
    guide](../../technical/guides/Retriever.md) and link it from
    [Troubleshooting](../../technical/guides/Troubleshooting.md).
-   ✔ Add a flag to disable automatic translation per prompt and mention
    it in the [Retriever guide](../../technical/guides/Retriever.md) and
    [Troubleshooting](../../technical/guides/Troubleshooting.md).
-   **Done:** Notes on RISC-V builds added. Manual toolchain install and
    `GORISCV64` flag still required until xgo supports the architecture.
    See [Xgo Cross
    Compile](../../technical/guides/Xgo_Cross_Compile.md#risc-v-support).
-   **Done:** Added `Debut_Channel_EN.md`, `FutureIdeas.md` and the
    archive pages
-   ✔ Environment generation moved into the Go CLI. `fluxibri env-info`
    and helpers in `pkg/config` now create the `local_env` files.
-   ✔ `./fluxibri model env` supports a `--download` flag so run scripts
    fetch weights automatically.
-   ✔ `fluxibri up` now invokes `./fluxibri model env` automatically
    when
-   ✔ Provide a structured overview of the current prompt-to-answer
    pipeline and note where backchannel or API fetchers plug in. See
    [Prompt-to-Answer
    Pipeline](../../technical/concepts/Prompt_to_Answer_Pipeline.md).
-   ✔ Added doc snippet to troubleshoot `undefined reference to ggml_*`
    linker errors by checking `CGO_LDFLAGS` and `-lllama`.
-   ✔ Document hardware and RAM requirements per model in
    `models/README.md`.
-   ✔ HNSW vectors now use `float32` internally to reduce memory
    footprint.
-   ✔ Documented local token throughput and daily energy usage in
    `benchmarks/Local_Hardware_Performance.md`.
-   **Done:** Summarised hardware setups for coding, research and legal
    personas in `../../technical/concepts/Hardware_Recommendations.md`.
-   ✔ Designed plugin architecture so new connectors and worker types
    can be loaded without changing the core. See [Plugin
    Architecture](../../technical/concepts/Plugin_Architecture.md).
-   ✔ Monitoring guide with Prometheus alerts and sample dashboards.
    Load `infra/monitoring/energy.rules.yml`.
-   ✔ Share a single `http.Client` in `pkg/llm_service` so vLLM and
    llama-server backends reuse connections instead of calling
    `http.Post` each time. This reduces latency and enables connection
    pooling.
-   ✔ Patch llama.cpp to free models via `llama_free` instead of
    `delete ctx->model`. See commit f9a28550.
-   ✔ Improve hardware detection: fall back to `rocm-smi` and `lspci`
    when `nvidia-smi` is missing. See `GPUNames()` in
    [pkg/workerutil/workerutil.go](../../../pkg/workerutil/workerutil.go).
    Real hardware tests are still pending.
-   ✔ Shared BuildKit cache
-   ✔ Implement `llamaService` with C API calls so `Generate` streams
    tokens and `Embed` returns vectors.
-   ✔ Provide a simple `Worker` type that queues prompts and reuses a
    loaded `Model`.
-   ✔ Add `llamaServerService` that forwards requests to a remote
    llama.cpp instance. Clients configure `LLAMA_SERVER_ENDPOINT`.
-   ✔ Research sharding options and keep a placeholder `ShardService`
    stub for future multi-node inference.
-   ✔ Implement `LLMPool` to balance multiple backends with a
    round-robin strategy. Include a dummy llama service for local tests.
-   ✔ Verify amd64 and arm64 builds by cross-compiling `libllama.a` and
    the Go binaries; update docs with the steps.
-   ✔ Expand Quickstart and Troubleshooting to mention
    `FLUXIBRI_BACKEND=llama.cpp` and `LLAMA_SERVER_ENDPOINT`.
-   ✔ Write unit tests covering `NewFromEnv` and the new `llamaService`
    functions.
-   ✔ Document the backend in the guides so contributors know how to
    enable it.
-   ✔ Ensure the Redis server loads the RediSearch module before the
    retriever starts. A helper `check_redisearch.sh` now exits with an
    error when the module is missing.
-   ✔ Verify that `fluxibri devstack` creates the search index if it
    does not exist. The new `redisutil.EnsureIndex` function runs during
    startup.
-   ✔ Summarised logging strategies for CPU-only LLM serving. We settled
    on zap with a request_id field.
-   ✔ Added a small Prometheus exporter and `/health` dashboard powered
    by a `HealthCollector` service.
-   ✔ Smoke tests now start the orchestrator and worker with a dummy
    model to verify startup and shutdown.
-   Archived: first plan was to keep model weights only on local
    storage. Multi-node setups can instead mount a shared cache via
    `scripts/mount_model_cache.sh`. \### Backlog cleanup 2026-12-13
-   ✔ Improve `scripts/install_go_local.sh` so it auto-detects the host
    architecture and downloads the right Go archive. \### Backlog
    cleanup 2026-12-14
-   ✔ `scripts/quickstart.sh` auto-initialises the
    `third_party/llama.cpp` submodule. \### Backlog cleanup 2026-12-15
-   ✔ Replace the temporary token history vector with a ringbuffer for
    lower memory usage.
