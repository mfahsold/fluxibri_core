---
title: Experimental approaches for retrieval and context preparation in LLMs
summary: Notes on innovative retrieval methods and RAG combinations.
updated: 2025-06-13
---

Great. I'm researching the latest experimental developments for retrieval and context building in LLMs – focusing on agentic retrieval, dynamic graphs, query planning, hybrid indexes and self-reflective RAG combinations.

I prioritise concepts with high innovative potential, concrete implementations and open-source references, regardless of whether they stem from academic papers, indie projects or lab previews.

I'll return with a structured overview, reliable sources and recommendations for your new pipeline.

## Glossary

| Term | Meaning |
| --- | --- |
| **DRAGIN** | Dynamic Retrieval Augmented Generation \u2013 loads extra context during the answer. |
| **CRAG** | Corrective Retrieval-Augmented Generation \u2013 evaluates and corrects retrieved results. |
| **SELF-RAG** | Self-reflective retrieval approach where the LLM reviews its own output. |


## Experimental features

## Agent-based retrieval (“Agentic Retrieval”)

A retrieval approach with autonomous LLM agents steers the search process dynamically. Instead of a fixed pipeline, an agent decides—through reasoning and planning—which knowledge source or index to query and how to proceed. This enables complex multi-step queries and adapts to different user questions. A recent overview defines *Agentic RAG* as embedding autonomous AI agents into the retrieval pipeline. Such agents rely on strategies like self-reflection, planning, tool usage and even multi-agent collaboration to refine context and manage workflows for complex tasks.

**Why is this relevant?** Agent-based retrieval systems overcome the rigidity of classic RAG pipelines. They offer greater flexibility and context awareness: the agent can choose the right knowledge base or perform additional steps. A LlamaIndex blog post showcases an agentic system with multiple indexes. First, a classifier selects the relevant subindex, then an automated mode chooses between chunk‑level search, metadata or full text. This layered decision-making leads to a *fully agentic retrieval system* that adapts to varying queries. For a local setup this is feasible if a capable LLM (possibly quantized on CPU) is available for the planning stages. The agent only analyzes text and takes decisions; it may require several iterations. With smaller models (e.g. Llama2 7B/13B) agentic retrieval can run on CPU, albeit slower.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Agent-based retrieval | Idea | tbd | Research Team | Potential use with small models |

## LangGraph for multi-agent orchestration

**LangGraph** is a Python framework that uses stateful graphs to orchestrate complex agent flows. Multiple LLM or tool agents coordinate via graph nodes that persist state, enabling resumable and parallel execution.

Open-source examples like the [Memvid RAG Agent with LangGraph](https://github.com/Sri-Krishna-V/memvid-rag-agent) show how a video knowledge base can be orchestrated with such graphs.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| LangGraph orchestration | Idea | tbd | Research Team | Stateful graphs for multi-agent workflows |

## Dynamic retrieval plans (adaptive query timing)

Classic RAG pipelines use a single retrieval step before answer generation. Recent work explores **dynamic retrieval plans** that decide **during** generation when and what to query. The DRAGIN framework (2024) analyses the full context to trigger new lookups exactly when needed. Experiments show significant gains on knowledge-heavy datasets.

**Why does this matter?** Dynamic retrieval feeds the LLM with extra knowledge exactly when required, reducing hallucinations on long or multi-part questions. In Fluxibri this would mean adding a controller that monitors generated text and launches searches at key points. Lightweight heuristics or small helper models keep the runtime overhead reasonable.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| DRAGIN planning | Concept | tbd | Research Team | Dynamic on-demand context loading |

## Self-reflective retrieval pipelines and context optimization

Another approach uses **self-reflection** to check the quality of retrieved context and adjust the search if necessary. _Corrective RAG (CRAG)_ adds a lightweight evaluator that scores each query result and decides whether to refine the search. Typical actions include quality scoring, a fallback web search and a "decompose-then-recompose" filter that summarizes only the relevant parts.

Experiments show that CRAG and related **SELF-RAG** techniques can significantly improve answers by letting the LLM evaluate its own context. Such feedback loops are slower but reduce hallucinations. Fluxibri could implement a simplified version where the LLM briefly critiques its first draft and triggers another search if needed.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| CRAG / SELF-RAG | Idea | tbd | Research Team | Self-reflective retrieval pipeline |

## Context reranking with cross-encoders

Vector search can miss relevant passages. **Cross‑encoder models** refine the results by jointly scoring the query and each document. After a standard vector search retrieves the top 20–50 hits, a cross‑encoder reorders them for higher precision. This approach is especially valuable in high‑accuracy domains such as legal or medical texts.

**Relevance and applicability:** Cross‑encoder reranking is well known in information retrieval but rarely used in LLM pipelines. It can greatly improve precision at the cost of extra compute. A lightweight model such as MiniLM (~100 M parameters) can score 20–50 documents on CPU within a few hundred milliseconds. This modest overhead yields almost expert-level ordering of the retrieved context and is feasible for local deployments.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Cross-Encoder reranking | Idea | tbd | Core Team | Quality improvement before the prompt |

## Hybrid vector and symbolic indexes

Pure vector search excels at finding semantically similar passages, whereas symbolic approaches (keyword search, knowledge graphs) offer precise matches. A hybrid strategy combines the two. Research such as the 2025 ACL paper *NeuSym‑RAG* indexes documents both structurally and as vectors so an agent can query each view and merge the results. Benchmarks show that hybrid retrieval consistently outperforms using neural or symbolic search alone, especially on specialized corpora.

**Why hybrid?** Symbolic indexes excel at exact terminology and structure while vector search handles paraphrased or fuzzy queries. A lightweight setup can combine both—e.g. BM25-based full text search plus a vector database. An agent then decides which index to query or merges both results. This reduces costly embedding comparisons yet preserves broad coverage, making hybrid indexes ideal for local deployments.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Hybride Indizes | Konzept | tbd | Research Team | Kombination aus Vektor- und Symbolsuche |

## Retrieval with multimodal features

Future RAG systems will not be limited to text. **Multimodal retrieval** integrates data such as images, charts, tables or audio.

**Practical relevance:** For Fluxibri this means the system could find matching images or tables for a question and show them alongside the answer.

---

Each approach above pushes the boundaries of how LLMs retrieve and use context. Combining these ideas—for instance an agent-based system that searches hybrid sources, filters results with a cross encoder and refines them through self reflection—could create a **highly extensible pipeline** for Fluxibri. The trade-off between **benefit and resources** is crucial: many of these methods can be simplified to run on CPU for **local privacy-friendly operation**. These approaches are experimental but show **promising results** and provide a toolkit for the next generation of retrieval-augmented LLMs.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Multimodal retrieval | Idea | tbd | Research Team | Include image and table data |



## Context graph retrieval ("FG-RAG")

The arXiv paper [FG-RAG: Enhancing Query-Focused Summarization with Context-Aware Fine-Grained Graph RAG](https://arxiv.org/abs/2504.07103) (2025) extends classical graph RAG with context-sensitive **entity expansion**. The graph is dynamically enriched with relevant neighbors and then pruned for the query, providing more context with less data.

For Fluxibri this is interesting because structured company data can be fetched precisely without loading large graph sections.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Context graph retrieval | Idea | tbd | Research Team | based on FG-RAG |

## MP4-based vector store

An experimental approach stores vector embeddings in MP4 files. Millions of text chunks can be kept cheaply in a single video and searched very quickly without a traditional database.

The underlying library [**Memvid**](https://github.com/Olow304/memvid) saves embeddings in MP4 videos and provides a simple Python wrapper for semantic search.

**Speed estimate**
Memvid promises sub‑second searches even with millions of embeddings. Compared to vector databases like FAISS or Qdrant this can be roughly five to ten times faster thanks to sequential reads and a minimal index.


**Geplanter Integrationspfad**
1. API-Review von Memvid und Erstellen eines Testvideos mit Beispieldaten.
2. Adapter im `context_builder` schreiben, um wahlweise LlamaIndex oder Memvid als Backend zu nutzen.
3. Retriever-Hooks anpassen, sodass Suchanfragen bei aktivem MP4-Store direkt auf dem Video laufen.

4. Aktivierung erfolgt über die neue Einstellung `CTX_STORE=memvid`.

### Architecture sketch
```mermaid
flowchart TD
    A[Dokument-Chunk] --> B[Embedding-Modell]
    B --> C[(MP4-Datei)]
    subgraph Memvid
        C --> D[Index]
    end
    D --> |Suche| E[Retriever]
    E --> F((RAG-Pipeline))
```

### Advantages compared to traditional methods
* **Simple persistent storage:** all embeddings reside in a single MP4 file which simplifies distribution and backups.
* **Energy efficient:** sequential reads and a slim index work well on devices like the Raspberry Pi 5.
* **No extra database:** no separate vector DB server is required, which keeps setup and maintenance minimal.
* **RAG optimized:** fast access makes this approach attractive as a semi‑persistent context store.
* **Automatic update on full battery:** when the energy manager reports "performance" the MP4 index refreshes from the documents folder and other sources (CTX‑20).
* **Incremental update:** new files should extend the existing MP4 index without rebuilding the entire video (CTX‑21).
* **Parallel hybrid retrieval:** Memvid and LlamaIndex return matches concurrently to speed up search (CTX‑22).
* **Clear fallback notice:** if the ``memvid`` package is missing Fluxibri logs a warning (CTX‑23).


| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| MP4 vector store | Idea | tbd | Research Team | Store embeddings in video files |

## Short term

## RAG benchmarking with Ragnarök (TREC 2024 RAG Track)

The paper [Ragnarök: A Reusable RAG Framework and Baselines for TREC 2024 Retrieval-Augmented Generation Track](https://arxiv.org/abs/2406.16828) presents an open framework for benchmarking RAG systems. It defines a standard interface and includes industrial baselines such as GPT‑4o and Cohere Command R+. The authors supply the new MS MARCO V2.1 collection and provide a web UI for crowd benchmarks.

**Why relevant?** The Ragnarök benchmarks enable objective measurement of retrieval and answer quality. Fluxibri could build a reproducible evaluation pipeline to quantify improvements from cross-encoder reranking or self-reflective loops. Because the framework is open, it works well for local experiments without cloud dependencies.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Ragnarök benchmark | planned | v0.3 | Core Team | Unified metrics for RAG tests |

## gRPC-Backchannel

A planned gRPC side channel allows the worker to fetch additional context during generation. Following the **DRAGIN** loop, after each token batch it checks whether more documents are required. The interim snippets are stored in Redis under `ctx:<job_id>` and can be scored with methods such as **CRAG** or **SELF‑RAG** before entering the final stream.

### New workflow
1. Worker schreibt einen Eintrag nach `backchannel.requests`.
2. `BackchannelService` liest die Anfrage aus Redis, ruft den Retriever auf und sendet die Ergebnisse über das Bidirektionale RPC zurück.
3. Der Worker speichert die erhaltenen Snippets wieder unter `ctx:<job_id>`.

### Retrieval evaluation
Ein leichter Cross-Encoder bewertet die Relevanz der gelieferten Snippets via
`evaluate_results`. Liegt der Durchschnittsscore unter einem Schwellenwert,
löst der Worker automatisch eine weitere Anfrage auf `backchannel.requests` aus
und erhält frischen Kontext über den Stream.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| gRPC backchannel | planned | v0.3 | Core Team | See backlog CTX-18 |

## GPU and eGPU support

Currently the workers only use CPUs. Support for integrated GPUs (such as the Ryzen iGPU in the T14s) and an optional **eGPU** on the Raspberry Pi 5 is planned. This speeds up Mistral 7B and enables larger models when needed.

### Planned steps
1. Evaluate inference engines with GPU support – `vllm` or `llama.cpp` with CUDA/ROCm.
2. Provide Docker images based on `nvidia/cuda:12` or ROCm and include the correct drivers.
3. Extend the energy manager with GPU metrics so jobs can fall back to CPU when power is limited.
4. Test an eGPU enclosure on the Pi 5 including power and cooling.

### Pitfalls
- ROCm on ARM is still experimental and may require kernel patches.
- eGPU bandwidth limits throughput so gains are smaller than with native PCIe GPUs.
- Higher power draw demands proper cooling and power planning.
- Mistral 7B needs about 7 GB of VRAM; larger models may require more.

### Preliminary checks
- **Measure a baseline:** record token/s and power usage of CPU workers to evaluate GPU gains later.
- **Check driver compatibility:** test AMDGPU/ROCm or CUDA with `llama.cpp` and `vllm` before larger changes.
- **Check the energy profile:** proceed only if the extra consumption is covered by solar power or cheap tariffs.

### Required stack adjustments
- **Worker images:** additional Docker builds for GPU (`nvidia/cuda:12`) and optionally ROCm. Entry points load the proper backend depending on the host.
- **Orchestrator scheduling:** GPU jobs use a dedicated queue or flag so the scheduler prefers GPU nodes.
- **Energy manager:** new metrics for GPU power and temperature with automatic CPU fallback when needed.
- **Monitoring/CI:** extend benchmarks and smoke tests for GPU paths. GitHub Actions could build multi-arch GPU images purely for smoke testing.

### Procedure
- First test GPU operation on the T14s and benchmark `vllm` vs. `llama.cpp`.
- Then evaluate eGPU performance on the Pi 5 and measure throughput.
- Extend deployment scripts (Compose, `.env` examples) with GPU options.

### When to start?
After releasing **v0.4** (Docs & Cleanup) the energy manager should be stabilized and tested. Once the CPU baseline is well understood and the Docker pipeline works reliably, the GPU branch (planned for Sprint 6) can begin. Evening prototype tests in the lab help avoid blocking main development.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| GPU/eGPU support | planned | v0.4 | Core Team | Performance boost for large models |

## Ultra low power worker (Raspberry Pi 4)

A dedicated "micro worker" should handle tiny jobs on a Raspberry Pi 4 (8 GB). Suitable models include **TinyLlama-1.1B-Chat**, **Phi-2** or **Gemma-2B** in 4-bit quantization below 1 GB RAM.

### Integration steps
1. Download the model and configure `WORKER_MICRO_PATH` in `.env`.
2. Derive `worker_micro.py` from the small worker, defaulting to 1–2 threads.
3. Add a `worker_micro` stage in the orchestrator routing when *Energy Mode* is **eco** or the prompt is very short.
4. Create a Dockerfile under `infra/docker/worker_micro` and adjust the Compose file.
5. Extend tests and documentation accordingly.

This lets the Pi 4 handle simple tasks itself and reduces network load and usage of the larger models.

## Cluster management best practices

To keep a small cluster stable consider the following points:

- **Queue monitoring**: track Redis Stream latency and throughput; switch to a master/replica setup if needed.
- **Dynamic scheduling**: evaluate algorithms such as *DynamoLLM* to distribute jobs based on energy and load.
- **Wake-on-LAN and Node Registry**: large workers can be woken via magic packets. IP and MAC addresses are stored in the YAML-based `NodeRegistry`.
- **Harden the containers**: multi-arch images and minimal entrypoints simplify updates and reduce energy use.
- **Fallback strategies**: if a node fails another one takes over its queue. Heartbeats and logs make diagnosis easier.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Cluster management | planned | v0.3 | Core Team | Monitoring and Wake-on-LAN |


## Medium/long term

## Marketplace for green token generation

Around 2024/25 several marketplaces appeared where GPU time or inference tokens are traded. Examples include **Bittensor (TAO)**, **Golem (GLM)**, **io.net (IO)** and **Gensyn**. Instead of renting fixed cloud instances you only pay for the tokens you consume and can scale flexibly. Because Fluxibri focuses on sustainable operation a dedicated platform bundling nodes powered by renewable energy would be plausible.

**Practical relevance:** Operators of small solar systems could convert surplus energy into compute and rent out their capacity. Customers would purchase climate-neutral token packages and receive transparent CO₂ and origin statements. Fluxibri might connect to existing networks or run a "Green Node" pool and take a small fee per transaction.

Combining renewable power with token accounting creates an extra revenue model that clearly communicates sustainability benefits and motivates the community to participate.

Possible integrations can follow the P2P approaches of the listed networks. **EU‑MiCA** rules may require token classification, a public whitepaper and registration with the national financial authority.

Ein nächster Schritt wäre eine Kopplung an einen P2P-Marktplatz. Sobald Batterie und Haushalt keine Leistung benötigen, könnten überzählige Tokens automatisch verkauft oder anteilig gespendet werden. Der gewünschte Spendenanteil ließe sich im Energy Manager hinterlegen. Weitere Details skizziert [P2PTokenMarketplace.md](P2PTokenMarketplace.md).

Offene Aufgaben:
- **Rechtliche Machbarkeit** (Steuern, Handelslizenz, EU‑MiCA‑Compliance)
- **Stable pricing model** for tokens and energy use
- **Donation mechanism** including wallet split

The monetization strategy is described in the private document ``Marketing_Monetarisierung.md``.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Green Token marketplace | Idea | > v0.4 | Maintainer | Trade sustainable compute time |

## Predictive energy manager

In the long term a **predictive energy manager** could log the power consumption of each generated token. Combined with PV and battery data this creates a cost model per request. The orchestrator then routes jobs on the most efficient path—only short analyses when solar power is scarce or enabling the big worker when plenty of energy is available. This allows even finer control over consumption and hardware utilisation.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Predictive energy manager | planned | > v0.4 | Maintainer | Consumption forecast for worker routing |

## Federated retrieval network

In the long term Fluxibri could link several local instances into a **P2P RAG cluster**. Each node would share selected documents or vector snippets and query neighbours when needed. Frameworks such as **Weaviate**, **Qdrant** or Bittensor subnets show how a distributed vector store can work. This expands coverage without centralising all data.

**Relevance:** A single corpus often offers only limited perspectives. Sharing index data across peers improves hit quality while sensitive content stays on each device. Every node can choose when to allow queries—for example only when enough solar power is available.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Federated retrieval | Idea | > v0.4 | Research Team | P2P exchange of index data |

## Clubbing look for the loading indicator

The website should convey a dark yet cozy club atmosphere. Strong accent colours meet plush lounge elements, accompanied by vibrant music and lighting. This style stays mindful of environmental responsibility, local communities and marginalised groups.
The loading bar reflects this vibe: small spotlights (“crowdfiller”) flash rhythmically to draw a warm pulse of light.
| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Clubbing progress bar | Idea | tbd | Design Team | Rhythmic spotlights in a dark club design |

## Office Suite Connectors

Many users want seamless integration with common tools such as **MS365**, **Google Workspace** or **Zapier**. In the long term optional
connectors should synchronize documents and trigger workflows.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| MS365 / Google Docs Sync | Idea | > v0.4 | Core Team | Access office documents |
| Zapier Trigger | Idea | > v0.4 | Core Team | Automated actions |

## Updates from the Go community

The Go community regularly proposes new concepts that may prove useful for Fluxibri:

- **Range-over-Function**: Go 1.22 experiments with iterators over functions (`GOEXPERIMENT=rangefunc`).
- **Generational GC**: A future garbage collector reduces pause times by focusing on young objects.
- **SwissMap**: Go 1.24 replaces the internal map implementation with the faster "Swiss Tables" design.
- **testing.B.Loop**: Benchmarks can be written more robustly with `b.Loop()`.
- **os.Root**: Also new in Go 1.24 for file access restricted to a specific directory tree.

## Documentation Hosting

At some point the project may publish a curated subset of the documentation via
GitHub Pages or another static site service. Until then the docs are only built
locally with MkDocs.

## Philosophical guiding questions

In parallel to these features two other projects come into view: the experimental *Alpha Evolve* approach and a "Green Token" marketplace for sustainable inference. Both raise fundamental questions:

- How much autonomy should agents like *Alpha Evolve* receive when they make creative decisions on their own?
- Who owns generated content when compute time is provided through a communal marketplace?
- How transparent must energy origin and compute effort be for users to build trust?
- Does trading green compute lead to fairer AI usage or simply new forms of energy dumping?

These points should be discussed early so that technical decisions also consider ethical implications.
