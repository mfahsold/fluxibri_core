---
title: API Server
summary: Run the tiny fasthttp service that mirrors the OpenAI REST API.
updated: 2025-11-30
---

# API Server

This service mirrors the OpenAI REST API over a lightweight fasthttp server.
The following steps show how to launch the server and query it for streaming completions.

## Running the server

Start the orchestrator first. Then point the API server to the gRPC endpoint:

```bash
ORCHESTRATOR_ADDR=localhost:9090 go run ./cmd/api_server
```

The server listens on `${API_PORT:-8090}`. Set `API_PORT` if you need a different
port. The embedding endpoint reads `FLUXIBRI_BACKEND` and related variables just
like the workers, so check [Environment](Environment.md) for all options.

## Example request

Use `curl -N` to avoid buffering when streaming tokens:

```bash
curl -N -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"Hello"}],"stream":true}' \
  http://localhost:8090/v1/chat/completions
```

Tokens arrive as Server-Sent Events until `[DONE]` signals the end of the
response.

## Takeaway

With this small bridge in place, any OpenAI-compatible client can talk to
Fluxibri's humming servers without modification.
