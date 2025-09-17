---
title: Script Atlas
summary: Overview of Fluxibri shell helpers and the proposed consolidation plan.
updated: 2025-09-17
---
_A hummingbird hovers high to chart the grove before diving in._

# Script Atlas

Fluxibri's shell helpers grew organically to cover bootstrap, build, and day-two operations. This atlas outlines how the pieces fit today and sketches the path toward a leaner toolkit.

## Bootstrap Family
_A bright trill rallies the nestlings for launch._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/quickstart.sh` | Full developer provisioning (modules, llama.cpp, Redis, tests) | Direct CLI, docs, CI smoke; calls `install_go_local.sh`, `setup_llama_cpp.sh`, `start_redis_stack.sh`, `run_smoke_tests.sh` | Primary onboarding path; mixes provisioning, build, and verification logic. |
| `scripts/setup_llama_cpp.sh` | Build/install llama.cpp archives & pkg-config data | `quickstart.sh`, `build_everything.sh`, manual | Now exports selected LTO/OpenMP flags; contains reusable logging/env helpers. |
| `scripts/install_go_local.sh` | Install pinned Go toolchain when system lacks required version | `quickstart.sh`, `run_smoke_tests.sh`, docs | Assumes sudo when necessary; overlaps with `check_go_version.sh`. |
| `scripts/setup_fluxibri.sh` | Convenience wrapper to build images and launch dev stack | power users; calls `docker_build_and_push_all.sh`, `start_redis_stack.sh` | Duplicates parts of quickstart/devstack pipeline. |
| `scripts/setup_bitnet.sh` | Build BitNet helper libs | Optional flows when `FLUXIBRI_BACKEND=bitnet` | Shares cross-compilation logic with llama setup. |
| `scripts/setup_buildx_builder.sh` | Configure Docker Buildx driver & cache | `build_everything.sh`, manual | Could become generic build helper. |
| `scripts/setup_mkdocs.sh` | Install MkDocs env | `run_doc_server.sh` | Similar pattern to other setup scripts. |
| `scripts/setup_onnxruntime.sh` | Download/configure ONNX Runtime dependencies | manual, automation when enabling ORT backend | Shares env detection logic with llama. |
| `scripts/setup_tls.sh` | Generate TLS assets for local stack | devops flows | Could live in ops bucket. |
| `scripts/install_cross_compiler.sh` | Apt-based install of cross compilers | cross builds, `setup_llama_cpp.sh` docs | Largely referenced by arm build instructions. |
| `scripts/setup_conky.sh` | Configure Conky dashboards | manual | Rarely used; candidate for optional extras. |
| `scripts/harden_system_redis.sh` | Apply Redis hardening from `.env` | `quickstart.sh`, docs | Part of runtime ops but tightly coupled to bootstrap. |
| `scripts/setup_hf_cli.sh` | Install Hugging Face CLI | manual | Adjacent to model management. |
| `scripts/setup_tls.sh` | Generate TLS certificates for dev services | manual | Could relocate to `scripts/ops/`. |

**Takeaway:** Bootstrap scripts handle environment provisioning but share duplicated installers, logging, and env detection that we can centralise.

## Build & Test Ensemble
_A hummingbird beats its wings in steady cadence to forge the airflow._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/build_everything.sh` | End-to-end build of binaries, images, llama libs | CI, release engineers; calls `setup_buildx_builder.sh`, `setup_llama_cpp.sh`, `docker_build_and_push_all.sh` | Acts as orchestration hub for build stage. |
| `scripts/docker_build_and_push_all.sh` | Build/push Docker images | CI | Shares env handling with build_everything. |
| `scripts/cross_compile.sh` | Cross compile Go binaries | manual | Duplicates toolchain detection from quickstart. |
| `scripts/run_go_tests.sh` | Execute Go test suites with tags | CI wrappers | Thin wrapper around `go test`. |
| `scripts/run_smoke_tests.sh` | Launch targeted smoke tests | `quickstart.sh`, CI | Sources `check_go_version.sh`; orchestrates CLI commands. |
| `scripts/run_fluxi_chain.sh` | Multi-stage pipeline test | manual regression | Relies on llama setup; heavy user of env helpers. |
| `scripts/run_vllm_benchmark.sh` | Benchmark alt backend | manual experiments | Rare; candidate to rehome under `experiments/`. |
| `scripts/staticcheck.sh` | Invoke staticcheck | pre-commit | Could fold into `dev_precommit.sh`. |
| `scripts/dev_precommit.sh` | Batch run lint/test targets | developer convenience | Wraps gofmt, staticcheck, go test. |
| `scripts/test_fluxi_chain.sh` | Validate quickstart chain | manual | Calls llama setup in dry-run. |
| `scripts/verify_build.sh` | Ensure released assets exist | release QA | Could be part of CI suite. |
| `scripts/run_doc_server.sh` | Build docs and run mkdocs serve | docs authors | Mixes build & runtime tasks. |
| `scripts/benchmark_tokens.sh` | Quick performance benchmark | manual | Shares `check_go_version.sh`. |
| `scripts/build_llama_examples.sh` | Build example binaries | manual | Similar to llama setup; seldom run. |
| `scripts/update_llama.sh` | Pull latest llama.cpp and rebuild | maintainers | A thin wrapper around `setup_llama_cpp.sh`. |

**Takeaway:** Build/test scripts already orbit around a few orchestration hubs; consolidating shared env/bootstrap logic will reduce the number of bespoke wrappers.

## Operations & Runtime Helpers
_A hummingbird skims the canopy to keep every bloom in balance._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/start_redis_stack.sh` | Launch Redis container or system service | `quickstart.sh`, devstack flows | Uses `redis_helpers.sh`. |
| `scripts/wait_for_redis.sh` | Health-check Redis endpoint | quickstart, tests, ops | Shares logging pattern with other waiters. |
| `scripts/redis_helpers.sh` | Common Redis helper functions | `check_prereqs.sh`, start scripts | Compatibility shim around `lib/redis.sh`. |
| `scripts/cleanup_dev_stack.sh` | Stop dev stack processes | dev ops | Interacts with pid/state files created by CLI. |
| `scripts/cleanup_registry.sh` | Remove local Docker registry data | manual | Single-purpose; candidate for ops bucket. |
| `scripts/rotate_logs.sh` | Rotate Fluxibri logs | ops | Could merge into log maintenance suite. |
| `scripts/collect_env_info.sh` | Gather environment diagnostics | support | Consumes other helpers. |
| `scripts/net_check.sh` / `scripts/net_watch.sh` | Network reachability monitoring | support | Share logic; can be merged into one script with modes. |
| `scripts/mount_model_cache.sh` | Bind model cache volumes | ops | Works alongside devstack. |
| `scripts/reset_repo_keep_models.sh` | Reset git repo without models | support | Danger script; needs gating. |
| `scripts/run_small_model.sh` | Launch lightweight model for manual smoke | manual | Wraps CLI commands. |
| `scripts/run_doc_server.sh` | Start docs server | docs authors | Lives between build & ops. |
| `scripts/debug_compose.sh` | Debug docker-compose stacks | ops | Should co-locate with devstack tooling. |
| `scripts/dev_check.sh` | Quick health check harness | manual | Calls CLI, tests, env checks. |
| `scripts/rotate_logs.sh` | Manage log rotation | ops | Could join maintenance suite. |
| `scripts/raspi_sync.sh` | Deploy assets to Raspberry Pi | ops | Candidate for hardware-specific folder. |

**Takeaway:** Runtime helpers overlap heavily; centralising Redis, network, and log utilities into reusable libs plus grouping by lifecycle will clarify responsibilities.

## Diagnostics & Compliance
_A hummingbird listens for discordant notes among the leaves._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/check_prereqs.sh` | Verify required services/binaries | quickstart, CI, doc flows | Sources `redis_helpers.sh`; outputs actionable hints. |
| `scripts/check_go_version.sh` | Ensure Go version matches requirements | quickstart, smoke tests, benchmarks | Exposes functions other scripts source. |
| `scripts/env_check.sh` / `scripts/env_check_common.sh` | Aggregate env sanity checks | support | Good candidate for shared library. |
| `scripts/check_module_updates.sh` | Track Go module updates | maintainers | Could integrate into dev_precommit. |
| `scripts/check_front_matter.sh` | Validate Markdown front matter | pre-commit | Already generic. |
| `scripts/check_env_docs.sh` | Ensure env docs up to date | pre-commit | Works with docs. |
| `scripts/check_llama_env.sh` | Verify llama artifacts | quickstart fallback, tests | Could become subcommand instead of standalone script. |
| `scripts/check_quickstart_snippets.sh` | Validate doc snippets | pre-commit | Candidate for docs tooling folder. |
| `scripts/check_symlinks.sh` | Ensure symlinks valid | pre-commit | Generic. |
| `scripts/check_links.sh` | Markdown link check | docs CI | Possibly move to docs toolkit. |
| `scripts/check_buildx_version.sh` / `check_buildx_node.sh` | Buildx validation | build_everything | Could merge. |
| `scripts/shell_checklist.sh` | Guided env verification | support | Wraps check_prereqs. |
| `scripts/validate_nodes.go` | Validate worker nodes | ops | Only Go script; may live under tools/. |
| `scripts/testbin` | Test harness for go test env | go tooling | Might merge into go helpers. |
| `scripts/git_cleanup_and_rebase.sh` | Git hygiene script | developers | Should be optional extras. |
| `scripts/dev_precommit.sh` | Aggregates formatting/lints | developers | Lives across diagnostics/build. |

**Takeaway:** Diagnostics scripts mostly revolve around a few primitives (Go version, Redis, docs consistency); consolidating these primitives into reusable libraries will shrink the surface area.

## Utilities & Experiments
_A hummingbird flits through side gardens to sample future nectar._

| Script | Responsibility | Invoked by / Depends on | Notes |
| --- | --- | --- | --- |
| `scripts/fetch_datasets.sh` | Download benchmark datasets | research | Could move under `data/`. |
| `scripts/convert-static-textures.mjs` | Convert UI assets | UI pipeline | Node-based; unique runtime. |
| `scripts/harden_system_redis.sh` | Apply Redis configs | quickstart | Could be folded into unified redis module. |
| `scripts/mise_silence.sh` | Suppress mise warnings | sourced by many scripts | Now a compatibility shim that forwards to `lib/common.sh`. |
| `scripts/sudo_prompt.sh` | Standardise sudo prompts | multiple scripts | Shim that delegates to `lib/common.sh` (`flux_require_sudo`). |
| `scripts/nfs_heal.sh` | Heal NFS mounts | ops experiments | Rare use. |
| `scripts/rotate_logs.sh` | Manage log rotation | ops | Already listed above but straddles categories. |
| `scripts/update_llama.sh` | Pull & rebuild llama | maintainers | Already in build ensemble. |
| `scripts/run_doc_server.sh` | Serve docs | docs authors | Already referenced elsewhere. |

**Takeaway:** Utility scripts either become shared libraries (mise, sudo, redis) or belong in specialised subdirectories to keep the root tidy.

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
