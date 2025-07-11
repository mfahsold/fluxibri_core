---
title: Documentation
summary: Overview of all guides, concepts and project docs.
updated: 2026-08-15
importance: 9
---

# Fluxibri Documentation

*A tiny hummingbird hovers over your keyboard, eager to share its knowledge.*

Fluxibri orchestrates small language model workers on everyday hardware. The stack keeps everything local yet remains quick to respond.

Start with the [Quickstart section](../README.md#quickstart) in the repository root to see the stack in action. The [Guides Overview](technical/guides/README.md) lists all how‑to documents.

This folder is the single source of truth for all project documentation. Automated LLM agents should read [AGENTS.md](../AGENTS.md) first to understand how the expanded test policy and documentation guidelines are handled.
The CLI now loads configuration via a lightweight `config` package based on Viper. Use `config.DocsRoot()` to obtain this path programmatically.
All business planning now lives in `docs/business`, so the repository no longer has a separate `private_docs` area.
For a bird's-eye view of our strategy, skim the [Fluxibri Business Vision](business/strategy/Fluxibri_Business_Vision.md).
For consistent tone across all texts, see the [Writing Style Guide](technical/guides/Writing_Style_Guide.md).
The core imagery is outlined in the [Fluxibri Brand Vision](business/marketing/Flux_Brand_Vision.md) ([English translation](business/marketing/Flux_Brand_Vision_EN.md)).
All documents, unless they are explicit translations of outreach or other marketing material, **must be written in English**. This ensures every contributor works from the same baseline.
All files are mirrored on the **internal doc server** at
`http://127.0.0.1:8090/` (the port may change when 8090 is busy).
Start it with:

```bash
scripts/run_internal_doc_server.sh
```
Use `--watch` to auto-reload when Markdown files change.
The helper now relies on a Go watcher built with `fsnotify` and falls back to
`inotifywait` when unavailable. It sets `GOWORK=off` automatically when the
`llama.cpp` local copy is absent, so it works right after cloning the
repository. `scripts/setup_llama_cpp.sh` clones the binding automatically if it's
missing. Subsequent runs check a stamp file with the last built commit so the
library only rebuilds when the llama.cpp revision changes or `--force` is passed.

The same Markdown sources will power a static site served by our
fasthttp doc server.
See [Technical Onboarding](onboarding/Collaborator_Onboarding.md) for access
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
- **Latest stable libraries** – Fluxibri upgrades dependencies as soon as new
  stable versions appear, falling back only when a release does not work on all
  target platforms.

### Why Fluxibri?

- **Energy‑aware processing** – tasks adapt to solar, battery and price data so even
  a small PV system keeps the stack responsive on low-power hardware.
- **Cloudless design** – everything works locally; the cloud is only an
  optional add‑on.
- **Modular agents** – each part can restart or upgrade without downtime thanks
  to a loosely coupled gRPC architecture.

## Quickstart

See [CLI Quickstart](technical/guides/CLI_Quickstart.md) for a detailed walkthrough of all commands. The page links to setup guides such as [System Requirements](technical/guides/System_Requirements.md). The optional interface is covered in [Web UI](technical/guides/WebUI.md).
Run `./fluxibri install --yes` to fetch all prerequisites. The command prints each step when you pass `-v`, falls back to `sudo` when needed and keeps the privileges active so you only enter the password once.
`redisearch.so` is now installed automatically during this step when `redis-stack-server` is unavailable.

```bash
./fluxibri devstack --build -v   # compile images and start the stack
```

_A clear sky means swift travel._ When your network uses a proxy, **do not** run
`fluxibri devstack` with plain `sudo`. The environment loses `HTTP_PROXY` and
`HTTPS_PROXY`, leaving the helper without a route to fetch models. Use
`sudo -E fluxibri devstack --build` to preserve these variables or run the
command without `sudo`.

Use `fluxibri` as the main command.

Stream service logs with `./fluxibri logs` and shut everything down via `./fluxibri cleanup --prune-volumes --force` when you're done. Add `--trace` to capture a detailed log under `logs/fluxi.log`.
For a step-by-step explanation of the workflow see [Fluxi Build Workflow](technical/guides/Fluxi_Build_Workflow.md).
For an overview of how this repository structures its documentation, check [Documentation Structure](Documentation_Structure.md).

## Folder layout

Each major area has its own directory so you can browse without starting the doc server:

- `onboarding/` – short PDFs and Markdown guides for new contributors.
- `technical/` – how‑tos, concepts and benchmark notes.
- `business/` – Fluxibri keeps all cooperative plans here—`marketing/`, `strategy/`, `finance/` and more.
- `general/` – roadmap, backlog and status archives.
- `assets/` – images and CSS used by the doc server.

## Use Cases and Personas

The example workflows live under [use_cases/](technical/use_cases/README.md). The short overview of target personas in [Personas Overview](technical/use_cases/Personas_Overview.md) links back to the marketing playbook for more background. The collection now covers a [Solo Document Archive](technical/use_cases/Solo_Document_Archive.md), a [Shared Model Registry](technical/use_cases/Shared_Model_Registry.md), a [Research Assistant](technical/use_cases/Research_Assistant.md), a [Legal Assistant](technical/use_cases/Legal_Assistant.md), a [Sensitive Data Hub](technical/use_cases/Sensitive_Data_Hub.md), an [Edge Artisan Workshop](technical/use_cases/Edge_Artisan_Workshop.md) and a [Mobile Event Booth](technical/use_cases/Mobile_Event_Booth.md), a [Data Science Notebook](technical/use_cases/Data_Science_Notebook.md).


## Build the Docs

You can explore the documentation offline using the
**internal doc server**, which serves each document on its own page.
The helper keeps dependencies minimal and skips the former WebAssembly preview:

```bash
./fluxibri install --yes
go run ./cmd/internal_doc_server
```

Use the MkDocs helper for local search and theming:

```bash
go run ./cmd/internal_doc_server -template docs/internal_docs.html &
# legacy: scripts/run_doc_server.sh mkdocs
```
Fluxibri's neon look is defined in `docs/assets/css/custom.css`. Adjust that file and restart the server to see new shades take flight.

Browse to `http://127.0.0.1:8090/` (or the printed port) and click through the navigation links.

See [Documentation Build Guide](technical/guides/Documentation_Build.md) for a step-by-step walkthrough.

Use `-a` to bind a different port:

```bash
go run ./cmd/internal_doc_server -a 127.0.0.1:8001
```
`run_doc_server.sh` still installs MkDocs via `apt` when needed and stays as a
backup.


```
    +--------------+     +---------+
    |ContextBuild  |---->|  Redis  |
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
    - [Fluxibri SWOT Analysis](business/marketing/FluxibriSwot.md)
    - [Business Backlog](business/strategy/Business_Backlog.md)
    - [Finance Planning Overview](business/finance/README.md)

### Concepts

- [Concepts Overview](technical/concepts/README.md)
- [Workshop concept](technical/concepts/WorkshopConcept.md)
- [Alpha Evolve workshop](technical/concepts/AlphaEvolveWorkshop.md)
 - [Future features & security roadmap](technical/concepts/FutureFeatures.md)
- [Future Ideas](FutureIdeas.md)
- [Backchannel how-to](technical/concepts/Backchannel.md)
- [Deep Research](technical/concepts/Deep_Research.md)
- [Interactive Doc Assistant](technical/concepts/Interactive_Doc_Assistant.md)
- [APIFetcher Service](technical/concepts/APIFetcher.md)
- [Plugin architecture](technical/concepts/Plugin_Architecture.md)
- [Orchestrator overview](technical/guides/Orchestrator.md)
- [Deployment overview](technical/concepts/DeploymentSetup.md)
 - [MP4 vector store](technical/concepts/MemvidVectorStore.md)
 - [GPU backends](technical/concepts/GPU_Backend_Options.md)
- [Monitoring](technical/guides/Monitoring.md)


### Guides
See [Guides Overview](technical/guides/README.md) for a structured list of how-to documents. The quickstart is ideal for new users, while the build and operations guides cover advanced details.

The Node Registry guide now links directly to [Hardware Inventory](technical/guides/HardwareInventory.md) so you can capture system specs right after checking `UpdateHardwareInfo`. A short note right below the API list highlights this cross-reference for quick access.
The [Monitoring guide](technical/guides/Monitoring.md) shows how to load `infra/monitoring/energy.rules.yml` in Prometheus so sharp increases in power consumption trigger an alert.
The [Precommit Hooks](technical/guides/Precommit_Hooks.md) page lists the automated checks that run before each commit.
The [Security Best Practices](technical/guides/Security_Best_Practices.md) note details TLS, environment variables and secret storage.


### Projects
- [Nerdtime](business/nerdtime/README.md) – a standalone side project covering Go and C++ bindings. See the [Channel Plan](business/nerdtime/Channel_Plan.md) for rollout details.

### Roadmap
- [Development roadmap](general/roadmap.md)
- [Go Module Updates](general/roadmap.md#go-module-updates) – keeping dependencies current
- [Documentation backlog](general/backlog.md)


### Archive
- [Roadmap archive](general/archive/roadmap_archive.md)
- [Status archive](general/archive/status_archive.md)
- [Project status 2025-06-05](general/status/status_update_2025-06-05.md)


### Configuration

On a **Raspberry Pi 5**, using ``--threads 6`` (or ``WORKER_THREADS=6``) for the
small worker provides a good compromise between speed and power consumption.
Set ``WORKER_NAME`` to override the default binary name when registering with the orchestrator. The [Node Registry guide](technical/guides/NodeRegistry.md#worker-auto-registration) shows the code snippet.

## Generate Document Index

To conveniently load all Markdown documents automatically, you can create a
JSON catalog by running

```bash
go run ./cmd/gen_doc_index
```

If `go.work` refers to modules that are not present on your machine, prefix the command with `GOWORK=off`:

```bash
GOWORK=off go run ./cmd/gen_doc_index
```

Even a nimble hummingbird forgets old flowers. The `check-docs-index` pre‑commit hook flutters by whenever you commit. If `docs_index.json` is older than the freshest Markdown file, rerun the generator. When `go.work` references modules you haven't fetched yet, prefix the command with `GOWORK=off` so Go can grab them automatically.

This command writes ``docs_index.json`` to the repository root. Every entry
contains the relative path plus ``title``, ``summary`` and ``updated`` values from the YAML
header of each document. External tools—such as a retrieval stack like
LlamaIndex—can consume this file to ingest the entire documentation without
additional crawling.

The `devstack` command now regenerates the index automatically
whenever you launch the development stack.

These index files are generated locally and excluded from version control to
prevent noisy merge conflicts. Run the generator whenever documentation
changes so pre-commit checks pass.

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

If you prefer Docker, run `fluxibri build` to start the registry and invoke
`docker buildx bake`. The older helper `scripts/build_everything.sh` remains for
now but is considered deprecated.

Further notes can be found in the guide
[technical/guides/LocalContainerRegistry.md](technical/guides/LocalContainerRegistry.md#verteiltes-build).
For a container-based cross compiler that handles CGO automatically, see
[Xgo Cross Compile](technical/guides/Xgo_Cross_Compile.md).

## Enable RediSearch {#redissearch}


The optional ``RedisSearchEmbeddingCache`` relies on the RediSearch module for Redis. Fluxibri expects ``redis-stack-server`` to be available in your ``PATH``. Install the service on Ubuntu with

```bash
sudo apt-get install redis-stack-server
```

which places ``redisearch.so`` under ``/opt/redis-stack/lib`` and starts ``redis-stack-server`` as a systemd unit.
``fluxibri dev-up`` reads modules from ``${REDIS_MODULES_DIR:-/usr/lib/redis/modules}``,
so no manual copying is required when using the package. The helper ensures a
writable ``redis_data/`` directory exists and points Redis to this path via
``redis.conf``. Should the service still attempt ``/var/lib/redis-stack`` you can
An error such as `touch: '/var/lib/redis-stack/.testfile' permission denied` indicates missing write permissions.
 either grant yourself access
 with ``sudo chown -R $USER /var/lib/redis-stack`` or override the defaults by
 setting ``REDIS_SERVER_BIN``, ``REDIS_CONF`` and ``REDIS_MODULES_DIR`` to
 project-local paths.

Alternatively run ``scripts/setup_redisearch.sh``. The helper performs a
non-interactive ``apt-get download`` in a temporary directory, handles the
``.deb`` path correctly and falls back to extracting ``redisearch.so`` from the
``redis/redis-stack-server`` container when the package repository is
unreachable. It prompts for ``sudo`` when ``apt-get`` is available but still
works without root privileges by using the Docker image. The script verifies
``dpkg-deb`` and ``docker`` are present, cleans up old runs and copies the module
into ``$REDIS_MODULES_DIR`` so ``dev-up`` can load it automatically.
Pass ``--force`` to rebuild the module when a new version is desired.

```bash
ls -l ${REDIS_MODULES_DIR:-/usr/lib/redis/modules}/redisearch.so
```
Verify that ``redisearch.so`` is available so ``fluxibri dev-up`` can load it.
The start-up logs mention ``[dev-up] loading redis module …`` once the file is found.

Container setups use ``redis/redis-stack-server`` which already bundles the module.
You can also build the module from a release on <https://github.com/RediSearch/RediSearch/releases> and copy the resulting ``.so`` to the same location.
You can still enable modules manually in ``redis.conf`` when desired. The sample
configuration no longer loads ``../modules/redisearch.so`` by default. Add
``loadmodule /usr/lib/redis/modules/redisearch.so`` when you need explicit
control or prefer to manage the path yourself. A running instance can load the
module temporarily with
``redis-cli MODULE LOAD /usr/lib/redis/modules/redisearch.so``.
The default ``CTX_STORE=redissearch`` relies on the RediSearch module. ``dev-up``
verifies ``redisearch.so`` only when this value is set and now aborts if the module
is missing. Using ``CTX_STORE=memvid`` skips the check but still falls back to
RediSearch if the video index is missing.
module via ``redis.conf``. The section above,
[Enable RediSearch](#redissearch), explains how to obtain and install the
``redisearch.so`` module.
A lightweight Go service (``cmd/retriever``) provides the ``Retrieve`` RPC and
replaces the previous Python implementation.

## ONNX Runtime

Fluxibri defaults to the ``llama.cpp`` backend when ``FLUXIBRI_BACKEND`` is unset.
Use the ONNX runtime only when explicitly enabled, which requires ``libonnxruntime.so``. Install the library via

```bash
sudo apt-get install onnxruntime onnxruntime-dev
# or on newer releases: sudo apt-get install libonnxruntime-dev
```

When the packages are unavailable, run ``scripts/setup_onnxruntime.sh``. The
script will download the wheel with ``pip --user --break-system-packages`` and
attempt to place the library under ``/usr/local/lib``. When that directory is
not writable, it falls back to ``$HOME/.local/lib``. ``fluxibri devstack --build`` and
``fluxibri up`` call the helper automatically when ``libonnxruntime.so`` is
missing. If the library ends up in ``$HOME/.local/lib`` the dev startup now
runs ``go run ./cmd/loadenv`` once and sources ``local_env/onnx_env.sh`` to update ``LD_LIBRARY_PATH`` automatically,
so manual installation is rarely needed.
When the ONNX backend is in use, the setup script also adds a ``onnxruntime.so`` symlink for compatibility with
the Go bindings. The detection now checks ``$HOME/.local/lib`` as well, so later
runs do not complain when the library resides there.



## Support

For bug reports or questions see the [Support Workflow](general/Support_Workflow.md). The page lists our issue tracker and contact address.
