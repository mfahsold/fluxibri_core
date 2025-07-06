---
title: Future Ideas
summary: Research insights on modern approaches to run Go code efficiently
updated: 2026-10-06
---

## Efficient and robust Go code

- **Profile-guided optimization (PGO)** improves runtime. Go 1.22 notes that most programs see 2–14% faster execution when PGO is enabled.
- **Closer GC metadata** in Go 1.22 reduces memory overhead by about 1% and speeds up programs 1–3%.
- **Cleanups and weak pointers** in Go 1.24 provide `runtime.AddCleanup` and `weak.Pointer` for automatic resource release in caches and similar structures «ac53d7†L10-L20» «dad59b†L150-L164»
- **Swiss Table maps** debuted in Go 1.24 for faster map operations «77a39e†L451-L460». ByteSizeGo explains the benefits «831e2a†L15-L22» and DoltHub details its early adoption «d56964†L1-L14». The Go team measured up to 60% faster map operations and a ~1.5% CPU time gain overall «64da07†L1-L4».
- **All caches benefit** because Go's built-in map now uses Swiss Tables under the hood. The NodeRegistry, Memvid store and energy manager's price cache all keep good lookup performance even when the data grows or is touched frequently during hardware-near operations.
- **Tune the garbage collector** via the `GOGC` environment variable. Cloudflare shows that adjusting `GOGC` and enabling `GODEBUG=gctrace=1` reveals collection impact.
- **Crypto performance** can jump dramatically with Cloudflare's Go fork, which reports AES‑128‑GCM at over 2 GB/s—about 23× faster than Go 1.4.2.
- **Concurrency mindset** from Effective Go: *Do not communicate by sharing memory; instead, share memory by communicating.*

### Code hygiene to prevent waste

- **Use static analysis**: run `go vet` and [Staticcheck](https://staticcheck.io/) to catch common mistakes early.
- **Format and lint** with `gofmt` or `goimports` so the codebase stays consistent.
- **Close resources** promptly. File handles and network connections leak memory if left open.
- **Pass `context.Context`** into goroutines and cancel them to avoid goroutine leaks.
- **Profile with `pprof`** to track down unexpected allocations or CPU spikes.

## Open questions

- Should Cloudflare's crypto optimisations be integrated or are upstream updates sufficient?
- Is PGO worth the build overhead for all services or only CPU-heavy ones?
- How much can upcoming generational GC shrink resource usage further?
- Investigate whether a tool like r.jina.ai or a local tool such as `lynx -dump` could automate stable citation snippets for blog posts.
- TinyML frameworks:
  - TensorFlow Lite Micro or microTVM as options for microcontrollers
  - Nur für sehr kleine LMs sinnvoll und aktuell kein Schwerpunkt
- Add a pre-commit hook to warn about non-English text in documentation files. Exceptions would be the outreach translations under `docs/business/nerdtime`.


## Retrieval and benchmarking ideas

- gRPC backchannel loops could stream additional context chunks during generation. The Redis buffer already exists, but scoring via Cross‑Encoder needs research. The idea follows the dynamic retrieval plan from DRAGIN (2024).
- **Deep Research** expands this idea with an autonomous planning agent. The agent decomposes complex questions, triggers multiple backchannel searches and merges the snippets into a sourced answer. A self-reflection loop checks each draft before returning the final response. See [Deep Research](technical/concepts/Deep_Research.md) for the planned architecture.
- Ragnarök provides a repeatable benchmark suite for RAG systems. Integrating it early will show progress on retrieval quality. See [arXiv:2406.16828](https://arxiv.org/abs/2406.16828).
- Memvid's MP4 store avoids a heavy database. A Go encoder plus optional HNSW index would speed up searches on small devices. The Rust reference implementation promotes a single binary approach.
- Hybrid or parallel retrieval modes could query Memvid and RediSearch in tandem to mix speed and recall.
- Explore storing embeddings in the GPU-friendly [KTX2](https://www.khronos.org/ktx/) format. The KTX tools include *libktx* for reading and writing textures, and command-line utilities like `ktx encode` and `ktx transcode`【5d5eee†L1-L13】.
- A micro worker for Raspberry Pi 4 can handle tiny prompts with 4‑bit models like TinyLlama.
- A simple Chaos-Monkey cron kills random workers to validate restart behaviour. (see [technical/tests/README.md](technical/tests/README.md))
- A lightweight fetcher could periodically pull documents from remote APIs
  into `CTX_DOC_DIR` so the context index stays current without manual imports.
- Integrate the new `APIFetcher` gRPC service so workers can request web data
  through the orchestrator. Combine with a search API to gather fresh context.
- Evaluate exposing energy metrics via gRPC or Redis so the Energy Manager no longer depends on a raw HTTP endpoint.
- **Central health dashboard** collecting the gRPC health state of all services
  could alert when Redis or other dependencies fail. Start with a simple polling
  script and expand to Prometheus later.
- Explore AI tools that summarise documentation sections and suggest outdated
  pages to review. Could integrate with the docs-as-code workflow.
 - Explore lightweight search plugins or index caching to keep the Fiber doc server with Bleve responsive on large sites.
- Research how P2P compute networks like Bittensor, Golem and Power Ledger handle token incentives and regulation.
- Prototype a simple worker registration that connects to a P2P marketplace.
  Surplus compute can then be sold or donated automatically. See
  [P2P Token Marketplace](technical/concepts/P2PTokenMarketplace.md) for the idea.
- Explore a plugin marketplace for workflow templates and connectors so the
  community can share integrations easily. A curated catalog would
  differentiate Fluxibri from generic orchestrators.
- Document a plugin architecture for connectors and worker add-ons.
  The concept lives in [technical/concepts/Plugin_Architecture.md](technical/concepts/Plugin_Architecture.md) with sample connectors for Notion, GitHub and RSS feeds.
- Provide a "one click" demo image that starts a small worker so readers can try the binding without cloning the repo. Host it on GHCR and link from the Nerdtime article.
- Finalize the `fluxi pull` command as a lightweight alternative to Git LFS.
  The stub in `pkg/modelpull` already supports resumable HTTP downloads and
  optional GGUF header checks. Future work adds a local cache, registry
  authentication and better progress reporting. See
  [technical/concepts/Fluxibri_Pull.md](technical/concepts/Fluxibri_Pull.md) for the overall vision.
- Document Git LFS partial clone usage and how to clean up outdated LFS objects (see **CLI-16** in the backlog).
- Publish a legal demo using public case law to showcase offline document search and note potential compliance steps for real deployments.
- Provide AVX2/AVX512 build variants to avoid illegal instruction errors on newer CPUs (see **WRK-12** in the backlog).
- Frameworks wie **vLLM** und **TensorRT‑LLM** liefern hohe Performance auf GPUs,
  werden aber wegen des Hardware-Bedarfs vorerst zurückgestellt. Siehe
  **WRK-13** im Backlog, falls später ein dedizierter GPU-Worker bereitsteht.
- Eine energie‑bewusste Strategie könnte CPUs für kleine Modelle nutzen und GPUs
  nur bei ausreichender Solarleistung aktivieren. Siehe
  [CPU/GPU Interplay](technical/concepts/CPU_GPU_Interplay.md) für Details.
- Vermeide Interferenzen zwischen CPU-Threads und GPU-Kernen durch pinned memory und dedizierte Host-Threads.

- **oneDNN** bietet optimierte Deep-Learning-Primitives für CPUs und GPUs und
  unterstützt Intel-, Arm-, NVIDIA- und AMD-Hardware «134068†L1-L21».
- **XNNPACK** fokussiert auf performante Inferenz und deckt ARM, x86,
  WebAssembly und RISC-V ab «71623c†L4-L22».
- **Apache TVM** schließt die Lücke zwischen Frameworks und effizienten
  Hardware-Backends «e6db00†L1-L22».
- **tinygrad** lässt sich leicht auf neue Beschleuniger portieren und setzt auf
  extreme Einfachheit «9a3cfd†L5-L23».
 - Build a tiny Fiber server that mimics OpenAI's API and streams tokens via Server-Sent Events. Map requests to the orchestrator gRPC calls so front-end tools work without modification. **Done** in `cmd/api_server`.
- Expand test coverage across all layers to reach 90% and include chaos as well as energy regression tests.
- Memory-mapped MoE weights with lazy expert loading could shrink the RAM footprint for large models like MiniMax-M1.
- Benchmark tokens per second on common CPUs and GPUs and track energy per token for future scheduling.
- Dynamically shard experts across workers so each node loads only the specialists it can handle.
- Implement gating heuristics so each prompt activates only the required experts.
- Add a policy engine to wake GPU workers when the energy manager reports abundant solar power.
- Add an automatic reload option to `run_internal_doc_server.sh` so documentation updates appear instantly while editing. The final version uses a Go helper with `fsnotify` and falls back to `inotifywait` when needed. **Done**.

### Persistent queue worker
*A patient hummingbird stores each request before sipping them one by one.*

The worker process keeps its model in memory and reads prompts from a simple Redis stream. Each message is handled sequentially so the model's KV cache can persist across jobs.
- Queue incoming prompts with their job ID and desired parameters.
- Pop the next item when the current generation finishes.
- Reuse the shared KV cache to avoid warm-up costs.
- Expose a minimal API so the orchestrator or CLI can enqueue new prompts.

An initial prototype now lives in `cmd/worker_batcher` using Redis lists and a tiny HTTP endpoint.

### DRAGIN-style retrieval loops
*A nimble hummingbird grabs fresh nectar mid-flight.*

Explore DRAGIN-style dynamic retrieval and self-reflective RAG. Prototype a worker that fetches extra context mid-generation and stores snippets in Redis. See [Future Features](technical/concepts/FutureFeatures.md#grpc-backchannel) for background.
- Rerank fetched snippets with a cross-encoder as proposed in **CTX-16** so irrelevant hits trigger another backchannel request.

### Hybrid MoE orchestrator
*A watchful hummingbird routes each ray of sunlight to the right expert.*

This concept combines Mixture-of-Experts models with an energy-aware policy engine. Each worker only loads the specialists it hosts and requests additional experts over gRPC when needed. Gating rules decide which expert runs for a given token, while the policy engine wakes GPU nodes only if the energy manager reports abundant solar power.
Related tasks: **ORC-06**, **WRK-14**, and **ENG-11** in the [backlog](general/roadmap.md).

### Gemma-3n integration
*A tiny gem yet to be embedded.*

Google recently open sourced **Gemma-3n E2B**, a compact 2 GB model. The micro worker could benefit from this new option. Evaluate quantised GGUF releases and update the startup scripts once a stable repo is available.

### Network drop statistics
*Every flutter of the WiFi wings counts.*

Aggregate the `net_watch.log` data into daily summaries and expose them via Grafana. A simple Go tool could parse the log and update a Prometheus textfile collector.

Pseudo-code sketch:

```go
func collect(log string) map[string]int {
    counts := map[string]int{}
    f, _ := os.Open(log)
    scanner := bufio.NewScanner(f)
    for scanner.Scan() {
        parts := strings.Split(scanner.Text(), "|")
        if len(parts) < 3 || parts[2] != "fail" {
            continue
        }
        day := strings.Split(parts[0], " ")[0]
        key := parts[1] + "_" + day
        counts[key]++
    }
    return counts
}
```
