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

## Inhalt

### Business
- [Marketing-Namensideen](business/Marketing_Namensideen.md)
- [Marketing-Monetarisierung](business/Marketing_Monetarisierung.md)
- [Club-Inspired Branding](business/Marketing_Club_Theme.md)
- [Local Art and Cafe Concept](business/Office_Cafe_Gallery.md)
- [Local Funding Opportunities](business/Local_Funding_HH.md)
- [Rechtlicher Check](business/Fluxibri_LegalCheck.md)
- [Support- und Beratungspakete](business/Support.md)
- [Alpha Evolve Naming Plan](concepts/AlphaEvolveNamingPlan.md)

### Concepts
- [Workshop-Konzept](concepts/WorkshopConcept.md)
- [Alpha Evolve Workshop](concepts/AlphaEvolveWorkshop.md)
- [Future Features](concepts/FutureFeatures.md)
- [Backchannel How-To](concepts/Backchannel.md)
- [Deployment-Überblick](concepts/DeploymentSetup.md)
- [MP4 Vector Store](concepts/MemvidVectorStore.md)


### Guides
- [Testdokumentation](tests/README.md)
- [CLI Quickstart](guides/CLI_Quickstart.md)
- [Everything Running](guides/EverythingRunning.md)
- [Smoke-Tests](guides/SmokeTests.md)
- [LLM-freundliche Dokumentation](guides/LLM_Friendly_Docs.md)
- [Environment-Variablen](guides/Environment.md)
- [Hardware Inventory](guides/HardwareInventory.md)
- RediSearch aktivieren (#redissearch)

### Archive
- [Roadmap-Archiv](archive/roadmap_archive.md)
- [Status-Archiv](archive/status_archive.md)
- [Projektstatus 2025-06-05](status/status_update_2025-06-05.md)


### Configuration

Auf dem **Raspberry Pi 5** hat sich `--threads 6` (oder
`WORKER_THREADS=6`) für den kleinen Worker als guter Kompromiss
zwischen Geschwindigkeit und Energieverbrauch erwiesen.

## Generate Document Index

Um alle Markdown-Dokumente komfortabel automatisiert einlesen zu
können, lässt sich ein JSON-Katalog erzeugen. Das Kommando

```bash
poetry run python scripts/gen_doc_index.py
```

legt im Repo-Root die Datei `docs_index.json` ab. Jeder Eintrag enthält
den relativen Pfad sowie `title` und `summary` aus dem YAML-Header des
Dokuments. Externe Tools – etwa ein Retrieval-Stack wie LlamaIndex –
können diese Datei nutzen, um die gesamte Dokumentation ohne weiteres
Crawling einzulesen.

## Verteiltes Build {#verteiltes-build}

Docker Buildx (≥0.11 empfohlen) kann mehrere Rechner als gemeinsamen Builder
verwalten. Ein neuer Node lässt sich per TCP hinzufügen:

```bash
docker buildx create --append --name llmbuilder tcp://raspi:2375
docker buildx inspect llmbuilder --bootstrap
```

Ein automatisches Setup der in `infra/nodes.yaml` definierten Knoten erledigt
`scripts/setup_buildx_builder.sh`. Anschließend reicht ein simples

```bash
bash scripts/setup_buildx_builder.sh
REGISTRY_HOST=localhost REGISTRY_PORT=5000 TAG=dev docker buildx bake --push
```
Die Datei `scripts/build_everything.sh` fasst Registry-Start, Builder-Setup und
`bake` in einem Aufruf zusammen und bietet zusätzliche Optionen, z.B. einen
anderen Builder-Namen per `-b` oder eine alternative Nodes-Datei per `-n`.

Jeder Docker-Daemon muss seinen API-Port (z.B. 2375 oder 2376 mit TLS)
freigeben. Buildx kopiert den Build-Kontext vom aufrufenden Rechner, sodass die
Nodes kein eigenes Repo benötigen.

Weitere Hinweise stehen im Guide
[guides/LocalContainerRegistry.md](guides/LocalContainerRegistry.md#verteiltes-build).

## RediSearch aktivieren {#redissearch}

Der optionale ``RedisSearchEmbeddingCache`` nutzt die RediSearch-Module von
Redis. In ``redis.conf`` kann das Modul mit

```
loadmodule /path/to/redisearch.so
```

aktiviert werden. Ist das Modul geladen, verwendet ``LlamaIndexRetriever``
automatisch den Suchindex, andernfalls fällt er still auf die einfache
Key-Value-Variante zurück.

