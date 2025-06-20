---
title: Backlog
summary: Collection of pending documentation tasks and ideas.
updated: 2025-06-20
---

# Backlog

This backlog collects ideas that have not yet been prioritized.

This file collects open ideas for improving the documentation structure.

- ✔ Split guides into beginner and advanced tracks so new users only see the minimal steps required. Added guides/README for orientation.
- **Done:** `run_everything.sh` checks prerequisites and prints missing tools.
- **Done:** Added `scripts/run_everything.sh` to wrap `go run ./cmd/fluxibri dev-up`. This simplifies the quickstart after building the images.
 - ✔ `dev-up` now picks free ports for the orchestrator and retriever. Set `ORCHESTRATOR_GRPC_PORT` or `RETRIEVER_PORT` to override. See the [Retriever guide](guides/Retriever.md) for details.
- **Done:** Documented the Compose profiles in more detail for common development workflows.
- ✔ Added examples for using a remote registry such as GHCR with authentication.
- Hold a short team session each month to prune completed tasks and archive stale entries.
- ✔ Note IPv6 issues: buildx may fail pushing to `localhost`. Document using `127.0.0.1` and add a check in `build_everything.sh`.
- Document that the Buildx builder needs `--driver-opt network=host` to reach a local registry. Place this note right after the IPv6 workaround so developers spot it quickly.
- ✔ Enable Buildx layer caching via `.buildx-cache` to speed up repeated builds.
- ✔ `CACHE_DIR` overrides the cache location so multiple projects can share it.
- ✔ `build_everything.sh` runs tests by default; set `RUN_TESTS=0` to skip them.
- ✔ Added `test_fluxi_chain.sh` for a dry-run check of `fluxi up` so script regressions surface early.
- ✔ Added `fluxi.sh deinstall` to wipe BuildKit caches and reset Docker.
- ✔ Unified environment variable name to LLAMA_SERVER_ENDPOINT.

- **High Priority:** Remove remaining Python dependencies and migrate helper scripts and tests to Go.

  - ✔ Reimplemented `scripts/gen_doc_index.py`, `hardware_inventory.py`, `osv_scan.py` and `download_models_env.py` in Go.
    - `gen_doc_index` is now a Cobra command with flags for docs directory, output file and concurrency.
    - `hardware_inventory` already exists in Go and gains a flag to output YAML.
    - `osv_scan` wraps [`osv-scanner`](https://github.com/google/osv-scanner), summarises vulnerabilities and stores reports under `osv-report.json`.
    - `download_models_env` clones Hugging Face repos via `git` and loads variables from `.env`.
  - ✔ Removed Python test suite and the generated gRPC stubs. Go tests now cover all scenarios.
  - ✔ Convert `tests/` to use Go's testing package and drop pytest. Introduce [Testify](https://github.com/stretchr/testify) for assertions.
  - ✔ Remove `poetry` and clean up Python config once all code is ported.

- ✔ Explore structured logging with [Zap](https://github.com/uber-go/zap) and keep the standard library as fallback.
  - ✔ Introduce [Testify](https://github.com/stretchr/testify) for new Go tests to reduce boilerplate.
- ✔ Document the existing Cobra CLI and Go-Redis integration for contributors.
- ✔ Add integration tests for the Go retriever service using a real Redis setup
- Provide a smoke test for `run_everything.sh --build-images` that verifies the
  stack responds to a basic gRPC health check once models are present.

**High Priority:** Run the manual smoke tests from `docs/guides/SmokeTests.md`
with `scripts/run_smoke_tests.sh` to confirm the stack works end-to-end.
✔ The environment now starts correctly. The `exec` command in
  `dev_startup.sh` passes `GOTOOLCHAIN` via `env`, fixing the previous
  build failure.

- ✔ Extended System Requirements with verification commands for each prerequisite.
- ✔ Consolidated Quickstart into its own guide for easier onboarding.
- ✔ Integrate `go test ./...` into `scripts/build_everything.sh` for automated
  verification before multi-arch builds.
- ✔ Added `ActiveSince` RPC to the NodeRegistry service and documented usage.
- Add a pre-commit hook that checks Markdown files for English text, skipping `docs/business/nerdtime`.

### Orchestrator

- ✔ NodeRegistry now hot-reloads `nodes.yaml` when modified and logs each reload.
- ✔ Invalid IP or MAC addresses are logged with the file path when loading `nodes.yaml`.

- ✔ Remove Python energy manager tests after migrating functionality to Go
- ✔ Remove remaining references to the old `fluxibri.energy` package from Python tests
- ✔ Consolidate marketing notes into a single playbook, removing duplicate unique selling points and logo docs.
- ✔ Add a **Projects** section in the documentation navigation and move Nerdtime under it.
- **Done:** Extended the marketing playbook with updated **800\u202fW balcony PV** numbers and deeper competitor research.
- Track competitor success metrics (stars, token prices) quarterly and update the playbook as needed.
- ✔ Document independent offline-LLM startups like Ollama, LocalAI and GPT4All for comparison.
- **Done:** Summarize balcony PV regulations across key markets (DE/EU/US) for bundling guidance.
- **Done:** Capture empathy maps for the Solar-savvy Freelancer, Tech-savvy Teacher and Coworking Host personas.
- **Done:** Map core Jobs-to-be-Done from the marketing playbook to existing features and note gaps.
- **Done:** Draft a short customer journey for the Tech-savvy Teacher showing discovery, installation and classroom use.
- Summarise value proposition highlights per persona in a reusable canvas.
- **Done:** Removed remaining duplicate concept, guide, status and test docs. A single set of documents remains.
- **Done:** Updated READMEs to reference the `docs/business` folder as the location for the Marketing Playbook.
- **Done:** Summarized the cooperative founding plan in `Fluxibri_Cooperative.md` and linked to the Business Punk article.
- **Done:** Researched the combination of **SCE** and **DAO** as a hybrid legal structure for cross-border projects.
- **Done:** Added further references about SCE formation, cooperative principles and DAO risks to strengthen the investor pitch.
- **Done:** Expanded the investor pitch with a budget table showing initial capital needs.
- **Done:** Created a 24-month financial plan to refine the investor pitch.
- **Done:** Revised community space rent to €30k per year in the investor financial plan.
- **Done:** Expanded `Fluxibri_Cooperative.md` with reasons why a cooperative is advantageous over a GmbH.
- **Done:** Raised the funding requirement to €300k–350k to cover additional staff and legal counsel.
- **Done:** Highlighted Business Punk's Generation Z quote in the investor pitch and vision docs.
- Develop investor memorandum showcasing the SCE+DAO cooperative model with clear ROI projections.
- Evaluate tokenised voting as a long-term option once EU regulations and practical examples emerge.
- Prototype DAO capsules as a bonus program to test token incentives before adopting full governance on-chain.
- **Done:** Added a dedicated business backlog and vision document with short-, medium- and long-term goals.
- Document the SCE capital deposit process with sources from EU Regulation 1435/2003.
- ✔ Document a consistent reference style for web citations.
- ✔ Added `scripts/make_citation.sh` to fetch snippets and generate IDs. (removed in July 2025 in favor of plain `curl` and direct URLs)
- **Done:** Summarised purpose-driven startup capital case studies for the investor docs.
- **Done:** `dev_startup.sh` regenerates `docs_index.json` via `go run ./cmd/gen_doc_index` before invoking `dev-up`.
- **Done:** Added `dev_startup.sh` and `run_smoke_tests.sh` for manual and automated startup checks.
- ✔ Extended smoke test guide with docs_index check and note that images are unnecessary before running.

 - **Fluxibri outreach is deferred, but #nerdtime cross-posting continues.**
 - #nerdtime remains a hobby effort and should not reference internal Fluxibri operations.

- **Done:** Plan Nerdtime channel rollout. Medium first, then blog cross-post, followed by Instagram, LinkedIn and Dev.to snippets.
- **Done:** Cross-posted the Medium debut article to the project blog with the canonical link. See [`Debut_Channel_EN.md`](business/nerdtime/Debut_Channel_EN.md).
- Remind contributors to consult [`Canonical_Link_Guide.md`](business/Canonical_Link_Guide.md) whenever they cross-post an article.
- ✔ Create Instagram carousel text snippets from the German draft.
- ✔ Remove the German draft after migrating its key points.
- **Done:** Review the automatic English translation for accuracy and tone.
- Keep the Dev.to and GitHub summaries in `Channel_Plan.md` until the Medium article and blog cross-post are live. Publish separate articles only if the content grows beyond a short summary or professional outreach requires LinkedIn.
- Collect niche developer communities (Hashnode, Hacker Noon, Daily.dev, Lobsters, relevant subreddits) for optional cross-posting once the main article is published.
- Evaluate DZone as an additional outlet. Use a trimmed tutorial and link back to the Medium version.
- Pitch an architecture-focused guest post to InfoQ highlighting lessons from `libbinding.a`.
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
- ✔ Added `scripts/validate_nodes.go` to check `infra/nodes.yaml` for duplicate IP or MAC entries before deploying.
- ✔ Document cross-compiling with [xgo](https://github.com/karalabe/xgo#readme) so Go binaries build for ARM64 on x86 hosts. Added [Xgo_Cross_Compile.md](guides/Xgo_Cross_Compile.md).
- Add notes on RISC-V builds; manual toolchain install and `GORISCV64` flag needed until xgo supports the architecture.
- Summarise research on documentation management and evaluate a docs-as-code workflow with automated metadata checks.
- Investigate exporting static HTML from the fasthttp doc server and integrate search so no additional build step is required.
- Investigate LLM-based tooling to summarise Markdown files and flag outdated sections. Prototype a job that reads `docs_index.json` and generates per-file digests.
- ✔ Provide an example `ENG_PV_FORECAST_URL` using OpenWeatherMap's Solar Radiation API and document the JSON fields.
- ✔ Add `ENG_TARIFF_URL` and price thresholds to control the mode based on dynamic electricity rates.
- Schedule periodic hardware inventory updates via `go run ./cmd/hardware_inventory` on each node.
- ✔ Prototype a scheduler that selects workers based on the stored hardware information.
- ✔ Documented the scheduler concept and explored weighted scoring for GPU and memory.

## Future Ideas

- ✔ Add a pre-flight check to dev_startup.sh to verify Go is installed and provide guidance if missing. dev-up now aborts early when `go` is unavailable.
- ✔ Removed the `poetry` pre-flight check from `dev_startup.sh` since documentation generation no longer depends on Python tooling.
- ✔ dev_startup.sh now checks `SMALL_MODEL_PATH` and `BIG_MODEL_PATH` and aborts
  when the models are missing.
- ✔ Create helper script `download_models_env.py` to fetch models defined in `.env`.
 - **Done:** Added `Debut_Channel_EN.md`, `FutureIdeas.md` and the archive pages
   to the documentation index for easier discovery.
- ✔ dev_startup.sh lädt jetzt `.env` automatisch, wenn vorhanden.
- Investigate Windows build support for go-llama.cpp and update Makefile accordingly.
- Replace the temporary token history vector with a ringbuffer for lower memory usage.


Pending before the first public release:

- ✔ Add `verify_models.py` to check SHA256 sums of downloaded GGUF files.
- **Done:** Document hardware and RAM requirements per model in `models/README.md`.
- Highlight that `download_models_env.py` should run before `dev_startup.sh`.
- ✔ `run_everything.sh` now triggers `download_models_env` when models are
  missing. Private repositories still require `HF_TOKEN` in `.env`.
  The script aborts with a clear message if the download fails.
✔ dev_startup.sh builds `libbinding.a` when missing and exports `CGO_LDFLAGS` automatically.
✔ dev_startup.sh validates the GGUF header and aborts when the model architecture is unknown.
- Added helper `llama_env.sh` to export CGO flags for manual `go test` runs.
- ✔ Mention `SMALL_MODEL_REPO` and `BIG_MODEL_REPO` variables in the Quickstart.
✔ setup_buildx_builder.sh keeps caches intact by detecting host network with a
  regex and skipping unreachable checks for the local IP.

- ✔ Outline gRPC backchannel loops in the docs and finalise a minimal Go stub for dynamic context requests. See [Backchannel How-To](concepts/Backchannel.md) and roadmap task **CTX-18**.
- ✔ Prototype the Ragnarök benchmark to evaluate retrieval and generation quality reproducibly. Documented usage in guides/Ragnarok_Benchmark.md.
- Extend the Memvid MP4 store with a pure Go encoder, optional HNSW index and FFI wrapper for [memvid-rs](https://github.com/AllenDang/memvid-rs).
- ✔ Micro worker for Raspberry Pi 4 that runs 4‑bit models and integrates via Docker routing.
- ✔ Document using a network share for model files and show `mount_model_cache.sh` mounting the share.
- **Future feature:** keep model weights on local storage for now. Revisit the mount script once multi-node deployments are stable.
- Add installer option to use `~/Fluxibri lokal/` as the default MODEL_CACHE when no environment variable is set.
- ✔ Provide a Chaos-Monkey cron example that kills random workers to test resilience. The service now uses `scripts/chaos_monkey.sh` (see [tests/README.md](tests/README.md))
- ✔ Document how to run `go run ./cmd/osv_scan` so developers can check third-party dependencies with [OSV-Scanner](https://github.com/google/osv-scanner). The tool writes `osv-report.json` for further analysis.
- Evaluate using the Go vulnerability checker [`govulncheck`](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) as an alternative or addition to OSV-Scanner. Compare the results and document a recommended workflow.
- ✔ Add a short note in the CLI Quickstart explaining how to enable the gRPC backchannel with `ENABLE_BACKCHANNEL=true` and how to trigger a context request.
- ✔ Summarised the Kolibri/Fluxkompensator theme in a "Brand Vision" doc and adopted the playful tone across README and guides.
- Gather requirements for a minimal GUI or interactive CLI menu. Evaluate Go TUI libraries such as [Bubble Tea](https://github.com/charmbracelet/bubbletea), [tview](https://github.com/rivo/tview), [gocui](https://github.com/jroimartin/gocui) and [termui](https://github.com/gizak/termui). Compare features, maintenance activity and learning curve. Start with a tview-based prototype that lets users load models interactively.
- Draft a very lean marketing website concept. Start with a single landing page and mostly placeholder sections for features, community and business.
- ✔ Create a stub web interface as its own service. The UI runs locally and stays isolated from other components. Provides basic start/stop endpoints and a placeholder page.
- ✔ Outline minimal functions for the local web interface: start/stop the stack, load model weights and show basic service status.
- ✔ Reused the neon "Nerdtime 1" color palette for a consistent mood and adapted the docs theme to the Fluxibri colours.
- ✔ Flesh out the retro design in the web UI with a simple header and accent colour. Include a placeholder logo slot so the interface is ready once graphics are available.
- ✔ Draft the Fluxibri logo: a tech-inspired neon hummingbird that looks friendly and helpful.
- ✔ Integrate the final vector logo and gradient palette into the internal doc server once the design is approved.
- ✔ Initial vertical navigation with dividers and hover highlights implemented. Next evaluate a collapsible side panel for complex docs.
- ✔ Add Space Grotesk headings and active link highlighting to match the design guide.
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

- ✔ Detect the Hugging Face token saved by `huggingface-cli login` so `download_models_env` works without setting `HF_TOKEN` manually.
- ✔ Convert existing binary test data to a text-based format like Base64 so repository diffs remain reviewable.
- Set up a weekly cron job that runs `check_module_updates.sh` and emails the results to maintainers. This ensures dependencies stay on the latest stable releases.
- Implement a real email service for module update notifications and remove the
  stub message from `check_module_updates.sh`.
- ✔ Document advanced Git LFS options such as `GIT_LFS_SKIP_SMUDGE` and pruning commands for large repositories. See [guides/Git_LFS_Tips.md](guides/Git_LFS_Tips.md)
- ✔ Add troubleshooting notes about CPU flags and "illegal instruction" errors when building for different architectures.
- Evaluate vLLM, TensorRT-LLM and llama-server as alternative GPU backends and
  document benchmark results. See [benchmarks/vllm_vs_llamacpp.md](benchmarks/vllm_vs_llamacpp.md) for the initial comparison.
- ✔ Documented CPU/GPU interplay. TODO: integrate energy-aware scheduling into the Energy Manager.
- Expand P2P Token Marketplace concept and link it with the Energy Manager for selling or donating surplus compute.

- Design a plugin architecture so new connectors and worker types can be loaded without changing the core. Document the interface and provide examples.
- Introduce Google Wire for compile-time DI. A stub injector now exists under `cmd/orchestrator/wire.go`; expand this to more services and measure build impact.
- ✔ Switch JSON handling to goccy/go-json for faster serialisation on Raspberry Pi devices.
- Add event-based triggers to start workflows via Git webhooks or message queues. This improves CI/CD integration.
- Expose metrics via Prometheus and prepare a simple dashboard to monitor orchestrator and workers.
- Spin up a lightweight `pprof` HTTP server in `cmd/orchestrator` for runtime profiling, guarded by a debug flag.
- Outline containerized execution of tasks and evaluate Kubernetes for scalable orchestration. Provide deployment manifests once the proof of concept runs.
- **High Priority:** Secure all gRPC services with TLS and optional mTLS. Provide a setup guide and fallback flags for local testing.
- **High Priority:** Migrate the large worker to `llama-server` for faster inference and simpler maintenance. `fluxi up` loads `.env` before building and variables set in the shell override its values, so the helper skips the `go-llama.cpp` step when this backend is active.
- <a name="binding-cuda-note"></a>
- ✔ The old `patches/1902-cuda.patch` was removed. CUDA bindings now reside in `binding_bindings.cpp`, so the helper skips patching upstream. Docs now reference this approach in [Go and ko Setup](guides/Go_Ko_Setup.md).
- Evaluate [KubeEdge](https://github.com/kubeedge/kubeedge) as an alternative to k3s for larger federated deployments. Document pros and cons once a prototype runs.
- **Low Priority:** Explore storing embeddings or video segments in the [KTX2](https://www.khronos.org/ktx/) format for GPU-friendly retrieval. Document advantages like memory-mapped uploads and universal GPU texture support.
- Prototype an active learning loop using [ModAL](https://github.com/modAL-python/modAL) to refine retrieval quality based on user feedback.
- Implement a central health dashboard that aggregates gRPC health results. Start with a polling script and later feed the data into Prometheus.
- Expose energy metrics via gRPC or Redis so the Energy Manager can operate without a dedicated HTTP API.
 - Evaluate lightweight search and caching options to keep the fasthttp doc server performant.
- Evaluate VideoCore VII GPU on Raspberry Pi 5 for KTX2-based reindexing. Measure energy cost vs. CPU mode.
- Test asynchronous Memvid rebuilds on a small Raspberry Pi 4 cluster with KTX2; provide CPU fallback guidance.
- ✔ Provide an onboarding guide that links to the internal doc server and summarises the repo structure.
- ✔ Added a simple Business Onboarding page for non-technical collaborators.
- Defer publishing a public documentation site until the internal server and onboarding flow are stable.


## Priority snapshot (July 2025)

Most important near‑term tasks:

- Integrate energy-aware scheduling into the Orchestrator so jobs pick GPU or CPU workers according to the current mode.
- Harden the container setup: enable TLS for Buildx/registry connections, add firewall guidance and explore a simple secrets vault.
- Provide a plugin architecture for custom connectors and worker types to keep the core slim.
- Evaluate k3s for multi-node orchestration and offer deployment manifests once stable.
- Prototype the P2P token marketplace tied to the Energy Manager for sharing surplus compute.

Low-priority ideas:
- Maintain the fasthttp-based doc server that serves each Markdown file on its own page.
- Add options to customize the animated bird and color theme in the internal doc server.
- Gather a small moodboard of neon hummingbird illustrations and link it in the design strategy.
- Draft marketing site copy and a retro web UI beyond the current placeholder.
- Experiment with Graph-of-Thoughts and Chain-of-Drafts for advanced retrieval but keep them optional.
- Write the terminal history article "Humans Who Stare at Consoles" for #nerdtime when time permits.
- Collect precise per-query energy metrics before refining CO₂ savings claims in marketing material.
- Document integration with Jupyter notebooks for the new Data Scientist persona.


## OpenAI-compatible API and streaming
Like a hummingbird sipping from modern flowers, our API should speak a familiar language while staying light on resources.
- Add optional REST endpoints using fasthttp that mirror OpenAI's `/v1/chat/completions` and `/v1/embeddings` routes. Translate requests to the existing gRPC services.
- A first version now lives in `cmd/api_server` and streams tokens via SSE.
- Provide Server-Sent Events streaming so clients can receive tokens in real time.
- Offer a configuration flag for GPU offload layers via `LLAMA_GPU_LAYERS` and document typical values.
- Bundle prebuilt `libbinding.a` binaries per architecture to simplify local builds.
- Draft a multi-stage **Research Crawler** so our hummingbird can gather facts from the web while respecting site policies. Start with vetted technical sites, then expand to broader exploration. Plan an ethics workshop and support energy-friendly runs on a Raspberry Pi 5 with optional overrides for deep dives. The crawler relies on a Redis queue, the gRPC-based APIFetcher and a small summariser model such as **Phi-3 Mini** or **Mistral 7B**. Document the architecture in [Research Crawler](concepts/Research_Crawler.md).
