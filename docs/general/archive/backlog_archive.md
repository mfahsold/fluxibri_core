---
title: Backlog Archive
summary: Completed backlog items moved from the main list.
updated: 2026-10-08
---

Older backlog entries are preserved here to keep the main backlog lean.
For modern usage see [CLI Quickstart](../technical/guides/CLI_Quickstart.md) which explains `fluxibri devstack`.

### Legacy llama.cpp setup (archived 2026-10-08)
The old guide instructed contributors to run `scripts/setup_llama_cpp.sh` manually:

```bash
scripts/setup_llama_cpp.sh --verbose
```

It built `libllama.a` and ensured submodules were initialised. This workflow is now replaced by `scripts/fluxi.sh build`, but the snippet remains for historical reference.

### Backlog cleanup 2026-10-08
  - ✔ Add `.env` variables `MULTIMODAL_MODEL_REPO` and `LLAMA_SERVER_MODEL`.
  - ✔ Split guides into beginner and advanced tracks so new users only see the minimal steps required. Added `technical/guides/README.md` for orientation.
  - ✔ Short pointer to [Xgo Cross Compile](../../technical/guides/Xgo_Cross_Compile.md) so newcomers find cross-platform build steps quickly.
  - ✔ `fluxi up` now picks free ports for the orchestrator and retriever. Set `ORCHESTRATOR_GRPC_PORT` or `RETRIEVER_PORT` to override. See the [Retriever guide](../../technical/guides/Retriever.md) for details.
  - ✔ Added examples for using a remote registry such as GHCR with authentication.
  - ✔ Note IPv6 issues: buildx may fail pushing to `localhost`. Document using `127.0.0.1` and add a check in `build_everything.sh`.
  - ✔ Enable Buildx layer caching via `.buildx-cache` to speed up repeated builds.
  - ✔ `CACHE_DIR` overrides the cache location so multiple projects can share it.
  - ✔ `build_everything.sh` runs `go vet` and `staticcheck` by default. Set `RUN_TESTS=1` to execute the Go tests.
  - ✔ Added `test_fluxi_chain.sh` for a dry-run check of `fluxibri up` so script regressions surface early.
  - ✔ Added `fluxi.sh deinstall` to wipe BuildKit caches and reset Docker.
  - ✔ Unified environment variable name to LLAMA_SERVER_ENDPOINT.
  - ✔ Reimplemented `scripts/gen_doc_index.py`, `hardware_inventory.py`, `osv_scan.py` and `download_models_env.py` in Go.
  - ✔ Removed Python test suite and the generated gRPC stubs. Go tests now cover all scenarios.
  - ✔ Convert `tests/` to use Go's testing package and drop pytest. Introduce [Testify](https://github.com/stretchr/testify) for assertions.
  - ✔ Remove `poetry` and clean up Python config once all code is ported.
  - ✔ Explore structured logging with [Zap](https://github.com/uber-go/zap) and keep the standard library as fallback.
  - ✔ Introduce [Testify](https://github.com/stretchr/testify) for new Go tests to reduce boilerplate.
  - ✔ Document the existing Cobra CLI and Go-Redis integration for contributors.
  - ✔ Add integration tests for the Go retriever service using a real Redis setup
  - ✔ The environment now starts correctly. The `exec` command in dev_stack.sh passes `GOTOOLCHAIN` via `env`, fixing the previous build failure.
  - ✔ Extended System Requirements with verification commands for each prerequisite.
  - ✔ Consolidated Quickstart into its own guide for easier onboarding.
  - ✔ Integrate `go test ./...` into `scripts/build_everything.sh` for automated verification before multi-arch builds.
  - ✔ Added `ActiveSince` RPC to the NodeRegistry service and documented usage.
  - ✔ Add a pre-commit hook that checks Markdown files for English text, skipping `docs/business/nerdtime`.
  - ✔ Document Conky setup and add a helper script for Raspberry Pi nodes.
  - ✔ Refine Conky config to auto-detect network interfaces and show battery stats.
  - ✔ Conky writes metrics to /tmp/fluxi_metrics.json for the orchestrator.
  - ✔ NodeRegistry now hot-reloads `nodes.yaml` when modified and logs each reload.
  - ✔ Invalid IP or MAC addresses are logged with the file path when loading `nodes.yaml`.
  - ✔ Remove Python energy manager tests after migrating functionality to Go
  - ✔ Remove remaining references to the old `fluxibri.energy` package from Python tests
  - ✔ Consolidate marketing notes into a single playbook, removing duplicate unique selling points and logo docs.
  - ✔ Add a **Projects** section in the documentation navigation and move Nerdtime under it.
  - ✔ Document independent offline-LLM startups like Ollama, LocalAI and GPT4All for comparison.
  - ✔ Document a consistent reference style for web citations.
  - ✔ Added `scripts/make_citation.sh` to fetch snippets and generate IDs. (removed in July 2025 in favor of plain `curl` and direct URLs)
  - ✔ Extended smoke test guide with docs_index check and note that images are unnecessary before running.
  - ✔ Create Instagram carousel text snippets from the German draft.
  - ✔ Remove the German draft after migrating its key points.
  - ✔ Added `scripts/validate_nodes.go` to check `infra/nodes.yaml` for duplicate IP or MAC entries before deploying.
  - ✔ Document cross-compiling with [xgo](https://github.com/karalabe/xgo#readme) so Go binaries build for ARM64 on x86 hosts. Added [Xgo_Cross_Compile.md](../../technical/guides/Xgo_Cross_Compile.md).
  - ✔ FreeBSD cross builds documented. See [FreeBSD Builds](../../technical/guides/Xgo_Cross_Compile.md#5-freebsd-builds) for the toolchain and target triple.
  - ✔ Provide an example `ENG_PV_FORECAST_URL` using OpenWeatherMap's Solar Radiation API and document the JSON fields.
  - ✔ Add `ENG_TARIFF_URL` and price thresholds to control the mode based on dynamic electricity rates.
  - ✔ Schedule periodic hardware inventory updates via `go run ./cmd/hardware_inventory` on each node.
  - ✔ Prototype a scheduler that selects workers based on the stored hardware information.
  - ✔ Documented the scheduler concept and explored weighted scoring for GPU and memory.
  - ✔ The simple worker now defaults to `runtime.NumCPU()` threads when `WORKER_THREADS` is unset.
  - ✔ Add a pre-flight check to dev_stack.sh to verify Go is installed and provide guidance if missing. `fluxibri up` now aborts early when `go` is unavailable.
  - ✔ Removed the `poetry` pre-flight check from `dev_stack.sh` since documentation generation no longer depends on Python tooling.
  - ✔ dev_stack.sh now checks `SMALL_MODEL_PATH` and `BIG_MODEL_PATH` and aborts when the models are missing.
  - ✔ Create helper script `download_models_env.py` to fetch models defined in `.env` (now `./fluxibri model env`).
  - ✔ dev_stack.sh lädt jetzt `.env` automatisch, wenn vorhanden.
  - ✔ cleanup_dev_stack.sh beendet verwaiste Prozesse, bevor der Stack neu startet.
  - ✔ Evaluated **Gemma-3n E2B** as the default micro worker model. The 2 GB GGUF is stable. Benchmarks and further quantisation tests are pending.
  - ✔ Document the llama.cpp API change (llama_load_model_from_file + llama_new_context_with_model) and update the Go bindings accordingly.
  - ✔ Add a Makefile target that rebuilds libllama.a after pulling the updated submodule.
  - ✔ Add `verify_models.py` to check SHA256 sums of downloaded GGUF files.
  - ✔ `run_everything.sh` now triggers `./fluxibri model env` when models are missing. Private repositories still require `HF_TOKEN` in `.env`. The script aborts with a clear message if the download fails.
  - ✔ dev_stack.sh builds `libllama.a` when missing and exports `CGO_LDFLAGS` automatically.
  - ✔ dev_stack.sh validates the GGUF header and aborts when the model architecture is unknown.
  - ✔ dev_stack.sh fetches `llama.cpp` automatically before verifying models.
  - ✔ fluxi.sh build fetches `llama.cpp` and copies `common.h` when missing so local builds work offline.
  - ✔ run_everything.sh verifies model SHA256 sums after each download so corrupt files fail fast.
  - ✔ fetch_llama_cpp.sh verifies snapshot SHA256 when `LLAMA_CPP_SHA256` is set.
  - ✔ setup_redisearch.sh validates `redisearch.so` via `REDISEARCH_SHA256`.
  - ✔ Fix dev_stack.sh so `setup_rs_index` runs after Redis starts. The current order fails with `connection refused` and leaves retrieval empty.
  - ✔ Created `check_rs_index.sh` with a basic Redis check to verify the `emb_idx` schema after Redis starts. Mentioned in the Troubleshooting guide.
  - ✔ Unified `llama_compat.go` as the single CGO wrapper and added Make targets `test-binding`, `static`, `orchestrator-tests` and `smoke` for local checks.
  - ✔ Mention `SMALL_MODEL_REPO` and `BIG_MODEL_REPO` variables in the Quickstart.
  - ✔ Outline gRPC backchannel loops in the docs and finalise a minimal Go stub for dynamic context requests. See [Backchannel How-To](../../technical/concepts/Backchannel.md) and roadmap task **CTX-18**.
  - ✔ Prototype the Ragnarök benchmark to evaluate retrieval and generation quality reproducibly. Documented usage in [Ragnarok_Benchmark.md](../../technical/guides/Ragnarok_Benchmark.md).
  - ✔ Initial Sponge adapter stub so conversation memory can be stored via the Memvid backend. The older `FileAdapter` remains for generic usage and will be merged once write support is implemented.
  - ✔ Micro worker for Raspberry Pi 4 that runs 4‑bit models and integrates via Docker routing.
  - ✔ Document using a network share for model files and show `mount_model_cache.sh` mounting the share.
  - ✔ Installer now defaults to `/mnt/fluxibri-models` when MODEL_CACHE is unset.
  - ✔ `mount_model_cache.sh` now creates the mountpoint with `sudo` when needed.
  - ✔ `mount_model_cache.sh` logs actions with timestamps in `logs/mount_cache.log`.
  - ✔ Provide a Chaos-Monkey cron example that kills random workers to test resilience. The service now uses `scripts/chaos_monkey.sh` (see [tests/README.md](../../technical/tests/README.md))
  - ✔ Document how to run `go run ./cmd/osv_scan` so developers can check third-party dependencies with [OSV-Scanner](https://github.com/google/osv-scanner). The tool writes `osv-report.json` for further analysis.
  - ✔ Add a short note in the CLI Quickstart explaining how to enable the gRPC backchannel with `ENABLE_BACKCHANNEL=true` and how to trigger a context request.
  - ✔ Document troubleshooting in the CLI Quickstart: rerun `setup_rs_index` when the retriever logs "Unknown Index name" and set `PROM_PORT` to avoid metrics port clashes in the API server.
  - ✔ Summarised the Kolibri/Fluxkompensator theme in a "Brand Vision" doc and adopted the playful tone across README and guides.
  - ✔ Create a stub web interface as its own service. The UI runs locally and stays isolated from other components. Provides basic start/stop endpoints and a placeholder page.
  - ✔ Outline minimal functions for the local web interface: start/stop the stack, load model weights and show basic service status.
  - ✔ Reused the neon "Nerdtime 1" color palette for a consistent mood and adapted the docs theme to the Fluxibri colours.
  - ✔ Flesh out the retro design in the web UI with a simple header and accent colour. Include a placeholder logo slot so the interface is ready once graphics are available.
  - ✔ Draft the Fluxibri logo: a tech-inspired neon hummingbird that looks friendly and helpful.
  - ✔ Link `fluxibri up` with the web UI service via the `--webui` flag or run `go run ./cmd/webui` after startup.
  - ✔ Warn when `ko` or `k3s` are missing in `bootstrap_worker_node.sh` so admins know which tools still need manual installation.
  - ✔ Detect the Hugging Face token saved by `huggingface-cli login` so `./fluxibri model env` works without setting `HF_TOKEN` manually.
  - ✔ Convert existing binary test data to a text-based format like Base64 so repository diffs remain reviewable.
  - ✔ Document advanced Git LFS options such as `GIT_LFS_SKIP_SMUDGE` and pruning commands for large repositories. See [Git LFS Tips](../../technical/guides/Git_LFS_Tips.md)
  - ✔ Add troubleshooting notes about CPU flags and "illegal instruction" errors when building for different architectures.
  - ✔ Documented CPU/GPU interplay. Energy-aware scheduling is now integrated into the Energy Manager.
  - ✔ Energy mode can be overridden via gRPC. The scheduler switches between CPU and GPU workers accordingly; see [Energy Manager](../../technical/concepts/EnergyManager.md#manual-override-via-rpc).
  - ✔ Basic ONNX runtime backend added (build tag `onnx`); capture INT4 benchmarks later. See [ONNX Runtime INT4](../../technical/concepts/ONNX_Runtime_Notes.md).
  - ✔ `worker_small` supports a `--backend` flag to override `FLUXIBRI_BACKEND` at startup.
