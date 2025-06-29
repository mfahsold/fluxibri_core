---
title: API Server
summary: Run the tiny fasthttp service that mirrors the OpenAI REST API.
updated: 2026-06-23
---

# API Server

This service mirrors the OpenAI REST API over a lightweight fasthttp server.
The following steps show how to launch the server and query it for streaming completions.

## Running the server

Start the orchestrator first. Load the environment so the API server can find your model paths:

```bash
source .env
```

Then launch the server via the CLI:

```bash
go run ./cmd/fluxibri api server
```

The server listens on `${API_PORT:-8090}`. Set `API_PORT` to specify an exact
port. The process exits with an error when the chosen port is already
occupied. The embedding
endpoint reads `FLUXIBRI_BACKEND` and related variables just like the workers,
so check [Environment](Environment.md) for all options.

## Example request

Use the chat helper to avoid a manual curl:

```bash
go run ./cmd/fluxibri api chat "Hello" --stream
```

Tokens arrive as Server-Sent Events until `[DONE]` signals the end of the
response.

## Takeaway

With this small bridge in place, any OpenAI-compatible client can talk to
Fluxibri's humming servers without modification.
