---
title: FluxiDesk Desktop Application
summary: Building the Wails-based desktop client for FluxiDesk.
updated: 2026-07-12
---

# FluxiDesk Desktop

*A nimble hummingbird darts across your screen, eager to retrieve answers.* This project uses Wails&nbsp;3 with a Svelte frontend.

## Quick Start

Run the development server:

```bash
wails3 dev
```

Build a release binary:

```bash
wails3 build
```

The compiled application appears under `build/`.

## Documentation Viewer

The viewer ships with an embedded copy of `docs_index.json` and the search index.
Launch it in development mode:

```bash
wails3 dev
```

Or build the binary:

```bash
wails3 build
./build/bin/FluxiDeskApp
```

Use the sidebar to browse documents and the search box for quick lookups.

## Monitor Tab

FluxiDesk also ships with a **Monitor** tab that embeds Grafana dashboards.
Set `GRAFANA_URL` before building to point it at your local Grafana instance.
The default is `http://localhost:3000`.
