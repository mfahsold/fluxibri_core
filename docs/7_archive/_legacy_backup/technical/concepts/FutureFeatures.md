Great. I'm researching the latest experimental developments for
retrieval and context building in LLMs -- focusing on agentic retrieval,
dynamic graphs, query planning, hybrid indexes and self-reflective RAG
combinations.

I prioritise concepts with high innovative potential, concrete
implementations and open-source references, regardless of whether they
stem from academic papers, indie projects or lab previews.

I'll return with a structured overview, reliable sources and
recommendations for your new pipeline.

# # Glossary

  -----------------------------------------------------------------------
  Term                                Meaning
  ----------------------------------- -----------------------------------
  **DRAGIN**                          Dynamic Retrieval Augmented
                                      Generation `\u2`{=tex}013 loads
                                      extra context during the answer.

  **CRAG**                            Corrective Retrieval-Augmented
                                      Generation `\u2`{=tex}013 evaluates
                                      and corrects retrieved results.

  **SELF-RAG**                        Self-reflective retrieval approach
                                      where the LLM reviews its own
                                      output.
  -----------------------------------------------------------------------

# # Overview by priority

# ## Short-term (v0.3--v0.4)

-   **Retrieval & Evaluation**: Ragnarök benchmark, gRPC backchannel,
    cross-encoder reranking.
-   **Hardware & Energy**: GPU/eGPU support, ultra low power worker.
-   **Infrastructure**: Cluster management, initial security hardening.
-   **UX & Tooling**: CLI polish with [CLIG](https://clig.dev) and
    [Rich](https://github.com/Textualize/rich), basic VS Code extension
    setup.

# ## Medium-term (\> v0.4)

-   **Retrieval Concepts**: Agentic retrieval, LangGraph orchestration,
    dynamic retrieval plans, self‑reflective loops, hybrid indexes,
    multimodal retrieval, context graph search, MP4 vector store.
-   **Energy Management**: Predictive energy manager.
-   **UX & Tooling**: Dedicated VS Code extension and interactive shells
    via
    [prompt_toolkit](https://github.com/prompt-toolkit/python-prompt-toolkit).
-   **Ecosystem**: Federated retrieval network, marketplace for green
    tokens, Office connectors, clubbing progress bar, documentation
    hosting.

# ## Additional Notes

-   **Go Community Updates**: SwissMap, generational GC and other
    runtime features.
-   **Philosophical Questions**: Autonomy of agents and the ethics of
    trading compute.

# # CLI and IDE integration

# ## Command line design guidelines

The [Command Line Interface Guidelines](https://clig.dev) describe best
practices for clear commands and help texts.

# ## Rich CLI output

The [Rich](https://github.com/Textualize/rich) Python library "makes it
easy to add color and style to terminal output."

# ## Interactive shell with prompt_toolkit

`prompt_toolkit` is "a library for building powerful interactive command
line applications in Python."

# ## VS Code extension

The official guide [Your First
Extension](https://code.visualstudio.com/api/get-started/your-first-extension)
explains how to scaffold a plugin via Yeoman.

  ----------------------------------------------------------------------------
  Feature          Status         Version        Responsible    Comments
  ---------------- -------------- -------------- -------------- --------------
  CLI guidelines   idea           v0.3           Docs           Basic
  (CLIG)                                                        structure and
                                                                help text

  Rich output      idea           v0.3           Core Team      Progress bars,
                                                                tables

  prompt_toolkit   concept        \> v0.4        Core Team      Interactive
  shell                                                         CLI loops

  VS Code          concept        \> v0.4        Core Team      Cline
  extension                                                     integration
  ----------------------------------------------------------------------------

# # Experimental features

# # Agent-based retrieval ("Agentic Retrieval")

A retrieval approach with autonomous LLM agents steers the search
process dynamically. Instead of a fixed pipeline, an agent
decides---through reasoning and planning---which knowledge source or
index to query and how to proceed. This enables complex multi-step
queries and adapts to different user questions. A recent overview
defines *Agentic RAG* as embedding autonomous AI agents into the
retrieval pipeline. Such agents rely on strategies like self-reflection,
planning, tool usage and even multi-agent collaboration to refine
context and manage workflows for complex tasks.

**Why is this relevant?** Agent-based retrieval systems overcome the
rigidity of classic RAG pipelines. They offer greater flexibility and
context awareness: the agent can choose the right knowledge base or
perform additional steps. A LlamaIndex blog post showcases an agentic
system with multiple indexes. First, a classifier selects the relevant
subindex, then an automated mode chooses between chunk‑level search,
metadata or full text. This layered decision-making leads to a *fully
agentic retrieval system* that adapts to varying queries. For a local
setup this is feasible if a capable LLM (possibly quantized on CPU) is
available for the planning stages. The agent only analyzes text and
takes decisions; it may require several iterations. With smaller models
(e.g. Llama2 7B/13B) agentic retrieval can run on CPU, albeit slower.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Agent-based    Idea           tbd            Research Team  Potential use
  retrieval                                                   with small
                                                              models

  --------------------------------------------------------------------------

# # LangGraph for multi-agent orchestration

**LangGraph** is a Python framework that uses stateful graphs to
orchestrate complex agent flows. Multiple LLM or tool agents coordinate
via graph nodes that persist state, enabling resumable and parallel
execution.

Open-source projects like the [Memvid RAG Agent with
LangGraph](https://github.com/Sri-Krishna-V/memvid-rag-agent) showcase
how a video-based knowledge base can be orchestrated with such graphs. A
young Rust project named
[**memvid-rs**](https://github.com/AllenDang/memvid-rs) (as of v1.2.0,
June 2025) advertises "150x+" faster indexing and a single static
binary. The repository currently has only one commit and an unresolved
Windows build issue, so maturity is limited. Blog posts praise the
*video-as-database* strategy and report 10× smaller storage requirements
compared to FAISS or Qdrant. Examples appear on Cohorte,
Undercodetesting and Plain English. Another reference project is
[**Controllable-RAG-Agent**](https://github.com/NirDiamant/Controllable-RAG-Agent)
(≈1200 stars). It uses LangGraph to plan multi-stage retrieval. A
planning agent breaks down complex questions and fetches context before
the final answer is produced. This demonstrates how dynamic retrieval
loops can work in open RAG systems.

  ---------------------------------------------------------------------------
  Feature         Status         Version        Responsible    Comments
  --------------- -------------- -------------- -------------- --------------
  LangGraph       Idea           tbd            Research Team  Stateful
  orchestration                                                graphs for
                                                               multi-agent
                                                               workflows

  ---------------------------------------------------------------------------

# # Dynamic retrieval plans (adaptive query timing)

Classic RAG pipelines use a single retrieval step before answer
generation. Recent work explores **dynamic retrieval plans** that decide
**during** generation when and what to query. The DRAGIN framework
(2024) analyses the full context to trigger new lookups exactly when
needed. Experiments show significant gains on knowledge-heavy datasets.

**Why does this matter?** Dynamic retrieval feeds the LLM with extra
knowledge exactly when required, reducing hallucinations on long or
multi-part questions. In Fluxibri this would mean adding a controller
that monitors generated text and launches searches at key points.
Lightweight heuristics or small helper models keep the runtime overhead
reasonable.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  DRAGIN         Concept        tbd            Research Team  Dynamic
  planning                                                    on-demand
                                                              context
                                                              loading

  --------------------------------------------------------------------------

# ## Graph-of-Thoughts planning

The [Graph of Thoughts](https://github.com/spcl/graph-of-thoughts)
framework suggests solving elaborate problems through a **graph of
operations** executed by an LLM. Each node represents a reasoning step
and may spawn additional subtasks. This approach can inform retrieval
planning by modelling query expansion as a directed
graph.«728344†L1-L13»

The method cycles through *generate -- evaluate -- expand*. Promising
nodes spawn new branches while weaker ideas are pruned. In practice the
reference implementation explores puzzle solutions in parallel and
backtracks if a path fails. For Fluxibri such a graph could issue
several retrieval queries at once and merge the best results,
effectively parallelising reasoning steps.

This pairs well with iterative techniques like the **Chain-of-Drafts**
method, where an LLM repeatedly drafts, critiques and rewrites longer
texts. Early drafts reveal knowledge gaps while the graph schedule
launches new lookups. Combining both concepts could yield a more robust
research assistant.

  -------------------------------------------------------------------------------
  Feature             Status         Version        Responsible    Comments
  ------------------- -------------- -------------- -------------- --------------
  Graph-of-Thoughts   Idea           tbd            Research Team  Multi-step
  planning                                                         retrieval
                                                                   graph

  -------------------------------------------------------------------------------

# # Self-reflective retrieval pipelines and context optimization

Another approach uses **self-reflection** to check the quality of
retrieved context and adjust the search if necessary. *Corrective RAG
(CRAG)* adds a lightweight evaluator that scores each query result and
decides whether to refine the search. Typical actions include quality
scoring, a fallback web search and a "decompose-then-recompose" filter
that summarizes only the relevant parts.

Experiments show that CRAG and related **SELF-RAG** techniques can
significantly improve answers by letting the LLM evaluate its own
context. Such feedback loops are slower but reduce hallucinations.
Fluxibri could implement a simplified version where the LLM briefly
critiques its first draft and triggers another search if needed.

  -----------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- -----------------
  CRAG /         Idea           tbd            Research Team  Self-reflective
  SELF-RAG                                                    retrieval
                                                              pipeline

  -----------------------------------------------------------------------------

# ## Chain-of-Drafts rewriting

The **Chain-of-Drafts** algorithm iteratively improves long-form
answers. An LLM produces an initial draft, a critic agent reviews it and
then a revised version is generated. These loops continue until the
output meets a desired quality bar. Retrieval steps can be inserted
between drafts to gather missing information.

  -----------------------------------------------------------------------------
  Feature           Status         Version        Responsible    Comments
  ----------------- -------------- -------------- -------------- --------------
  Chain-of-Drafts   Idea           tbd            Research Team  Iterative
                                                                 long-form
                                                                 generation

  -----------------------------------------------------------------------------

# # Context reranking with cross-encoders

Vector search can miss relevant passages. **Cross‑encoder models**
refine the results by jointly scoring the query and each document. After
a standard vector search retrieves the top 20--50 hits, a cross‑encoder
reorders them for higher precision. This approach is especially valuable
in high‑accuracy domains such as legal or medical texts.

**Relevance and applicability:** Cross‑encoder reranking is well known
in information retrieval but rarely used in LLM pipelines. It can
greatly improve precision at the cost of extra compute. A lightweight
model such as MiniLM (\~100 M parameters) can score 20--50 documents on
CPU within a few hundred milliseconds. This modest overhead yields
almost expert-level ordering of the retrieved context and is feasible
for local deployments.

  ---------------------------------------------------------------------------
  Feature         Status         Version        Responsible    Comments
  --------------- -------------- -------------- -------------- --------------
  Cross-Encoder   Idea           tbd            Core Team      Quality
  reranking                                                    improvement
                                                               before the
                                                               prompt

  ---------------------------------------------------------------------------

# # Hybrid vector and symbolic indexes

Pure vector search excels at finding semantically similar passages,
whereas symbolic approaches (keyword search, knowledge graphs) offer
precise matches. A hybrid strategy combines the two. Research such as
the 2025 ACL paper *NeuSym-RAG* indexes documents both structurally and
as vectors so an agent can query each view and merge the results.
Benchmarks show that hybrid retrieval consistently outperforms using
neural or symbolic search alone, especially on specialized corpora.

**Why hybrid?** Symbolic indexes excel at exact terminology and
structure while vector search handles paraphrased or fuzzy queries. A
lightweight setup can combine both---e.g. BM25-based full text search
plus a vector database. An agent then decides which index to query or
merges both results. This reduces costly embedding comparisons yet
preserves broad coverage, making hybrid indexes ideal for local
deployments. \| Hybrid indexes \| Concept \| tbd \| Research Team \|
Combination of vector and symbolic search \|

# # Retrieval with multimodal features

Future RAG systems will not be limited to text. **Multimodal retrieval**
integrates information from other data types such as images, charts,
tables or audio -- um dem LLM ein **reichhaltigeres Kontextverständnis**
zu ermöglichen. Dies ist insbesondere relevant, da viele Wissensquellen
in Unternehmen nicht nur Fließtext enthalten, sondern z. B. Schaubilder,
Diagramme oder visuelle Anleitungen. Eine technische Herausforderung
besteht darin, dass LLMs traditionell auf Text trainiert sind und eine
*Modalitätskluft* besteht. Aktuelle Arbeiten zielen darauf, diese zu
überbrücken. So betont ein NVIDIA-Entwicklungsteam, dass eine
RAG-Anwendung **deutlich mehr Nutzen stiftet, wenn sie mit vielfältigen
Datentypen umgehen kann** -- beispielsweise Tabellen, Graphen, Charts,
Bilder -- statt nur Text einzubeziehen. Dafür braucht es ein Framework,
das Texte und visuelle Informationen **gemeinsam interpretieren und in
Antworten einbetten** kann. Ein Ansatz hierzu ist die Verwendung
**vereinheitlichter Embeddings**: Das *UniMuR*-Verfahren (Unified
Multimodal Retrieval) bettet Bild- und Textinhalte in einen gemeinsamen
Vektorraum ein und nutzt ein eingefrorenes LLM, um sowohl visuelle als
auch textuelle Ergebnisse einheitlich abzurufen. Durch **duales
Alignment-Training** werden visuelle und sprachliche Semantik
aufeinander abgestimmt, sodass das LLM nicht mehr nur zur Textausgabe
tendiert, sondern auch relevante Bilder oder Diagramme als
Antwortbestandteil "abrufen" kann. In Experimenten mit multimodalen
Dialogen zeigte sich, dass UniMuR im Zero-Shot Retrieval von gemischten
Bild-Text-Antworten signifikant besser abschneidet als frühere Ansätze
(z. B. +6,5% Hit-Rate auf einem Benchmark).

**Practical relevance:** For Fluxibri this means the system could find
**matching images or tables** for a question and show them to the user
at the right moment.

------------------------------------------------------------------------

Each approach above pushes the boundaries of how LLMs retrieve and use
context. Combining these ideas---for instance an agent-based system that
searches hybrid sources, filters results with a cross encoder and
refines them through self reflection---could create a **highly
extensible pipeline** for Fluxibri. The trade-off between **benefit and
resources** is crucial: many of these methods can be simplified to run
on CPU for **local privacy-friendly operation**. These approaches are
experimental but show **promising results** and provide a toolkit for
the next generation of retrieval-augmented LLMs.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Multimodal     Idea           tbd            Research Team  Include image
  retrieval                                                   and table data

  --------------------------------------------------------------------------

# # Context graph retrieval ("FG-RAG")

The arXiv paper [FG-RAG: Enhancing Query-Focused Summarization with
Context-Aware Fine-Grained Graph RAG](https://arxiv.org/abs/2504.07103)
(2025) extends classic graph RAG techniques with fine-grained
dependencies

For Fluxibri this means structured corporate data can be retrieved
selectively without loading unnecessary graph sections.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Context graph  Idea           tbd            Research Team  based on
  retrieval                                                   FG-RAG

  --------------------------------------------------------------------------

# # MP4-based vector store

An experimental approach uses MP4 files as containers for vector
embeddings. Millions of text chunks can be stored cheaply and searched
quickly without a traditional database.

The underlying library [**Memvid**](https://github.com/Olow304/memvid)
saves embeddings in MP4 videos and provides a simple Python wrapper for
semantic search. **Speed estimate** Memvid promises sub‑second searches
even with millions of embeddings. Compared to vector databases like
FAISS or Qdrant this can be roughly five to ten times faster thanks to
sequential reads and a minimal index. For the Go version we plan to
integrate an HNSW index, one of the fastest approximate nearest
neighbour algorithms. The MP4 file will store raw embeddings while HNSW
enables quick lookups even on low-power hardware. **Planned integration
path** 1. API review of Memvid and creation of a test video with sample
data. 2. Write an adapter in `context_builder` so LlamaIndex or Memvid
can act as the backend. 3. Adapt retriever hooks so queries hit the
video directly when the MP4 store is active. 4. Activation happens via
the new setting `CTX_STORE=memvid`.

# ## Architecture sketch

``` mermaid
flowchart TD
    A[Dokument-Chunk] --> B[Embedding-Modell]
    B --> C[(MP4-Datei)]
    subgraph Memvid
        C --> D[Index]
    end
    D --> |Suche| E[Retriever]
    E --> F((RAG-Pipeline))
```

# ## Advantages compared to traditional methods

-   **Simple persistent storage:** all embeddings reside in a single MP4
    file which simplifies distribution and backups.
-   **Energy efficient:** sequential reads and a slim index work well on
    devices like the Raspberry Pi 5.
-   **No extra database:** no separate vector DB server is required,
    which keeps setup and maintenance minimal.
-   **RAG optimized:** fast access makes this approach attractive as a
    semi‑persistent context store.
-   **Automatic update on full battery:** when the energy manager
    reports "performance" the MP4 index refreshes from the documents
    folder and other sources (CTX‑20).
-   **Incremental update:** new files should extend the existing MP4
    index without rebuilding the entire video (CTX‑21).
-   **Parallel hybrid retrieval:** Memvid and LlamaIndex return matches
    concurrently to speed up search (CTX‑22).
-   **Clear fallback notice:** if the `memvid` package is missing
    Fluxibri logs a warning (CTX‑23). \| Feature \| Status \| Version \|
    Responsible \| Comments \| \| --- \| --- \| --- \| --- \| --- \| \|
    MP4 vector store \| Idea \| tbd \| Research Team \| Store embeddings
    in video files \|

# # Short term

# # RAG benchmarking with Ragnarök (TREC 2024 RAG Track)

The paper [Ragnarök: A Reusable RAG Framework and Baselines for TREC
2024 Retrieval-Augmented Generation
Track](https://arxiv.org/abs/2406.16828) describes an open framework for
comparable RAG evaluations. Its key idea is a standardised interface and
a set of industrial baselines (e.g. GPT‑4o, Cohere Command R+). The
authors provide the new MS MARCO V2.1 collection and offer a web UI for
crowd benchmarks.

**Why does this matter?** The Ragnarök benchmarks enable objective
measurement of retrieval and answer quality. Fluxibri could build a
reproducible evaluation pipeline on top, quantifying progress on
cross‑encoder reranking or self-reflective loops. Because Ragnarök is
open source, it also works offline for local experiments.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Ragnarök       planned        v0.3           Core Team      Unified
  benchmark                                                   metrics for
                                                              RAG tests

  --------------------------------------------------------------------------

# # gRPC-Backchannel

The gRPC side channel allows the worker to fetch additional context
during generation. Following the **DRAGIN** loop, after each token batch
it checks whether more documents are required. The interim snippets are
stored in Redis under `ctx:<job_id>` and can be scored with methods such
as **CRAG** or **SELF‑RAG** before entering the final stream.

# ## New workflow

1.  The worker writes a request to `backchannel.requests`.
2.  `BackchannelService` reads the entry from Redis, calls the retriever
    and streams the results back via the bidirectional RPC.
3.  The worker stores the received snippets under `ctx:<job_id>`.

# ## Retrieval evaluation

A lightweight cross-encoder scores the returned snippets via
`evaluate_results`. If the average score falls below a threshold the
worker submits another request to `backchannel.requests` and receives
fresh context over the stream.

  ---------------------------------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- ---------------------------------------
  gRPC           in progress    v0.3           Core Team      See backlog CTX-18
  backchannel                                                 ([backlog](../../general/backlog.md))

  ---------------------------------------------------------------------------------------------------

# # GPU and eGPU support

Currently the workers only use CPUs. Support for integrated GPUs (such
as the Ryzen iGPU in the T14s) and an optional **eGPU** on the Raspberry
Pi 5 is planned. This speeds up Mistral 7B and enables larger models
when needed.

# ## Planned steps

1.  Evaluate an inference engine with GPU support---`vllm` or
    `llama.cpp` built with CUDA/ROCm.
2.  Prepare Docker containers using `nvidia/cuda:12` or a ROCm base
    image and include the required drivers.
3.  Extend the energy manager with GPU-specific metrics so jobs fall
    back to CPU under heavy load or low battery.
4.  Test an eGPU on the Pi 5 (USB4/Thunderbolt enclosure) including
    power and cooling.

# ## Pitfalls

-   ROCm support on ARM is experimental and may require kernel patches.
-   eGPU bandwidth limits throughput so the gain is smaller than with
    native PCIe GPUs.
-   Higher power draw requires an appropriate cooling and power plan.
-   VRAM requirements: Mistral 7B needs around 7 GB; larger models may
    need more. \### Preliminary checks
-   **Record the baseline:** log tokens/s and power usage of the CPU
    workers to objectively compare later GPU gains.
-   **Check hardware compatibility:** test drivers (AMDGPU/ROCm or CUDA)
    with `llama.cpp` and `vllm`. Only once simple forward passes are
    stable should we attempt bigger changes.
-   **Review the energy profile:** how much does consumption rise under
    continuous load? The plan only works if extra demand is covered by
    solar or cheap tariffs.

# ## Required stack adjustments

-   **Worker images:** create additional Docker builds for GPU
    (`nvidia/cuda:12`) and optionally ROCm. Entrypoints load the
    appropriate backend for the environment.
-   **Orchestrator scheduling:** treat GPU jobs as a separate queue or
    flag them so dedicated nodes are preferred.
-   **Energy manager:** add metrics for GPU power (watts, temperature)
    and dynamically fall back to CPU when load is high.
-   **Monitoring/CI:** extend benchmarks and smoke tests to exercise GPU
    paths. A local buildx script can build multi-arch GPU images (smoke
    tests only). \### Procedure
-   First test GPU mode on the T14s and benchmark `vllm` versus
    `llama.cpp`.
-   Then evaluate an eGPU setup on the Pi 5 and measure performance.
-   Extend deployment scripts (Compose, `.env` examples) with GPU
    options. \### When to start? After the release of **v0.4** (Docs &
    Cleanup) the energy manager should first be stabilised and observed
    in production tests. Once the CPU baseline is well understood and
    the Docker pipeline runs smoothly the GPU branch (likely sprint 6)
    can start. Evening prototype tests are recommended so main
    development is not disrupted.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  GPU/eGPU       planned        v0.4           Core Team      Performance
  support                                                     boost for
                                                              large models

  --------------------------------------------------------------------------

# # Ultra low power worker (Raspberry Pi 4)

An extra "micro worker" should handle tiny tasks directly on a
Raspberry Pi 4 (8 GB). Suitable models include **TinyLlama‑1.1B‑Chat**,
**Phi‑2**, **Gemma‑3n E2B** or **Gemma‑2B** quantised to 4‑bit and under
1 GB RAM.

These candidate models were listed before **Gemma‑3n** became the
standard micro model.

> **Note:** The `cmd/worker_micro` binary now mirrors the small worker
> but loads a lightweight model. It remains experimental and may change.

# ## Integration steps

1.  Set `MICRO_MODEL_PATH` in `.env` to a tiny 4-bit model.
2.  `cmd/worker_micro` reuses the small worker logic via
    `pkg/simpleworker`.
3.  The orchestrator routes jobs to it when nodes register as
    `worker_micro`.
4.  A dedicated Dockerfile is still planned.
5.  Tests and docs cover the experimental status.

This lets the Pi 4 handle simple jobs by itself and relieves the network
and larger models.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Ultra low      planned        v0.3           Core Team      Micro worker
  power worker                                                for very small
                                                              tasks

  --------------------------------------------------------------------------

# # Cluster management best practices

For a stable mini cluster consider the following points:

-   **Queue monitoring:** watch Redis streams for latency and throughput
    and switch to a master/replica setup if needed.
-   **Dynamic scheduling:** evaluate algorithms like *DynamoLLM* to
    distribute jobs based on energy and load.
-   **Wake-on-LAN and Node Registry:** large workers can be woken via
    magic packet. The `NodeRegistry` stores IP and MAC addresses in
    YAML.
-   **Hardened containers:** multi-arch images and minimal entrypoints
    make updates easier and reduce power consumption.
-   **Fallback strategies:** if one node fails another takes over its
    queue; heartbeats and logs help diagnose issues.
-   **Chaos-monkey cron:** a periodic job randomly kills worker
    processes (see [../tests/README.md](../tests/README.md)) to verify
    the automatic restart logic. \| Feature \| Status \| Version \|
    Responsible \| Comments \| \| --- \| --- \| --- \| --- \| --- \| \|
    Cluster management \| planned \| v0.3 \| Core Team \| Monitoring and
    Wake-on-LAN \| \## Medium/long term

# # Marketplace for green token generation

Around 2024/25 several marketplaces emerged where GPU compute time or
inference tokens are traded. Notable examples include **Bittensor
(TAO)**, **Golem (GLM)**, **io.net (IO)** and **Gensyn**. Instead of
renting fixed cloud instances you pay only for used tokens and can scale
capacity flexibly. Fluxibri focuses on sustainable operation, so a
dedicated platform bundling nodes powered by renewable energy would be
feasible.

**Practical relevance:** Owners of small solar arrays could convert
excess energy into compute time and rent out their capacity. Customers
would purchase climate-neutral token packages with transparent CO₂ and
origin tracking. Fluxibri could tap into existing networks or operate a
"green node" pool and charge a small fee per transaction.

Combining renewable power with token-based billing creates an extra
revenue model that clearly communicates sustainability benefits and
motivates community involvement.

Potential integrations follow the P2P approach used by these networks.
**EU‑MiCA** requirements should be considered---token classification, a
public whitepaper and registration with the national financial authority
may be necessary.

A next step could link Fluxibri to a P2P marketplace. When the battery
and household do not need power, surplus tokens could automatically be
sold or partially donated. The desired donation amount could be
configured in the energy manager. Further details are outlined in
[P2PTokenMarketplace.md](P2PTokenMarketplace.md).

Open questions: - **Legal feasibility** (taxes, trading licence, EU‑MiCA
compliance) - **Stable pricing model** for tokens and energy usage -
**Donation mechanism** including wallet split

More detailed marketing and monetisation strategies are summarised in
the [Marketing
Playbook](../../business/marketing/Marketing_Playbook.md#monetization-path).

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Green Token    Idea           \> v0.4        Maintainer     Trade
  marketplace                                                 sustainable
                                                              compute time

  --------------------------------------------------------------------------

# # Predictive energy manager

Over the long term a **predictive energy manager** could track the power
usage of each generated token. Combined with PV and battery data this
yields a cost model per request. The orchestrator can schedule jobs on
the most efficient path---short analyses when solar power is low or
spinning up the big worker when enough energy is available. This allows
finer control over power usage and hardware load. The same metrics feed
a policy engine that decides whether MoE experts run locally or
remotely. GPU workers wake only when predicted solar surplus can cover
the cost.

A small open-source project like **GBEnergyDataManager** collects energy
data for the UK and exposes consumption and grid load via an API. Tools
like this can inspire the monitoring backend.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  Predictive     planned        \> v0.4        Maintainer     Consumption
  energy manager                                              forecast for
                                                              worker routing

  --------------------------------------------------------------------------

# # Federated retrieval network

In the long term, *Fluxibri* could connect multiple local instances into
a **P2P RAG cluster**. Each node would share selected documents or
vector snippets and query neighbours on demand. Frameworks like
**Weaviate**, **Qdrant** or Bittensor subnets show how a distributed
vector store can work. This enlarges coverage without centralising all
data.

**Relevance:** A single corpus often provides limited perspectives.
Sharing index data across nodes increases hit quality while sensitive
content stays local. Each node can decide when to accept queries
(e.g. only with enough solar power). \## MiniMax-M1 80k cluster roadmap

*Our hummingbird aims for the summit and brings a giant home.*

MiniMax-M1-80k pushes the limit with one million tokens of context. The
model uses a Mixture-of-Experts design, so only a subset of weights are
active per token. To run it locally we plan a three stage approach:

1.  **Proof-of-Concept** with a smaller model. This validates the job
    flow via orchestrator, worker and Redis queues.
2.  **Quantisation and caching**. We load the shared weights via memory
    mapping and pull expert blocks on demand. 4-bit quantisation keeps
    each expert below 16 GB.
3.  **Expert sharding**. Workers exchange activations over the
    backchannel so each node can host a different set of experts.

```{=html}
<!-- -->
```
    Client (OpenAI API Request)
     |
     v HTTP (OpenAI JSON)                 +----------------------+
     [ Fluxibri API-Server ]              | Retriever Service    |
         |   (fasthttp)                  /| (Context Builder)   |\
         |                                +----------------------+
         | gRPC (Generate/Stream)                    ^
         v                                           | gRPC (ctx)
     +--------------------+        Heartbeat/Register|
     | Orchestrator       |<-------------------------+
     | (Go gRPC server)   | (NodeRegistry)           |
     +----------+---------+                         |
        Schedule|Jobs via Redis    +----------------------+
        & Route v (queues)         |   Redis Server       |
             +------------+       /| (job & result queues)|
             | jobs.small |<---+ + +----------------------+
             +------------+    | |
             | jobs.big   |<-- |-|--+
             +------------+    | |  | XAdd/XRead streams
                               | |  |
     +-------------------------v-v--v-----------------------+
     |            Worker Nodes (gRPC clients)               |
     |                                                     |
     | [Worker Micro] [Worker Small] [Worker Big]          |
     | (Pi 5, 8GB)   (Laptop 16GB)  (Server GPU)           |
     |    TinyLLM        Phi‑3 4bit     M1‑80k             |
     +-----------------------------------------------------+
         ^    ^                    |   ^
         |    +---- Backchannel <--+   |
    SSE  |         (tools & ctx)       |
    stream|                             |
     (API) +----------- result tokens ---+

          +------------------- Orchestrator -------------------+
          | Gating: Token t -> Expert #7                      |
          +---------------------------+-----------------------+
                                      | dispatch Expert7 call
                                      v
     +----------------------+      +----------------------+
     | Worker A (GPU Node) |      | Worker B (CPU Node) |
     | - Experts 0-6       |----->| - Expert 7          |
     | - Token processing  |      | - Loads weights     |
     +----------------------+      +----------+-----------+
                                      | result (activations)
                                      +-------------------+

  ---------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- ---------------
  MiniMax-M1 PoC idea           v0.3           Core Team      Memory-mapped
                                                              weights

  Expert caching concept        \> v0.3        Core Team      4-bit blocks
  & quantisation                                              

  Expert         concept        \> v0.4        Research Team  Backchannel RPC
  sharding                                                    
  ---------------------------------------------------------------------------

# # Clubbing look for the loading indicator

The website should feel like a cosy club. Bold accent colours mix with
soft lounge elements while energetic music and lighting build
excitement. The style still respects our responsibility toward the
environment, local communities and marginalised groups. The progress bar
carries that vibe: tiny spotlights---our "Crowdfiller"---flash in
sequence to draw a warm pulse of light. \| Feature \| Status \| Version
\| Responsible \| Comments \| \| --- \| --- \| --- \| --- \| --- \| \|
Clubbing progress bar \| Idea \| tbd \| Design Team \| Rhythmic
spotlights in a dark club design \|

# # Office Suite Connectors

Many users want seamless integration with common tools such as
**MS365**, **Google Workspace** or **Zapier**. In the long term optional
connectors should synchronize documents and trigger workflows.

  --------------------------------------------------------------------------
  Feature        Status         Version        Responsible    Comments
  -------------- -------------- -------------- -------------- --------------
  MS365 / Google Idea           \> v0.4        Core Team      Access office
  Docs Sync                                                   documents

  Zapier Trigger Idea           \> v0.4        Core Team      Automated
                                                              actions
  --------------------------------------------------------------------------

# # Updates from the Go community

The Go community continually introduces new ideas that could benefit
Fluxibri:

-   **Range-over-Function**: Go 1.22 experiments with iterating over
    functions via `GOEXPERIMENT=rangefunc`.
-   **Generational GC**: a future garbage collector will shorten pauses
    by focusing on young objects.
-   **SwissMap**: Go 1.24 replaces the internal map implementation with
    the faster "Swiss Tables" design.
-   **testing.B.Loop**: benchmarks can use `b.Loop()` for cleaner setup.
-   **os.Root**: also new in Go 1.24 for restricting file access to a
    specific directory tree.
-   **Flight Recorder telemetry**: Go 1.25 promotes the runtime flight
    recorder. Fluxibri now exposes it via `ENABLE_FLIGHT_RECORDER` so
    operators can dump traces without restarting services.

# # Security and Safety Mechanisms

The build host currently contacts workers over an unencrypted TCP
connection. Planned hardening steps include:

-   **TLS for the Buildx API** so each worker's Docker daemon can be
    reached securely on port `2375`.
-   **Firewall automation** to restrict access to the orchestrator and
    registry.
-   **Central secrets vault** instead of `.env` files on every node.

Additional ideas involve image signing and periodic vulnerability
scanning.

# # Documentation Hosting

At some point the project may publish a curated subset of the
documentation via the same fasthttp server used internally. Until then
the docs are only built locally.

# # Philosophical guiding questions

In parallel to these features two other projects come into view: the
experimental *Thought Evolve* approach and a "Green Token" marketplace
for sustainable inference. Both raise fundamental questions:

-   How much autonomy should agents like *Thought Evolve* receive when
    they make creative decisions on their own?
-   Who owns generated content when compute time is provided through a
    communal marketplace?
-   How transparent must energy origin and compute effort be for users
    to build trust?
-   Does trading green compute lead to fairer AI usage or simply new
    forms of energy dumping?

These points should be discussed early so that technical decisions also
consider ethical implications.
