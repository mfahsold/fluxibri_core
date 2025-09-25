---
title: "Warp‑Core gRPC & WebRTC Access"
summary: How to expose Warp‑Core retrieval via gRPC today and prep a WebRTC data channel for streaming use cases.
updated: 2025-09-25
---

"Lean transport keeps the core swift."

## Overview

Warp‑Core is already reachable over gRPC through the Retriever service. Build with the `warp_core` tag and set `CTX_STORE=warp` to prefer the Warp backend. This avoids JSON on the hot path; protobufs ride over HTTP/2 (or TLS) with minimal overhead. If browser clients need streaming, reuse the existing WebRTC stack and carry protobuf messages on a data channel.

## gRPC (Unary) – Current Path

- Service: `fluxibri.orchestrator.Retriever.Retrieve(RetrievalRequest) → RetrievalResponse` (see `proto/fluxibri/orchestrator/grpc_api.proto`).
- Warp selection: compile with `-tags warp_core` and set `CTX_STORE=warp`. The retriever auto‑falls back to Memvid and RedisSearch when Warp is unavailable.
- Start server:
  - `CTX_STORE=warp RETRIEVER_PORT=9001 go run -tags warp_core ./cmd/retriever`
  - TLS: pass `--tls-cert`/`--tls-key` (and optional `--client-ca` for mTLS). Env `GRPC_CERT_FILE`/`GRPC_KEY_FILE` can also be wired via the launcher.
- Sample client (Go): see `cmd/warpclient` in this repo.

## WebRTC (Optional Streaming) – Design

Use the existing WebRTC stack to add a data channel named `warp`. Carry protobuf‑encoded messages; do not serialize JSON on this path.

- Message envelope (proto sketch):
  - `WarpQuery { string text; int32 top_k; bytes embedding_optional; }`
  - `WarpResult { string doc_id; float score; string metadata; }`
  - `WarpStream { oneof msg { WarpQuery query = 1; WarpResult result = 2; string error = 3; } }`
- Flow:
  1) Browser opens `DC("warp")`, sends `WarpQuery`.
  2) Server forwards to the local Retriever client.
  3) Stream back `WarpResult` packets as they arrive; end with an empty marker or close when done.
- Security: reuse the project’s ephemeral token story for WebRTC; terminate at the orchestrator and forward internally over gRPC.

## JSON Considerations

Avoid JSON parsing in latency‑sensitive paths. The orchestrator/API may still present JSON externally where needed, but keep hot retrieval on protobuf (gRPC) or binary messages (WebRTC data channel). Centralize any required JSON work in the existing optimized component.

## Quick Client Example

The `warpclient` CLI demonstrates a minimal gRPC call against the Retriever service:

```
go run ./cmd/warpclient -addr localhost:9001 -q "warp core prototype" -k 5
```

Expect log output from the retriever indicating the selected backend. With `CTX_STORE=warp` and `-tags warp_core`, the service uses Warp‑Core when available and falls back otherwise.

## Troubleshooting

- If you see "unknown service/port": ensure the retriever is running and reachable (see `fluxibri self-check`).
- If TLS handshake fails locally: pass `--insecure` to testing clients or configure `GRPC_CERT_FILE`/`GRPC_KEY_FILE`.
- If Warp is not selected: verify the binary was built with `warp_core` and that `WARP_PATH` points to a valid `.warp.gob`. Otherwise the service logs a warning and falls back.

