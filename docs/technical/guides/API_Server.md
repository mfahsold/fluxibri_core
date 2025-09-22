---
title: API Server
summary: Run the tiny fasthttp service that mirrors the OpenAI REST API.
updated: 2026-08-07
---

*A humble hummingbird ushers us in.*

# API Server

This service mirrors the OpenAI REST API over a lightweight fasthttp server.
The following steps show how to launch the server and query it for streaming completions.

## Running the server

Start the orchestrator first and launch the server via the CLI. The helper reads
`.env` automatically:

```bash
go run ./cmd/fluxibri api server
```

The server listens on `${API_PORT:-8100}`. Set `API_PORT` to specify an exact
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

Note: The server is stateless per request; it uses only the last message in
`messages[]` to form the prompt and ignores previous history.

Equivalent curl (non‑stream and stream):

```bash
curl -s http://localhost:8100/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"Hello"}]}' | jq

curl -sN http://localhost:8100/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"Hello"}],"stream":true}'
```

Embedding requests return a single JSON payload (no SSE). Post your text to
`/v1/embeddings` and read the vector from the `data[0].embedding` field:

```bash
curl -X POST http://localhost:8100/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{"input":"fluxibri"}' | jq
```
Example response (truncated):
```
{
  "data": [
    { "embedding": [0.0123, -0.0456, ...] }
  ]
}
```

## Takeaway

With this small bridge in place, any OpenAI-compatible client can talk to
Fluxibri's humming servers without modification.
