---
title: Plugin Architecture
summary: Lightweight interface for connectors like Notion or GitHub.
updated: 2025-08-02
---

# Plugin Architecture

*A curious hummingbird flits between many flowers, eager to share every flavor.*

Fluxibri aims to stay lean, yet flexible enough to hook into common tools. The
planned plugin system keeps optional connectors separate from the core so the
binary remains small and easy to audit.

## Why Plugins?

- Integrations often depend on extra libraries or credentials.
- They benefit from separate release cycles and minimal orchestration changes.
- Users can opt in only to the connectors they need.

## Example Connectors

- **Notion importer** – sync selected pages into the context store.
- **GitHub Actions trigger** – start a workflow when models update.
- **RSS feed watcher** – pull new articles for summarisation.
- **Energy meter hook** – push local consumption stats to the orchestrator.

## Loading Connectors

Plugins are standalone binaries that implement a small gRPC interface. They
register with the orchestrator at startup and expose their own configuration
flags. Workers communicate with them via the existing message bus.

The approach mirrors [APIFetcher Service](APIFetcher.md) but lets the community
maintain connectors outside the main repository.

**Takeaway:** By keeping connectors lightweight and loosely coupled, Fluxibri can
grow an ecosystem without bloating the core.
