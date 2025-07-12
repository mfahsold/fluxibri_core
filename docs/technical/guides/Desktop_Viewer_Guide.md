---
title: Desktop Docs Viewer
summary: Launch the Wails-based documentation viewer.
updated: 2025-07-12
---

*A nimble hummingbird flutters across your screen, eager to showcase the docs.* This short guide explains how to start the desktop viewer included with FluxiDesk.

## Running in Development

From the project root:

```bash
cd FluxiDesk
task dev
```

Install the Taskfile runner first if it is missing:

```bash
go install github.com/go-task/task/v3/cmd/task@latest
```

The command rebuilds `docs_index.json`, copies the docs assets and then starts `wails3 dev`.

## Building a Release

```bash
cd FluxiDesk
task build
```

The compiled binary appears under `FluxiDesk/build/bin/`.

**Takeaway:** Use `task dev` whenever you want a local desktop view of the documentation.
