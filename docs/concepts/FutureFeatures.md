---
title: Future Features
summary: Structured overview of upcoming and experimental ideas.
updated: 2025-08-30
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

## Overview by priority

### Short-term (v0.3–v0.4)
- **Retrieval & Evaluation**: Ragnarök benchmark, gRPC backchannel, cross-encoder reranking.
- **Hardware & Energy**: GPU/eGPU support, ultra low power worker.
- **Infrastructure**: Cluster management, initial security hardening.
- **UX & Tooling**: CLI polish with [CLIG](https://clig.dev) and [Rich](https://github.com/Textualize/rich), basic VS Code extension setup.

### Medium-term (> v0.4)
- **Retrieval Concepts**: Agentic retrieval, LangGraph orchestration, dynamic retrieval plans, self‑reflective loops, hybrid indexes, multimodal retrieval, context graph search, MP4 vector store.
- **Energy Management**: Predictive energy manager.
- **UX & Tooling**: Dedicated VS Code extension and interactive shells via [prompt_toolkit](https://github.com/prompt-toolkit/python-prompt-toolkit).
- **Ecosystem**: Federated retrieval network, marketplace for green tokens, Office connectors, clubbing progress bar, documentation hosting.

### Additional Notes
- **Go Community Updates**: SwissMap, generational GC and other runtime features.
- **Philosophical Questions**: Autonomy of agents and the ethics of trading compute.

## CLI and IDE integration

### Command line design guidelines
The [Command Line Interface Guidelines](https://clig.dev) describe best practices for clear commands and help texts.

### Rich CLI output
The [Rich](https://github.com/Textualize/rich) Python library "makes it easy to add color and style to terminal output."

### Interactive shell with prompt_toolkit
`prompt_toolkit` is "a library for building powerful interactive command line applications in Python."

### VS Code extension
The official guide [Your First Extension](https://code.visualstudio.com/api/get-started/your-first-extension) explains how to scaffold a plugin via Yeoman.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| CLI guidelines (CLIG) | idea | v0.3 | Docs | Basic structure and help text |
| Rich output | idea | v0.3 | Core Team | Progress bars, tables |
| prompt_toolkit shell | concept | > v0.4 | Core Team | Interactive CLI loops |
| VS Code extension | concept | > v0.4 | Core Team | Cline integration |

## Experimental features

## Agent-based retrieval (“Agentic Retrieval”)

A retrieval approach with autonomous LLM agents steers the search process dynamically. Instead of a fixed pipeline, an agent decides—through reasoning and planning—which knowledge source or index to query and how to proceed. This enables complex multi-step queries and adapts to different user questions. A recent overview defines *Agentic RAG* as embedding autonomous AI agents into the retrieval pipeline. Such agents rely on strategies like self-reflection, planning, tool usage and even multi-agent collaboration to refine context and manage workflows for complex tasks.

**Why is this relevant?** Agent-based retrieval systems overcome the rigidity of classic RAG pipelines. They offer greater flexibility and context awareness: the agent can choose the right knowledge base or perform additional steps. A LlamaIndex blog post showcases an agentic system with multiple indexes. First, a classifier selects the relevant subindex, then an automated mode chooses between chunk‑level search, metadata or full text. This layered decision-making leads to a *fully agentic retrieval system* that adapts to varying queries. For a local setup this is feasible if a capable LLM (possibly quantized on CPU) is available for the planning stages. The agent only analyzes text and takes decisions; it may require several iterations. With smaller models (e.g. Llama2 7B/13B) agentic retrieval can run on CPU, albeit slower.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Agent-based retrieval | Idea | tbd | Research Team | Potential use with small models |

## LangGraph for multi-agent orchestration

**LangGraph** is a Python framework that uses stateful graphs to orchestrate complex agent flows. Multiple LLM or tool agents coordinate via graph nodes that persist state, enabling resumable and parallel execution.

Open-Source-Beispiele wie der [Memvid RAG Agent with LangGraph](https://github.com/Sri-Krishna-V/memvid-rag-agent) demonstrieren, wie eine Video-basierte Wissensdatenbank mit solchen Graphen orchestriert werden kann.
Ein junges Rust-Projekt namens [**memvid-rs**](https://github.com/AllenDang/memvid-rs) (Stand: v1.2.0, Juni 2025) wirbt mit "150x+" schnellerem Indexaufbau und einem einzigen statischen Binary. Das Repo besteht bisher nur aus einem Commit und einer offenen Windows-Build-Fehlermeldung, daher ist die Reife noch begrenzt.
Aktive Blogposts loben die *video-as-database* Strategie und berichten von 10× kleinerem Speicherbedarf verglichen mit FAISS oder Qdrant. Beispiele finden sich auf Cohorte, Undercodetesting und Plain&nbsp;English.
Ein weiteres Referenzprojekt ist [**Controllable-RAG-Agent**](https://github.com/NirDiamant/Controllable-RAG-Agent) (≈1200 Stars), das LangGraph nutzt, um mehrstufige Retrieval-Schritte zu planen. Ein spezieller Planungsagent zerlegt komplexe Fragen und ruft gezielt Kontext nach, bevor die finale Antwort entsteht. Dieser Ansatz zeigt praxisnah, wie dynamische Retrieval‑Loops in offenen RAG-Systemen funktionieren können.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| LangGraph orchestration | Idea | tbd | Research Team | Stateful graphs for multi-agent workflows |

## Dynamic retrieval plans (adaptive query timing)

Classic RAG pipelines use a single retrieval step before answer generation. Recent work explores **dynamic retrieval plans** that decide **during** generation when and what to query. The DRAGIN framework (2024) analyses the full context to trigger new lookups exactly when needed. Experiments show significant gains on knowledge-heavy datasets.

**Why does this matter?** Dynamic retrieval feeds the LLM with extra knowledge exactly when required, reducing hallucinations on long or multi-part questions. In Fluxibri this would mean adding a controller that monitors generated text and launches searches at key points. Lightweight heuristics or small helper models keep the runtime overhead reasonable.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| DRAGIN planning | Concept | tbd | Research Team | Dynamic on-demand context loading |

### Graph-of-Thoughts planning

The [Graph of Thoughts](https://github.com/spcl/graph-of-thoughts) framework suggests solving elaborate problems through a **graph of operations** executed by an LLM. Each node represents a reasoning step and may spawn additional subtasks. This approach can inform retrieval planning by modelling query expansion as a directed graph.«728344†L1-L13»

The method cycles through _generate – evaluate – expand_. Promising nodes spawn new branches while weaker ideas are pruned. In practice the reference implementation explores puzzle solutions in parallel and backtracks if a path fails. For Fluxibri such a graph could issue several retrieval queries at once and merge the best results, effectively parallelising reasoning steps.

This pairs well with iterative techniques like the **Chain-of-Drafts** method, where an LLM repeatedly drafts, critiques and rewrites longer texts. Early drafts reveal knowledge gaps while the graph schedule launches new lookups. Combining both concepts could yield a more robust research assistant.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Graph-of-Thoughts planning | Idea | tbd | Research Team | Multi-step retrieval graph |

## Self-reflective retrieval pipelines and context optimization

Another approach uses **self-reflection** to check the quality of retrieved context and adjust the search if necessary. _Corrective RAG (CRAG)_ adds a lightweight evaluator that scores each query result and decides whether to refine the search. Typical actions include quality scoring, a fallback web search and a "decompose-then-recompose" filter that summarizes only the relevant parts.

Experiments show that CRAG and related **SELF-RAG** techniques can significantly improve answers by letting the LLM evaluate its own context. Such feedback loops are slower but reduce hallucinations. Fluxibri could implement a simplified version where the LLM briefly critiques its first draft and triggers another search if needed.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| CRAG / SELF-RAG | Idea | tbd | Research Team | Self-reflective retrieval pipeline |

### Chain-of-Drafts rewriting

The **Chain-of-Drafts** algorithm iteratively improves long-form answers. An LLM produces an initial draft, a critic agent reviews it and then a revised version is generated. These loops continue until the output meets a desired quality bar. Retrieval steps can be inserted between drafts to gather missing information.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Chain-of-Drafts | Idea | tbd | Research Team | Iterative long-form generation |

## Context reranking with cross-encoders

Vector search can miss relevant passages. **Cross‑encoder models** refine the results by jointly scoring the query and each document. After a standard vector search retrieves the top 20–50 hits, a cross‑encoder reorders them for higher precision. This approach is especially valuable in high‑accuracy domains such as legal or medical texts.

**Relevance and applicability:** Cross‑encoder reranking is well known in information retrieval but rarely used in LLM pipelines. It can greatly improve precision at the cost of extra compute. A lightweight model such as MiniLM (~100 M parameters) can score 20–50 documents on CPU within a few hundred milliseconds. This modest overhead yields almost expert-level ordering of the retrieved context and is feasible for local deployments.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Cross-Encoder reranking | Idea | tbd | Core Team | Quality improvement before the prompt |

## Hybrid vector and symbolic indexes

Pure vector search excels at finding semantically similar passages, whereas symbolic approaches (keyword search, knowledge graphs) offer precise matches. A hybrid strategy combines the two. Research such as the 2025 ACL paper *NeuSym-RAG* indexes documents both structurally and as vectors so an agent can query each view and merge the results. Benchmarks show that hybrid retrieval consistently outperforms using neural or symbolic search alone, especially on specialized corpora.

**Why hybrid?** Symbolic indexes excel at exact terminology and structure while vector search handles paraphrased or fuzzy queries. A lightweight setup can combine both—e.g. BM25-based full text search plus a vector database. An agent then decides which index to query or merges both results. This reduces costly embedding comparisons yet preserves broad coverage, making hybrid indexes ideal for local deployments.
| Hybrid indexes | Concept | tbd | Research Team | Combination of vector and symbolic search |

## Retrieval with multimodal features

Future RAG systems will not be limited to text. **Multimodal retrieval** integrates information from other data types such as images, charts, tables or audio – um dem LLM ein **reichhaltigeres Kontextverständnis** zu ermöglichen. Dies ist insbesondere relevant, da viele Wissensquellen in Unternehmen nicht nur Fließtext enthalten, sondern z. B. Schaubilder, Diagramme oder visuelle Anleitungen. Eine technische Herausforderung besteht darin, dass LLMs traditionell auf Text trainiert sind und eine _Modalitätskluft_ besteht. Aktuelle Arbeiten zielen darauf, diese zu überbrücken. So betont ein NVIDIA-Entwicklungsteam, dass eine RAG-Anwendung **deutlich mehr Nutzen stiftet, wenn sie mit vielfältigen Datentypen umgehen kann** – beispielsweise Tabellen, Graphen, Charts, Bilder – statt nur Text einzubeziehen. Dafür braucht es ein Framework, das Texte und visuelle Informationen **gemeinsam interpretieren und in Antworten einbetten** kann. Ein Ansatz hierzu ist die Verwendung **vereinheitlichter Embeddings**: Das _UniMuR_-Verfahren (Unified Multimodal Retrieval) bettet Bild- und Textinhalte in einen gemeinsamen Vektorraum ein und nutzt ein eingefrorenes LLM, um sowohl visuelle als auch textuelle Ergebnisse einheitlich abzurufen. Durch **duales Alignment-Training** werden visuelle und sprachliche Semantik aufeinander abgestimmt, sodass das LLM nicht mehr nur zur Textausgabe tendiert, sondern auch relevante Bilder oder Diagramme als Antwortbestandteil “abrufen” kann. In Experimenten mit multimodalen Dialogen zeigte sich, dass UniMuR im Zero-Shot Retrieval von gemischten Bild-Text-Antworten signifikant besser abschneidet als frühere Ansätze (z. B. +6,5% Hit-Rate auf einem Benchmark).

**Practical relevance:** For Fluxibri this means the system could find **matching images or tables** for a question and show them to the user ori entsprechendem Modell) dem LLM zur Verfügung stellen kann. Konkret könnte man etwa einen **CLIP-Encoder** einsetzen, um Bilder ähnlich wie Texte durchsuchbar zu machen, oder man nutzt OCR, um Text aus Bildern erst lesbar zu machen und dann zu indizieren. Multimodale Pipelines stehen noch am Anfang, zeigen aber jetzt schon, dass sie komplexe Fragen besser beantworten können – man stelle sich eine technische Frage vor, bei der eine Schema-Zeichnung aus einem Handbuch die Antwort erheblich erleichtert. Lokal ist das natürlich anspruchsvoll: Das Verarbeiten von Bildern erfordert **zusätzliche Modelle** (für Bildembeddings oder Objekterkennung), was auf einem Raspberry Pi u. U. zu schwer wäre. Doch auf einem leistungsfähigeren lokalen Rechner lässt sich durchaus ein kleiner Bild-Encoder vorhalten. Außerdem kann man einen Kompromiss eingehen, indem man Bilder **vorab beschreibt** (Alt-Text oder Caption) und diese Beschreibungen in den Textindex aufnimmt – so kann das LLM zumindest indirekt auf visuelle Inhalte zugreifen. Insgesamt ist multimodales Retrieval ein **zukunftsweisender Ansatz**, der bereits teilweise implementiert wird (etwa in Forschungsprototypen von LlamaIndex oder LangChain für PDF-Dokumente mit Bildern). Für eine wirklich _energieeffiziente_ Umsetzung muss man allerdings sorgsam optimieren – z. B. nur für bestimmte Anfragen die rechenaufwendige Bildsuche aktivieren. Nichtsdestotrotz eröffnet die Fähigkeit, **visuelle und andere nicht-textuelle Kontexte** heranzuziehen, ganz neue Anwendungsfelder für lokale LLM-Systeme.

---

Each approach above pushes the boundaries of how LLMs retrieve and use context. Combining these ideas—for instance an agent-based system that searches hybrid sources, filters results with a cross encoder and refines them through self reflection—could create a **highly extensible pipeline** for Fluxibri. The trade-off between **benefit and resources** is crucial: many of these methods can be simplified to run on CPU for **local privacy-friendly operation**. These approaches are experimental but show **promising results** and provide a toolkit for the next generation of retrieval-augmented LLMs.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Multimodal retrieval | Idea | tbd | Research Team | Include image and table data |



## Context graph retrieval ("FG-RAG")

Das arXiv-Paper [FG-RAG: Enhancing Query-Focused Summarization with Context-Aware Fine-Grained Graph RAG](https://arxiv.org/abs/2504.07103) (2025) erweitert klassische Graph-RAG-Techniken um eine kontextsensitive **Entity Expansion**. Dabei wird der Wissensgraph dynamisch um passende Nachbarn ergänzt und im Anschluss query-spezifisch verdichtet. Durch diese Feingranularisierung entsteht mehr Kontext bei geringerem Datenvolumen.

Für _Fluxibri_ ist das spannend, weil sich strukturierte Firmendaten gezielt abrufen lassen, ohne unnötig große Graphbereiche zu laden.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Context graph retrieval | Idea | tbd | Research Team | based on FG-RAG |

## MP4-based vector store

Ein experimenteller Ansatz nutzt MP4-Dateien als Container für Vektor-Embeddings. Millionen Text-Chunks lassen sich so preiswert ablegen und blitzschnell durchsuchen – ganz ohne klassische Datenbank.

The underlying library [**Memvid**](https://github.com/Olow304/memvid) saves embeddings in MP4 videos and provides a simple Python wrapper for semantic search.


**Speed estimate**
Memvid promises sub‑second searches even with millions of embeddings. Compared to vector databases like FAISS or Qdrant this can be roughly five to ten times faster thanks to sequential reads and a minimal index.
For the Go version we plan to integrate an HNSW index, one of the fastest approximate nearest neighbour algorithms. The MP4 file will store raw embeddings while HNSW enables quick lookups even on low-power hardware.


**Planned integration path**
1. API review of Memvid and creation of a test video with sample data.
2. Write an adapter in `context_builder` so LlamaIndex or Memvid can act as the backend.
3. Adapt retriever hooks so queries hit the video directly when the MP4 store is active.
4. Activation happens via the new setting `CTX_STORE=memvid`.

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

Das Paper [Ragnarök: A Reusable RAG Framework and Baselines for TREC 2024 Retrieval-Augmented Generation Track](https://arxiv.org/abs/2406.16828) beschreibt ein offenes Framework, um RAG-Systeme vergleichbar zu evaluieren. Kernidee ist ein standardisiertes Interface und eine Sammlung industrieller Baselines (z. B. GPT-4o, Cohere Command R+). Die Autoren stellen die neue MS MARCO V2.1 Kollektion bereit und bieten ein Web-UI für Crowd-Benchmarks.

**Warum relevant?** Die Ragnarök-Benchmarks ermöglichen objektive Messung der Retrieval- und Antwortqualität. Für _Fluxibri_ ließe sich damit eine reproduzierbare Evaluierungspipeline aufbauen, die Fortschritte bei Cross-Encoder-Reranking oder selbstreflexiven Schleifen quantifiziert. Durch die offene Umsetzung eignet sich Ragnarök auch für lokale Experimente ohne Cloudabhängigkeit.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Ragnarök benchmark | planned | v0.3 | Core Team | Unified metrics for RAG tests |

## gRPC-Backchannel

The gRPC side channel allows the worker to fetch additional context during generation. Following the **DRAGIN** loop, after each token batch it checks whether more documents are required. The interim snippets are stored in Redis under `ctx:<job_id>` and can be scored with methods such as **CRAG** or **SELF‑RAG** before entering the final stream.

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
| gRPC backchannel | in progress | v0.3 | Core Team | See backlog CTX-18 ([backlog](../backlog.md)) |

## GPU and eGPU support

Currently the workers only use CPUs. Support for integrated GPUs (such as the Ryzen iGPU in the T14s) and an optional **eGPU** on the Raspberry Pi 5 is planned. This speeds up Mistral 7B and enables larger models when needed.

### Planned steps
1. Geeignete Inferenz-Engine mit GPU-Support evaluieren – `vllm` oder
   `llama.cpp` mit CUDA/ROCm.
2. Docker-Container mit `nvidia/cuda:12` bzw. ROCm-Basis aufsetzen und
   passende Treiber einbinden.
3. Energie-Manager um GPU-spezifische Verbrauchswerte erweitern, damit Jobs bei
   hoher Last oder knapper Energie wieder auf CPU zurückfallen können.
4. eGPU-Anschluss am Pi 5 testen (USB4/Thunderbolt-Gehäuse) inkl.
   Stromversorgung und Kühlung.

### Pitfalls
- ROCm-Support auf ARM ist experimentell; ggf. Kernel-Patches notwendig.
- eGPU-Bandbreite limitiert den Durchsatz, der Gewinn ist geringer als bei
  nativen PCIe-GPUs.
- Höhere Leistungsaufnahme verlangt ein angepasstes Kühl- und Stromkonzept.
- VRAM-Anforderungen: Mistral 7B benötigt rund 7 GB, größere Modelle evtl. mehr.


### Preliminary checks
- **Baseline messen:** Token/s und Stromverbrauch der CPU-Worker protokollieren,
  um den späteren GPU-Gewinn objektiv bewerten zu können.
- **Hardware-Kompatibilität:** Treiber (AMDGPU/ROCm oder CUDA) im Zusammenspiel
  mit `llama.cpp` und `vllm` testen. Erst wenn Simple-Forward-Passes stabil
  laufen, lohnt ein größerer Umbau.
- **Energieprofil checken:** Wie stark steigt der Verbrauch unter Dauerlast? Nur
  wenn der Energiemehrbedarf durch Solar oder günstige Tarife gedeckt ist,
  bleibt das Konzept nachhaltig.

### Required stack adjustments
- **Worker-Images:** Zusätzliche Docker-Builds für GPU (`nvidia/cuda:12`) und
  experimentell ROCm. Entrypoints laden je nach Umgebung das passende Backend.
- **Orchestrator-Scheduling:** GPU-Jobs als eigene Queue oder mit Flag, sodass
  der Scheduler dedizierte Nodes bevorzugen kann.
- **Energie-Manager:** Neue Metriken für GPU-Leistung (Watt, Temperatur) und
  dynamischer Fallback auf CPU bei zu hoher Last.
- **Monitoring/CI:** Benchmarks und Smoke-Tests erweitern, um auch GPU-Pfade zu
  prüfen. GitHub Actions könnte über `docker buildx` Multi-Arch-GPU-Images bauen
  (nur smoke, keine echten Tests).


### Procedure
- Zuerst GPU-Betrieb auf dem T14s testen und Benchmarks mit `vllm` vs.
  `llama.cpp` erstellen.
- Anschließend eGPU-Anbindung am Pi 5 evaluieren und Performance messen.
- Deployment-Skripte (Compose, .env-Beispiele) um GPU-Optionen erweitern.


### When to start?
Nach dem Release von **v0.4** (Docs & Cleanup) sollte zunächst der
Energie-Manager stabilisiert und in produktiven Tests beobachtet werden. Sobald
die CPU-Baseline gut verstanden ist und die Docker-Pipeline fehlerfrei läuft,
kann der GPU-Branch (voraussichtlich Sprint 6) beginnen. Vorher wären
Prototyp-Tests abends im Lab sinnvoll, damit die Hauptentwicklung nicht blockiert
ist.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| GPU/eGPU support | planned | v0.4 | Core Team | Performance boost for large models |

## Ultra low power worker (Raspberry Pi 4)

Ein zusätzlicher "Micro-Worker" soll sehr kleine Aufgaben direkt auf einem
Raspberry Pi 4 (8 GB) bearbeiten. Geeignete Modelle sind
**TinyLlama‑1.1B‑Chat**, **Phi‑2** oder **Gemma‑2B** – jeweils in 4‑bit
Quantisierung mit weniger als 1 GB RAM.

> **Note:** The `cmd/worker_micro` binary now mirrors the small worker but loads a lightweight model. It remains experimental and may change.

### Integration steps
1. Set `MICRO_MODEL_PATH` in `.env` to a tiny 4-bit model.
2. `cmd/worker_micro` reuses the small worker logic via `pkg/simpleworker`.
3. The orchestrator routes jobs to it when nodes register as `worker_micro`.
4. A dedicated Dockerfile is still planned.
5. Tests and docs cover the experimental status.

So kann der Pi 4 einfache Jobs selbst übernehmen und entlastet Netzwerk und
größere Modelle.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Ultra low power worker | planned | v0.3 | Core Team | Micro worker for very small tasks |

## Cluster management best practices

Für einen stabilen Mini-Cluster sind folgende Punkte vorgesehen:

- **Queue-Monitoring**: Redis‑Streams auf Latenz und Durchsatz überwachen,
  bei Bedarf auf ein Master/Replica-Setup wechseln.
- **Dynamisches Scheduling**: Algorithmen wie *DynamoLLM* evaluieren, um Jobs
  nach Energie und Auslastung optimal zu verteilen.
- **Wake-on-LAN und Node Registry**: Große Worker lassen sich per Magic Packet
  wecken. IP- und MAC-Adressen verwaltet die `NodeRegistry` im YAML-Format.
- **Härtung der Container**: Multi-Arch‑Images und minimale Entrypoints
  vereinfachen Updates und senken den Energiebedarf.
- **Fallback-Strategien**: Fällt ein Knoten aus, übernimmt ein anderer dessen
  Queue; Heartbeats und Logs erleichtern die Diagnose.
- **Chaos-Monkey-Cron**: Ein periodischer Job beendet zufällig Worker-Prozesse, siehe [../tests/README.md](../tests/README.md),
  um die automatische Neustart-Logik zu prüfen.


| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Cluster management | planned | v0.3 | Core Team | Monitoring and Wake-on-LAN |


## Medium/long term

## Marketplace for green token generation

Rund um 2024/25 entstehen diverse Marktplätze, auf denen GPU-Rechenzeit oder Inferenz-Tokens gehandelt werden. Bekannte Beispiele sind **Bittensor (TAO)**, **Golem (GLM)**, **io.net (IO)** oder **Gensyn**. Statt feste Cloud-Instanzen zu mieten, bezahlt man nur die genutzten Tokens und kann so flexibel Kapazitäten skalieren. Fluxibri setzt konsequent auf nachhaltigen Betrieb – daher wäre eine eigene Plattform denkbar, die Knoten mit erneuerbarem Strom bündelt.

**Praxisrelevanz:** Betreiber kleiner Solaranlagen könnten überschüssige Energie in Rechenleistung umwandeln und ihre Kapazitäten vermieten. Kunden buchen klimaneutrale Token-Pakete und erhalten transparente CO₂- und Herkunftsnachweise. Fluxibri könnte an bestehende Netzwerke andocken oder einen "Green-Node"-Pool betreiben und für jede Transaktion eine kleine Provision erheben.

Durch die Verbindung von regenerativem Strom und tokenbasierter Abrechnung entsteht ein zusätzliches Monetarisierungsmodell, das Nachhaltigkeitsvorteile klar kommuniziert und die Community zum Mitmachen motiviert.

Mögliche Integrationen orientieren sich an P2P-Ansätzen der genannten Netzwerke. Dabei sollten auch **EU‑MiCA**‑Vorgaben berücksichtigt werden: Token-Klassifizierung, ein öffentliches Whitepaper und Registrierung bei der nationalen Finanzaufsicht sind denkbare Schritte.

Ein nächster Schritt wäre eine Kopplung an einen P2P-Marktplatz. Sobald Batterie und Haushalt keine Leistung benötigen, könnten überzählige Tokens automatisch verkauft oder anteilig gespendet werden. Der gewünschte Spendenanteil ließe sich im Energy Manager hinterlegen. Weitere Details skizziert [P2PTokenMarketplace.md](P2PTokenMarketplace.md).

Offene Aufgaben:
- **Rechtliche Machbarkeit** (Steuern, Handelslizenz, EU‑MiCA‑Compliance)
- **Stabiles Preismodell** für Token und Energieverbrauch
- **Spendenmechanismus** inkl. Wallet‑Aufteilung

Ausführlichere Marketing- und Monetarisierungsansätze finden sich im
Marketing-Playbook der Business-Dokumente sowie im ergänzenden Dokument
`Marketing_Monetarisierung.md`.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Green Token marketplace | Idea | > v0.4 | Maintainer | Trade sustainable compute time |

## Predictive energy manager

Langfristig könnte ein **predictiver Energie-Manager** den Stromverbrauch jedes generierten Tokens protokollieren. Kombiniert mit PV- und Batteriedaten entsteht so ein Kostenmodell pro Anfrage. Der Orchestrator plant Jobs dann automatisch auf dem effizientesten Pfad – etwa nur kurze Analysen bei wenig Solarstrom oder das Zuschalten des großen Workers, wenn genügend Energie bereitsteht. Dadurch lassen sich Energieverbrauch und Hardware-Auslastung noch feiner steuern.

Ein kleines Open‑Source‑Projekt wie **GBEnergyDataManager** sammelt Energiedaten für Großbritannien und zeigt, wie Verbrauch und Netzlast über eine API zugänglich sind.«10223c†L1-L13» Solche Tools können als Inspiration für das eigene Mess-Backend dienen.

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Predictive energy manager | planned | > v0.4 | Maintainer | Consumption forecast for worker routing |

## Federated retrieval network

Langfristig k\u00f6nnte _Fluxibri_ mehrere lokale Instanzen zu einem **P2P-RAG-Cluster** verbinden. Jeder Knoten teilt ausgew\u00e4hlte Dokumente oder Vektor-Snippets und fragt bei Bedarf die Nachbarn ab. Frameworks wie **Weaviate**, **Qdrant** oder Bittensors Subnets zeigen, wie ein verteilter Vektorstore funktionieren kann. So l\u00e4sst sich die Abdeckung vergr\u00f6\u00dfern, ohne dass alle Daten zentralisiert werden.

**Relevanz:** Ein einzelner Korpus bietet oft nur begrenzte Perspektiven. Durch das \u00fcbergreifende Teilen von Index-Daten erh\u00f6ht sich die Trefferqualit\u00e4t, w\u00e4hrend sensible Inhalte auf dem jeweiligen Ger\u00e4t verbleiben. Jeder Knoten kann entscheiden, wann Anfragen zugelassen werden (z.B. nur bei ausreichend Solarstrom).

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| Federated retrieval | Idea | > v0.4 | Research Team | P2P exchange of index data |

## MiniMax-M1 80k cluster roadmap

*Our hummingbird aims for the summit and brings a giant home.*

MiniMax-M1-80k pushes the limit with one million tokens of context. The model uses a Mixture-of-Experts design, so only a subset of weights are active per token. To run it locally we plan a three stage approach:

1. **Proof-of-Concept** with a smaller model. This validates the job flow via orchestrator, worker and Redis queues.
2. **Quantisation and caching**. We load the shared weights via memory mapping and pull expert blocks on demand. 4-bit quantisation keeps each expert below 16 GB.
3. **Expert sharding**. Workers exchange activations over the backchannel so each node can host a different set of experts.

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
```

```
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
```

| Feature | Status | Version | Responsible | Comments |
| --- | --- | --- | --- | --- |
| MiniMax-M1 PoC | idea | v0.3 | Core Team | Memory-mapped weights |
| Expert caching & quantisation | concept | > v0.3 | Core Team | 4-bit blocks |
| Expert sharding | concept | > v0.4 | Research Team | Backchannel RPC |

## Clubbing look for the loading indicator

Der Webauftritt soll eine dunkle, gemu00fctliche Club-Atmosphu00e4re vermitteln. Starke Akzentfarben treffen auf flauschige Lounge-Elemente, unterstu00fctzt von einer mitreiu00dfenden Musik- und Lichtinstallation. Dieser Stil bleibt im Einklang mit der Verantwortung gegenu00fcber Umwelt, lokalen Communities und marginalisierten Gruppen.
Der Ladebalken greift dieses Gefu00fchl auf: Kleine Scheinwerfer (u201eCrowdfilleru201c) blinken nacheinander rhythmisch auf und zeichnen einen warmen Lichtpuls.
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

Die Go-Entwicklergemeinde liefert kontinuierlich neue Konzepte, die auch für Fluxibri relevant werden könnten:

- **Range-over-Function**: Go 1.22 bietet ein Experiment für Iteratoren über Funktionen (`GOEXPERIMENT=rangefunc`).
- **Generational GC**: Ein künftiger Garbage Collector reduziert Pausenzeiten, indem er junge Objekte bevorzugt sammelt.
- **SwissMap**: Go 1.24 ersetzt die interne Map-Implementierung durch das schnellere "Swiss Tables"-Design «77a39e†L451-L460».
- **testing.B.Loop**: Benchmarks können mit `b.Loop()` weniger fehleranfällig gestaltet werden.
- **os.Root**: Ebenfalls in Go 1.24 eingeführt für Dateizugriffe auf einen begrenzten Verzeichnisbaum.

## Security and Safety Mechanisms

The build host currently contacts workers over an unencrypted TCP connection.
Planned hardening steps include:

- **TLS for the Buildx API** so each worker's Docker daemon can be reached
  securely on port `2375`.
- **Firewall automation** to restrict access to the orchestrator and registry.
- **Central secrets vault** instead of `.env` files on every node.

Additional ideas involve image signing and periodic vulnerability scanning.

## Documentation Hosting

At some point the project may publish a curated subset of the documentation via
the same fasthttp server used internally. Until then the docs are only built
locally.

## Philosophical guiding questions

In parallel to these features two other projects come into view: the experimental *Thought Evolve* approach and a "Green Token" marketplace for sustainable inference. Both raise fundamental questions:

- How much autonomy should agents like *Thought Evolve* receive when they make creative decisions on their own?
- Who owns generated content when compute time is provided through a communal marketplace?
- How transparent must energy origin and compute effort be for users to build trust?
- Does trading green compute lead to fairer AI usage or simply new forms of energy dumping?

These points should be discussed early so that technical decisions also consider ethical implications.
