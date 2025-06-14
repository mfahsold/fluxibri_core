---
title: Documentation
summary: Overview of all concepts and guides.
updated: 2025-06-14
---

# Fluxibri Documentation

Fluxibri orchestrates small language model workers on everyday hardware. This
folder is the single source of truth for all public project documentation. The
code retrieves this path via `Settings().DOCS_ROOT`. Business planning lives in
`private_docs` so the public site stays focused on the technical side.

## What is Fluxibri?

Fluxibri is a local‑first LLM stack that aims for low maintenance and minimal
energy use. The idea is to keep your data private and run on the power you
already have—ideally from a small balcony or rooftop solar array. The vision is
a self‑sustaining system that delivers modern LLM capabilities without cloud
dependencies. It's interesting if you want full control over your AI workloads
while keeping power usage and costs low.

### Why Fluxibri?

- **Energy‑aware processing** – tasks adapt to solar and battery status so even
  a small PV system keeps the stack responsive on low-power hardware.
- **Cloudless design** – everything works locally; the cloud is only an
  optional add‑on.
- **Modular agents** – each part can restart or upgrade without downtime thanks
  to a loosely coupled gRPC architecture.

## Quickstart

The fastest way to start the dev stack is:

```bash
cp .env.example .env     # contains default ports and paths
bash scripts/build_everything.sh
bash scripts/dev_startup.sh
```

`build_everything.sh` builds all container images, starts a local registry on the
next free port and prepares the multi-arch Buildx builder. It runs
`go test ./...` before compiling, prepares `third_party/go-llama.cpp` and sets the required Go environment variables.
`dev_startup.sh` then generates `docs_index.json` and launches every service via `dev-up`.

If you prefer the manual steps, run:

```bash
poetry install
poetry run build-proto
# override the default registry port when needed
REGISTRY_HOST=localhost
REGISTRY_PORT=5000 docker compose -f docker-compose.registry.yml up -d
export KO_DOCKER_REPO=${REGISTRY_HOST}:${REGISTRY_PORT}/llm
# The repository path after the port is mandatory. Omitting "/llm" leads to
# publishing errors.
# First build the amd64 images only.
ko build --bare --platform=linux/amd64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Build the arm64 images next if the cross compiler is available:
ko build --bare --platform=linux/arm64 \
  ./cmd/worker_small ./cmd/retriever ./cmd/orchestrator \
  ./cmd/worker_big ./cmd/context_builder ./cmd/energy_manager
# Installing `gcc-aarch64-linux-gnu` or running
# `scripts/install_cross_compiler.sh` is required for the arm build.
For finer control, `scripts/cross_compile.sh` compiles the arm binaries
manually after checking that `go`, the AArch64 toolchain and the vendored
`go-llama.cpp` sources are present.
go run ./cmd/fluxibri dev-up
```

The snippet above merely outlines the most common steps. The
[CLI Quickstart](guides/CLI_Quickstart.md) explains each command in detail
and shows how to verify the cross compiler. Consult
[Go and ko Setup](guides/Go_Ko_Setup.md) if `go` or `ko` are missing
and review [Environment variables](guides/Environment.md) for additional
configuration options. For a discussion of prebuilt versus source
workflows see [Setup Options](guides/Setup_Options.md).

## Build the Docs

Preview the documentation locally with:

```bash
poetry run mkdocs serve
```


Publishing the docs online is not yet supported. A future release may enable
GitHub Pages or a similar static site.

![Orchestration Diagram](assets/orchestration_diagram.svg)

## Contents

### Business
Internal planning documents such as marketing strategies and funding notes are
kept in the `private_docs` folder. They are excluded from the public site to
maintain a concise technical focus. The consolidated Marketing Playbook lives
there as well.
Notes on founding Fluxibri as a cooperative can be found in
`private_docs/business/Fluxibri_Cooperative.md`.

The investor elevator pitch lives in `private_docs/business/Investor_Elevator_Pitch.md`.
The extended financial plan is in `private_docs/business/Investor_Financial_Plan.md`.
The community space concept is documented in `private_docs/business/Office_Cafe_Gallery.md`.
Possible public grants and loans are summarised in `private_docs/business/Local_Funding_HH.md`.
Case studies on startup funding successes and failures—including community-driven examples—are in
`private_docs/business/Startup_Capital_Stories.md`.
Overall milestones are outlined in `private_docs/business/Fluxibri_Business_Vision.md`.
Ongoing business tasks are tracked in `private_docs/business/Business_Backlog.md`.
### Concepts
- [Workshop concept](concepts/WorkshopConcept.md)
- [Alpha Evolve workshop](concepts/AlphaEvolveWorkshop.md)
 - [Future features & security roadmap](concepts/FutureFeatures.md)
- [Backchannel how-to](concepts/Backchannel.md)
- [Deployment overview](concepts/DeploymentSetup.md)
- [MP4 vector store](concepts/MemvidVectorStore.md)


### Guides
- [Test documentation](tests/README.md)
- [CLI Quickstart](guides/CLI_Quickstart.md)
- [System Requirements](guides/System_Requirements.md)
- [Setup Options](guides/Setup_Options.md)
- [Everything Running](guides/EverythingRunning.md)
- [Smoke-Tests](guides/SmokeTests.md)
- [LLM-friendly documentation](guides/LLM_Friendly_Docs.md)
- [Environment variables](guides/Environment.md)
- [Hardware Inventory](guides/HardwareInventory.md)
- [Network Basics](guides/Network_Basics.md)

- [Worker Node Setup](guides/Worker_Node_Setup.md) – explains which commands run on each worker or on the build host and lists the IP and SSH details you need for the [quick preparation snippet](guides/Worker_Node_Setup.md#quick-worker-prep)
- [Node Registry](guides/NodeRegistry.md) – workers send their IP and MAC to the orchestrator via gRPC

- [Common Commands](guides/CommonCommands.md)
- [Docker Maintenance](guides/Docker_Maintenance.md)
- [Troubleshooting](guides/Troubleshooting.md)
- [K3s Setup](guides/K3s_Setup.md)
- [Remote backups](guides/GoogleDrive_Backup.md)
- [Development principles](guides/Development_Principles.md)
- [Reference style](guides/Reference_Style.md) – how to cite external sources consistently. Use `scripts/make_citation.sh` to fetch quotes.
- [Project Overview for LLMs](guides/Project_Overview_LLM.md)
- [Publishing the Documentation](guides/Documentation_Build.md)
- Enable RediSearch (#redissearch)

### Roadmap
- [Development roadmap](roadmap.md)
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
poetry run python scripts/gen_doc_index.py
```

This command writes ``docs_index.json`` to the repository root. Every entry
contains the relative path along with ``title`` and ``summary`` from the YAML
header of each document. External tools—such as a retrieval stack like
LlamaIndex—can consume this file to ingest the entire documentation without
additional crawling.

The helper script `dev_startup.sh` runs the command automatically so the
index stays current whenever you launch the development stack.

## Distributed build {#verteiltes-build}

`ko build` handles container images without a complex builder setup. Use
the local registry and push the image for `amd64`:

```bash
export REGISTRY_HOST=localhost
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

