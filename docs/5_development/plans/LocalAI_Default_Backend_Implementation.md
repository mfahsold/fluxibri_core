# ollama Default Backend Implementation Plan

# # 1. Objectives

-   Make ollama the default `FLUXIBRI_BACKEND` for all Fluxibri
    deployments, with robust fallbacks to llama.cpp, vLLM, and other
    existing adapters.
-   Provide first-class operational support for ollama (configuration,
    build/test workflows, observability, documentation).
-   Preserve opt-in pathways for alternative backends and ensure
    regressions are prevented through targeted testing.
-   Align product messaging (PRD, README, AGENTS) with the OSS-first
    inference strategy.

# # 2. Scope

  -----------------------------------------------------------------------
  Area                    Included                Excluded
  ----------------------- ----------------------- -----------------------
  Configuration           Defaults, env vars,     Removing non-ollama
                          quickstart scripts, CLI backends
                          helpers                 

  Deployment              Compose profiles,       Kubernetes/Helm
                          runtime env generation, installs (later phase)
                          stack CLI integration   

  Code                    `pkg/llm_service`       Advanced ollama
                          selection logic,        features (function
                          ollama adapter         calling, reranking
                          enhancements, metrics   pipelines)

  Testing                 Unit coverage for       Long-running benchmarks
                          backend selection,      (tracked separately)
                          ollama smoke tests, CI 
                          hooks                   

  Documentation           PRD, README,            Marketing collateral
                          quickstart, AGENTS,     
                          ollama guide,          
                          environment reference   
  -----------------------------------------------------------------------

# # 3. Architecture Adjustments

# ## 3.1 Backend Selection Flow

``` mermaid
flowchart LR
    Start[NewFromEnv()] --> CheckEnv{FLUXIBRI_BACKEND set?}
    CheckEnv -- No --> ollamaDefault[Set backend = ollama]
    CheckEnv -- Yes --> BackendFromEnv[Backend = env value]
    ollamaDefault --> Dispatch
    BackendFromEnv --> Dispatch
    Dispatch --> Caseollama{backend == ollama?}
    Caseollama -- Yes --> ollamaAdapter[Initialize ollama adapter]
    Caseollama -- No --> CaseLlama{backend == llama.cpp?}
    CaseLlama -- Yes --> LlamaAdapter[Initialize CGO llama.cpp]
    CaseLlama -- No --> CaseOthers[onnx/vllm/bitnet/llama-server]
    ollamaAdapter --> Return
    LlamaAdapter --> Return
    CaseOthers --> Return
```

-   **ollama Adapter Enhancements**
    - Ensure streaming, embeddings, metrics parity with existing
        adapters.
    - Support API key + endpoint overrides (`ollama_API_KEY`,
        `ollama_ENDPOINT`).
    - Record token metrics (tokens/sec, completion length) for
        Prometheus.
-   **Fallback Rules**
    - ollama initialization failure → clear error (no automatic
        fallback).
    - llama.cpp remains explicit via `FLUXIBRI_BACKEND=llama.cpp`.
    - Onnx/vLLM/others unchanged.

# ## 3.2 Configuration Defaults

-   `pkg/config/config.go`: `FLUXIBRI_BACKEND=ollama`,
    `ollama_ENDPOINT=http://localhost:8080`,
    `ollama_STARTUP_MODEL=phi-2`.
-   `.env` / `.env.example`: mirror defaults; note GPU variants via
    comments.
-   `scripts/quickstart/prepare.sh`: writes `FLUXIBRI_BACKEND=ollama`
    unless overridden.
-   `cmd/envcompose-helper`: default backend flag `ollama`.
-   `scripts/generate_runtime_env.sh`: include ollama variables in
    runtime env.
-   CLI (TUI, `fluxibri up --backend`) surfaces ollama as default
    choice.

# ## 3.3 Deployment & Operations

-   `docker-compose.yml`: ollama service participates in default
    profiles; ensure `depends_on` ordering and health checks.
-   `deploy/config/backends.yaml`: ollama backends (CPU, GPU) marked as
    active, with energy metrics for scheduler.
-   Runtime env ensures containers discover ollama via
    `ollama_ENDPOINT=http://ollama:8080`.
-   Compose worker variants set backend to `ollama`; provide
    instructions for overriding per tier.
-   Provide optional profile to disable ollama for lightweight bring-up
    (`--profile no-ollama`).

# ## 3.4 Product & Documentation Alignment

-   PRD: highlight ollama as canonical OSS inference base, Ollama for
    specialized tiers.
-   README / Quickstart: update installation steps, highlight ollama
    commands (`docker compose up ollama`).
-   AGENTS.md: specify ollama defaults and testing expectations.
-   ollama guide: adjust for default usage (not just opt-in); include
    troubleshooting appendix.
-   Environment guide: update variable table and backend selection
    guidelines.

# # 4. Testing Strategy

  -------------------------------------------------------------------------------------------
  Test Type               Description                                 Owner
  ----------------------- ------------------------------------------- -----------------------
  Unit Tests              `pkg/llm_service/service_env_test.go`:      Core
                          default=ollama, explicit `llama.cpp` path, 
                          ollama adapter init.                       

  Integration             `tests/integration/ollama_smoke_test.go`   Core
                          (new) -- start ollama container, run       
                          sample prompt, verify response.             

  CLI Smoke               `./fluxibri prompt` first-run with ollama  DevOps
                          (CI job).                                   

  Regression              Existing tests for llama.cpp, onnx, vllm    Core
                          continue to run; ensure no exclusive        
                          gating.                                     

  Observability           Optional manual check: `/metrics` includes  Core/DevOps
                          ollama metrics.                            
  -------------------------------------------------------------------------------------------

CI updates: - Add optional ollama job in GitHub Actions (if not
present). - Guard integration tests with `RUN_ollama_TESTS` env flag to
control runtime.

# # 5. Documentation & Communication Tasks

1.  Update README, Quickstart, AGENTS, Environment guide.
2.  Expand ollama integration guide with default usage, GPU variants,
    API key instructions.
3.  PRD & architecture docs referencing ollama as base.
4.  ChangeLog entry summarizing shift + action items for developers.
5.  Internal announcement / migration notes for contributors (optional).

# # 6. Implementation Phases

  -----------------------------------------------------------------------
  Phase                   Duration                Deliverables
  ----------------------- ----------------------- -----------------------
  Phase 0 -- Preparation  0.5 day                 Finalize plan, confirm
                                                  open PRs, align with
                                                  stakeholders.

  Phase 1 -- Config &     1 day                   Update defaults,
  Code                                            backend selector logic,
                                                  ollama adapter
                                                  improvements,
                                                  compile/test.

  Phase 2 -- Deployment & 0.5 day                 Compose changes,
  Scripts                                         runtime env updates,
                                                  CLI adjustments, local
                                                  smoke test.

  Phase 3 -- Testing      1 day                   Unit tests, integration
                                                  tests, CI pipeline
                                                  update.

  Phase 4 --              0.5 day                 README, Quickstart,
  Documentation                                   AGENTS, ollama guide,
                                                  PRD updates, changelog
                                                  entry.

  Phase 5 -- Validation   0.5 day                 End-to-end run
                                                  (quickstart +
                                                  `./fluxibri prompt`),
                                                  stakeholder sign-off.
  -----------------------------------------------------------------------

# # 7. Risks & Mitigations

  -----------------------------------------------------------------------
  Risk                    Impact                  Mitigation
  ----------------------- ----------------------- -----------------------
  ollama image pull /    Build fails             Provide pinned image
  startup failures                                tag, health check,
                                                  fallback doc.

  Missing models for      Requests fail           Ensure startup model
  default endpoint                                (phi-2) auto-download
                                                  via ollama CLI or
                                                  quickstart script.

  CI instability due to   Slower pipelines        Scope ollama
  ollama dependency                              integration tests;
                                                  allow opt-in flag,
                                                  cache images.

  Contributors unaware of Misconfigured env       Update AGENTS/README,
  change                                          add `fluxibri doctor`
                                                  hint.
  -----------------------------------------------------------------------

# # 8. Next Actions

1.  Update config defaults and env files (Phase 1.a).
2.  Reinstate ollama service in default Compose stack with health
    checks (Phase 1.b/2).
3.  Modify `pkg/llm_service` to treat ollama as default, ensure metrics
    instrumentation (Phase 1.c).
4.  Run targeted unit tests (`go test ./pkg/llm_service`) to verify
    selection logic.
5.  Begin documentation updates (Phase 4), starting with quick reference
    pages.

# # 9. Approval Checklist

-   [ ] Stakeholder sign-off on plan (product & engineering).
-   [ ] Confirm no conflicting PRs targeting backend defaults.
-   [ ] Ensure ollama image version is stable (document pinned tag if
    needed).
-   [ ] Validate plan against AGENTS.md / repo governance.

Once approved, proceed to implementation phases following the sequence
outlined above.
