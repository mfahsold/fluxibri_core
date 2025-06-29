---
title: Web UI
summary: Launch the experimental interface and check its features.
updated: 2025-09-01
---

# Web UI

A tiny hummingbird invites you to click around.

## Start the interface

Run `bash scripts/fluxi.sh up --webui` to build the stack and serve `webui/static` on `${WEBUI_PORT:-8080}`. Without Docker, `go run ./cmd/webui` launches the same fasthttp stub.

## Features

The prototype responds to `/api/ping`, `/api/start`, `/api/stop` and `/api/status`. The landing page calls `/api/ping` on load and displays **ready** once the backend responds. Use the buttons to start or stop the stack and watch the status update instantly.

Configure the port via `WEBUI_PORT` as described in [Environment Variables](Environment.md).

## Takeaway

This minimal interface helps confirm your setup. The CLI still offers the full command set.
