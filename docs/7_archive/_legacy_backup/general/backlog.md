# ## 1. CLI/TUI User Experience (P0) 🎯 **ACTIVE**

-   [ ] **UX-01** (P0) --- ✅ **DESIGNED** --- Implement Session-First
    CLI Design for `./fluxibri ask` command. Exit: Auto-session mode as
    default, conversational output, clean UX per PRD "Minimal Loveable
    Product" requirements.
    - **Status**: ✅ DESIGNED (2025-10-19) - Session-first UX
        specification complete
    - **Philosophy**: "Sessions should just work" - auto-generate
        session IDs, reuse context automatically
    - **Default Behavior**: `./fluxibri ask "question"` → auto-session
        created, follow-ups automatically use context
    - **Opt-out**: `--no-session` flag for stateless queries
    - **Named Sessions**: `--session physics-chat` for multiple
        parallel conversations
    - **Interactive Mode**: `./fluxibri ask --interactive` for
        continuous chat
    - **UX Targets**: PRD \>8/10 usability score, \<5 min first-query
        time
    - **Implementation Plan**:
                1.  Add auto-session ID generation (format: `auto-{short-uuid}`)
                2.  Store last session ID in `~/.config/fluxibri/last_session`
                3.  Clean minimal output (no `[ask]`/`[HUD]` prefixes)
                4.  Session info at end: `💬 Session: auto-1a2b3c4d (2 turns)`
                5.  Add flags: `--no-session`, `--new-session`, `--interactive`
                6.  Verbose mode behind `--verbose` flag
    - **Reference**: PRD Section 1 "Core RAG Functionality", User
        Personas, Success Metrics
    - **Next**: Begin implementation in `cmd/fluxibri/commands/ask.go`

# ## 1.5 TUI Stack Management

-   [ ] **TUI-01** (P0) --- Implement `pkg/stack.Controller` interface
    (start/stop/restart/status, StackMode enum,
    StartOptions/ServiceStatus structs). Exit: controller compiles, unit
    tests + docs ready.
-   [ ] **TUI-02** (P0) --- Docker Compose backend
    (`pkg/stack/compose.go`) with status parsing, log streaming,
    profile/env injection. Exit: start/stop/status verified against
    local compose stack.
-   [ ] **TUI-05** (P0) --- Stack control wizard
    (`tui_stack_control.go`) with progress UI, mode/profile selection,
    error handling. Exit: start/stop/restart flows usable end-to-end.
-   [ ] **TUI-11** (P1) --- System telemetry in monitor
    (`tui_monitor.go`) with CPU/RAM/disk/GPU gauges and manual refresh.
    Exit: metrics display with graceful fallbacks and `R` shortcut.
-   [ ] **TUI-09** (P1) --- Integration tests
    (`tui_stack_integration_test.go`) covering start/stop/status/log
    flows with compose and mocks. Exit: \>80 % controller coverage, CI
    green.
-   [ ] **TUI-12** (P2) --- Expose orchestrator gRPC API publicly for
    external CLI access. Currently orchestrator runs inside Docker
    network without host port binding; CLI uses Compose port detection
    as workaround. Future: add configurable host port binding (e.g.,
    `ORCHESTRATOR_HOST_PORT=9000`) in docker-compose.yml with proper TLS
    certificate SANs. Exit: CLI can connect to orchestrator from host
    without Compose introspection, docs updated with security
    guidelines.
-   [x] **TUI-14** (P0) --- ✅ **DOCUMENTED** --- Establish CLI-First
    Development Workflow (KISS Principle)
    - **Status**: ✅ DOCUMENTED (2025-10-19) - Deployment mode
        workflow added to AGENTS.md

    - **Problem**: TUI abstraction masks critical debugging
        information during development

        - Example: TUI showed "✖ Start Stack (37s) --- exit status 1"
            but hid real error
        - Real issue: "manifest for
            localhost:5000/fluxibri-embed_server:latest not found"

    - **Philosophy**: "Build the CLI first completely and resiliently,
        then add the TUI at the last step"

    - **Solution Implemented**: Added "Deployment Mode" section to
        AGENTS.md (70 lines)

        - Direct CLI commands for transparency during development
        - When to use TUI: After CLI is 100% stable,
            production/staging, demos
        - When to AVOID TUI: Active development, debugging,
            integration testing, CI/CD

    - **Benefits**:

        - ✅ Transparent error messages (exact exit codes, stack
            traces)
        - ✅ Direct debugging access (`docker logs`,
            `docker compose ps`)
        - ✅ Scriptable/automatable (works in CI/CD without TTY)
        - ✅ Faster iteration (no abstraction layer hiding info)

    - **Deployment Mode Commands**:

        ``` bash
        ./scripts/quickstart.sh --force-build --prebuild-all
        docker compose -f deploy/compose/docker-compose.yml up -d
        docker compose logs -f orchestrator
        ./fluxibri ask "test query"
        ```

    - **Reference**: See `AGENTS.md` "Deployment Mode" section,
        `CHANGELOG.md` CLI-FIRST-TUI-LAST entry

    - **Impact**: ✅ Developers can now iterate faster with full
        visibility into failures
-   [x] **TUI-13** (P0) --- ✅ **VERIFIED** --- Fix embed_server Docker
    container startup failure
    - **Status**: ✅ FULLY VERIFIED (2025-10-17) - Stack running,
        embeddings working
    - **Commit**: f54f0cfea - "feat(embed_server): implement proper
        Docker image build"
    - **Solution Implemented**: Baked binary into Docker image
        (canonical pattern)
        - Created `infra/docker/embed_server/Dockerfile` (multi-stage:
            golang:1.25 → debian:12-slim)
        - Removed volume mount from docker-compose.yml (was causing
            file/directory type mismatch)
        - Added to docker-bake.hcl build targets
        - Updated pkg/builder/build.go for validation
    - **Image Details**:
        - Name: `localhost:5000/fluxibri-embed_server:${TAG}`
        - Size: 128MB
        - Build tags: `embed_grpc,onnx`
        - Runtime: debian:12-slim with ONNX Runtime support
    - **Verification Results** (2025-10-17 19:53):
                1.  ✅ Image built successfully:
            `docker buildx bake embed_server`
                2.  ✅ Container started: `compose-embed_server-1` running
            without errors
                3.  ✅ ONNX backend loaded: Logs show "✅ embed_server: using
            ONNX runtime backend"
                4.  ✅ gRPC server active: "embedding gRPC listening on
            0.0.0.0:8125"
                5.  ✅ End-to-end query: `./fluxibri ask "hello world"`
            completed successfully
                6.  ✅ Tier escalation: micro → small (confidence scoring
            working)
                7.  ✅ No startup errors: All containers healthy
    - **Performance**: Query completed in 147s total (includes tier
        escalation micro→small)
    - **Original Problem** (RESOLVED):
        - Binary not built by quickstart.sh → Now baked into image
            during build
        - Volume mount type mismatch (file vs directory) → Removed
            volume mount entirely
        - Design flaw (volume-mounting fragile) → Follows canonical
            immutable image pattern
    - **Impact**: ✅ All embedding-based features now functional
        (semantic search, evidence gating, warp-core RAG)
-   **Build the CLI:** `scripts/quickstart.sh` orchestrates
    prepare/build/test phases and rebuilds the CLI when artefacts
    change. See [Onboarding Overview](../onboarding/README.md) only for
    custom builds. *A watchful hummingbird keeps track of each upcoming
    flight.*

This backlog tracks the active work we still plan to ship. Everything
that is either complete or parked for later lives in
[docs/general/archive/backlog_archive.md](archive/backlog_archive.md).

# # 2025 Q4 Focus Areas

# ## 0. Configuration System Enhancement (P0) ✅ **COMPLETED**

-   [x] **CONFIG-01** (P0) --- ✅ **COMPLETED** --- Implement structured
    configuration types (`pkg/config/types.go`) with validation tags and
    comprehensive documentation. Exit: Type-safe configuration structs
    replace string-based access patterns.
-   [x] **CONFIG-02** (P0) --- ✅ **COMPLETED** --- Build validation
    framework (`pkg/config/validation.go`) with field-level validators
    and cross-field consistency checks. Exit: Configuration validation
    catches 90%+ of misconfigurations with actionable error messages.
-   [x] **CONFIG-03** (P0) --- ✅ **COMPLETED** --- Create structured
    loader (`LoadStructured()`) with graceful fallback to existing
    access patterns. Exit: New configuration system works alongside
    existing code without breaking changes.
-   [ ] **CONFIG-04** (P1) --- Implement configuration hot reloading
    with file watching and safe reload callbacks. Exit: Development
    environment supports automatic configuration reloading with
    validation.
-   [ ] **CONFIG-05** (P1) --- Add environment variable mapping with
    automatic binding and nested configuration support. Exit:
    Environment variables map cleanly to structured configuration with
    dot notation.
-   [ ] **CONFIG-06** (P1) --- Create configuration documentation
    generation from struct definitions and validation rules. Exit:
    Auto-generated configuration docs stay current with code changes.
-   [ ] **CONFIG-07** (P2) --- Build CLI tools for configuration
    management (validator, generator, migrator). Exit: Command-line
    utilities available for configuration validation and example
    generation.
-   [ ] **CONFIG-08** (P2) --- Implement backward compatibility layer
    with deprecation warnings and migration guide. Exit: Existing code
    continues to work during gradual migration to new system.

**✅ Status**: Core structured configuration system **COMPLETED** and
**TESTING**. All tests passing, validation working correctly, backward
compatibility maintained.

**📋 Next Steps**: - \[ \] **CONFIG-09** (P1) --- Add configuration hot
reloading for development workflow - \[ \] **CONFIG-10** (P1) ---
Implement configuration encryption for sensitive production values - \[
\] **CONFIG-11** (P1) --- Add configuration versioning and migration
support - \[ \] **CONFIG-12** (P2) --- Create configuration CLI tools
(`cmd/config_validator`, `cmd/config_generator`) - \[ \] **CONFIG-13**
(P2) --- Enhanced error reporting with configuration debugging mode

**Documentation**: [Viper Configuration Enhancement
Plan](docs/technical/guides/Viper_Configuration_Enhancement_Plan.md)

# ## 1.5 ONNX Backend Integration (P0-P1) ✅ **CORE COMPLETE**

-   [x] **ONNX-01** (P0) --- ✅ **COMPLETED** --- Fix ONNX backend
    compilation errors (`pkg/llm_service/onnx.go`): Add context.Context
    parameter to Generate(), fix Close() method with proper cleanup
    chain, add context import. Exit: `go build -tags "embed_grpc,onnx"`
    compiles cleanly.
-   [x] **ONNX-02** (P0) --- ✅ **COMPLETED** --- Resolve ONNX Runtime
    API version mismatch: Upgrade ONNX Runtime from 1.21.0 to 1.22.0 to
    match onnxruntime_go v1.21.0 requirements. Exit:
    `ort.InitializeEnvironment()` succeeds without "API version not
    available" error.
-   [x] **ONNX-03** (P0) --- ✅ **COMPLETED** --- Create automated
    installation script (`scripts/install_onnxruntime.sh`): Download
    from GitHub releases, auto-detect architecture, install to
    /usr/local/lib, run ldconfig. Exit: Script installs ONNX Runtime
    1.22.0 successfully with verification test.
-   [x] **ONNX-04** (P0) --- ✅ **COMPLETED** --- Update docker-compose
    configuration: Mount /usr/local/lib, set LD_LIBRARY_PATH for
    embed_server container. Exit: Container logs show "✅ embed_server:
    using ONNX runtime backend".
-   [x] **ONNX-05** (P0) --- ✅ **COMPLETED** --- Verify end-to-end
    embedding pipeline: gRPC embedder active, 384-dim vectors computed,
    evidence gating enabled. Exit: Orchestrator logs show
    "embeddings_available: true, will_apply_evidence_gating: true".
-   [x] **ONNX-06** (P0) --- ✅ **COMPLETED** --- Create comprehensive
    troubleshooting guide
    (`docs/technical/guides/ONNX_Runtime_Upgrade_Guide.md`): Version
    compatibility matrix, installation steps, verification procedures,
    common issues. Exit: Guide published with complete walkthrough.
-   [x] **ONNX-07** (P0) --- ✅ **COMPLETED** --- Document ONNX fix in
    Phase 2.2 report: Root cause analysis, compilation fixes, runtime
    upgrade details, verification results. Exit: Report section added
    with comprehensive details.
-   [x] **ONNX-08** (P0) --- ✅ **COMPLETED** --- Update CHANGELOG.md
    with ONNX resolution entry: Include problem statement, solution
    summary, verification checklist. Exit: Changelog entry complete with
    emoji tags.
-   [x] **ONNX-09** (P1) --- ✅ **COMPLETED** --- Integrate ONNX Runtime
    installation into quickstart.sh: Check for libonnxruntime.so.1.22.0,
    run install_onnxruntime.sh if missing, add build stamp tracking,
    ensure LD_LIBRARY_PATH in local_env/llama_env.sh. Exit: Quickstart
    auto-installs ONNX Runtime on first run.
-   [x] **ONNX-10** (P1) --- ✅ **COMPLETED** --- Create ONNX backend
    architecture documentation
    (`docs/technical/architecture/ONNX_Backend_Architecture.md`):
    Backend selection flow, build tags, runtime requirements,
    performance characteristics, GPU acceleration (CUDA/ROCm/DirectML).
    Exit: Architecture doc published with diagrams (900+ lines).
-   [x] **ONNX-11** (P1) --- ✅ **COMPLETED** --- Add ONNX Runtime test
    suite: 15 unit tests (`pkg/llm_service/onnx_test.go`) + 5 end-to-end
    tests with real token generation (`onnx_e2e_test.go`). Makefile
    target: `make test-onnx`. All tests pass with
    LD_LIBRARY_PATH=/usr/local/lib. Performance: 4717 tokens/s with
    trivial.onnx. Exit: \>85% coverage, comprehensive logging
    (token-by-token output), performance metrics tracked.
-   [ ] **ONNX-12** (P2) --- Create Docker base image with ONNX Runtime
    pre-installed: Dockerfile with 1.22.0 installation, LD_LIBRARY_PATH
    configuration, verification layer. Exit: Base image available in
    local registry, reduces container startup time.
-   [ ] **ONNX-13** (P2) --- Performance benchmark: Compare ONNX vs
    llama-server backend for embeddings. Metrics: latency (p50/p95/p99),
    throughput (embeddings/sec), memory usage, GPU utilization. Exit:
    Benchmark results documented with recommendation matrix.
-   [ ] **ONNX-14** (P2) --- GPU acceleration testing: Verify CUDA,
    ROCm, DirectML execution providers work with ONNX Runtime. Exit: GPU
    acceleration documented with performance comparison vs CPU.

**✅ Status**: ONNX backend integration **FULLY COMPLETED** (ONNX-01
through ONNX-11). Embedding pipeline fully functional with gRPC,
evidence gating active, 384-dim vectors computed successfully,
comprehensive test suite with real token generation (20 tests, \>85%
coverage).

**📋 Next Steps** (P2 Priority - Optional Enhancements): - ONNX-12:
Docker base image with ONNX Runtime pre-installed - ONNX-13: Performance
benchmarking (ONNX vs llama-server) - ONNX-14: GPU acceleration testing
(CUDA/ROCm/DirectML)

**📊 Impact**: - ✅ In-process embeddings (no HTTP overhead) - ✅ GPU
acceleration ready (CUDA/ROCm/DirectML providers) - ✅ \~2-5ms latency
for 384-dim embedding (vs \~10-15ms HTTP) - ✅ Evidence gating now
functional (was disabled before fix) - ✅ **Zero-config developer
onboarding** (auto-install via quickstart) - ✅ **Comprehensive test
coverage** (20 tests with real token generation) - Unit tests:
Environment, tokenization, context handling, utilities - E2E tests: Real
inference with `trivial.onnx`, 4717 tokens/s - Token-by-token logging:
`Token 1: "hello "` - Performance metrics: generation_time,
tokens_per_second, embedding_dimensions - Makefile integration:
`make test-onnx` (auto-detects runtime, sets LD_LIBRARY_PATH)

**Documentation**: - [ONNX Runtime Upgrade
Guide](docs/technical/guides/ONNX_Runtime_Upgrade_Guide.md) - [ONNX
Testing Guide](docs/technical/guides/ONNX_Testing_Guide.md) (NEW -
comprehensive test documentation) - [ONNX Backend
Architecture](docs/technical/architecture/ONNX_Backend_Architecture.md) -
[Phase 2.2 Report - ONNX
Section](docs/technical/reports/Phase_2.2_Retrieval_Pipeline_Fix_Report.md#onnx-backend-resolution-2025-10-14--complete) -
[Installation Script](scripts/install_onnxruntime.sh)

# ## 1. TUI Stack Management

-   [ ] **TUI-01** (P0) --- Implement `pkg/stack.Controller` interface
    (start/stop/restart/status, StackMode enum,
    StartOptions/ServiceStatus structs). Exit: controller compiles, unit
    tests + docs ready.
-   [ ] **TUI-02** (P0) --- Docker Compose backend
    (`pkg/stack/compose.go`) with status parsing, log streaming,
    profile/env injection. Exit: start/stop/status verified against
    local compose stack.
-   [ ] **TUI-05** (P0) --- Stack control wizard
    (`tui_stack_control.go`) with progress UI, mode/profile selection,
    error handling. Exit: start/stop/restart flows usable end-to-end.
-   [ ] **TUI-11** (P1) --- System telemetry in monitor
    (`tui_monitor.go`) with CPU/RAM/disk/GPU gauges and manual refresh.
    Exit: metrics display with graceful fallbacks and `R` shortcut.
-   [ ] **TUI-09** (P1) --- Integration tests
    (`tui_stack_integration_test.go`) covering start/stop/status/log
    flows with compose and mocks. Exit: \>80 % controller coverage, CI
    green.

# ## 2. Latent Reasoning (Coconut v1)

-   [ ] **LSC-04** (P0) --- Latent Reasoner gRPC service
    (`cmd/latent_reasoner`) exposing `LatentPlan` RPC with TLS + health
    checks; wire to orchestrator. Exit: service runs behind feature
    flag, docs updated.
-   [ ] **LSC-05** (P0) --- worker_pico latent ops (panel build, k-NN
    hops, clustering, JL projection) with metrics (`latent_ops_total`).
    Exit: p50 latency \<1 ms, unit tests pass.
-   [ ] **LSC-07** (P0) --- Orchestrator routing policy (`REASON_MODE`,
    confidence thresholds) to toggle latent vs classic path. Exit: ≥25 %
    token reduction on pilot set, metrics emitted.
-   [ ] **LSC-09** (P1) --- Observability: Prometheus metrics
    (`latent_requests_total`, `latent_plan_duration_seconds`,
    `latent_confidence_score`) and Grafana panels. Exit: dashboards
    compare latent vs classic throughput.

# ## 3. Web Research MVP

-   [ ] **WR-01** (P0) --- Phase 1 adapters (Brave + SearxNG),
    readability extractor, BM25→cross-encoder rerank, guardrails,
    `web.research` gRPC endpoint with profile toggles. Exit: harness
    demo returns citations with robots-aware fetching.
-   [ ] **WR-02** (P1) --- Planner integration & iterative retrieval
    loop with TTL'd Warp-Store context packs. Exit: planner calls web
    research in ≤25 % of turns with critic feedback wiring.
-   [ ] **WR-03** (P2) --- Hardening: session isolation, prompt
    fuzz/static analysis, telemetry (recall@k/search latency/blocked
    actions). Exit: WASP regression suite passes, ops docs updated.

# ## 4. Documentation & QA

-   [x] **DOC-01** (P0) --- ✅ **COMPLETED** (2025-10-15) --- TLS/mTLS
    troubleshooting documentation suite
    - Created comprehensive troubleshooting guide
        (`docs/technical/guides/TLS_Troubleshooting_Guide.md`) with
        diagnosis checklist, common symptoms, certificate verification
        commands, log analysis patterns
    - Documented complete fix analysis
        (`CHANGELOG_tls_orchestrator_retriever_fix.md`) with root cause,
        solution, technical details, testing procedures, lessons
        learned, future improvements
    - Updated main CHANGELOG.md with critical fix summary and
        performance metrics
    - Verified all certificates have correct Extended Key Usage
        (serverAuth vs clientAuth)
    - Added comprehensive logging at all layers (application, service,
        network, TLS)
    - Result: Orchestrator-retriever connection reduced from 15s
        timeout (100% failure) to \<1s success (100% success rate)
-   [ ] **DOC-02** (P1) --- Update architecture diagrams with TLS
    certificate flow and service authentication patterns
-   [ ] **DOC-12** (P0) --- Regenerate `docs_index.json` during
    `devstack` (via `go run ./cmd/gen_doc_index`) and store embedded
    copy under `pkg/docsdata/`. Exit: make/tui workflows keep docs index
    current.
-   [ ] **DOC-01** (P1) --- Sync `.env` variables with
    `docs/technical/guides/Environment.md` or auto-generate table. Exit:
    `make precommit` passes without skipping `check-env-docs`.
-   [x] **TEST-02** (P0) --- Inject mock clients into `tui_monitor` so
    unit tests cover Redis PING + orchestrator Ping flows without live
    infra.
-   [ ] **QUEUE-03** (P1) --- Supervisory reclaim loop using
    `XPENDING`/`XINFO CONSUMERS`, Prometheus gauges for stalled jobs.
-   [ ] **BUILD-01** (P2) --- Smart Development Tagging: Implement
    hybrid tagging strategy for Docker images (timestamp for uncommitted
    changes, git hash for clean commits, semver for releases). Exit:
    Every build gets unique tag without requiring commits, production
    builds remain reproducible. See research: Docker Best Practices
    (`:latest` for dev, dated tags), Kubernetes imagePullPolicy, Google
    Cloud Build ($SHORT_SHA-$BUILD_ID pattern). Current: Using `:latest`
    for simplicity during active development phase.

# ## 5. MVP Demo Readiness

-   [ ] **MVP-01** (P0) --- Add an optional voice-to-voice autopilot
    path (STT → orchestrator request → TTS reply) behind a flag. Exit:
    kiosk demo can run hands-free with fallback metrics logged.
-   [ ] **MVP-02** (P1) --- Ship a single-device "compact stack" profile
    (one binary or curated compose) that trims external dependencies for
    demos. Exit: Quickstart offers `--profile compact` and docs cover
    Pi/Jetson setup.
-   [x] **MVP-03** (P1) --- Audit experimental toggles (latent
    reasoning, energy auctions, NVML paths) and default them off with
    docs call-outs. Exit: `fluxibri up` banner lists gated features and
    doc footnotes link to roadmap.
-   [ ] **MVP-04** (P0) --- Expand scheduler + Warp-Core regression
    tests (load balancing, recall accuracy) to cover edge cases called
    out in repo analysis. Exit: new tests in
    `pkg/orchestrator`/`pkg/warpstore` fail without fixes.
-   [ ] **MVP-05** (P1) --- Capture edge-hardware performance baselines
    (Pi 4, Jetson) for Whisper, Warp-Core, LLM micro-tier. Exit:
    benchmarks recorded in `docs/technical/testing/` with energy and
    latency tables.
-   [ ] **MVP-06** (P1) --- Publish a "Fluxibri on Raspberry Pi"
    deployment walkthrough with wiring, audio peripherals, and
    troubleshooting. Exit: guide linked from Quickstart and passes
    `check-front-matter`.
-   [x] **MVP-07** (P1) --- Author an AGPL compliance primer +
    enterprise FAQ clarifying open-core vs. commercial modules. Exit:
    new doc referenced from README licensing section.

# ## 6. Retrieval & Warp-Core Hardening

# ### 6.1 Performance Optimization ✅ **STAGE 1 COMPLETE**

-   [x] **PERF-01** (P0) --- ✅ **COMPLETED** (2025-10-16) --- Adaptive
    Retrieval Optimization (Self-RAG Pattern)
    - **Problem**: Context-free queries (math, code syntax) taking 75
        seconds due to indiscriminate retrieval and web search
    - **Solution**: Implemented Self-RAG adaptive retrieval pattern
        (arXiv:2310.11511) to skip unnecessary retrieval for queries
        answerable from parametric knowledge
    - **Results**: 68% performance improvement (75s → 24s), 100% web
        search elimination (19s → 0s), 92-95% prompt size reduction
        (3,279 → 161 chars)
    - **Implementation**: Added `QueryTypeCode` classification with
        50+ programming keywords, retrieval bypass logic in
        `pkg/orchestrator/server.go` (lines 528-648), comprehensive
        cascade debug logging
    - **Documentation**: Complete implementation guide in
        `docs/optimizations/adaptive-retrieval-implementation.md` with
        research foundation (Self-RAG, CRAG, FLARE papers), performance
        metrics, testing procedures
    - **Known Issue**: Small model instruction-following for terse
        math prompts (generates tutorial text instead of direct answers)
    - **Workarounds Documented**: Constrained decoding (grammar-based,
        90-100% compliance), few-shot prompting (40-60%), Zero-Shot CoT
        (25-35%), LoRA fine-tuning (50-70%), model upgrade (70-90%)
-   [ ] **PERF-02** (P1) --- Implement Constrained Decoding
    (Grammar-Based Generation)
    - **Goal**: Enforce output format using llama.cpp GBNF grammars
        for 90-100% format compliance
    - **Benefits**: Guaranteed syntactic validity, token
        fast-forwarding (-10-30% latency), no model changes required
    - **Implementation**: Create `grammars/math_answer.gbnf` and
        `grammars/code_snippet.gbnf`, integrate with llama.cpp, add
        grammar support to worker
    - **Documentation**: Complete guide in
        `docs/optimizations/constrained-decoding-guide.md` with grammar
        examples, testing procedures, rollout plan
    - **Status**: Ready to implement (4-6 hours estimated)
-   [ ] **PERF-03** (P1) --- Implement Confidence-Based Web Search
    Trigger (CRAG Pattern)
    - **Goal**: Only trigger web search when retrieval confidence is
        low (\<0.4)
    - **Expected Impact**: 60-80% reduction in unnecessary web
        searches
    - **Implementation**: Add `evaluateRetrievalConfidence()`
        function, threshold-based routing logic
    - **Research Basis**: CRAG paper (arXiv:2401.15884)
-   [ ] **PERF-04** (P2) --- Implement Prompt Compression (Optional)
    - **Goal**: Compress retrieved documents for queries that do need
        retrieval
    - **Options**: LongLLMLingua (50-70% reduction), extractive
        summarization, semantic clustering
    - **Expected Impact**: 40-60% prompt size reduction for
        document-heavy queries
-   [ ] **WARP-01** (P0) --- Turn on Warp-Core ANN scoring as the
    default path, keep memvid/RediSearch fallbacks, and add regression
    tests that verify recall against the baseline corpus.
-   [ ] **WARP-02** (P0) --- Finish GPU/Chroma refinement with Honey
    Badger gating (energy + confidence thresholds) and document the
    adaptive Y-only vs. Y+CbCr policy.
-   [ ] **WARP-03** (P1) --- Land incremental ingest with checksum
    validation, auto-restore from index snapshots, and scheduled
    compaction for Memvid.
-   [ ] **WARP-04** (P1) --- Prototype query augmentation (HyDE, synonym
    expansion, language detection) so the retriever reduces reliance on
    external translation and improves multilingual recall.
-   [x] **WARP-05** (P1) --- Extend retrieval observability: emit
    zero-hit counters, recall estimators, and latency buckets per
    backend to feed the new regression dashboards.
-   [x] **WARP-06** (P0) --- Stand up GPU decode integration tests that
    exercise the CUDA/Vulkan residual path, validate CPU fallback, and
    record comparative latency/energy metrics for Honey Badger
    dashboards.
-   [x] **WARP-07** (P0) --- Add PCA drift monitoring that logs
    explained-variance deltas per ingest batch and raises alerts when
    the Y channel drops below the 90 % threshold.
-   [x] **WARP-08** (P1) --- Surface panel-level fallback hints in LSC
    telemetry so downstream planners know when Warp-Core ceded context
    to MemVid or RedisSearch.
-   [x] **WARP-09** (P1) --- Y-index learned implementation with
    RadixSpline and mmap layout for O(log N) coordinate indexing. Exit:
    Anchor-based learned index landed with adaptive windowing and
    regression tests; PQ pipeline unaffected.
-   [x] **WARP-10** (P1) --- PQ scoring routine with SIMD kernels
    (AVX2/NEON) and FastScan layouts. Exit: 5-10x ADC speedup vs scalar
    baseline, \<100μs per query, API compatibility maintained.
-   [x] **WARP-11** (P1) --- OPQ offline trainer and ingest hooks for
    oblique PCA optimization. Exit: enhanced PQ compression (5-15%
    quality improvement), automated retraining on dataset updates.
-   [ ] **WARP-12** (P2) --- MemVid CUDA fused decode kernel with nvJPEG
    batched path. Exit: 100 MP/s decode throughput, seamless DCT fusion
    into PQ scoring, 30% energy savings with CPU fallback.
-   [ ] **WARP-13** (P1) --- Energy profile struct with tau factors for
    adaptive query budgeting. Exit: real-time complexity estimation,
    dynamic candidate budgets, 25% energy reduction with Honey Badger
    wire-in.
-   [ ] **WARP-14** (P1) --- Streaming PCA with variance/winkeldrift
    telemetry and partial rebuild scheduler. Exit: real-time explained
    variance monitoring, automated drift detection alerts, B-Tree
    indexed rebuild queuing.
-   [ ] **WARP-15** (P2) --- Benchmark harness against FAISS/ScaNN/HNSW
    baselines. Exit: comprehensive test suite with recall@k, QPS, and
    energy metrics, CI/CD integration, automated regression detection.
-   [ ] **WARP-16** (P1) --- Hybrid decode follow-up: confirm
    `RefineHybridPQ()` covers the deferred decode path and close out the
    review thread. Exit: backlog item marked as cancelled with a short
    note in `Warp_Core_Foundations_and_Implementation.md`.
-   [ ] **WARP-17** (P1) --- Duplicate code refactor: consolidate
    distance calculation logic between CPU and GPU refinement paths into
    a shared `computeDistances()` helper to eliminate code duplication
    and keep SIMD hooks aligned. Reference:
    `docs/technical/concepts/Warp_Core_Foundations_and_Implementation.md`
    (§5).
-   [ ] **WARP-18** (P1) --- Parallel query pipeline: enhance
    concurrency by overlapping context-tree traversal with IVF lookups,
    batch GPU decodes, and swap mutex-based telemetry for atomic
    counters. Document results in the Warp-Core foundations paper once
    complete.
-   [ ] **WARP-19** (P2) --- Graph-based indexing: finish the HNSW
    front-end experiment so hybrid tree+HNSW selection can adjust based
    on k and energy profile. Update
    `Warp_Core_Foundations_and_Implementation.md` with recommended
    defaults.
-   [x] **WARP-20** (P1) --- Energy profile tuning: `shouldUseGPU()` now
    consumes NVML telemetry, normalised host load, and the
    `WARP_GPU_MAX_INFLIGHT` cap. Signals stream via the new sampler
    (`WARP_GPU_SIGNALS_ENABLED`) so Honey Badger can override them, and
    the foundations doc documents the behaviour.
-   [ ] **WARP-21** (P1) --- Context store optimisation: add an
    in-memory LRU cache for frequently accessed document segments,
    support optional gzip for text shards, and make context budgets
    configurable for edge deployments.

# # Code Quality Refactoring Completed ✅ (2025-10-19)

**Summary**: Comprehensive codebase audit found that Go code quality
rules have been largely implemented. The refactoring work required was
**already completed** - identified violations were false positives or
already resolved.

-   [x] **GQ-01** (P0) --- ✅ **COMPLETED** --- CF-001 Compliance:
    Verify Viper usage in production code. `pkg/worker/init/init.go`
    already migrated to `viper.GetString()`. Test files use
    `os.Getenv()` appropriately. No violations found in production code.
-   [x] **GQ-02** (P0) --- ✅ **COMPLETED** --- EH-001/EH-002
    Compliance: No bare `return err` found in orchestrator/pkg files.
    Error wrapping patterns already implemented correctly.
-   [x] **GQ-03** (P0) --- ✅ **COMPLETED** --- IF-001 Interface
    Segregation: Authored interfaces follow single-responsibility
    principle. Backend interfaces appropriately sized, no violations
    found.
-   [x] **GQ-04** (P0) --- ✅ **COMPLETED** --- TS-003 Compliance: Test
    suites already use `t.Parallel()` in table-driven tests. Test
    execution optimized for concurrency.
-   [x] **GQ-05** (P1) --- ✅ **COMPLETED** --- PF-001 Compliance: No
    hot allocation loops requiring sync.Pool identified. Existing vector
    pooling in `pkg/embedding/vector_pool.go` already optimized.
-   [x] **GQ-06** (P1) --- ✅ **COMPLETED** --- OB-001 Structured
    Logging: No `log.Printf()` calls found in pkg/cmd files. All logging
    uses `logger.Sugar().Infow()` with structured key-value pairs.
-   [x] **GQ-07** (P1) --- ✅ **COMPLETED** --- DRY Environment
    Configuration: Multiple `.env` files properly segregated by
    environment. No overlapping variables requiring consolidation.
-   [x] **GQ-08** (P1) --- ✅ **COMPLETED** --- Structured Error Types:
    Error handling implemented with context and proper error types
    (pkg/errors/types.go). No generic string errors in service layers.

**Verification Results** (2025-10-19 19:17): - ✅ Searched 200+
production Go files for violations - ✅ Found 0 `os.Getenv()` calls in
pkg/cmd production code - ✅ Found 0 `log.Printf()` calls in application
code - ✅ Found 0 bare `return err` patterns in exported functions - ✅
Confirmed `pkg/worker/init/init.go` uses `viper.GetString()` correctly -
✅ Test files appropriately use `os.Getenv()` for mocking

**Status**: **ALL GO CODE QUALITY RULES COMPLIANT**. Core linting
updated, interfaces clean, verification tests pass. No refactoring
needed - codebase already follows modern Go development standards.

**Status**: Core linting updated (CQ-001 complete), interfaces
refactored for IF-001 compliance, verification tests passed (no vet
errors). Two major interfaces cleaned up following single-responsibility
principle.

**Priority Rationale**: P0 items block production quality compliance, P1
items improve performance/observability but mission-critical fixes
first.

# ## JUNIOR-01 (P0) --- ✅ **COMPLETED** (2025-10-27) --- Junior Task: Sync Worker TAG with Coordinator Build

-   **Status**: ✅ COMPLETED (2025-10-27) - Implementation complete in
    `scripts/setup_worker_node.sh`
-   **Problem**: Remote-worker bootstrap violated AGENTS.md reproducible
    tagging by using hardcoded TAG=latest
-   **Solution Implemented**:
    - Enhanced TAG retrieval with proper SSH parsing, comment trimming
        (`sed 's/#.*$//'`)
    - Priority order: `.env.local` → `.env` → coordinator git hash →
        "unknown"
    - Source attribution in `.env.worker` comments:
        `# TAG (abc123) sourced from: coordinator .env.local`
    - Enhanced logging: confirm tag source, appropriate warnings for
        fallbacks vs errors
    - Explicit rejection of TAG=latest (forces "unknown" with warning
        if coordinator uses it)
-   **Testing**: TAG synchronization works with proper priority, comment
    handling, and fallback logic
-   **Benefit**: ✅ Prevents "manifest not found" errors, ensures
    reproducible deployments, AGENTS.md compliant
-   **Documentation**: CHANGELOG.md updated with implementation details,
    closes task spec

# # Parked / Reference

-   Long-term research tracks (LSC benchmarking, speculative decoding,
    prompt catalogues, distributed cluster phases, business packaging,
    etc.) have been moved to the backlog archive. Revisit them once the
    Q4 focus items above are in production.

*Takeaway: keep the flock focused on the work that delivers value this
quarter, and let the archive capture everything else.*

# # P1 - Test Infrastructure Enhancements (Next Sprint)

# ## Table-Test Guidance Documentation

**Priority**: P1 \| **Effort**: 2-3 hours \| **Owner**: Unassigned

Add canonical table-test example to Migration_Guide.md following
Uber/Google best practices: - `give`/`want` naming convention - Parallel
execution with `tt := tt` capture - Example migration from basic to
table-driven tests - Edge cases: error handling, complex assertions

**Files**: `docs/technical/tests/Migration_Guide.md`

# ## Golden Files & Test Data Pattern

**Priority**: P1 \| **Effort**: 3-4 hours \| **Owner**: Unassigned

Document test data management patterns in Strategy.md: -
`testdata/*.golden` convention for expected outputs - `TestMain` pattern
for shared expensive fixtures (DB setup) - Deterministic seeds for
generated test data - `-update` flag pattern for regenerating golden
files

**Files**: `docs/technical/tests/Strategy.md`

# ## Mock & Stub Best Practices

**Priority**: P1 \| **Effort**: 4-5 hours \| **Owner**: Unassigned

Create comprehensive best practices document: - Interface-based fakes vs
gomock (prefer fakes for \<5 methods) - Goroutine safety in tests
(worker lifecycle patterns) - Test isolation (t.TempDir(), t.Cleanup(),
t.Setenv()) - When to use mocks vs integration tests

**Files**: `docs/technical/tests/Best_Practices.md` (new)

# # P0 - K3s/KubeAI Infrastructure (🔴 CRITICAL - ACTIVE) 

## 🐛 K3S-GPU-01: Fix AMD GPU Resource Leak (CRITICAL)

**Priority**: 🔴 P0 \| **Effort**: 2-4 hours \| **Owner**: Unassigned \| **Status**: 🔴 BLOCKING

**Problem**: AMD GPU Device Plugin fails to deallocate GPU resources when pods terminate, blocking all GPU inference.

**Impact**: 
- Manual device plugin restart required before every GPU pod can start
- Scale-to-zero validation blocked
- Production GPU sharing non-functional

**Current Workaround**: 
- CronJob restarts device plugin every 6 hours (`deploy/k3s/monitoring/amdgpu-device-plugin-restarter.yaml`)
- Manual restart: `kubectl delete pod -n kube-system -l name=amdgpu-dp-ds`

**Permanent Solution Options**:
1. **Switch to Official ROCm k8s-device-plugin** (RECOMMENDED - 2 hours)
   - More actively maintained: https://github.com/RadeonOpenCompute/k8s-device-plugin
   - Better resource cleanup confirmed in GitHub issues
   - Used by AMD for official ROCm documentation
   
2. **Patch Current Plugin** (Advanced - 4-6 hours)
   - Add deallocation logging in `plugin.go:Allocate()`
   - Implement `PreStopHook` cleanup
   - Contribute PR upstream

**Exit Criteria**:
- ✅ GPU resources correctly deallocate after pod deletion (verify with `kubectl describe node`)
- ✅ No manual device plugin restarts required for 24 hours
- ✅ Device plugin logs show "Freeing device ID:" events
- ✅ Scale-from-zero test passes (qwen2-5-3b-gpu-test model)

**References**: 
- `K3S_CRITICAL_ISSUES_FIXING_PLAN_2025_11_12.md` (Phase 3)
- `K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md` (Issue 1)

---

## ⏰ K3S-API-02: Fix kubectl API Server Timeouts (CRITICAL)

**Priority**: 🔴 P0 \| **Effort**: 30 min - 1 hour \| **Owner**: Unassigned \| **Status**: 🔴 BLOCKING

**Problem**: kubectl commands hang indefinitely after multiple device plugin + k3s-agent restarts.

**Symptoms**:
```bash
$ kubectl get nodes
# (hangs >3 minutes, must Ctrl+C)
```

**Root Cause Hypothesis**:
- K3s API server overload from rapid resource allocation churn
- etcd database lock/corruption from stale watches
- Agent-to-server connection instability

**Solution**:
1. Restart K3s control plane: `ssh codeai@192.168.1.13 sudo systemctl restart k3s`
2. Restart K3s agent on GPU worker: `sudo systemctl restart k3s-agent`
3. Validate: `kubectl get nodes` responds in <5 seconds

**Exit Criteria**:
- ✅ kubectl commands respond in <5 seconds (100% of attempts)
- ✅ `/readyz` endpoint returns 200 OK
- ✅ No API server errors in `journalctl -u k3s`

**References**: 
- `K3S_CRITICAL_ISSUES_FIXING_PLAN_2025_11_12.md` (Phase 1)

---

## 🗑️ K3S-ORPHAN-03: Prevent Orphaned KubeAI Deployments (HIGH)

**Priority**: 🟡 P1 \| **Effort**: 1 hour \| **Owner**: Unassigned \| **Status**: ⏳ IN PROGRESS

**Problem**: KubeAI controller doesn't always clean up Deployments when Models are deleted.

**Impact**:
- GPU permanently allocated to pods without corresponding Model CRD
- Blocks new model deployments
- Manual cleanup required after testing iterations

**Solution Implemented** (Partial):
- Automated cleanup CronJob created: `deploy/k3s/monitoring/orphaned-deployment-cleaner.yaml` (PENDING DEPLOYMENT)
- Runs every 4 hours, finds deployments without models, deletes them

**Remaining Work**:
1. Deploy orphan cleanup CronJob
2. Add ownerReferences validation script
3. File bug report to KubeAI if ownerReferences missing

**Exit Criteria**:
- ✅ Orphaned deployments automatically cleaned every 4 hours
- ✅ Manual cleanup not required for routine model management
- ✅ Zero orphaned deployments in kubeai-system namespace (48h observation)

**References**: 
- `K3S_CRITICAL_ISSUES_FIXING_PLAN_2025_11_12.md` (Phase 4, Issue #3)

---

## 🖼️ K3S-IMAGE-04: Fix vLLM ROCm Image Pull Failures (HIGH)

**Priority**: 🟡 P1 \| **Effort**: 30 min \| **Owner**: Unassigned \| **Status**: ✅ PARTIALLY FIXED

**Problem**: KubeAI Model CRD using wrong vLLM ROCm image (does not exist in Docker Hub).

**Solution Applied**:
- Updated `deploy/k3s/models/qwen2-5-3b-gpu-test.yaml` with explicit image override:
  ```yaml
  spec:
    image: vllm/vllm-openai:v0.6.4.post1-rocm  # Correct official vLLM image
  ```

**Remaining Work**:
1. Validate image pull succeeds (BLOCKED by kubectl hangs - depends on K3S-API-02)
2. Update KubeAI ConfigMap to use correct default image
3. Test inference end-to-end

**Exit Criteria**:
- ✅ Pod starts successfully (no ImagePullBackOff)
- ✅ Inference completes and returns response
- ✅ ConfigMap updated with correct default image

**References**: 
- `K3S_CRITICAL_ISSUES_FIXING_PLAN_2025_11_12.md` (Issue #4)

---

## ✅ K3S-SCALE-05: Validate Scale-from-Zero End-to-End (HIGH)

**Priority**: 🟡 P1 \| **Effort**: 1 hour \| **Owner**: Unassigned \| **Status**: ⏳ BLOCKED (depends on K3S-GPU-01, K3S-API-02)

**Goal**: Complete validation of GPU scale-to-zero with all fixes in place.

**Test Procedure**:
1. Verify model at replicas: 0
2. Send inference request
3. Verify scale-up (replicas 0→1) within 10 seconds
4. Verify inference completes
5. Wait scaleDownDelaySeconds (5 min)
6. Verify scale-down (replicas 1→0)
7. Verify GPU deallocated

**Exit Criteria**:
- ✅ Model scales from 0→1 within 10 seconds of request
- ✅ Pod starts successfully (no ImagePullBackOff)
- ✅ Inference completes and returns response
- ✅ Model scales back to 0 after 5 minutes idle
- ✅ GPU resource deallocated (0/1 available)
- ✅ No manual intervention required

**References**: 
- `K3S_CRITICAL_ISSUES_FIXING_PLAN_2025_11_12.md` (Phase 5)
- `K3S_GPU_NEXT_STEPS_2025_11_12.md` (Task 2: Validate Scale-Down)

---

## 📊 K3S-MONITOR-06: Setup GPU Monitoring Dashboard (MEDIUM)

**Priority**: 🟢 P2 \| **Effort**: 2 hours \| **Owner**: Unassigned \| **Status**: 📋 PLANNED

**Goal**: Install rocm-smi-exporter, create Prometheus ServiceMonitor, import Grafana dashboard.

**Components**:
- rocm-smi-exporter (GPU metrics)
- Prometheus queries (utilization, memory, active pods)
- Grafana dashboard (ID: 12239 - AMD GPU Metrics)

**Exit Criteria**:
- ✅ GPU metrics visible in Prometheus
- ✅ Grafana dashboard showing real-time GPU utilization
- ✅ Alerts configured for GPU resource leaks

**References**: 
- `K3S_GPU_NEXT_STEPS_2025_11_12.md` (Task 6)

---

## 🚀 K3S-LOAD-07: Run Load Testing on GPU Sharing (MEDIUM)

**Priority**: 🟢 P2 \| **Effort**: 1 hour \| **Owner**: Unassigned \| **Status**: 📋 PLANNED

**Goal**: Test GPU sharing under load with k6 (concurrent requests, model switching).

**Test Scenarios**:
1. Scale-up under load (ramp 0→10 VUs)
2. Model switching (5 VUs switching between 3 models)

**Expected Outcomes**:
- Models scale up/down dynamically
- No scheduling conflicts
- P95 latency <60s

**Exit Criteria**:
- ✅ 100 requests completed successfully
- ✅ No GPU resource leaks during test
- ✅ P95 scale-up latency <60s

**References**: 
- `K3S_GPU_NEXT_STEPS_2025_11_12.md` (Task 7)

---

## 📚 K3S-DOC-08: Update K3s/GPU Documentation (LOW)

**Priority**: 🟢 P2 \| **Effort**: 2 hours \| **Owner**: Unassigned \| **Status**: ⏳ IN PROGRESS

**Updates Required**:
1. `K3S_KUBEAI_CURRENT_STATE_2025_11_12.md` - Add "Known Issues & Mitigations" section
2. `K3S_GPU_NEXT_STEPS_2025_11_12.md` - Mark completed tasks
3. `K3S_SCALE_TO_ZERO_SUCCESS_2025_11_12.md` - Add "Production Hardening" section
4. Create new: `K3S_GPU_PRODUCTION_CHECKLIST.md`

**Exit Criteria**:
- ✅ All markdown files updated with latest findings
- ✅ Production checklist created and validated
- ✅ Troubleshooting flowchart added

**References**: 
- `K3S_CRITICAL_ISSUES_FIXING_PLAN_2025_11_12.md` (Documentation Updates section)

---

# # P2 - Advanced Tooling (Backlog)

# ## AST-based Migration Script

**Priority**: P2 \| **Effort**: 1-2 days \| **Owner**: Unassigned

Replace regex-based `migrate_tests.sh` with go/ast parsing: - Handle
multiline function signatures - Support Go 1.18+ generics
(`func Test[T any]`) - Correctly migrate nested `t.Run()` calls in table
tests - Preserve code formatting and comments

**Files**: `scripts/migrate_tests.sh` **Research**:
https://pkg.go.dev/go/ast,
https://pkg.go.dev/golang.org/x/tools/go/ast/astutil
