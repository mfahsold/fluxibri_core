---
title: Backlog
summary: Collection of pending documentation tasks and ideas.

updated: 2026-10-07
---

# Backlog

*A nimble hummingbird flits across ideas, pausing where we should focus next.*

This backlog collects ideas that have not yet been prioritized.
- 🚨 Strategy Personalities Emerge Once LLMs Meet Punishment And Reward
- 🧠 Andrej Karpathy posts on writing code, write like bacteria, share code without friction.
- 📢 Kyutai Labs open-sourced Kyutai TTS, a text-to-speech model designed for fast, real-time use
## Sprint Focus (2026 Revised)
| Sprint | Tech / Org Focus | Output |
|-------|------------------|--------|
| S-1 | **Energy-Manager v0.3** & Quantised LLM demo | First public kit image |
| S-2 | **Design A1-A7** graphics & firmware OTA | Visual deck + signed build |
| S-3 | **Pilot portal** + basic member voting app | Self-onboarding beta |
| S-4 | **Security audit** & RL-scheduler PoC | Hardened stack draft |


This file collects open ideas for improving the documentation structure.
 - **P0:** Evaluate `llama-server` for multimodal processing and outline a migration plan (#12898, #13012, #13141).
  - Update submodule to include libmtmd and build `llama-server`.
  - Remove deprecated LLaVA patches and libs.
  - Extend `setup_llama_cpp.sh` to compile the server binaries.
  - `fluxibri pull` also downloads `mmproj` files for vision models.
  - Add `.env` variables `MULTIMODAL_MODEL_REPO` and `LLAMA_SERVER_MODEL`.
  - Optionally start `llama-server` via `scripts/fluxi.sh up` when `FLUXIBRI_BACKEND=llama-server`.
  - Pipeline sends Base64 images in user messages and warns if no vision backend.
  - Include a vision test model in CI and document the setup under "Bilder verstehen".

 - ✔ Split guides into beginner and advanced tracks so new users only see the minimal steps required. Added `technical/guides/README.md` for orientation.
 - ✔ Short pointer to [Xgo Cross Compile](../technical/guides/Xgo_Cross_Compile.md) so newcomers find cross-platform build steps quickly.
 - **Done:** `run_everything.sh` checks prerequisites and prints missing tools.
- **Done:** Added `scripts/run_everything.sh` to wrap `fluxi up`. This simplifies the quickstart after building the images.
 - ✔ `fluxi up` now picks free ports for the orchestrator and retriever. Set `ORCHESTRATOR_GRPC_PORT` or `RETRIEVER_PORT` to override. See the [Retriever guide](../technical/guides/Retriever.md) for details.
- **Done:** Documented the Compose profiles in more detail for common development workflows.
- ✔ Added examples for using a remote registry such as GHCR with authentication.
- Hold a short team session each month to prune completed tasks and archive stale entries.
- **Done:** Formalised commit message rules in the docs and referenced them from CONTRIBUTING. See [Commit Guidelines](../contributing/Commit_Guidelines.md).
- ✔ Note IPv6 issues: buildx may fail pushing to `localhost`. Document using `127.0.0.1` and add a check in `build_everything.sh`.
- Document that the Buildx builder needs `--driver-opt network=host` to reach a local registry. Place this note right after the IPv6 workaround so developers spot it quickly.
- ✔ Enable Buildx layer caching via `.buildx-cache` to speed up repeated builds.
- ✔ `CACHE_DIR` overrides the cache location so multiple projects can share it.
- ✔ `build_everything.sh` runs `go vet` and `staticcheck` by default. Set `RUN_TESTS=1` to execute the Go tests.
- ✔ Added `test_fluxi_chain.sh` for a dry-run check of `fluxi up` so script regressions surface early.
- ✔ Added `fluxi.sh deinstall` to wipe BuildKit caches and reset Docker.
- ✔ Unified environment variable name to LLAMA_SERVER_ENDPOINT.
- Plan restructure of outreach docs with AI-service trends and plug-in diagrams.
- Collect edge AI benchmarks (Wevolver report and LLM-Pi study) for marketing.
- Keep `SRS.md` updated as features evolve; review quarterly.
- Maintain `Feasibility.md` with budget revisions each release cycle.

- **High Priority:** Remove remaining Python dependencies and migrate helper scripts and tests to Go.

  - ✔ Reimplemented `scripts/gen_doc_index.py`, `hardware_inventory.py`, `osv_scan.py` and `download_models_env.py` in Go.
    - `gen_doc_index` is now a Cobra command with flags for docs directory, output file and concurrency.
    - `hardware_inventory` already exists in Go and gains a flag to output YAML.
    - `osv_scan` wraps [`osv-scanner`](https://github.com/google/osv-scanner), summarises vulnerabilities and stores reports under `osv-report.json`.
    - `./fluxibri model env` clones Hugging Face repos via `git`, loads variables from `.env` and now searches subfolders for model files when linking.
  - ✔ Removed Python test suite and the generated gRPC stubs. Go tests now cover all scenarios.
  - ✔ Convert `tests/` to use Go's testing package and drop pytest. Introduce [Testify](https://github.com/stretchr/testify) for assertions.
  - ✔ Remove `poetry` and clean up Python config once all code is ported.

- ✔ Explore structured logging with [Zap](https://github.com/uber-go/zap) and keep the standard library as fallback.
- Implement per-request correlation IDs and document forwarding logs to a local Loki stack.
- Provide a small Loki + Promtail compose setup so each service can push logs to
  a central container during development.
  - ✔ Introduce [Testify](https://github.com/stretchr/testify) for new Go tests to reduce boilerplate.
- ✔ Document the existing Cobra CLI and Go-Redis integration for contributors.
- ✔ Add integration tests for the Go retriever service using a real Redis setup
- Provide a smoke test for `run_everything.sh --build-images` that verifies the
  stack responds to a basic gRPC health check once models are present.

**High Priority:** Run the manual smoke tests from `docs/technical/guides/SmokeTests.md`
with `scripts/run_smoke_tests.sh` to confirm the stack works end-to-end.
✔ The environment now starts correctly. The `exec` command in
  `dev_startup.sh` passes `GOTOOLCHAIN` via `env`, fixing the previous
  build failure.

- ✔ Extended System Requirements with verification commands for each prerequisite.
- ✔ Consolidated Quickstart into its own guide for easier onboarding.
- ✔ Integrate `go test ./...` into `scripts/build_everything.sh` for automated
  verification before multi-arch builds.
- ✔ Added `ActiveSince` RPC to the NodeRegistry service and documented usage.
- ✔ Add a pre-commit hook that checks Markdown files for English text, skipping `docs/business/nerdtime`.


### Tooling

- ✔ `build_everything.sh` now runs `go vet` and `staticcheck`. The Go tests run only when `RUN_TESTS=1` and the build aborts if any check fails.
- Integrate `scripts/check_symlinks.sh` into CI to prevent broken docs links.
- ✔ Document Conky setup and add a helper script for Raspberry Pi nodes.
- ✔ Refine Conky config to auto-detect network interfaces and show battery stats.
- ✔ Conky writes metrics to /tmp/fluxi_metrics.json for the orchestrator.

- Auto-heal NFS mounts via `nfs_heal.sh` and a 5‑minute systemd timer.
- Summarise `net_watch.log` failures into Prometheus metrics.
  ```go
  // daily job pseudocode
  counts := collect("logs/net_watch.log")
  for host, total := range counts {
      fmt.Printf("network_failures{host=\"%s\"} %d\n", host, total)
  }
  ```
### Orchestrator

- ✔ NodeRegistry now hot-reloads `nodes.yaml` when modified and logs each reload.
- ✔ Invalid IP or MAC addresses are logged with the file path when loading `nodes.yaml`.

- ✔ Remove Python energy manager tests after migrating functionality to Go
- ✔ Remove remaining references to the old `fluxibri.energy` package from Python tests
- ✔ Consolidate marketing notes into a single playbook, removing duplicate unique selling points and logo docs.
- ✔ Add a **Projects** section in the documentation navigation and move Nerdtime under it.
- **Done:** Extended the marketing playbook with updated **800\u202fW balcony PV** numbers and deeper competitor research.
- Track competitor success metrics (stars, token prices) quarterly and update the playbook as needed.
- **Fluxi ReStruc:** Store previous text versions in a memvid-backed meta-git so revisions only regenerate changed chunks. Enables delta and history analysis for easy style tweaks.
- Research the energy savings of this "reuse over recompute" approach and capture numbers in [Reuse vs Recompute](../technical/concepts/Reuse_vs_Recompute.md).
- Persist important query results in the memvid graph even when feedback is neutral. The Energy Manager rebuilds the index during solar or battery surplus so Alpha Evolve can refine strategies.
- Capture relationships between documents and topics in the same graph so context windows stay small. Reuse these links to suggest typical next steps.
- Centralise the memvid graph across modules and let the Energy Manager schedule rebuilds during surplus power.
- ✔ Document independent offline-LLM startups like Ollama, LocalAI and GPT4All for comparison.
- **Done:** Summarize balcony PV regulations across key markets (DE/EU/US) for bundling guidance.
- **Done:** Capture empathy maps for the Solar-savvy Freelancer, Tech-savvy Teacher and Coworking Host personas.
- **Done:** Map core Jobs-to-be-Done from the marketing playbook to existing features and note gaps.
- **Done:** Draft a short customer journey for the Tech-savvy Teacher showing discovery, installation and classroom use.
- Summarise value proposition highlights per persona in a reusable canvas.
- **Done:** Removed remaining duplicate concept, guide, status and test docs. A single set of documents remains.
- **Done:** Updated READMEs to reference the `docs/business` folder as the location for the Marketing Playbook.
- **Done:** Summarized the cooperative founding plan in `Fluxibri_Cooperative.md`.
- **Done:** Researched the combination of **SCE** and **DAO** as a hybrid legal structure for cross-border projects.
- **Done:** Added further references about SCE formation, cooperative principles and DAO risks to strengthen the investor pitch.
- **Done:** Expanded the investor pitch with a budget table showing initial capital needs.
- **Done:** Created a 24-month financial plan to refine the investor pitch.
- **Done:** Revised community space rent to €30k per year in the investor financial plan.
- **Done:** Expanded `Fluxibri_Cooperative.md` with reasons why a cooperative is advantageous over a GmbH.
- **Done:** Raised the funding requirement to €300k–350k to cover additional staff and legal counsel.
- Develop investor memorandum showcasing the SCE+DAO cooperative model with clear ROI projections.
- Evaluate tokenised voting as a long-term option once EU regulations and practical examples emerge.
- Prototype DAO capsules as a bonus program to test token incentives before adopting full governance on-chain.
- **Done:** Added a dedicated business backlog and vision document with short-, medium- and long-term goals.
- Document the SCE capital deposit process with sources from EU Regulation 1435/2003.
- **Done:** Quarterly finance template to track plan vs actual numbers. See [finance overview](../business/finance/README.md).
- **Done:** Finance overview now appears in the Business / Marketing section of the site navigation.
- ✔ Document a consistent reference style for web citations.
- ✔ Added `scripts/make_citation.sh` to fetch snippets and generate IDs. (removed in July 2025 in favor of plain `curl` and direct URLs)
- **Done:** Summarised purpose-driven startup capital case studies for the investor docs.
- **Done:** `dev_startup.sh` regenerates `docs_index.json` via `go run ./cmd/gen_doc_index` before invoking `fluxi up`.
- **Done:** Added `dev_startup.sh` and `run_smoke_tests.sh` for manual and automated startup checks.
- ✔ Extended smoke test guide with docs_index check and note that images are unnecessary before running.

 - **Fluxibri outreach is deferred, but #nerdtime cross-posting continues.**
 - #nerdtime remains a hobby effort and should not reference internal Fluxibri operations.

- **Done:** Plan Nerdtime channel rollout. Medium first, then blog cross-post, followed by Instagram, LinkedIn and Dev.to snippets.
- **Done:** Cross-posted the Medium debut article to the project blog with the canonical link. See [`Debut_Channel_EN.md`](../business/nerdtime/Debut_Channel_EN.md).
- **Done:** Remind contributors to consult the [cross‑posting](../business/marketing/Marketing_Playbook.md#cross‑posting) section whenever they cross-post an article.
- ✔ Create Instagram carousel text snippets from the German draft.
- ✔ Remove the German draft after migrating its key points.
- **Done:** Review the automatic English translation for accuracy and tone.
- **Done:** Document the new translation fallback in the [Retriever guide](../technical/guides/Retriever.md) and link it from [Troubleshooting](../technical/guides/Troubleshooting.md).
- **Done:** Add a flag to disable automatic translation per prompt and mention it in the [Retriever guide](../technical/guides/Retriever.md) and [Troubleshooting](../technical/guides/Troubleshooting.md).
- Keep the Dev.to and GitHub summaries in `Channel_Plan.md` until the Medium article and blog cross-post are live. Publish separate articles only if the content grows beyond a short summary or professional outreach requires LinkedIn.
- Collect niche developer communities (Hashnode, Hacker Noon, Daily.dev, Lobsters, relevant subreddits) for optional cross-posting once the main article is published.
- Evaluate DZone as an additional outlet. Use a trimmed tutorial and link back to the Medium version.
- Pitch an architecture-focused guest post to InfoQ highlighting lessons from `libllama.a`.
- Submit the core text to freeCodeCamp News with a short intro and canonical link.
- Adapt an open-source summary for opensource.com and invite contributions.
- Prepare a web-centric variant for SitePoint emphasising container builds.
- Post a detailed guide on CodeProject referencing the canonical article.
- Cross-post a condensed version to the "Better Programming" Medium publication.
- Submit a practical build tips article to ITNEXT.
- Send a short digest via Substack linking to the blog cross-post.
- Mirror the Substack digest on Beehiiv to test another newsletter channel.
- Publish the Dev.to cross-post now that the Makefile build note and CGo overhead table are part of `Debut_Article_EN.md`.
- Record a short Buildx demo video for TikTok once cross-platform builds run reliably.
- Provide a minimal demo repository with prebuilt images so readers can run `docker run ghcr.io/fluxibri/demo-binding:latest` after reading the article.
- Research precise per-query energy metrics for GPT-style models to refine CO₂ savings in marketing materials.
- Investigate PUE values and network overhead to compare local nodes against modern datacentres; update marketing claims accordingly.
- Analyse consumer adoption barriers for edge computing and craft messaging emphasising simplicity and privacy.
- Document energy trade-offs between cloud and local inference in `benchmarks/Chatbot_Energy_Comparison.md`.
- Log per-request kWh and CO₂ estimates on each worker and summarise them daily.
- Explore micro-batching to reduce GPU run time per request without extra latency.
- Research typical renewable mixes and feed results into the Energy Manager for better carbon forecasts.
- ✔ Added `scripts/validate_nodes.go` to check `infra/nodes.yaml` for duplicate IP or MAC entries before deploying.
 - ✔ Document cross-compiling with [xgo](https://github.com/karalabe/xgo#readme) so Go binaries build for ARM64 on x86 hosts. Added [Xgo_Cross_Compile.md](../technical/guides/Xgo_Cross_Compile.md).
 - **Done:** Notes on RISC-V builds added. Manual toolchain install and `GORISCV64` flag still required until xgo supports the architecture. See [Xgo Cross Compile](../technical/guides/Xgo_Cross_Compile.md#risc-v-support).
 - ✔ FreeBSD cross builds documented. See [FreeBSD Builds](../technical/guides/Xgo_Cross_Compile.md#5-freebsd-builds) for the toolchain and target triple.
- Summarise research on documentation management and evaluate a docs-as-code workflow with automated metadata checks.
- Evaluate open-source document management solutions such as **Papra**. Confirm the AGPLv3 license is compatible with running it as a separate container and hooking into our API. Consult the FSF's AGPL FAQ and the official license text for guidance on network interactions and container aggregation.
- Investigate exporting static HTML from the fasthttp doc server and integrate search so no additional build step is required.
- Investigate LLM-based tooling to summarise Markdown files and flag outdated sections. Prototype a job that reads `docs_index.json` and generates per-file digests.
- ✔ Provide an example `ENG_PV_FORECAST_URL` using OpenWeatherMap's Solar Radiation API and document the JSON fields.
- ✔ Add `ENG_TARIFF_URL` and price thresholds to control the mode based on dynamic electricity rates.
 - ✔ Schedule periodic hardware inventory updates via `go run ./cmd/hardware_inventory` on each node.
- ✔ Prototype a scheduler that selects workers based on the stored hardware information.
- ✔ Documented the scheduler concept and explored weighted scoring for GPU and memory.
- ✔ The simple worker now defaults to `runtime.NumCPU()` threads when `WORKER_THREADS` is unset.
- Replace the `parts []string` accumulation in `pkg/simpleworker/simpleworker.go`
with a `strings.Builder` for fewer allocations. The
[Builder documentation](https://pkg.go.dev/strings#Builder) notes that calling
`Grow` reserves space so subsequent writes avoid extra copies.

  ```go
  var builder strings.Builder
  builder.Grow(len(j.Prompt) + 512) // rough guess for generated output
  err := l.Generate(j.Prompt, cfg.threads, func(tok string) bool {
      if ctx.Err() != nil {
          return false
      }
      builder.WriteString(tok)
      pipe.Publish(ctx, "stream:"+j.JobID, tok)
      return true
  })
  if err != nil {
      log.Printf("predict error: %v", err)
      return
  }
  res, _ := json.Marshal(map[string]string{"output": builder.String()})
  pipe.RPush(ctx, "result:"+j.JobID, string(res))
  if _, err := pipe.Exec(ctx); err != nil {
      log.Printf("pipeline exec error: %v", err)
  }
  ```

## Future Ideas

- ✔ Add a pre-flight check to dev_startup.sh to verify Go is installed and provide guidance if missing. `fluxi up` now aborts early when `go` is unavailable.
- ✔ Removed the `poetry` pre-flight check from `dev_startup.sh` since documentation generation no longer depends on Python tooling.
- ✔ dev_startup.sh now checks `SMALL_MODEL_PATH` and `BIG_MODEL_PATH` and aborts
  when the models are missing.
 - ✔ Create helper script `download_models_env.py` to fetch models defined in `.env` (now `./fluxibri model env`).
 - **Done:** Added `Debut_Channel_EN.md`, `FutureIdeas.md` and the archive pages
   to the documentation index for easier discovery.
- ✔ dev_startup.sh lädt jetzt `.env` automatisch, wenn vorhanden.
- ✔ cleanup_dev_stack.sh beendet verwaiste Prozesse, bevor der Stack neu startet.
- Investigate Windows build support for llama.cpp and update Makefile accordingly.
- Replace the temporary token history vector with a ringbuffer for lower memory usage.
- ✔ Evaluated **Gemma-3n E2B** as the default micro worker model. The 2\u00a0GB GGUF is stable. Benchmarks and further quantisation tests are pending.

- Document the llama.cpp integration and CGO build pipeline so contributors know how bindings and model paths link together.
- Outline a submodule or vendor strategy for llama.cpp to keep snapshots consistent across clones.
- Explain how workers load models from local storage or a network share. Include example fstab entries and troubleshooting tips.
- Move environment generation from the shell scripts into the Go CLI. `fluxi env-info` is the first step; next consolidate `.env` loading and CGO exports under `pkg/config` so `fluxi up` needs less shell glue.
  ```go
  // draft helper
  func WriteLocalEnv() error {
      cfg := config.Load()
      line := fmt.Sprintf("export CGO_CFLAGS=\"%s\"\n", cfg.CGOFlags)
      return os.WriteFile("local_env/llama_env.sh", []byte(line), 0o644)
  }
  ```
 - Add a `--download` flag to `./fluxibri model env` so run scripts can fetch
  weights without interaction.
- **Done:** Merged `run_everything.sh` and `dev_startup.sh` into `dev_stack.sh` to reduce duplication.
 - Let `fluxi up` invoke `./fluxibri model env` automatically when model paths
  are missing.
- **Done:** Provide a structured overview of the current prompt-to-answer pipeline and note where backchannel or API fetchers plug in. See [Prompt-to-Answer Pipeline](../technical/concepts/Prompt_to_Answer_Pipeline.md).
- Research alternative llama.cpp wrappers and summarise stable approaches for cross-platform builds.
- ✔ Document the llama.cpp API change (llama_load_model_from_file + llama_new_context_with_model) and update the Go bindings accordingly.
 - ✔ Add a Makefile target that rebuilds libllama.a after pulling the updated submodule.
- Extend the Quickstart with troubleshooting steps for the "could not determine what C.llama_free refers to" error.
- Provide a minimal main() stub for cmd/ragnarok or exclude the target until the benchmark is ready.
- Note the build failure in the README and link to the patched instructions.

Pending before the first public release:

- ✔ Add `verify_models.py` to check SHA256 sums of downloaded GGUF files.
- **Done:** Document hardware and RAM requirements per model in `models/README.md`.
 - Highlight that `./fluxibri model env` should run before `dev_startup.sh`.
 - ✔ `run_everything.sh` now triggers `./fluxibri model env` when models are
  missing. Private repositories still require `HF_TOKEN` in `.env`.
  The script aborts with a clear message if the download fails.
✔ dev_startup.sh builds `libllama.a` when missing and exports `CGO_LDFLAGS` automatically.
- ✔ dev_startup.sh validates the GGUF header and aborts when the model architecture is unknown.
- ✔ dev_startup.sh fetches `llama.cpp` automatically before verifying models.
- ✔ fluxi.sh build fetches `llama.cpp` and copies `common.h` when missing so
  local builds work offline.
- ✔ run_everything.sh verifies model SHA256 sums after each download so corrupt
  files fail fast.
- ✔ fetch_llama_cpp.sh verifies snapshot SHA256 when `LLAMA_CPP_SHA256` is set.
- ✔ setup_redisearch.sh validates `redisearch.so` via `REDISEARCH_SHA256`.
- Implement digest checks for any remaining downloads such as dataset archives so
  helpers fail fast when a file is incomplete.
 - ✔ Fix dev_startup.sh so `setup_rs_index` runs after Redis starts. The current order fails with `connection refused` and leaves retrieval empty.
- ✔ Created `check_rs_index.sh` with a basic Redis check to verify the `emb_idx` schema after Redis starts. Mentioned in the Troubleshooting guide.
- Added helper `llama_env.sh` to export CGO flags for manual `go test` runs.
- ✔ Unified `llama_compat.go` as the single CGO wrapper and added Make targets `test-binding`, `static`, `orchestrator-tests` and `smoke` for local checks.
- ✔ Mention `SMALL_MODEL_REPO` and `BIG_MODEL_REPO` variables in the Quickstart.
✔ setup_buildx_builder.sh keeps caches intact by detecting host network with a
  regex and skipping unreachable checks for the local IP.
- ✔ Outline gRPC backchannel loops in the docs and finalise a minimal Go stub for dynamic context requests. See [Backchannel How-To](../technical/concepts/Backchannel.md) and roadmap task **CTX-18**.

 - ✔ Prototype the Ragnarök benchmark to evaluate retrieval and generation quality reproducibly. Documented usage in [Ragnarok_Benchmark.md](../technical/guides/Ragnarok_Benchmark.md).
- Extend the Memvid MP4 store with a pure Go encoder, optional HNSW index and FFI wrapper for [memvid-rs](https://github.com/AllenDang/memvid-rs).
- Investigate professional codecs like ProRes or DNxHD for faster memvid encoding via `FFMPEG_ARGS`.
- Evaluate wavelet-based compression and GPU decode paths for low-latency retrieval.
- **Done:** HNSW vectors now use `float32` internally to reduce memory footprint.
- **Next step:** Bind against `hnswlib` via CGO to accelerate searches (see **CTX-35**).
 - ✔ Initial Sponge adapter stub so conversation memory can be stored via the Memvid backend. The older `FileAdapter` remains for generic usage and will be merged once write support is implemented.
- ✔ Micro worker for Raspberry Pi 4 that runs 4‑bit models and integrates via Docker routing.
- ✔ Document using a network share for model files and show `mount_model_cache.sh` mounting the share.
- **Future feature:** keep model weights on local storage for now. Revisit the mount script once multi-node deployments are stable.
- ✔ Installer now defaults to `/mnt/fluxibri-models` when MODEL_CACHE is unset.
- ✔ `mount_model_cache.sh` now creates the mountpoint with `sudo` when needed.
- ✔ `mount_model_cache.sh` logs actions with timestamps in `logs/mount_cache.log`.
- ✔ Provide a Chaos-Monkey cron example that kills random workers to test resilience. The service now uses `scripts/chaos_monkey.sh` (see [tests/README.md](../technical/tests/README.md))
- ✔ Document how to run `go run ./cmd/osv_scan` so developers can check third-party dependencies with [OSV-Scanner](https://github.com/google/osv-scanner). The tool writes `osv-report.json` for further analysis.
- Evaluate using the Go vulnerability checker [`govulncheck`](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) as an alternative or addition to OSV-Scanner. Compare the results and document a recommended workflow.
- ✔ Add a short note in the CLI Quickstart explaining how to enable the gRPC backchannel with `ENABLE_BACKCHANNEL=true` and how to trigger a context request.
- ✔ Document troubleshooting in the CLI Quickstart: rerun `setup_rs_index` when the retriever logs "Unknown Index name" and set `PROM_PORT` to avoid metrics port clashes in the API server.
- ✔ Summarised the Kolibri/Fluxkompensator theme in a "Brand Vision" doc and adopted the playful tone across README and guides.
- Gather requirements for a minimal GUI or interactive CLI menu. Evaluate Go TUI libraries such as [Bubble Tea](https://github.com/charmbracelet/bubbletea), [tview](https://github.com/rivo/tview), [gocui](https://github.com/jroimartin/gocui) and [termui](https://github.com/gizak/termui). Compare features, maintenance activity and learning curve. Start with a tview-based prototype that lets users load models interactively.
- Compare modern vector databases like **Chroma**, **Weaviate** and **Milvus** with the planned Qdrant backend. Summarise the findings in a new concept doc and create stubs so future experiments can switch backends easily.
- Draft a very lean marketing website concept. Start with a single landing page and mostly placeholder sections for features, community and business.
- ✔ Create a stub web interface as its own service. The UI runs locally and stays isolated from other components. Provides basic start/stop endpoints and a placeholder page.
- ✔ Outline minimal functions for the local web interface: start/stop the stack, load model weights and show basic service status.
- ✔ Reused the neon "Nerdtime 1" color palette for a consistent mood and adapted the docs theme to the Fluxibri colours.
- ✔ Flesh out the retro design in the web UI with a simple header and accent colour. Include a placeholder logo slot so the interface is ready once graphics are available.
- ✔ Draft the Fluxibri logo: a tech-inspired neon hummingbird that looks friendly and helpful.
- Integrate the final vector logo and gradient palette into the Hugo docs once the design is approved.
- Build the web UI so non-technical users can manage Fluxibri entirely in the browser, without invoking the CLI.
- ✔ Link `fluxi up` with the web UI service via the `--webui` flag or run `go run ./cmd/webui` after startup.
- Summarise key changes in Go 1.24 (SwissMap, generational GC, `testing.B.Loop`) and evaluate whether upgrading the toolchain benefits Fluxibri.
- Benchmark the orchestrator, retriever and worker binaries with PGO and the generational GC. They handle most CPU and memory load and should benefit the most.
- Investigate Go's profile-guided optimisation (PGO) to improve orchestrator and worker performance. Record results once Go 1.24+ tooling stabilises.
- Investigate **Graph-of-Thoughts** planning for query expansion.
- Research the **Chain-of-Drafts** method for refining long-form responses.
- Explain the benefits of gRPC over REST and track current downsides of the Fluxibri stack.
- Introduce an `APIFetcher` gRPC service that stores responses in Redis so workers can pull fresh snippets on demand.
- ✔ Warn when `ko` or `k3s` are missing in `bootstrap_worker_node.sh` so admins know which tools still need manual installation.
- Draft a #nerdtime article titled 'Humans Who Stare at Consoles' with puns from the movie, covering terminal history and productivity tips. *(draft stub added 2025-07-11)*

 - ✔ Detect the Hugging Face token saved by `huggingface-cli login` so `./fluxibri model env` works without setting `HF_TOKEN` manually.
- ✔ Convert existing binary test data to a text-based format like Base64 so repository diffs remain reviewable.
- Set up a weekly cron job that runs `check_module_updates.sh` and emails the results to maintainers. This ensures dependencies stay on the latest stable releases.
- Implement a real email service for module update notifications and remove the
  stub message from `check_module_updates.sh`.
- Add crash reporting so panics write `logs/crash-*.log` and prompt users to file a GitHub issue.
- Provide stable, beta and dev update channels via `fluxi update --channel`.
- Schedule monthly patch releases and document the procedure in `CHANGELOG.md`.
 - ✔ Document advanced Git LFS options such as `GIT_LFS_SKIP_SMUDGE` and pruning commands for large repositories. See [Git LFS Tips](../technical/guides/Git_LFS_Tips.md)
- ✔ Add troubleshooting notes about CPU flags and "illegal instruction" errors when building for different architectures.
- Evaluate vLLM, TensorRT-LLM and llama-server as alternative GPU backends and
  document benchmark results. See [benchmarks/vllm_vs_llamacpp.md](../technical/benchmarks/vllm_vs_llamacpp.md) for the initial comparison.
- ✔ Documented CPU/GPU interplay. Energy-aware scheduling is now integrated into the Energy Manager.
- ✔ Energy mode can be overridden via gRPC. The scheduler switches between CPU and GPU workers accordingly; see [Energy Manager](../technical/concepts/EnergyManager.md#manual-override-via-rpc).
- **Done:** Documented local token throughput and daily energy usage in `benchmarks/Local_Hardware_Performance.md`.
- Build a script `scripts/benchmark_tokens.sh` to measure tokens/s, first-token latency and energy usage on each node. Append results to the benchmark doc monthly.
- Schedule a quarterly update to refresh the numbers and add new hardware.
- Record per-model metrics: response time, energy usage and Ragnarök accuracy. A FluxMetrics module should intercept each request and push usage data to Prometheus. See [Model_Metrics.md](../technical/concepts/Model_Metrics.md) for pseudocode and RAPL references.
- Investigate ROCm or OpenCL support for the integrated AMD GPU and note gains or blockers.
 - **Done:** Summarised hardware setups for coding, research and legal personas in `../technical/concepts/Hardware_Recommendations.md`.
- Expand P2P Token Marketplace concept and link it with the Energy Manager for selling or donating surplus compute.
- **Pending:** Token Manager service will trade surplus compute once the marketplace is operational.
- **Done:** Designed plugin architecture so new connectors and worker types can be loaded without changing the core. See [Plugin Architecture](../technical/concepts/Plugin_Architecture.md).
- Extend [Plugin Architecture](../technical/concepts/Plugin_Architecture.md) with a sequence diagram and a minimal connector example. Mention a `fluxi plugin create` helper to scaffold new plugins.
- Document how to use the Roo Code (Cline) VS Code extension with Fluxibri. Start the API server via `fluxibri api server` and set the extension's base URL to `http://localhost:8100`. Provide a helper extension stub in [Cline_VSCode_Integration.md](../technical/guides/Cline_VSCode_Integration.md) with an ASCII architecture sketch and pseudocode for a connector that forwards test results automatically.
- Describe the context builder and retrieval flow in [Context_Builder_Workflow.md](../technical/guides/Context_Builder_Workflow.md).
- Introduce Google Wire for compile-time DI. A stub injector now exists under `cmd/orchestrator/wire.go`; expand this to more services and measure build impact.
- ✔ Switch JSON handling to goccy/go-json for faster serialisation on Raspberry Pi devices.
- Add event-based triggers to start workflows via Git webhooks or message queues. This improves CI/CD integration.
- Expose metrics via Prometheus and prepare a simple dashboard to monitor orchestrator and workers.
- Document how to load `infra/monitoring/energy.rules.yml` in Prometheus so energy spikes trigger alerts.
- **Done:** Monitoring guide with Prometheus alerts and sample dashboards. Load `infra/monitoring/energy.rules.yml`.
- Evaluate a Fluent Bit setup to collect orchestrator and worker logs. Assess log rotation and a basic viewer like Grafana Loki.
- Rotate `logs/fluxi.log` via `logrotate` and expand the cron job to all services once verified.
- Add a `fluxi logs` command to stream orchestrator, worker and retriever logs.
- Extend the logging helper to cover the API and doc servers and expose their metrics for Prometheus.
- Spin up a lightweight `pprof` HTTP server in `cmd/orchestrator` for runtime profiling, guarded by a debug flag. **Done**.
- Enable the Go 1.25 FlightRecorder via `ENABLE_FLIGHT_RECORDER` to capture short traces on demand.
- Outline containerized execution of tasks and evaluate Kubernetes for scalable orchestration. Provide deployment manifests once the proof of concept runs.
- **High Priority:** Secure all gRPC services with TLS and optional mTLS. Provide a setup guide and fallback flags for local testing.
- Integrate [Security Best Practices](../technical/guides/Security_Best_Practices.md) into all deployment scripts so TLS and secret handling are consistent.
- Remind contributors to run `scripts/setup_tls.sh` (customise with `DAYS` and an output directory) or supply their own certificates when enabling TLS.
- ✔ Orchestrator and Retriever binaries now accept `--tls-cert` and `--tls-key` flags for secure gRPC traffic. See the new [TLS Architecture](../technical/concepts/TLS_Architecture.md) sketch for an overview.
- Evaluate [KubeEdge](https://github.com/kubeedge/kubeedge) as an alternative to k3s for larger federated deployments. Document pros and cons once a prototype runs.
- **Low Priority:** Explore storing embeddings or video segments in the [KTX2](https://www.khronos.org/ktx/) format for GPU-friendly retrieval. Document advantages like memory-mapped uploads and universal GPU texture support.
- Prototype an active learning loop using [ModAL](https://github.com/modAL-python/modAL) to refine retrieval quality based on user feedback.
- **High Priority:** Replace the substring matcher with embedding search so queries in different languages still return context.
- Prototype a Qdrant backend for the retriever and benchmark CPU usage vs. RediSearch.
- Implement a central health dashboard that aggregates gRPC health results. Start with a polling script and later feed the data into Prometheus.
- Integrate a Qdrant container into `fluxi dev-up` and seed it with the existing docs to test fuzzy retrieval.
- Expose energy metrics via gRPC or Redis so the Energy Manager can operate without a dedicated HTTP API.
- Evaluate advanced MkDocs options (`navigation.prune`, `toc.integrate`) to improve documentation site performance.
- ✘ Removed the TinyGo WebAssembly preview; the docs server now skips this step for stability.

- Evaluate VideoCore VII GPU on Raspberry Pi 5 for KTX2-based reindexing. Measure energy cost vs. CPU mode.
- Test asynchronous Memvid rebuilds on a small Raspberry Pi 4 cluster with KTX2; provide CPU fallback guidance.

- Plan MiniMax-M1-80k integration with memory-mapped weights and lazy expert loading. Document the architecture using ASCII diagrams and outline the multi-stage roadmap.
- Evaluate 4-bit quantisation and caching to fit each expert into 16 GB RAM. Benchmark GPU versus CPU fallback modes on the cluster.
- Implement expert sharding across nodes via the backchannel and update the API proxy to expose an OpenAI-compatible endpoint.
 - Develop memory-mapped weight loader so workers read GGUF blocks on demand (see [MiniMax-M1 Cluster Roadmap](../technical/concepts/MiniMaxM1_Cluster_Roadmap.md)).
- Implement lazy expert loading with an LRU cache to keep hot modules in RAM.
- Quantise MiniMax-M1-80k to 4-bit and verify quality on the GPU worker.
- Study Mix-of-Experts trade-offs for energy vs speed. Benchmark partial expert loading and document results.
- Add orchestrator RPCs for expert handoff so remote nodes process missing experts.
- Document the OpenAI-compatible API and run integration tests with existing tools.
- Prototype asynchronous tool workers using the backchannel for web search and math helpers.

- Prefetch weight segments in parallel using worker threads so slow storage does not stall generation.
- Cache frequently used embeddings in Redis to avoid recomputation.
- Use a Redis pipeline in `handleJob` to publish tokens and push final results, cutting network overhead. A rough sketch:

```go
pipe := rdb.Pipeline()
defer pipe.Close()

err := l.Generate(prompt, cfg.threads, func(tok string) bool {
    if ctx.Err() != nil {
        return false
    }
    parts = append(parts, tok)
    pipe.Publish(ctx, "stream:"+j.JobID, tok)
    return true
})
if err != nil {
    log.Printf("predict error: %v", err)
    return
}
_, _ = pipe.Exec(ctx)
res, _ := json.Marshal(map[string]string{"output": strings.Join(parts, "")})
pipe.RPush(ctx, "result:"+j.JobID, string(res))
pipe.Exec(ctx)
```
Measure throughput and CPU usage after adopting the pipeline to confirm the gain.
- Share a single `http.Client` in `pkg/llm_service` so vLLM and llama-server backends reuse connections instead of calling `http.Post` each time. This reduces latency and enables connection pooling.
- Mirror large model files via an optional HTTP registry so nodes can fetch weights once and keep them locally.

||| PRIO 0: STABLE lokal build: Perfekt – ich entwickle einen umfassenden Implementierungsplan für den lokalen manuellen Build des Repos (Fluxibri + llama.cpp), mit dem Ziel einer späteren Automatisierung und Dockerisierung. Der Fokus liegt auf einem funktionierenden lokalen Build inklusive Tests und CPU-Inferenz. Ich stelle sicher, dass alle externen Abhängigkeiten (wie `ragnarok`) korrekt eingebunden werden und dokumentiere Build-Skripte, Compiler-Flags und Umgebungsvariablen präzise.

Ich melde mich, sobald der vollständige Ablauf bereit ist.


# Implementierungsplan: Lokale Inbetriebnahme von `llm_local` (Fluxibri mit llama.cpp)

## 1. Systemvoraussetzungen und Repository-Klon

* **Go & Werkzeuge installieren:** Stellen Sie sicher, dass Go (Version ≥ 1.24) und erforderliche Build-Tools vorhanden sind. Installieren Sie zudem CMake, da es für den Build der C++-Komponenten benötigt wird. (Unter Ubuntu z.B. `sudo apt-get install -y build-essential cmake`).
* **Repository klonen:** Klonen Sie das `llm_local` Repository auf Ihre lokale Maschine:

  ```bash
  git clone https://github.com/mfahsold/llm_local.git
  cd llm_local
  ```
* **Abhängigkeiten einrichten:** Führen Sie direkt danach das Skript `scripts/setup_llama_cpp.sh` aus. Es klont `third_party/llama.cpp` mitsamt seinem internen `llama.cpp` und baut anschließend `libllama.a`.

  ```bash
  scripts/setup_llama_cpp.sh
  ```

  Das Skript erkennt fehlende Quellen automatisch und legt sie erneut an. Weitere optionale Submodule (z.B. `ragnarok` für Benchmarks) werden bei Bedarf ebenfalls geladen.

> **Hinweis:** Stellen Sie sicher, dass **kein GPU-spezifischer Build** aktiviert ist. Für unsere lokale CPU-Nutzung darf die Umgebungsvariable `BUILD_TYPE` **nicht** gesetzt sein (oder auf einen leeren Wert). So bleibt die Standardeinstellung (CPU-only) aktiv, und das nachfolgende Build-Skript kompiliert mit `NO_CUDA=1` (d.h. ohne CUDA-Unterstützung).

## 2. C++-Binding (llama.cpp) bauen

Nun erstellen wir die statische Bibliothek `libllama.a`, welche die Llama.cpp-Funktionalität für Go bereitstellt:

1. **Build-Skript ausführen:** Führen Sie im Projektverzeichnis das vorbereitete Skript `scripts/setup_llama_cpp.sh` aus, um das Binding zu bauen:

   ```bash
   bash scripts/setup_llama_cpp.sh --verbose
   ```

   Dieses Skript erledigt mehrere Schritte automatisch:

   * Das Skript initialisiert das `llama.cpp` Submodul bei Bedarf und kompiliert die Bindings.
   * Anschließend wird für die aktuelle Architektur die Bibliothek kompiliert. Da wir `BUILD_TYPE` nicht gesetzt haben, erfolgt ein reiner CPU-Build mit `NO_CUDA=1` (im Skript wird dies automatisch gehandhabt).

2. **Build Stability:** CMake invokes `make` itself and ignores `MAKEFLAGS`. The helper script therefore runs without extra flags. Parallelism is controlled by `cmake --build` so you don't need to set `MAKE_JOBS` manually.

3. **Erfolgreichen Build prüfen:** Nach Abschluss des Skripts sollte die Meldung `🎉 Build erfolgreich` erscheinen, und im Ordner `third_party/llama.cpp/build/$(ARCH)/` (z.B. `build/amd64/` auf x86\_64-Systemen) muss die Datei **libllama.a** liegen. Das Skript legt pro Architektur einen Build-Ordner an, sodass auch plattformübergreifende Builds möglich sind. Auf einem x86-Rechner wurde zunächst nur `amd64/libllama.a` erstellt. (Wenn Sie später auch ARM64 unterstützen wollen, installieren Sie die Cross-Compiler und führen z.B. `scripts/setup_llama_cpp.sh --arch arm64` aus.)

> **Tipp:** Falls während dieses Schritts Fehler auftreten (z.B. fehlende CMake-Installation oder Netzwerkprobleme beim Klonen), beheben Sie die Probleme und führen Sie das Skript erneut mit `--verbose` aus, um detaillierte Logs zu erhalten. Ein häufiger Fehler ist ein nicht initialisiertes Submodul – in dem Fall hilft die oben genannte `git submodule update` Anweisung, wie vom Skript suggeriert.

## 3. CGO-Konfiguration für die Go-Integration

Damit Go den gerade kompilierten C++-Code nutzen kann, müssen wir die entsprechenden **CGO-Umgebungsvariablen** setzen, damit Header und Library gefunden und gelinkt werden:

* **CGO in Go aktivieren:** Stellen Sie sicher, dass `CGO_ENABLED=1` gesetzt ist. Bei lokalen Builds auf einer unterstützten Plattform ist CGO meist automatisch an, aber es schadet nicht, dies explizit zu kontrollieren (gerade wenn cross-kompiliert werden soll).

* **Include-Pfade setzen (CGO\_CFLAGS):** Exportieren Sie `CGO_CFLAGS` so, dass es auf die Header von llama.cpp zeigt. In unserem Projekt liegen die relevanten Header im Verzeichnis `third_party/llama.cpp` sowie dessen Unterordnern (`include`, `common`). Das Skript `llama_env.sh` kann diese Flags automatisch setzen. Führen Sie aus:

  ```bash
  source <(scripts/llama_env.sh)
  ```

  Dadurch werden die benötigten Flags in Ihrer Shell exportiert. (Alternativ können Sie `source scripts/llama_env.sh` verwenden – beide Varianten laden die Export-Anweisungen.) Nach dem Sourcen sollten Umgebungsvariablen wie `CGO_CFLAGS` sichtbar sein, z.B. via `echo $CGO_CFLAGS`. Typischerweise enthält `CGO_CFLAGS` nun sowas wie:
  `-I./third_party/llama.cpp -I./third_party/llama.cpp/common` – dies stellt sicher, dass beim Kompilieren die `common.h` und andere Header gefunden werden. Sollte hier ein Pfad fehlen, bekommen Sie Fehler wie „`common.h: No such file or directory`“; dann das Skript nochmals prüfen.

* **Linker-Pfade setzen (CGO\_LDFLAGS):** Ebenso wichtig ist `CGO_LDFLAGS`. Diese Variable muss dem Linker mitteilen, **wo** die eben gebaute `libllama.a` liegt und welche Libraries zu binden sind. Unser Static-Archive befindet sich (für amd64) z.B. unter `third_party/llama.cpp/build/amd64/libllama.a`. Das Skript `llama_env.sh` setzt `CGO_LDFLAGS` üblicherweise auf `-L./third_party/llama.cpp/build/amd64 -lllama -pthread` (bzw. entsprechend für arm64). Dies bewirkt: Der Linker sucht im angegebenen Pfad nach einer Library namens `libllama` und bindet sie. Das `-pthread` flag ist ebenfalls wichtig, da `llama.cpp` pthreads verwendet – ohne dieses würden später beim Linken undefinierte Thread-Symbole auftreten.
  **Wichtig:** Vergewissern Sie sich, dass `CGO_LDFLAGS` korrekt den **Build-Ordner und -lllama** enthält. Ein häufiger Fehler ist, `-lllama` anzugeben, aber den Pfad zu vergessen – dann erscheint beim Build die Meldung „`cannot find -lllama`“. Ist alles korrekt, sollte Go das Archive finden. Falls Ihr C++-Code die C++-Standardbibliothek nutzt (z.B. iostream), fügen Sie außerdem `-lstdc++` hinzu, damit `libstdc++` gelinkt wird. In vielen Fällen ist das bei reinem llama.cpp jedoch nicht nötig, da es in C geschrieben ist, aber bei erweiterten Bindings könnte es relevant werden.

* **Umgebungsvariablen prüfen:** Nachdem `llama_env.sh` geladen wurde, prüfen Sie via `env | grep CGO_`, ob `CGO_CFLAGS` und `CGO_LDFLAGS` gesetzt sind. Das Troubleshooting-Dokument bestätigt, dass `llama_env.sh` genau diese beiden Variablen definiert. Sollte später ein Buildfehler auftreten („`-lllama` not found“ oder fehlende Symbole), stellen Sie sicher, dass Sie diesen Schritt durchgeführt haben. Notfalls führen Sie `scripts/setup_llama_cpp.sh` erneut aus und laden die Flags nochmals neu (bei veralteten Bindings kann ein erneutes Bauen nötig sein).

> **Hinweis:** Das Skript `llama_env.sh` ruft intern ebenfalls `setup_llama_cpp.sh --export` auf, falls nötig, um die Pfade zu ermitteln. Sie können alternativ `scripts/setup_llama_cpp.sh --export` direkt ausführen, was die benötigten `export CGO_CFLAGS=...` und `export CGO_LDFLAGS=...` Zeilen ausgibt – diese könnten Sie dann manuell in Ihre Shell übernehmen. Der beschriebene `source`-Aufruf erledigt dies jedoch bequem in einem Schritt.

## 4. Build der Go-Komponenten und CLI-Test (LLM-Inferenz über CPU)

Mit gebauter C++-Library und gesetzten CGO-Flags können wir nun die Go-Programme kompilieren und ausführen. Ziel ist es, die Kommandozeilen-Tools (insbesondere `fluxibri`) lokal zum Laufen zu bringen und sicherzustellen, dass die LLM-Inferenz auf der CPU funktioniert.

* **.env konfigurieren:** Erstellen Sie zunächst eine lokale Konfigurationsdatei aus dem mitgelieferten Beispiel:

  ```bash
  cp .env.example .env
  ```

  Öffnen Sie `.env` in einem Editor und passen Sie relevante Einträge an. Insbesondere:

  * Setzen Sie `SMALL_MODEL_REPO` auf ein HuggingFace-Repository oder einen Pfad zu einem kleineren Modell, das Sie für erste Tests nutzen möchten (z.B. **Phi-1.5**). Alternativ können Sie auch direkt `SMALL_MODEL_PATH` auf die lokale Pfad-zu-Modelldatei (gguf oder bin) setzen, falls Sie bereits ein Modell heruntergeladen haben.
  * **Backend auf lokales llama.cpp umstellen:** `.env` setzt `FLUXIBRI_BACKEND=llama.cpp`. Möchten Sie einen anderen Backend testen, passen Sie die Variable an:

    ```env
    FLUXIBRI_BACKEND=llama.cpp
    ```

    Damit wird der **lokale** Llama.cpp‑Backend aktiviert, sodass unsere im Prozess eingebundene `libllama.a` verwendet wird. (Sie können diese Variable entweder in `.env` setzen oder beim Start des CLI als Umgebungsvariable übergeben; wichtig ist, dass zur Laufzeit `FLUXIBRI_BACKEND` auf `llama.cpp` steht.)

* **Modelle bereitstellen:** Stellen Sie sicher, dass das im `.env` referenzierte Modell verfügbar ist. Wenn Sie `SMALL_MODEL_REPO` gesetzt haben (z.B. auf `TKDKid1000/phi-1_5-GGUF`), können Sie das mitgelieferte Tool zum Herunterladen nutzen:

  ```bash
  ./fluxibri model env
  ```

  Dieses Skript liest die Einträge aus `.env` und klont die entsprechenden HuggingFace-Repositories (erfordert `git-lfs` für große Dateien). Alternativ können Sie auch `fluxibri model pull <Repo-Name>` nutzen, um ein Modell direkt per CLI herunterzuladen. Nach dem Download sollten `SMALL_MODEL_PATH` (und ggf. `BIG_MODEL_PATH`) in `.env` automatisch auf die heruntergeladenen Dateien verweisen. *Falls Sie das Modell manuell bereitstellen, kopieren Sie die Datei an einen Ort und tragen den Pfad in `SMALL_MODEL_PATH` ein.* Überprüfen Sie, dass die Pfadangabe stimmt und die Datei vorhanden ist – ein häufiger Grund für Ladefehler ist ein falscher oder leerer Pfad.

* **CLI bauen:** Kompilieren Sie nun die Go-Binaries. Sie können entweder alle Komponenten bauen oder fürs Erste nur das Hauptkommando `fluxibri`. Zum Beispiel:

  ```bash
  go build -o fluxibri ./cmd/fluxibri
  ```

  Dadurch entsteht das ausführbare Programm `./fluxibri`. (Alternativ können Sie auch `go run ./cmd/fluxibri <args>` verwenden, um ohne explizites Bauen direkt auszuführen.) Da wir zuvor `CGO_ENABLED=1` und die Flags gesetzt haben, sollte der Linker jetzt `libllama.a` einbinden. Wenn dieser Schritt fehlschlägt (Fehler `-lllama not found`), fehlen vermutlich die CGO\_LDFLAGS – stellen Sie sicher, dass Sie Schritt 3 ausgeführt haben.

* **Entwicklungs-Stack lokal starten:** Starten Sie die lokale Infrastruktur mit dem CLI im Entwicklungsmodus. Führen Sie z.B. aus:

  ```bash
  ./fluxibri dev-up
  ```

  Dieser Befehl (äquivalent zu `fluxi up` im Skript-Wrapper) startet die wesentlichen Komponenten auf Ihrem Rechner. Im Log sollten Sie sehen, dass zunächst ein Redis-Server gestartet wird (sofern nicht bereits laufend, da `dev-up` einen lokalen Redis auf Port 6379 startet, falls `REDIS_SKIP_START` nicht gesetzt ist). Anschließend werden orchestrator, retriever und die Worker-Prozesse in Gang gesetzt. Das Skript wählt automatisch freie Ports für die internen Services (Prometheus, Orchestrator gRPC auf 9000, Retriever auf 9001 etc.). Achten Sie auf Meldungen wie `[dev-up] ... ready`. Seit Juli 2025 wartet der Startvorgang außerdem darauf, dass der Orchestrator-Port erreichbar ist, bevor der Worker startet – so verschwinden initiale RPC-Fehler.

* **Überprüfung der LLM-Inferenz:** Sobald die Services laufen, sollte der **Worker (small)** versuchen, das Modell zu laden. Prüfen Sie die Konsole: bei Erfolg erscheint keine Fehlermeldung – der Worker loggt ggf. Speicherverbrauch oder einfach, dass er bereit ist. Falls etwas schiefgeht, sieht man oft einen Fehler in der Art `failed to load model`. In diesem Fall beachten Sie folgende Punkte:

  * **Pfad prüfen:** Ist `SMALL_MODEL_PATH` korrekt gesetzt und zeigt auf die vorhandene Modelldatei? Bei relativen Pfaden bedenken, dass das aktuelle Arbeitsverzeichnis des Prozesses maßgeblich ist. Gegebenenfalls den absoluten Pfad verwenden.
  * **Format-Kompatibilität:** Handelt es sich um ein vom Binding unterstütztes Format? Wenn Sie ein brandneues GGUF-Modell verwenden, stellen Sie sicher, dass die verwendete `llama.cpp`-Version in unserem Binding aktuell genug ist. Ggf. müssen Sie `scripts/setup_llama_cpp.sh` erneut ausführen, damit `third_party/llama.cpp` mitsamt `llama.cpp` auf einen neueren Commit zeigt und `libllama.a` neu gebaut wird.
  * **Speicher:** Vergewissern Sie sich, dass genügend RAM für das Modell frei ist. Große Modelle können beim Laden viel Speicher benötigen – bei Speichermangel bricht der Ladevorgang evtl. kommentarlos ab. Im Zweifel mit einem kleineren Modell testen.
  * **Fehlermeldungen auswerten:** Nutzen Sie die Debug-Ausgabe. `fluxi.sh up` startet z.B. standardmäßig mit `LOG_LEVEL=DEBUG` und setzt `FLUXIBRI_DEBUG=1`. Bei manuellem `dev-up` können Sie diese Umgebungsvariablen auch setzen, um ausführlichere Logs zu erhalten. So können Sie genau sehen, an welcher Stelle es klemmt.

* **Funktionstest:** Ist der Stack erfolgreich hochgefahren, haben wir eine laufende lokale Umgebung. Sie können nun beispielsweise einen einfachen Prompt-Test durchführen. Da `fluxibri dev-up` die Dienste im Hintergrund laufen lässt, können Sie ein separates Terminal nutzen, um z.B. den **Retriever** oder **Orchestrator** zu testen. Bei aktiviertem Orchestrator-gRPC (Port 9000) könnten Sie mit einem passenden gRPC-Client eine Anfrage stellen, oder – falls implementiert – einen einfachen CLI-Aufruf wie `fluxibri prompt "Hallo, LLM!"` (sofern ein solcher Befehl vorhanden ist). Prüfen Sie auch, ob der `/health` Endpoint der Dienste erreichbar ist (die Compose-Datei pingt diesen, um den Ready-Status festzustellen). Im Zweifel genügt es, die Logs zu beobachten: sobald `[fluxi up] Redis ready` und ähnliche Statusmeldungen erscheinen, und keine Fehlermeldungen im Raum stehen, können wir von einer funktionierenden Inferenz ausgehen.

## 5. Test Suite ausführen und Überprüfungen

Ein weiterer wichtiger Schritt ist das Ausführen aller relevanten Tests, um sicherzustellen, dass Ihre lokale Build-Umgebung stabil ist und keine Regressionen aufweist.

* **Go-Tests lokal ausführen:** Starten Sie die Go-Test-Suite mit:

  ```bash
  go test -v ./...
  ```

  Dies führt alle Unit- und Integrationstests im Repository aus. Idealerweise sollten **alle Tests grün** durchlaufen. Die Test-Ausgabe (`-v`) gibt detaillierte Hinweise, falls etwas fehlschlägt. Achten Sie insbesondere auf Tests, die die LLM-Bindings verwenden.

* **Mögliche Fallstricke bei Tests:** Einige Tests könnten voraussetzen, dass bestimmte Services laufen oder Umgebungsvariablen gesetzt sind. Beispielsweise könnte es Tests für den Retriever oder Orchestrator geben, die einen Redis-Zugriff erfordern. Falls ein Test wegen fehlendem Redis fehlschlägt, stellen Sie sicher, dass entweder:

  * Ein Redis-Server auf dem Standard-Port läuft **oder**
  * In Ihrer Umgebung `REDIS_SKIP_START=1` gesetzt ist, damit die Anwendung ihren internen Redis-Start überspringt und Sie stattdessen einen externen nutzen (bzw. die Tests entsprechend gemockt sind). Im Zweifel starten Sie einen Redis (`sudo service redis-server start` unter Ubuntu) bevor Sie `go test` ausführen.

  Ebenso sollten `SMALL_MODEL_PATH`/`BIG_MODEL_PATH` gültig sein, da ansonsten Tests, die den Worker initialisieren, scheitern könnten. Für CI-Zwecke wird oft ein kleines Dummy-Modell oder ein Pfad zu einem minimalen Modelldummy verwendet. Lokal können Sie ggf. ein sehr kleines Modell (z.B. 7B mit quantization) angeben, um die Tests schneller zu halten.

* **Tests in the build script:** The `build_everything.sh` helper skips the test suite unless `RUN_TESTS=1` is set. This keeps builds fast while `go vet` and `staticcheck` still run by default.
* **Expected test results:** After the run all tests should report *PASS*. The `llama.cpp` integration must succeed since the library was built locally. Failures like segfaults or panics often indicate wrong linkage or an incompatible library. Ensure the `llama.cpp` commit matches the Go binding (see `go.mod`) or update the submodule.

## 6. Preparation for future containerization

Although we run everything locally for now, it is useful to lay the groundwork for container builds:

* **Multi-arch builds:** We plan Docker images for both amd64 and arm64. The `setup_llama_cpp.sh` script already builds `libllama.a` for each architecture. In container builds (e.g. Buildx) compile the library for all targets first, then cross-compile the Go binaries with static linking. The `build/amd64` and `build/arm64` directories support this. On x86 you need the `aarch64-linux-gnu-gcc` cross compiler for the arm64 build.

* **Review Docker build scripts:** Helper scripts like `fluxi.sh` (along with `run_everything.sh` and `build_everything.sh`) orchestrate container builds. You can run `bash scripts/fluxi.sh build --no-push` to verify your setup works with Docker. The command builds the images, runs the tests and would push to a local registry if you omit `--no-push`. Keep `FLUXIBRI_BACKEND` in `.env` set to `llama.cpp` for CPU-based containers; GPU support can be enabled later.

* **Avoid duplicate downloads in containers:** All submodules are vendored and `libllama.a` is already built, so the Docker pipeline reuses these artifacts. The scripts and Dockerfiles avoid re-cloning `llama.cpp`, enabling reproducible offline builds.
* **Environment exports persisted:** `fluxi.sh` now writes CGO and ONNX variables to `local_env/llama_env.sh` and `local_env/onnx_env.sh`. Source these files when building tools manually.
  The wrapper documentation was expanded so new contributors understand which
  data is generated and when concurrent runs may overwrite these exports.

* **Plan GPU support:** Currently we compile with `NO_CUDA=1`. To experiment with GPUs later, set `BUILD_TYPE=cublas` or `hipblas` and update the `llama.cpp` submodule accordingly.

## 7. Conclusion and hand-over
Following this plan yields a **stable local development environment** for the `llm_local` project:

* The CLI runs locally on CPU using the embedded Llama.cpp library.
* All relevant tests pass, indicating build and integration are correct.
* llama.cpp is vendored, built into `libllama.a` and linked via CGO.
* Common issues like parallel make races or missing linker flags have been fixed.
* The groundwork for future containerization is already in place without disrupting the current workflow.
This setup can now be shared with other developers. Encourage them to follow the docs and use the helper scripts (`fluxi.sh`, `setup_llama_cpp.sh`, `llama_env.sh`) to automate steps and maintain consistent environments. With this guidance a newcomer can run the project locally, make changes, test them and later move to the Docker-based deployment pipeline smoothly.
## 8. Tasks from CPU LLM analysis
- ✔ Document `.env` defaults: `FLUXIBRI_BACKEND` now defaults to `onnx`. Ensure `SMALL_MODEL_PATH` and `BIG_MODEL_PATH` are valid.
- **Done:** Patch llama.cpp to free models via `llama_free` instead of `delete ctx->model`. See commit f9a28550.
- **Done:** Improve hardware detection: fall back to `rocm-smi` and `lspci` when `nvidia-smi` is missing. See `GPUNames()` in [pkg/workerutil/workerutil.go](../../pkg/workerutil/workerutil.go). Real hardware tests are still pending.
- Add cross-compilation flags in the docs and mention `LLAMA_NO_SIMD=1` for legacy CPUs.
- ✔ Basic ONNX runtime backend added (build tag `onnx`); capture INT4 benchmarks later. See [ONNX Runtime INT4](../technical/concepts/ONNX_Runtime_Notes.md).
- Implement proper tokenizer and decoder for the ONNX backend so answers no longer echo the prompt.
 - Verify end-to-end flow with Phi‑1.5 ONNX weights and document performance results.
- Draft the high level [ONNX Pipeline Plan](../technical/concepts/ONNX_Pipeline_Plan.md) and refine it as implementation progresses.
- ✔ `worker_small` supports a `--backend` flag to override `FLUXIBRI_BACKEND` at startup.
- Prototype a persistent worker that batches prompts, inspired by vLLM, even without a GPU.

## 9. Build process optimization tasks
This section lists planned improvements for a faster build. Each task includes a short stub for later refinement.

- **Done:** Shared BuildKit cache
  `docker-bake.hcl` now accepts `CACHE_REGISTRY` and `CACHE_TAG` so BuildKit
  layers can be stored in a registry. Use `cache-to` and `cache-from` for all
  targets:
  ```bash
  docker buildx bake --set *.cache-to=type=registry,ref=ghcr.io/fluxibri/buildcache,mode=max                      --set *.cache-from=type=registry,ref=ghcr.io/fluxibri/buildcache
  ```
- **Build matrix**
  Add a GitHub Actions matrix for amd64 and arm64:
  ```yaml
  strategy:
    matrix:
      arch: [amd64, arm64]
  ```
  Each job runs `docker buildx bake --set target.platform=linux/${{ matrix.arch }}`.
- **Lean Go builds**
  Compile binaries with trimming flags:
  ```bash
  go build -ldflags="-s -w" -trimpath ./cmd/...
  ```
- **Smaller images**
  Update `.dockerignore` and COPY steps to skip docs and scripts.
  Switch runtime images to `gcr.io/distroless/static` once Python is gone.
- **UPX compression**
  Prototype:
  ```bash
  upx -9 bin/fluxi
  ```
  Measure start time vs. size.
- **WASM with TinyGo**
  Enforce in CI:
  ```bash
  tinygo build -target wasm -o webui/doc_preview.wasm ./cmd/doc_preview
  ```
- **Taskfile**
  Create `Taskfile.yml` with tasks for build, test and push.

- Investigate `GOGC` values for orchestrator and workers to reduce pause times. Document findings in `FutureIdeas.md`.
- Prototype a doc chatbot that uses RAG and cites sources. Start with the interactive assistant concept.

## 10. Fluxibri Node Implementation

*A tiny bird flutters from panel to battery, guiding every watt.*

- Real-time monitoring for inverters, batteries and smart meters via Modbus/TCP.
- Forecasting engine using weather data and historical usage patterns.
- Control logic to optimise charge/discharge cycles and shift loads.
- User-defined goals for self-consumption, cost savings and backup reserve.
- Persist energy metrics in a local time-series database for graphs and CSV export.
  Implement a simple collector and HTTP endpoint:

  ```go
  type Metric struct{ Time time.Time; PV float64; SOC float64 }
  func record(m Metric) { influx.WritePoint("energy", m.Time, m) }
  func metricsCSV(w http.ResponseWriter, r *http.Request) {
      rows := influx.Query("select * from energy")
      csv.NewWriter(w).WriteAll(rows)
  }
  ```
- Add a flexible load scheduler that activates devices when surplus PV is forecast.
  ```go
  func manageLoads(m Metrics) {
      avail := m.Forecast - m.BaseLoad
      for _, dev := range cfg.FlexibleLoads {
          if avail <= 0 {
              break
          }
          if !dev.Active {
              mqtt.Publish(dev.Topic, "on")
              avail -= dev.Power
          }
      }
  }
  ```

### Local AI Orchestrator

*Heavy jobs should wait until the sun powers their wings.*

- Containerise LLM and vision services on the node.
- Schedule and throttle AI tasks based on available power.
  ```go
  func dispatch(job Job) {
      mode := energy.Status()
      switch mode {
      case "performance":
          sendToGPU(job)
      case "eco":
          if job.Priority < 5 {
              delayQueue.Push(job)
              return
          }
          sendToCPU(job)
      default:
          sendToCPU(job)
      }
  }
  ```
- Spread asynchronous indexing and RAG tasks across the day so the CPU handles them during PV surplus.
- Document a scheduler that batches small jobs and defers them until forecast sunny periods.
- Expose a local API (REST or WebSocket) for integrations.
- Secure updates with delta downloads and manual opt-out.
- Ensure all AI processing stays on-site:
  - Add a configuration flag `AI_OFFLINE_MODE` that blocks outbound network traffic for AI containers.
  - Require token-based authentication for any remote API calls.
  - Document a USB update workflow for environments with no internet access.
    ```bash
    mount /dev/sda1 /mnt/usb
    fluxibri update /mnt/usb/update.tgz
  umount /mnt/usb
  ```

### Model Sync & Routing

*A poised hummingbird syncs its wings before soaring.*

- Stabilise model downloads via `huggingface_hub.snapshot_download()` with resume support.
- Cache models in `FLUXIBRI_MODEL_DIR` to avoid duplicate transfers.
- Provide a `ModelLoader` that loads HF weights with `device_map="auto"` and optional `load_in_8bit`.
- Add a minimal smoke test to verify generation after loading.
- Draft an `Orchestrator` struct that registers models and chooses one via `choose_model()`.
  ```go
  func (o *Orchestrator) chooseModel(q string) string {
      if strings.Contains(q, "science") { return "science-model" }
      return "default"
  }
  ```
- Include a simple architecture diagram mapping Query -> Orchestrator -> Model.
- Outline the daily task split across three developers for clarity.
- Accelerate downloads with `HF_HUB_ENABLE_HF_TRANSFER=1` and show a progress bar for huge models.
- Investigate embedding-based and LLM-driven routing (e.g. `semantic-router`, LangChain) for specialised models.
- Document bitsandbytes quantisation and CPU fallbacks so every setup can run at least one expert model.
- Add `ModelManager.ensure_model_available(model_id)` to avoid repeated downloads and expose a `fluxibri model download` command.
  ```go
  type ModelManager struct{dir string}
  func (m *ModelManager) Ensure(repo string) string {
      path := filepath.Join(m.dir, repo)
      if _, err := os.Stat(path); os.IsNotExist(err) {
          snapshot_download(repo, local_dir=path, resume_download=True)
      }
      return path
  }
  ```
- Bundle a `LoadedModel` struct holding `model` and `tokenizer` for easy orchestrator registration.
- Create a `fluxibri smoke` helper that generates a short test reply after loading a model.
- Summarise insights from llama.cpp, Ollama and vLLM in a new `Model_Pull_Best_Practices.md` guide.
- Profile common desktop CPUs and GPUs to map suitable model sizes. Capture results in `benchmarks/Local_Model_Profiles.md`.
- Outline an inference pipeline with optional tool calling and note how the orchestrator selects tools per job.
- Investigate multimodal models with `llama-server` and log benchmarks in `benchmarks/mm_pipeline.md`.
- Document cross-platform Wails v3 setup with a Svelte UI. The README states:
  "Build desktop applications using Go & Web Technologies." «0a9c1c†L5-L7»
- Benchmark key GGUF models via `llama-cli -hf <model>` and summarise memory
  usage and speed in `benchmarks/GGUF_Benchmarks.md`. «e1b053†L281-L296»
- Design an orchestrator control panel in the desktop app to start jobs, adjust
  resource profiles and show live metrics.
- Collate CPU, GPU and RAM profiles for popular models in
  `benchmarks/Local_Model_Profiles.md` to guide selections.

### Hardware Integration & Testing

*Each prototype installation tests a new feather.*

- Trial setups from 800\u200fW balcony kits to 30\u200fkW arrays.
- Integrate smart plugs, thermostats and EV chargers via MQTT or Zigbee.
- Implement safety cut-offs and graceful islanding.
- Simulate grid outages and sensor failures to verify islanding and recovery:
  - Build a test rig that briefly disconnects mains input while logging battery response.
  - Mock sensor readings in software to trigger failover routines.
  - Verify the node resynchronises automatically when power returns.
  - Implement a watchdog loop reacting within 100ms:
    ```go
    func gridWatch() {
        prev := grid.Online()
        for {
            now := grid.Online()
            if now != prev {
                if !now {
                    enterIsland()
                }
                prev = now
            }
            time.Sleep(100 * time.Millisecond)
        }
    }
    ```

### User Interface

*Show every flutter on a clear dashboard.*

- Web dashboard with solar, usage, battery level and running devices.
- Control panel for energy goals and appliance schedules.
- Notifications for battery or forecast events, plus AI tips.
- Desktop app using Wails v3 and Svelte for offline access.
- Add a control panel to start/stop the inference pipeline and show the current job queue.
- Display CPU, memory and VRAM usage by polling the orchestrator.
- Document cross-platform packaging steps in `technical/guides/Desktop_Builds.md`.
- Translate interface starting with English and German, with high-contrast and keyboard navigation options:
  - Add an i18n layer with JSON translation files and a language toggle.
  - Implement a high-contrast theme and ensure all controls have keyboard focus indicators.
- Support user accounts and multi-tenant setups for coworking spaces:
  - Introduce a simple login system with admin and member roles.
  - Track per-tenant energy and AI usage for billing.

### Cooperative Cloud & Community

*Together we fly further.*

- Update server distributing models and software.
- Community portal with docs, forum and shared stories.
- Optional stats sharing to refine algorithms.
- Pilot energy sharing between nearby nodes.

### Business and Deployment

*Prepare the nest for many birds.*

- Comprehensive docs and training for installers and users.
- Hardware kits via partnerships with manufacturers.
- Ensure electrical and data protection compliance.
- Run pilot programs across home, SME and NGO sites.
- Establish support channels with local technicians.
- Adopt the MoSCoW method to prioritise tasks for the first MVP.
  - Tag backlog entries with `Must`, `Should`, `Could` or `Won't` so priorities remain visible.
  - Focus on the `Must` items to deliver a lean first release before tackling lower categories.
  - Capture short notes on each ranking in `docs/general/README.md` so newcomers understand the trade-offs.
  - Review the list monthly and downgrade any lingering "Should" or "Could" items.
  - Keep categories balanced so the number of "Must" tasks stays achievable.
  - For a deeper explanation and related frameworks, see [Methodologies](Methodologies.md).

### Business/Finance

*Keep the ledger crisp.*

- Keep quarterly reviews updated and link the latest CSV via [finance/README.md](../business/finance/README.md).

### Scaling & Future

*The swarm keeps evolving.*

- Predictive maintenance and advanced energy trading.
- Manage heating and EV charging as sector coupling.
- Resilient mesh or LTE links and security audits.
- Simplified plug-and-play hardware kits.
- Outreach material for municipalities and case studies.
- Document the delta between early PV-only notes and the new local AI stack.
  Restructure the outreach docs (OnePager, Short, Complete and Appendix)
  so the energy-aware AI angle is front and centre. Gather
  international benchmarks for similar edge AI or microgrid projects.
- Compile references from sources like OpenEMS, Linux Foundation and Edge AI Vision
  to strengthen the research notes.

*Takeaway: Implementing these steps brings Fluxibri from concept to a reliable community energy platform.*

## 11. Llama backend integration tasks

*A quick wingbeat lets the local backend take flight.*

- [ ] Implement `llamaService` with C API calls so `Generate` streams tokens and `Embed` returns vectors.
- [x] Provide a simple `Worker` type that queues prompts and reuses a loaded `Model`.
- [ ] Add `llamaServerService` that forwards requests to a remote llama.cpp instance. Clients configure `LLAMA_SERVER_ENDPOINT`.
- [ ] Research sharding options and keep a placeholder `ShardService` stub for future multi-node inference.
- [x] Implement `LLMPool` to balance multiple backends with a round-robin strategy. Include a dummy llama service for local tests.
- [x] Add early checks in `fluxi.sh` and `run_everything.sh` that run `setup_llama_cpp.sh` when `libllama.a` is missing.
- [x] Verify amd64 and arm64 builds by cross-compiling `libllama.a` and the Go binaries; update docs with the steps.
- [x] Expand Quickstart and Troubleshooting to mention `FLUXIBRI_BACKEND=llama.cpp` and `LLAMA_SERVER_ENDPOINT`.
- [x] Write unit tests covering `NewFromEnv` and the new `llamaService` functions.
- [x] Document the backend in the guides so contributors know how to enable it.

*Takeaway: once complete, the stack runs smoothly on llama.cpp across architectures.*

## Done

The following milestones are finished and archived:

- Split guides into beginner and advanced tracks and added `technical/guides/README.md`.
- `scripts/run_everything.sh` wraps `fluxi up` and checks prerequisites.
- Compose profiles documented for common workflows and Buildx caching enabled via `.buildx-cache`.
- `NodeRegistry` hot‑reloads `nodes.yaml` and validates IP/MAC addresses.
- `validate_nodes.go` checks `infra/nodes.yaml` before deployments.
- `dev_startup.sh` now fetches `llama.cpp`, builds `libllama.a` and validates GGUF headers automatically.
- The gRPC backchannel stub is documented in [Backchannel How-To](../technical/concepts/Backchannel.md).
- A stub web interface starts and stops the stack and uses the retro theme.
- Basic ONNX runtime backend added; set `FLUXIBRI_BACKEND=onnx`.


### KV Cache Optimization Strategies
*A focused flutter for leaner memory.*

- Evaluate constant-size caches like **MorphKV** to keep a fixed memory footprint.
- Explore cache compression schemes such as **MiniCache** to merge similar layers.
- Prototype selective retention (**SnapKV**) so only attention-relevant tokens stay in the cache.
- Experiment with dynamic KV quantisation (**AQUA-KV**) to shrink memory without quality loss.
- Test retrieval-based caching (**RetrievalAttention**) that offloads past KV to CPU and fetches on demand.
- Combine sliding-window caches with **Grouped-Query Attention** to reduce per-token storage.
- Adopt **PagedAttention** for page-based KV storage and prefix sharing across requests.
- Compare static versus dynamic caches and reuse common prefixes to cut start-up latency.

*Takeaway: better caching keeps throughput high even with huge contexts.*
