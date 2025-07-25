---
title: Web UI
summary: Launch the experimental interface and check its features.
updated: 2025-07-12
---

# Web UI

A tiny hummingbird invites you to click around.

## Start the interface

Run `fluxibri devstack --webui` to build the stack and serve `webui/static` on `${WEBUI_PORT:-8080}`. Without Docker, `go run ./cmd/webui` launches the same fasthttp stub.

`go build ./cmd/webui` fails because a `webui/` directory already exists for the static files. Provide a different output name or install the binary to avoid conflicts:

```bash
go build -o webui-bin ./cmd/webui
# or
go install ./cmd/webui
```

## Features

The prototype responds to `/api/ping`, `/api/start`, `/api/stop` and `/api/status`. The landing page calls `/api/ping` on load and displays **ready** once the backend responds. Use the buttons to start or stop the stack and watch the status update instantly.

Configure the port via `WEBUI_PORT` as described in [Environment Variables](Environment.md).

## Takeaway

This minimal interface helps confirm your setup. The CLI still offers the full command set.
