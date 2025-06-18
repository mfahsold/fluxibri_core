---
title: Documentation
summary: Overview of all guides, concepts and project docs.
updated: 2025-07-23
---

# Fluxibri Documentation

Fluxibri orchestrates small language model workers on everyday hardware. Like a nimble hummingbird with a spark of flux energy, it keeps everything local yet remarkably quick. This
folder is the single source of truth for all project documentation. The
code retrieves this path via `Settings().DOCS_ROOT`. All business planning now
lives in `docs/business` so the repository no longer has a separate
`private_docs` area.
For consistent tone across all texts, see the [Writing Style Guide](guides/Writing_Style_Guide.md).
All documents, unless they are explicit translations of outreach or other marketing material, **must be written in English**. This ensures every contributor works from the same baseline.
All files are mirrored on the internal document server at
`http://127.0.0.1:8090/`.
See [Collaborator Onboarding](guides/Collaborator_Onboarding.md) for access
instructions.

## What is Fluxibri?

Fluxibri is a local‑first LLM stack that aims for low maintenance and minimal
energy use. Your data stays private and the stack runs on the power you already
have—ideally from a small balcony or rooftop solar array. Our long‑term goal is
a self‑sustaining system that provides modern LLM capabilities without cloud
dependencies. We want you to keep full control over your AI workloads while the
software schedules heavy tasks when solar energy is abundant.

### Project goals

- **Zero cloud lock‑in** – all models run locally and only fetch updates when you
  allow it.
- **Energy‑aware orchestration** – the Go orchestrator wakes large workers only
  when extra power is available or electricity is cheap.
- **Simple maintenance** – small binaries and clear configuration keep the
  system easy to manage on single nodes or small clusters.

### Why Fluxibri?

- **Energy‑aware processing** – tasks adapt to solar, battery and price data so even
  a small PV system keeps the stack responsive on low-power hardware.
- **Cloudless design** – everything works locally; the cloud is only an
  optional add‑on.
- **Modular agents** – each part can restart or upgrade without downtime thanks
  to a loosely coupled gRPC architecture.

## Quickstart

See [Quickstart](guides/Quickstart.md) for the essential build commands. The page links to detailed setup guides such as [System Requirements](guides/System_Requirements.md) and [CLI Quickstart](guides/CLI_Quickstart.md).

To build all container images and start the stack in one go, run `bash scripts/fluxi.sh up` from the repo root.
Extra options after `up` are passed through to `scripts/run_everything.sh` and ultimately `dev_startup.sh`.
For a full command trace, run:

```bash
bash scripts/fluxi.sh up -v
# prints each step and sets LOG_LEVEL=DEBUG and FLUXIBRI_DEBUG=1
```

For an overview of how this repository structures its documentation, check [Documentation Structure](Documentation_Structure.md).

## Use Cases and Personas

The example workflows live under [use_cases/](use_cases/README.md). The short overview of target personas in [Personas Overview](use_cases/Personas_Overview.md) links back to the marketing playbook for more background. The collection now covers a [Solo Document Archive](use_cases/Solo_Document_Archive.md), a [Shared Model Registry](use_cases/Shared_Model_Registry.md), a [Research Assistant](use_cases/Research_Assistant.md), a [Legal Assistant](use_cases/Legal_Assistant.md), a [Sensitive Data Hub](use_cases/Sensitive_Data_Hub.md), an [Edge Artisan Workshop](use_cases/Edge_Artisan_Workshop.md) and a [Mobile Event Booth](use_cases/Mobile_Event_Booth.md), a [Data Science Notebook](use_cases/Data_Science_Notebook.md).


## Build the Docs

Preview the documentation locally with:

```bash
scripts/run_doc_server.sh hugo
```
The helper installs Hugo automatically if missing. Fluxibri's neon look is defined in `docs/assets/css/custom.css`. Adjust that file or `docs-hugo/hugo.toml` to change colours or the logo, then restart the server.

See [Documentation Build Guide](guides/Documentation_Build.md) for a step-by-step walkthrough.

Use `-a` to bind a different port:

```bash
scripts/run_doc_server.sh hugo -a 127.0.0.1:8001
```

`run_doc_server.sh` installs MkDocs and the Material theme via `pipx` when required.
Even if MkDocs is installed system-wide, the script sets up a separate pipx environment so the Material theme is always available and the local server starts without errors.
Set `SKIP_DOC_INDEX=1` to skip regenerating `docs_index.json` when you know the documentation hasn't changed. After the first run the server works fully offline.

See [MkDocs Navigation Options](guides/MkDocs_Navigation.md) for tips on tuning the sidebar.

Publishing the docs online is not yet supported.
An experimental alternative uses `internal_doc_server` to combine all Markdown files into a single page. Run `go run ./cmd/internal_doc_server` and open http://localhost:8090 to explore the entire knowledge base in one scroll. The page carries a subtle gradient and a little bird that glides across the top.


![Orchestration Diagram](assets/orchestration_diagram.svg)

```
    +--------------+     +---------+
    | Orchestrator |---->| Worker  |
    +--------------+     +----+----+
         |                 |
         v                 v
    +-------------+     +------+
    |ContextBuild |---->| Redis|
    +-------------+     +------+
```

## Contents

### Business
All marketing and financial docs live in the `docs/business` folder.
The consolidated Marketing Playbook and other planning notes used to reside in
`private_docs/business`, but that directory has been removed. Nerdtime article
drafts live in
`docs/business/nerdtime`; see
[business/nerdtime/README.md](business/nerdtime/README.md) for an overview.
If you want to help, proofread or translate the drafts and submit a pull
request. Open tasks are listed in that folder.

### Concepts

- [Concepts Overview](concepts/README.md)
- [Workshop concept](concepts/WorkshopConcept.md)
- [Alpha Evolve workshop](concepts/AlphaEvolveWorkshop.md)
 - [Future features & security roadmap](concepts/FutureFeatures.md)
- [Future Ideas](FutureIdeas.md)
- [Backchannel how-to](concepts/Backchannel.md)
- [Deep Research](concepts/Deep_Research.md)
- [APIFetcher Service](concepts/APIFetcher.md)
- [Orchestrator overview](guides/Orchestrator.md)
- [Deployment overview](concepts/DeploymentSetup.md)
 - [MP4 vector store](concepts/MemvidVectorStore.md)
 - [GPU backends](concepts/GPU_Backend_Options.md)


### Guides
See [Guides Overview](guides/README.md) for a structured list of how-to documents. The quickstart is ideal for new users, while the build and operations guides cover advanced details.


### Projects
- [Nerdtime](business/nerdtime/README.md) – debut series about Go and C++ bindings. See the [Channel Plan](business/nerdtime/Channel_Plan.md) for the planned rollout.

### Roadmap
- [Development roadmap](roadmap.md)
- [Go Module Updates](roadmap.md#go-module-updates) – keeping dependencies current
- [Documentation backlog](backlog.md)


### Archive
- [Roadmap archive](archive/roadmap_archive.md)
- [Status archive](archive/status_archive.md)
- [Project status 2025-06-05](status/status_update_2025-06-05.md)


### Configuration

On a **Raspberry Pi 5**, using ``--threads 6`` (or ``WORKER_THREADS=6``) for the
small worker provides a good compromise between speed and power consumption.

## Generate Document Index

To conveniently load all Markdown documents automatically, you can create a
JSON catalog by running

```bash
go run ./cmd/gen_doc_index
```

This command writes ``docs_index.json`` to the repository root. Every entry
contains the relative path plus ``title``, ``summary`` and ``updated`` values from the YAML
header of each document. External tools—such as a retrieval stack like
LlamaIndex—can consume this file to ingest the entire documentation without
additional crawling.

The helper script `dev_startup.sh` runs the command automatically so the
index stays current whenever you launch the development stack.

## Distributed build {#verteiltes-build}

`ko build` handles container images without a complex builder setup. Use
the local registry and push the image for `amd64`:

```bash
export REGISTRY_HOST=127.0.0.1
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# Build for amd64 first
ko build --bare --platform=linux/amd64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Then cross-compile for arm64 once the toolchain is installed
ko build --bare --platform=linux/arm64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
```

The `KO_DOCKER_REPO` variable selects the registry. `ko` reads the existing
Dockerfiles via `--bare`, cross‑compiles for the given platforms and creates a
manifest list.

If you prefer Docker, the helper script `scripts/build_everything.sh` still
starts the registry and runs `docker buildx bake` with the configured nodes.

Further notes can be found in the guide
[guides/LocalContainerRegistry.md](guides/LocalContainerRegistry.md#verteiltes-build).
For a container-based cross compiler that handles CGO automatically, see
[Xgo Cross Compile](guides/Xgo_Cross_Compile.md).

## Enable RediSearch {#redissearch}

The optional ``RedisSearchEmbeddingCache`` relies on the RediSearch modules of
Redis. Place the ``.so`` files in a ``modules/`` directory (customizable via
``REDIS_MODULES_DIR``) and they are loaded automatically on startup. Modules can
also be enabled manually in ``redis.conf`` using

```
loadmodule /path/to/redisearch.so
```

Set ``CTX_STORE=redissearch`` to use the search index. Without this setting the
retriever falls back to the simple key‑value variant. A lightweight Go service
(``cmd/retriever``) provides the ``Retrieve`` RPC and replaces the previous
Python implementation.

