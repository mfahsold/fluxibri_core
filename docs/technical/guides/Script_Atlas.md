---
title: Script Atlas
summary: Overview of Fluxibri shell helpers and the proposed consolidation plan.
updated: 2025-10-28
---
_A hummingbird hovers high to chart the grove before diving in._

# Script Atlas

Fluxibri's shell helpers grew organically to cover bootstrap, build, and day-two operations. This atlas outlines how the pieces fit today and sketches the path toward a leaner toolkit.

## Bootstrap Family
_A bright trill rallies the nestlings for launch._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/bootstrap/quickstart.sh` | Orchestrate modular quickstart phases (prepare, build, tests, launch) | Direct CLI | Calls phase scripts under `scripts/quickstart/`; honours caching stamps + flags. Launch phase is opt-in via `--launch`. |
| `scripts/quickstart/prepare.sh` | Prepare phase: load env, surface missing deps, update defaults | Orchestrator | Warns about voice/web deps without auto-installing. |
| `scripts/quickstart/build.sh` | Build phase: rebuild llama + CLI when stale | Orchestrator | Respects `--with-redis`, `--skip-llama`, `--skip-cli`. |
| `scripts/quickstart/test_quick.sh` | Quick tests: curated Go suites via `make test-quick` | Orchestrator, CI smoke | Skips when sources untouched; supports timeout + `--force`. |
| `scripts/quickstart/test_smoke.sh` | Optional smoke/integration pass | Orchestrator | Runs `make test-smoke` + harness when requested. |
| `scripts/quickstart/launch.sh` | Launch phase: `fluxibri up` | Orchestrator | Detached from build/tests to keep CLI launch opt-in. |
| `scripts/bootstrap/setup_llama_cpp.sh` | Build/install llama.cpp archives & pkg-config data | `bootstrap/quickstart.sh`, `build/build_everything.sh`, manual | Exports selected LTO/OpenMP flags via shared lib helpers. |
| `scripts/bootstrap/setup_whisper_mini.sh` | Download Whisper.cpp binary + small GGML model; write `.env.local` | `bootstrap/quickstart.sh` (guided), manual | Sets WHISPER_BIN/WHISPER_MODEL_PATH and 16 kHz mono defaults; prints Voice status. |
| `scripts/bootstrap/install_go_local.sh` | Install pinned Go toolchain when system lacks required version | `bootstrap/quickstart.sh`, docs | Uses shared sudo/env helpers; overlaps with `checks/check_go_version.sh`. |
| `scripts/setup_fluxibri.sh` | Convenience wrapper to build images and launch dev stack | power users; calls `build/build_everything.sh`, `ops/start_redis_stack.sh` | Duplicates parts of quickstart/devstack pipeline. |
| `scripts/checks/tui_preflight.sh` | Minimal preflight for the TUI (verify artefacts, optional context warmup) | Developers before `fluxibri up` | Read-only check; provisioning lives in Quickstart. `fluxibri up --preflight` wraps the same routine. |
| `scripts/setup_bitnet.sh` | Wrapper around `bootstrap/setup_bitnet.sh` | Optional flows when `FLUXIBRI_BACKEND=bitnet` | Shares cross-compilation logic with llama setup. |
| `scripts/setup/setup_gpu_auto.sh` | Auto-detect GPU vendor and print setup guidance | developers | Legacy GPU placeholders (`setup_amd_rocm.sh`, etc.) now forward here. |
| `scripts/build/buildx.sh` | Configure Docker Buildx driver & cache (`check_buildx_version.sh`, etc. now wrap this) | `build/build_everything.sh`, manual | Consolidated version/node/setup helpers into one entry point. |
| `scripts/bootstrap/setup_mkdocs.sh` | Install MkDocs env | `build/run_doc_server.sh` | Similar pattern to other setup scripts. |
| `scripts/bootstrap/setup_onnxruntime.sh` | Download/configure ONNX Runtime dependencies | manual, ORT backend enablement | Shares env detection logic with llama. |
| `scripts/ops/setup_tls.sh` | Generate TLS assets for local stack | devops flows | Self-signed cert helper. |
| `scripts/bootstrap/install_cross_compiler.sh` | Apt-based install of cross compilers | cross builds, llama/bitnet setup | Largely referenced by arm build instructions. |
| `scripts/ops/setup_conky.sh` | Configure Conky dashboards | manual | Rarely used; candidate for optional extras. |
| `scripts/ops/harden_system_redis.sh` | Apply Redis hardening from `.env` | `bootstrap/quickstart.sh`, docs | Part of runtime ops but tightly coupled to bootstrap. |
| `scripts/bootstrap/setup_hf_cli.sh` | Install Hugging Face CLI | manual | Adjacent to model management. |
| `scripts/k3s/install_k3s.sh` | Install single-node k3s server | quickstart (`--k3s-prepare`), manual | Idempotent; reuses upstream installer. |
| `scripts/k3s/prepare_node.sh` | Prepare storage + registries for k3s | quickstart (`--k3s-prepare`) | Applies `deploy/k3s/storage-local.yaml`, updates `registries.yaml` when present. |

**Takeaway:** Bootstrap scripts handle environment provisioning but share duplicated installers, logging, and env detection that we can centralise.

### Quickstart Refactor Blueprint
_A hummingbird traces a tighter helix so new wings catch the breeze without delay._

The refactored quickstart suite breaks one monolithic script into composable phases that can be run independently or chained by a thin orchestrator.

- **Prepare** – validate the workstation, load `.env` files, surface missing system packages without invoking installers, and ensure voice/model metadata is recorded.
- **Build** – rebuild Go binaries or llama artifacts only when stamps indicate stale sources, otherwise reuse cached outputs and skip Redis provisioning by default.
- **Quick Tests** – execute `make test-quick` with llama tags under a timeout guard, emitting phase logs and stamps so unchanged trees avoid another sweep.
- **Quick Tests** – execute `make test-quick` (CGO disabled by default; add custom tags via `QUICK_TEST_TAGS=...`) so recompiles stay under a minute while still covering the curated Go suites.
- **Smoke Tests** – optional `make test-smoke` plus `scripts/test/run_tests.sh smoke`, launched only when explicitly requested.
- **Launch** – handoff to `./fluxibri up`, keeping the TUI outside the critical path unless the operator opts in.

Each phase accepts flags such as `--skip-prepare`, `--build`, `--tests=quick|smoke`, and `--launch`, allowing CI and humans to pick the minimal set they need while still sharing telemetry/state files under `logs/`.

**Takeaway:** Modular quickstart phases keep onboarding fast by default and still let power users stitch together full stack bring-up when required.

## Build & Test Ensemble
_A hummingbird beats its wings in steady cadence to forge the airflow._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/build/run_build.sh` | Consolidated build orchestrator (quickstart phases + docker bake) | CLI, CI, `install_stack` | Subcommands (`quickstart`, `build`, `docker`) replace ad-hoc wrappers. |
| `scripts/build/build_everything.sh` | Run full quickstart pipeline | CI, release engineers | Legacy entry point → delegates to `run_build.sh quickstart`. |
| `scripts/build/docker_build_and_push_all.sh` | Build/push Docker images | CI | Delegates to `run_build.sh docker`; honours TAG/REGISTRY hierarchy. |
| `scripts/build/cross_compile.sh` | Cross compile Go binaries | manual | Duplicates toolchain detection from quickstart. |
| `scripts/test/run_tests.sh` | Unified test harness (unit, smoke, quickstart smoke) | developers, CI smoke | Replaces multiple wrappers; forwards flags to specific suites. |
| `scripts/checks/run_go_tests.sh` | Execute Go test suites with tags | CI wrappers | Thin wrapper around `go test`. |
| `scripts/test_smoke.sh` | Extended smoke wrapper (`run_tests.sh extended-smoke`) | manual, CI smoke stage | Preserved for compatibility during transition. |
| `scripts/extras/run_vllm_benchmark.sh` | Benchmark alt backend | manual experiments | Requires curl/jq/bc. |
| `scripts/checks/staticcheck.sh` | Invoke staticcheck | pre-commit | Supports `--exclude` flag. |
| `scripts/checks/dev_precommit.sh` | Batch run lint/test targets | developer convenience | Wraps gofmt, staticcheck, go test. |
| `scripts/checks/test_fluxi_chain.sh` | Validate quickstart chain | manual | Calls llama setup in dry-run with stubs. |
| `scripts/build/verify_build.sh` | Ensure released assets exist | release QA | Could be part of CI suite. |
| `scripts/build/run_doc_server.sh` | Build docs and run mkdocs serve | docs authors | Mixes build & runtime tasks. |
| `scripts/build/build_llama_examples.sh` | Build example binaries | manual | Similar to llama setup; seldom run. |
| `scripts/build/update_llama.sh` | Pull latest llama.cpp and rebuild | maintainers | A thin wrapper around `bootstrap/setup_llama_cpp.sh`. |

**Takeaway:** Build/test scripts already orbit around a few orchestration hubs; consolidating shared env/bootstrap logic will reduce the number of bespoke wrappers.

## Operations & Runtime Helpers
_A hummingbird skims the canopy to keep every bloom in balance._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/ops/start_redis_stack.sh` | Launch Redis container or system service | `bootstrap/quickstart.sh`, devstack flows | Uses shared redis helpers; root wrapper preserved. |
| `scripts/ops/wait_for_redis.sh` | Health-check Redis endpoint | quickstart, tests, ops | Shares logging pattern with other waiters. |
| `scripts/redis_helpers.sh` | Common Redis helper functions | `check_prereqs.sh`, start scripts | Compatibility shim around `lib/redis.sh`. |
| `scripts/ops/cleanup_dev_stack.sh` | Stop dev stack processes | dev ops | Interacts with pid/state files created by CLI. |
| `scripts/ops/cleanup_registry.sh` | Remove local Docker registry data | manual | Single-purpose; candidate for ops bucket. |
| `scripts/ops/collect_env_info.sh` | Gather environment diagnostics | support | Consumes other helpers. |
| `scripts/ops/chaos_monkey.sh` | Kill random worker processes | experiments | Useful for resilience drills. |
| `scripts/debug_compose.sh` | Debug Docker Compose stacks | ops | Co-located with devstack tooling. |
| `scripts/ops/harden_system_redis.sh` | Apply Redis configs | quickstart | Uses shared redis helpers and runtime fallback. |
| `scripts/ops/mount_model_cache.sh` | Bind model cache volumes | ops | Works alongside devstack. |
| `scripts/ops/network.sh` | Network reachability monitoring (`net_check.sh` / `net_watch.sh` wrappers) | support | Provides `check` and `watch` subcommands with shared logging. |
| `scripts/ops/nfs_heal.sh` | Heal NFS mounts | ops experiments | Rare use. |
| `scripts/ops/rotate_logs.sh` | Manage log rotation | ops | Uses logrotate or gzip fallback. |
| `scripts/reset_repo_keep_models.sh` | Reset git repo without models | support | Danger script; needs gating. |
| `scripts/ops/raspi_sync.sh` | Deploy assets to Raspberry Pi | ops | Candidate for hardware-specific folder. |
| `scripts/ops/setup_conky.sh` | Install/start Conky monitor | ops | Optional desktop telemetry. |
| `scripts/ops/setup_fluxibri.sh` | Build images and start dev stack | ops | Wraps `fluxibri build`/`devstack`. |
| `scripts/ops/setup_tls.sh` | Generate local TLS certs | ops | Self-signed cert helper. |
| `scripts/ops/wait_for_docker.sh` | Wait for Docker daemon availability | support | Used by other ops scripts. |

**Takeaway:** Runtime helpers overlap heavily; centralising Redis, network, and log utilities into reusable libs plus grouping by lifecycle will clarify responsibilities.

## Diagnostics & Compliance
_A hummingbird listens for discordant notes among the leaves._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/health/check-system-health.sh` | Unified env/code/dependency health suite | developers, support | Replaces `doctor.sh`, `code-health-check.sh`, `dependency-health-monitor.sh`. |
| `scripts/checks/check_prereqs.sh` | Verify required services/binaries | quickstart, CI, doc flows | Uses shared redis helpers; root wrapper preserved. |
| `scripts/checks/check_go_version.sh` | Ensure Go version matches requirements | quickstart, smoke tests, benchmarks | Exposes functions other scripts source. |
| `scripts/checks/env_check.sh` / `scripts/checks/lib/env_check_common.sh` | Aggregate env sanity checks | support | Good candidate for further consolidation. |
| `scripts/checks/check_module_updates.sh` | Track Go module updates | maintainers | Could integrate into dev_precommit. |
| `scripts/checks/check_front_matter.sh` | Validate Markdown front matter | pre-commit | Already generic. |
| `scripts/checks/check_env_docs.sh` | Ensure env docs up to date | pre-commit | Works with docs. |
| `scripts/checks/check_llama_env.sh` | Verify llama artifacts | quickstart fallback, tests | Wraps the Go checker and rebuilds on failure. |
| `scripts/checks/check_quickstart_snippets.sh` | Validate doc snippets | pre-commit | Candidate for docs tooling folder. |
| `scripts/checks/check_symlinks.sh` | Ensure symlinks valid | pre-commit | Generic. |
| `scripts/checks/check_links.sh` | Markdown link check | docs CI | Possibly move to docs toolkit. |
| `scripts/build/buildx.sh` (`check` / `node` wrappers) | Buildx validation | build_everything | Consolidated version/node/setup helpers. |
| `scripts/checks/staticcheck.sh` | Invoke staticcheck | pre-commit | Supports optional `--exclude`. |
| `scripts/checks/shell_checklist.sh` | Guided env verification | support | Wraps check_prereqs. |
| `scripts/checks/dev_check.sh` | Quick health check harness | manual | Runs Redis smoke, tool checks, short Go suite. |
| `scripts/validate_nodes.go` | Validate worker nodes | ops | Only Go script; may live under tools/. |
| `scripts/testbin` | Test harness for go test env | go tooling | Might merge into go helpers. |
| `scripts/extras/git_cleanup_and_rebase.sh` | Git hygiene script | developers | Should be optional extras. |
| `scripts/checks/dev_precommit.sh` | Aggregates formatting/lints | developers | Lives across diagnostics/build. |

**Takeaway:** Diagnostics scripts mostly revolve around a few primitives (Go version, Redis, docs consistency); consolidating these primitives into reusable libraries will shrink the surface area.

## Utilities & Experiments
_A hummingbird flits through side gardens to sample future nectar._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/extras/fetch_datasets.sh` | Download benchmark datasets | research | Lives in extras; keeps local samples in sync. |
| `scripts/extras/benchmark_tokens.sh` | Measure worker throughput via gRPC | ops/benchmarks | Wraps `cmd/benchmark_tokens`. |
| `scripts/extras/run_vllm_benchmark.sh` | Benchmark a vLLM HTTP endpoint | experiments | Requires curl/jq/bc; reports tokens/sec. |
| `scripts/extras/run_small_model.sh` | Launch llama-cli with the small model | manual | Helpful smoke test for local builds. |
| `scripts/convert-static-textures.mjs` | Convert UI assets | UI pipeline | Node-based; unique runtime. |
| `scripts/ops/harden_system_redis.sh` | Apply Redis configs | quickstart | Uses shared redis helpers and runtime fallback. |
| `scripts/mise_silence.sh` | Suppress mise warnings | sourced by many scripts | Now a compatibility shim that forwards to `lib/common.sh`. |
| `scripts/sudo_prompt.sh` | Standardise sudo prompts | multiple scripts | Shim that delegates to `lib/common.sh` (`flux_require_sudo`). |
| `scripts/ops/nfs_heal.sh` | Heal NFS mounts | ops experiments | Rare use. |
| `scripts/ops/rotate_logs.sh` | Manage log rotation | ops | Already listed above but straddles categories. |
| `scripts/build/update_llama.sh` | Pull & rebuild llama | maintainers | Already in build ensemble. |
| `scripts/build/run_doc_server.sh` | Serve docs | docs authors | Already referenced elsewhere. |

**Takeaway:** Utility scripts either become shared libraries (mise, sudo, redis) or belong in specialised subdirectories to keep the root tidy.

## Current Script Consolidation Findings

### Wrapper Script Pattern (HIGH PRIORITY)
Multiple scripts in `scripts/` are thin wrappers that delegate to subdirectories:

**Root-level Wrappers to Consolidate:**
- `scripts/quickstart.sh` → `scripts/bootstrap/quickstart.sh`
- `scripts/check_prereqs.sh` → `scripts/checks/check_prereqs.sh`
- `scripts/dev_check.sh` → `scripts/checks/dev_check.sh`
- `scripts/run_go_tests.sh` → `scripts/checks/run_go_tests.sh`
- `scripts/setup_llama_cpp.sh` → `scripts/bootstrap/setup_llama_cpp.sh`
- `scripts/mise_silence.sh` → Redirects to `scripts/lib/common.sh`

### Duplicate/Redundant Scripts

**Scripts to Archive Immediately:**
- `scripts/quickstart.sh.bak` - Obsolete backup file
- `scripts/build_linter.sh` - Superseded by `build_linter_robust.sh`

**Redundant Environment Checkers:**
- `scripts/check_prereqs.sh` vs `scripts/checks/check_prereqs.sh` - Keep more comprehensive
- `scripts/dev_check.sh` vs `scripts/checks/dev_check.sh` - Consolidate functionality

**Duplicate Build Scripts:**
- `scripts/build/build_everything.sh` - Overlaps with `bootstrap/quickstart.sh`
- `scripts/setup_fluxibri.sh` - Duplicates devstack functionality

## Recommended Consolidation Actions

### Phase 1: Immediate Cleanup ✅ COMPLETED
- ✅ Archive `scripts/quickstart.sh.bak` (backup file)
- ✅ Archive `scripts/build_linter.sh` (redundant)
- ✅ Remove root-level wrapper scripts, update docs to reference subdirectories
- ✅ Consolidate duplicate environment checking scripts

### Phase 2: Reorganization
- Move remaining root-level scripts into appropriate subdirectories:
  - Bootstrap setup → `scripts/bootstrap/`
  - Validation/testing → `scripts/checks/`
  - Operations → `scripts/ops/`
  - Utilities → `scripts/extras/`
- Create clear separation: bootstrap/, checks/, ops/, tools/

### Phase 3: Documentation
- ✅ Update Script Atlas with current state and consolidation plan
- ⚠️ **URGENT**: Add Script Atlas reference to root README.md

## Refactor Flight Plan
_A hummingbird sketches a new spiral, keeping airflow smooth for the flock._

1. **Document & tag** – Move this atlas into the docs nav and keep it updated; treat categories as the future directory structure.
2. **Shared library (done)** – `scripts/lib/common.sh` centralises logging, sudo prompts, env loading, and mise silencing; `scripts/lib/redis.sh` exposes container helpers while legacy shims forward to the new APIs.
3. **Restructure directories** – Split `scripts/` into `bootstrap/`, `build/`, `ops/`, `checks/`, and `extras/`, leaving thin entry points in the root (or updating docs to the new paths).
4. **Collapse wrappers** – Merge single-purpose wrappers (e.g., buildx checks, net checks) into multi-mode commands with subcommands or flags.
5. **Promote CLI equivalents** – Where Go already exposes the functionality (e.g., `fluxibri check`), migrate shell scripts into CLI subcommands to reduce Bash surface area.
6. **Sunset unused items** – Track usage via `rg`/CI; archive or delete scripts without references or with better replacements.

**Takeaway:** A staged refactor—library first, then directory reshuffle, then wrapper consolidation—avoids breaking consumer workflows while moving toward DRY/KISS.

## Next Steps
_A hummingbird loops back to guide the team toward the next bloom._

- Socialise the proposed directory structure (shared library already merged) with the team (PR / RFC referencing this atlas).
- Time-box implementation into sprints: migrate bootstrap scripts into subdirectories next, then apply the pattern to build/test, finally ops/diagnostics.
- Update quickstart and docs after each batch to keep onboarding smooth; run full test matrix after every major shuffle.

**Takeaway:** Align on the roadmap, deliver changes in controlled batches, and keep the documentation in lockstep.
