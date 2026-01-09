---
title: "Script Atlas"
updated: 2026-01-09
---

*A hummingbird hovers high to chart the grove before diving in.*

# Script Atlas

Fluxibri's shell helpers grew organically to cover bootstrap, build, and
day-two operations. This atlas outlines how the pieces fit today and
sketches the path toward a leaner toolkit.

# # Bootstrap Family

*A bright trill rallies the nestlings for launch.*

  -----------------------------------------------------------------------------------------------------------------------------------------------
  Script                                          Responsibility                Invoked by / Depends on        Notes
  ----------------------------------------------- ----------------------------- ------------------------------ ----------------------------------
  `scripts/bootstrap/quickstart.sh`               Orchestrate modular           Direct CLI                     Calls phase scripts under
                                                  quickstart phases (prepare,                                  `scripts/quickstart/`; honours
                                                  build, tests, launch)                                        caching stamps + flags. Launch
                                                                                                               phase is opt-in via `--launch`.

  `scripts/quickstart/prepare.sh`                 Prepare phase: load env,      Orchestrator                   Warns about voice/web deps without
                                                  surface missing deps, update                                 auto-installing.
                                                  defaults                                                     

  `scripts/quickstart/build.sh`                   Build phase: rebuild llama +  Orchestrator                   Respects `--with-redis`,
                                                  CLI when stale                                               `--skip-llama`, `--skip-cli`.

  `scripts/quickstart/test_quick.sh`              Quick tests: curated Go       Orchestrator, CI smoke         Skips when sources untouched;
                                                  suites via `make test-quick`                                 supports timeout + `--force`.

  `scripts/quickstart/test_smoke.sh`              Optional smoke/integration    Orchestrator                   Runs `make test-smoke` + harness
                                                  pass                                                         when requested.

  `scripts/quickstart/launch.sh`                  Launch phase: `fluxibri up`   Orchestrator                   Detached from build/tests to keep
                                                                                                               CLI launch opt-in.

  `scripts/bootstrap/setup_llama_cpp.sh`          Build/install llama.cpp       `bootstrap/quickstart.sh`,     Exports selected LTO/OpenMP flags
                                                  archives & pkg-config data    `build/build_everything.sh`,   via shared lib helpers.
                                                                                manual                         

  `scripts/bootstrap/setup_whisper_mini.sh`       Download Whisper.cpp binary + `bootstrap/quickstart.sh`      Sets
                                                  small GGML model; write       (guided), manual               WHISPER_BIN/WHISPER_MODEL_PATH and
                                                  `.env.local`                                                 16 kHz mono defaults; prints Voice
                                                                                                               status.

  `scripts/bootstrap/install_go_local.sh`         Install pinned Go toolchain   `bootstrap/quickstart.sh`,     Uses shared sudo/env helpers;
                                                  when system lacks required    docs                           overlaps with
                                                  version                                                      `checks/check_go_version.sh`.

  `scripts/setup_fluxibri.sh`                     Convenience wrapper to build  power users; calls             Duplicates parts of
                                                  images and launch dev stack   `build/build_everything.sh`,   quickstart/devstack pipeline.
                                                                                `ops/start_redis_stack.sh`     

  `scripts/checks/tui_preflight.sh`               Minimal preflight for the TUI Developers before              Read-only check; provisioning
                                                  (verify artefacts, optional   `fluxibri up`                  lives in Quickstart.
                                                  context warmup)                                              `fluxibri up --preflight` wraps
                                                                                                               the same routine.

  `scripts/setup_bitnet.sh`                       Wrapper around                Optional flows when            Shares cross-compilation logic
                                                  `bootstrap/setup_bitnet.sh`   `FLUXIBRI_BACKEND=bitnet`      with llama setup.

  `scripts/setup/setup_gpu_auto.sh`               Auto-detect GPU vendor and    developers                     Legacy GPU placeholders
                                                  print setup guidance                                         (`setup_amd_rocm.sh`, etc.) now
                                                                                                               forward here.

  `scripts/build/buildx.sh`                       Configure Docker Buildx       `build/build_everything.sh`,   Consolidated version/node/setup
                                                  driver & cache                manual                         helpers into one entry point.
                                                  (`check_buildx_version.sh`,                                  
                                                  etc. now wrap this)                                          

  `scripts/bootstrap/setup_mkdocs.sh`             Install MkDocs env            `build/run_doc_server.sh`      Similar pattern to other setup
                                                                                                               scripts.

  `scripts/bootstrap/setup_onnxruntime.sh`        Download/configure ONNX       manual, ORT backend enablement Shares env detection logic with
                                                  Runtime dependencies                                         llama.

  `scripts/ops/setup_tls.sh`                      Generate TLS assets for local devops flows                   Self-signed cert helper.
                                                  stack                                                        

  `scripts/bootstrap/install_cross_compiler.sh`   Apt-based install of cross    cross builds, llama/bitnet     Largely referenced by arm build
                                                  compilers                     setup                          instructions.

  `scripts/ops/setup_conky.sh`                    Configure Conky dashboards    manual                         Rarely used; candidate for
                                                                                                               optional extras.

  `scripts/ops/harden_system_redis.sh`            Apply Redis hardening from    `bootstrap/quickstart.sh`,     Part of runtime ops but tightly
                                                  `.env`                        docs                           coupled to bootstrap.

  `scripts/bootstrap/setup_hf_cli.sh`             Install Hugging Face CLI      manual                         Adjacent to model management.

  `scripts/k3s/install_k3s.sh`                    Install single-node k3s       quickstart (`--k3s-prepare`),  Idempotent; reuses upstream
                                                  server                        manual                         installer.

  `scripts/k3s/prepare_node.sh`                   Prepare storage + registries  quickstart (`--k3s-prepare`)   Applies
                                                  for k3s                                                      `deploy/k3s/storage-local.yaml`,
                                                                                                               updates `registries.yaml` when
                                                                                                               present.
  -----------------------------------------------------------------------------------------------------------------------------------------------

**Takeaway:** Bootstrap scripts handle environment provisioning but
share duplicated installers, logging, and env detection that we can
centralise.

# ## Quickstart Refactor Blueprint

*A hummingbird traces a tighter helix so new wings catch the breeze
without delay.*

The refactored quickstart suite breaks one monolithic script into
composable phases that can be run independently or chained by a thin
orchestrator.

-   **Prepare** -- validate the workstation, load `.env` files, surface
    missing system packages without invoking installers, and ensure
    voice/model metadata is recorded.
-   **Build** -- rebuild Go binaries or llama artifacts only when stamps
    indicate stale sources, otherwise reuse cached outputs and skip
    Redis provisioning by default.
-   **Quick Tests** -- execute `make test-quick` with llama tags under a
    timeout guard, emitting phase logs and stamps so unchanged trees
    avoid another sweep.
-   **Quick Tests** -- execute `make test-quick` (CGO disabled by
    default; add custom tags via `QUICK_TEST_TAGS=...`) so recompiles
    stay under a minute while still covering the curated Go suites.
-   **Smoke Tests** -- optional `make test-smoke` plus
    `scripts/test/run_tests.sh smoke`, launched only when explicitly
    requested.
-   **Launch** -- handoff to `./fluxibri up`, keeping the TUI outside
    the critical path unless the operator opts in.

Each phase accepts flags such as `--skip-prepare`, `--build`,
`--tests=quick|smoke`, and `--launch`, allowing CI and humans to pick
the minimal set they need while still sharing telemetry/state files
under `logs/`.

**Takeaway:** Modular quickstart phases keep onboarding fast by default
and still let power users stitch together full stack bring-up when
required.

# # Build & Test Ensemble

*A hummingbird beats its wings in steady cadence to forge the airflow.*

  ------------------------------------------------------------------------------------------------------------------------------------
  Script                                         Responsibility                    Invoked by /      Notes
                                                                                   Depends on        
  ---------------------------------------------- --------------------------------- ----------------- ---------------------------------
  `scripts/build/run_build.sh`                   Consolidated build orchestrator   CLI, CI,          Subcommands (`quickstart`,
                                                 (quickstart phases + docker bake) `install_stack`   `build`, `docker`) replace ad-hoc
                                                                                                     wrappers.

  `scripts/build/build_everything.sh`            Run full quickstart pipeline      CI, release       Legacy entry point → delegates to
                                                                                   engineers         `run_build.sh quickstart`.

  `scripts/build/docker_build_and_push_all.sh`   Build/push Docker images          CI                Delegates to
                                                                                                     `run_build.sh docker`; honours
                                                                                                     TAG/REGISTRY hierarchy.

  `scripts/build/cross_compile.sh`               Cross compile Go binaries         manual            Duplicates toolchain detection
                                                                                                     from quickstart.

  `scripts/test/run_tests.sh`                    Unified test harness (unit,       developers, CI    Replaces multiple wrappers;
                                                 smoke, quickstart smoke)          smoke             forwards flags to specific
                                                                                                     suites.

  `scripts/checks/run_go_tests.sh`               Execute Go test suites with tags  CI wrappers       Thin wrapper around `go test`.

  `scripts/test_smoke.sh`                        Extended smoke wrapper            manual, CI smoke  Preserved for compatibility
                                                 (`run_tests.sh extended-smoke`)   stage             during transition.

  `scripts/extras/run_vllm_benchmark.sh`         Benchmark alt backend             manual            Requires curl/jq/bc.
                                                                                   experiments       

  `scripts/checks/staticcheck.sh`                Invoke staticcheck                pre-commit        Supports `--exclude` flag.

  `scripts/checks/dev_precommit.sh`              Batch run lint/test targets       developer         Wraps gofmt, staticcheck, go
                                                                                   convenience       test.

  `scripts/checks/test_fluxi_chain.sh`           Validate quickstart chain         manual            Calls llama setup in dry-run with
                                                                                                     stubs.

  `scripts/build/verify_build.sh`                Ensure released assets exist      release QA        Could be part of CI suite.

  `scripts/build/run_doc_server.sh`              Build docs and run mkdocs serve   docs authors      Mixes build & runtime tasks.

  `scripts/build/build_llama_examples.sh`        Build example binaries            manual            Similar to llama setup; seldom
                                                                                                     run.

  `scripts/build/update_llama.sh`                Pull latest llama.cpp and rebuild maintainers       A thin wrapper around
                                                                                                     `bootstrap/setup_llama_cpp.sh`.
  ------------------------------------------------------------------------------------------------------------------------------------

**Takeaway:** Build/test scripts already orbit around a few
orchestration hubs; consolidating shared env/bootstrap logic will reduce
the number of bespoke wrappers.

# # Operations & Runtime Helpers

*A hummingbird skims the canopy to keep every bloom in balance.*

  --------------------------------------------------------------------------------------------------------------------
  Script                                 Responsibility    Invoked by / Depends on      Notes
  -------------------------------------- ----------------- ---------------------------- ------------------------------
  `scripts/ops/start_redis_stack.sh`     Launch Redis      `bootstrap/quickstart.sh`,   Uses shared redis helpers;
                                         container or      devstack flows               root wrapper preserved.
                                         system service                                 

  `scripts/ops/wait_for_redis.sh`        Health-check      quickstart, tests, ops       Shares logging pattern with
                                         Redis endpoint                                 other waiters.

  `scripts/redis_helpers.sh`             Common Redis      `check_prereqs.sh`, start    Compatibility shim around
                                         helper functions  scripts                      `lib/redis.sh`.

  `scripts/ops/cleanup_dev_stack.sh`     Stop dev stack    dev ops                      Interacts with pid/state files
                                         processes                                      created by CLI.

  `scripts/ops/cleanup_registry.sh`      Remove local      manual                       Single-purpose; candidate for
                                         Docker registry                                ops bucket.
                                         data                                           

  `scripts/ops/collect_env_info.sh`      Gather            support                      Consumes other helpers.
                                         environment                                    
                                         diagnostics                                    

  `scripts/ops/chaos_monkey.sh`          Kill random       experiments                  Useful for resilience drills.
                                         worker processes                               

  `scripts/debug_compose.sh`             Debug Docker      ops                          Co-located with devstack
                                         Compose stacks                                 tooling.

  `scripts/ops/harden_system_redis.sh`   Apply Redis       quickstart                   Uses shared redis helpers and
                                         configs                                        runtime fallback.

  `scripts/ops/mount_model_cache.sh`     Bind model cache  ops                          Works alongside devstack.
                                         volumes                                        

  `scripts/ops/network.sh`               Network           support                      Provides `check` and `watch`
                                         reachability                                   subcommands with shared
                                         monitoring                                     logging.
                                         (`net_check.sh` /                              
                                         `net_watch.sh`                                 
                                         wrappers)                                      

  `scripts/ops/nfs_heal.sh`              Heal NFS mounts   ops experiments              Rare use.

  `scripts/ops/rotate_logs.sh`           Manage log        ops                          Uses logrotate or gzip
                                         rotation                                       fallback.

  `scripts/reset_repo_keep_models.sh`    Reset git repo    support                      Danger script; needs gating.
                                         without models                                 

  `scripts/ops/raspi_sync.sh`            Deploy assets to  ops                          Candidate for
                                         Raspberry Pi                                   hardware-specific folder.

  `scripts/ops/setup_conky.sh`           Install/start     ops                          Optional desktop telemetry.
                                         Conky monitor                                  

  `scripts/ops/setup_fluxibri.sh`        Build images and  ops                          Wraps
                                         start dev stack                                `fluxibri build`/`devstack`.

  `scripts/ops/setup_tls.sh`             Generate local    ops                          Self-signed cert helper.
                                         TLS certs                                      

  `scripts/ops/wait_for_docker.sh`       Wait for Docker   support                      Used by other ops scripts.
                                         daemon                                         
                                         availability                                   
  --------------------------------------------------------------------------------------------------------------------

**Takeaway:** Runtime helpers overlap heavily; centralising Redis,
network, and log utilities into reusable libs plus grouping by lifecycle
will clarify responsibilities.

# # Diagnostics & Compliance

*A hummingbird listens for discordant notes among the leaves.*

  --------------------------------------------------------------------------------------------------------------------------
  Script                                          Responsibility        Invoked by /       Notes
                                                                        Depends on         
  ----------------------------------------------- --------------------- ------------------ ---------------------------------
  `scripts/health/check-system-health.sh`         Unified               developers,        Replaces `doctor.sh`,
                                                  env/code/dependency   support            `code-health-check.sh`,
                                                  health suite                             `dependency-health-monitor.sh`.

  `scripts/checks/check_prereqs.sh`               Verify required       quickstart, CI,    Uses shared redis helpers; root
                                                  services/binaries     doc flows          wrapper preserved.

  `scripts/checks/check_go_version.sh`            Ensure Go version     quickstart, smoke  Exposes functions other scripts
                                                  matches requirements  tests, benchmarks  source.

  `scripts/checks/env_check.sh` /                 Aggregate env sanity  support            Good candidate for further
  `scripts/checks/lib/env_check_common.sh`        checks                                   consolidation.

  `scripts/checks/check_module_updates.sh`        Track Go module       maintainers        Could integrate into
                                                  updates                                  dev_precommit.

  `scripts/checks/check_front_matter.sh`          Validate Markdown     pre-commit         Already generic.
                                                  front matter                             

  `scripts/checks/check_env_docs.sh`              Ensure env docs up to pre-commit         Works with docs.
                                                  date                                     

  `scripts/checks/check_llama_env.sh`             Verify llama          quickstart         Wraps the Go checker and rebuilds
                                                  artifacts             fallback, tests    on failure.

  `scripts/checks/check_quickstart_snippets.sh`   Validate doc snippets pre-commit         Candidate for docs tooling
                                                                                           folder.

  `scripts/checks/check_symlinks.sh`              Ensure symlinks valid pre-commit         Generic.

  `scripts/checks/check_links.sh`                 Markdown link check   docs CI            Possibly move to docs toolkit.

  `scripts/build/buildx.sh` (`check` / `node`     Buildx validation     build_everything   Consolidated version/node/setup
  wrappers)                                                                                helpers.

  `scripts/checks/staticcheck.sh`                 Invoke staticcheck    pre-commit         Supports optional `--exclude`.

  `scripts/checks/shell_checklist.sh`             Guided env            support            Wraps check_prereqs.
                                                  verification                             

  `scripts/checks/dev_check.sh`                   Quick health check    manual             Runs Redis smoke, tool checks,
                                                  harness                                  short Go suite.

  `scripts/validate_nodes.go`                     Validate worker nodes ops                Only Go script; may live under
                                                                                           tools/.

  `scripts/testbin`                               Test harness for go   go tooling         Might merge into go helpers.
                                                  test env                                 

  `scripts/extras/git_cleanup_and_rebase.sh`      Git hygiene script    developers         Should be optional extras.

  `scripts/checks/dev_precommit.sh`               Aggregates            developers         Lives across diagnostics/build.
                                                  formatting/lints                         
  --------------------------------------------------------------------------------------------------------------------------

**Takeaway:** Diagnostics scripts mostly revolve around a few primitives
(Go version, Redis, docs consistency); consolidating these primitives
into reusable libraries will shrink the surface area.

# # Utilities & Experiments

*A hummingbird flits through side gardens to sample future nectar.*

  ------------------------------------------------------------------------------------------------------
  Script                                   Responsibility    Invoked by /      Notes
                                                             Depends on        
  ---------------------------------------- ----------------- ----------------- -------------------------
  `scripts/extras/fetch_datasets.sh`       Download          research          Lives in extras; keeps
                                           benchmark                           local samples in sync.
                                           datasets                            

  `scripts/extras/benchmark_tokens.sh`     Measure worker    ops/benchmarks    Wraps
                                           throughput via                      `cmd/benchmark_tokens`.
                                           gRPC                                

  `scripts/extras/run_vllm_benchmark.sh`   Benchmark a vLLM  experiments       Requires curl/jq/bc;
                                           HTTP endpoint                       reports tokens/sec.

  `scripts/extras/run_small_model.sh`      Launch llama-cli  manual            Helpful smoke test for
                                           with the small                      local builds.
                                           model                               

  `scripts/convert-static-textures.mjs`    Convert UI assets UI pipeline       Node-based; unique
                                                                               runtime.

  `scripts/ops/harden_system_redis.sh`     Apply Redis       quickstart        Uses shared redis helpers
                                           configs                             and runtime fallback.

  `scripts/mise_silence.sh`                Suppress mise     sourced by many   Now a compatibility shim
                                           warnings          scripts           that forwards to
                                                                               `lib/common.sh`.

  `scripts/sudo_prompt.sh`                 Standardise sudo  multiple scripts  Shim that delegates to
                                           prompts                             `lib/common.sh`
                                                                               (`flux_require_sudo`).

  `scripts/ops/nfs_heal.sh`                Heal NFS mounts   ops experiments   Rare use.

  `scripts/ops/rotate_logs.sh`             Manage log        ops               Already listed above but
                                           rotation                            straddles categories.

  `scripts/build/update_llama.sh`          Pull & rebuild    maintainers       Already in build
                                           llama                               ensemble.

  `scripts/build/run_doc_server.sh`        Serve docs        docs authors      Already referenced
                                                                               elsewhere.
  ------------------------------------------------------------------------------------------------------

**Takeaway:** Utility scripts either become shared libraries (mise,
sudo, redis) or belong in specialised subdirectories to keep the root
tidy.

# # Current Script Consolidation Findings

# ## Wrapper Script Pattern (HIGH PRIORITY)

Multiple scripts in `scripts/` are thin wrappers that delegate to
subdirectories:

**Root-level Wrappers to Consolidate:** - `scripts/quickstart.sh` →
`scripts/bootstrap/quickstart.sh` - `scripts/check_prereqs.sh` →
`scripts/checks/check_prereqs.sh` - `scripts/dev_check.sh` →
`scripts/checks/dev_check.sh` - `scripts/run_go_tests.sh` →
`scripts/checks/run_go_tests.sh` - `scripts/setup_llama_cpp.sh` →
`scripts/bootstrap/setup_llama_cpp.sh` - `scripts/mise_silence.sh` →
Redirects to `scripts/lib/common.sh`

# ## Duplicate/Redundant Scripts

**Scripts to Archive Immediately:** - `scripts/quickstart.sh.bak` -
Obsolete backup file - `scripts/build_linter.sh` - Superseded by
`build_linter_robust.sh`

**Redundant Environment Checkers:** - `scripts/check_prereqs.sh` vs
`scripts/checks/check_prereqs.sh` - Keep more comprehensive -
`scripts/dev_check.sh` vs `scripts/checks/dev_check.sh` - Consolidate
functionality

**Duplicate Build Scripts:** - `scripts/build/build_everything.sh` -
Overlaps with `bootstrap/quickstart.sh` - `scripts/setup_fluxibri.sh` -
Duplicates devstack functionality

# # Recommended Consolidation Actions

# ## Phase 1: Immediate Cleanup ✅ COMPLETED

-   ✅ Archive `scripts/quickstart.sh.bak` (backup file)
-   ✅ Archive `scripts/build_linter.sh` (redundant)
-   ✅ Remove root-level wrapper scripts, update docs to reference
    subdirectories
-   ✅ Consolidate duplicate environment checking scripts

# ## Phase 2: Reorganization

-   Move remaining root-level scripts into appropriate subdirectories:
    - Bootstrap setup → `scripts/bootstrap/`
    - Validation/testing → `scripts/checks/`
    - Operations → `scripts/ops/`
    - Utilities → `scripts/extras/`
-   Create clear separation: bootstrap/, checks/, ops/, tools/

# ## Phase 3: Documentation

-   ✅ Update Script Atlas with current state and consolidation plan
-   ⚠️ **URGENT**: Add Script Atlas reference to root README.md

# # Refactor Flight Plan

*A hummingbird sketches a new spiral, keeping airflow smooth for the
flock.*

1.  **Document & tag** -- Move this atlas into the docs nav and keep it
    updated; treat categories as the future directory structure.
2.  **Shared library (done)** -- `scripts/lib/common.sh` centralises
    logging, sudo prompts, env loading, and mise silencing;
    `scripts/lib/redis.sh` exposes container helpers while legacy shims
    forward to the new APIs.
3.  **Restructure directories** -- Split `scripts/` into `bootstrap/`,
    `build/`, `ops/`, `checks/`, and `extras/`, leaving thin entry
    points in the root (or updating docs to the new paths).
4.  **Collapse wrappers** -- Merge single-purpose wrappers (e.g., buildx
    checks, net checks) into multi-mode commands with subcommands or
    flags.
5.  **Promote CLI equivalents** -- Where Go already exposes the
    functionality (e.g., `fluxibri check`), migrate shell scripts into
    CLI subcommands to reduce Bash surface area.
6.  **Sunset unused items** -- Track usage via `rg`/CI; archive or
    delete scripts without references or with better replacements.

**Takeaway:** A staged refactor---library first, then directory
reshuffle, then wrapper consolidation---avoids breaking consumer
workflows while moving toward DRY/KISS.

# # Next Steps

*A hummingbird loops back to guide the team toward the next bloom.*

-   Socialise the proposed directory structure (shared library already
    merged) with the team (PR / RFC referencing this atlas).
-   Time-box implementation into sprints: migrate bootstrap scripts into
    subdirectories next, then apply the pattern to build/test, finally
    ops/diagnostics.
-   Update quickstart and docs after each batch to keep onboarding
    smooth; run full test matrix after every major shuffle.

**Takeaway:** Align on the roadmap, deliver changes in controlled
batches, and keep the documentation in lockstep.
