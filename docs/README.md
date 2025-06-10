---
title: Documentation
summary: Overview of all concepts and guides.
updated: 2025-06-06
---

# Documentation

This directory serves as the **single point of truth** for all project documentation. Test-related information is stored separately under [tests](tests/README.md).
The code retrieves this path via `Settings().DOCS_ROOT`.

This library collects all additional texts and concepts around **Fluxibri**. The files are organized by topic.

## Quickstart

The fastest way to start the dev stack is:

```bash
poetry install
poetry run fluxibri dev-up
```

The [CLI Quickstart](guides/CLI_Quickstart.md) provides further details.

![Orchestration Diagram](assets/orchestration_diagram.svg)

## Contents

### Business
- [Marketing name ideas](business/Marketing_Namensideen.md)
- [Marketing monetization](business/Marketing_Monetarisierung.md)
- [Club-Inspired Branding](business/Marketing_Club_Theme.md)
- [Local Art and Cafe Concept](business/Office_Cafe_Gallery.md)
- [Local Funding Opportunities](business/Local_Funding_HH.md)
- [Legal check](business/Fluxibri_LegalCheck.md)
- [Support packages](business/Support.md)
- [Open source strategy](business/OpenSource_Strategy.md)
- [Alpha Evolve naming plan](concepts/AlphaEvolveNamingPlan.md)

### Concepts
- [Workshop concept](concepts/WorkshopConcept.md)
- [Alpha Evolve workshop](concepts/AlphaEvolveWorkshop.md)
- [Future features](concepts/FutureFeatures.md)
- [Backchannel how-to](concepts/Backchannel.md)
- [Deployment overview](concepts/DeploymentSetup.md)
- [MP4 vector store](concepts/MemvidVectorStore.md)


### Guides
- [Test documentation](tests/README.md)
- [CLI Quickstart](guides/CLI_Quickstart.md)
- [Everything Running](guides/EverythingRunning.md)
- [Smoke-Tests](guides/SmokeTests.md)
- [LLM-freundliche Dokumentation](guides/LLM_Friendly_Docs.md)
- [Environment-Variablen](guides/Environment.md)
- [Hardware Inventory](guides/HardwareInventory.md)
- [Network Basics](guides/Network_Basics.md)
- [Common Commands](guides/CommonCommands.md)
- [Remote backups](guides/GoogleDrive_Backup.md)
- [Project Overview for LLMs](guides/Project_Overview_LLM.md)
- Enable RediSearch (#redissearch)

### Roadmap
- [Development roadmap](roadmap.md)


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
poetry run python scripts/gen_doc_index.py
```

This command writes ``docs_index.json`` to the repository root. Every entry
contains the relative path along with ``title`` and ``summary`` from the YAML
header of each document. External tools—such as a retrieval stack like
LlamaIndex—can consume this file to ingest the entire documentation without
additional crawling.

## Distributed build {#verteiltes-build}

Docker Buildx (≥0.11 recommended) can manage multiple machines as a shared
builder. A new node can be added via TCP:

```bash
docker buildx create --append --name llmbuilder tcp://raspi:2375
docker buildx inspect llmbuilder --bootstrap
```

`ko build` from the [ko project](https://github.com/ko-build/ko) can build Go
containers without Docker and works as a drop-in alternative when the stack is
mostly Go-based.

`scripts/setup_buildx_builder.sh` automates the setup of the nodes defined in
``infra/nodes.yaml``. Unreachable entries are ignored with a warning.
Afterward a single

```bash
bash scripts/setup_buildx_builder.sh
REGISTRY_PORT=5000 REGISTRY=localhost:${REGISTRY_PORT} TAG=dev docker buildx bake --push
```
is enough. The script ``scripts/build_everything.sh`` wraps registry startup,
builder setup and ``bake`` in one call and offers extra options such as a custom
builder name via ``-b`` or an alternative nodes file via ``-n``. Use ``-r`` if a
registry is already running and you want to reuse it. The helper reuses a running
``flux-registry`` container, restarts it when necessary and skips the
startup if the port is taken by another process.

Every Docker daemon must expose its API port (e.g. 2375 or 2376 with TLS).
Buildx copies the build context from the calling machine so the nodes don't need
their own clone of the repository.

Further notes can be found in the guide
[guides/LocalContainerRegistry.md](guides/LocalContainerRegistry.md#verteiltes-build).

## Enable RediSearch {#redissearch}

The optional ``RedisSearchEmbeddingCache`` relies on the RediSearch modules of
Redis. They can be enabled in ``redis.conf`` using

```
loadmodule /path/to/redisearch.so
```

Set ``CTX_STORE=redissearch`` to use the search index. Without this setting the
retriever falls back to the simple key‑value variant.

