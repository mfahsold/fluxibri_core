---
title: Documentation
summary: Overview of all concepts and guides.
updated: 2025-06-06
---

# Documentation

This directory serves as the **single point of truth** for all public project documentation.
The code retrieves this path via `Settings().DOCS_ROOT`.

The full documentation, including detailed guides, concepts and test notes,
lives in a private repository. This public folder only contains a small set of
vision documents.

This library collects all additional texts and concepts around **Fluxibri**. The files are organized by topic.

## Quickstart

The fastest way to start the dev stack is:

```bash
poetry install
poetry run build-proto
# override the default registry port when needed
REGISTRY_HOST=localhost
REGISTRY_PORT=5000 docker compose -f docker-compose.registry.yml up -d
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
ko build --bare --platform=linux/amd64,linux/arm64 ./infra/docker/...
go run ./cmd/fluxibri dev-up
```

The [CLI Quickstart](guides/CLI_Quickstart.md) provides further details. Older
``poetry`` commands remain available in the legacy section of that guide. See
[Setup Options](guides/Setup_Options.md) for an overview of running prebuilt
images versus building everything locally.

## Build the Docs

Preview the documentation locally with:

```bash
poetry run mkdocs serve
```

Publish updates to GitHub Pages using:

```bash
poetry run mkdocs gh-deploy --clean --force
```

The generated site appears under <https://mfahsold.github.io/llm_local/>.

## Legacy Python workflow

Older revisions used a Python CLI. The Go-based ``fluxibri`` command fully
replaced it. If you still have the old package installed, ``poetry run
fluxibri dev-up`` may work, but current instructions rely on the Go sources.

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
- [Setup Options](guides/Setup_Options.md)
- [Everything Running](guides/EverythingRunning.md)
- [Smoke-Tests](guides/SmokeTests.md)
- [LLM-freundliche Dokumentation](guides/LLM_Friendly_Docs.md)
- [Environment-Variablen](guides/Environment.md)
- [Hardware Inventory](guides/HardwareInventory.md)
- [Network Basics](guides/Network_Basics.md)
- [Common Commands](guides/CommonCommands.md)
- [K3s Setup](guides/K3s_Setup.md)
- [Remote backups](guides/GoogleDrive_Backup.md)
- [Project Overview for LLMs](guides/Project_Overview_LLM.md)
- [Publishing the Documentation](guides/Documentation_Build.md)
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

`ko build` handles multi‑platform images without a complex builder setup. Use
the local registry and push both `arm64` and `amd64` layers in one go:

```bash
export REGISTRY_HOST=localhost
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}
ko build --bare --platform=linux/amd64,linux/arm64 ./infra/docker/...
```

The `KO_DOCKER_REPO` variable selects the registry. `ko` reads the existing
Dockerfiles via `--bare`, cross‑compiles for the given platforms and creates a
manifest list.

If you prefer Docker, the helper script `scripts/build_everything.sh` still
starts the registry and runs `docker buildx bake` with the configured nodes.

Further notes can be found in the guide
[guides/LocalContainerRegistry.md](guides/LocalContainerRegistry.md#verteiltes-build).

## Enable RediSearch {#redissearch}

The optional ``RedisSearchEmbeddingCache`` relies on the RediSearch modules of
Redis. They can be enabled in ``redis.conf`` using

```
loadmodule /path/to/redisearch.so
```

Set ``CTX_STORE=redissearch`` to use the search index. Without this setting the
retriever falls back to the simple key‑value variant. A lightweight Go service
(``cmd/retriever``) provides the ``Retrieve`` RPC and replaces the previous
Python implementation.

