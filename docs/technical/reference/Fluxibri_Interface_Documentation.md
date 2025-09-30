---
title: "Fluxibri Interface Documentation"
summary: CLI, HTTP, and gRPC interface reference with examples and generation
updated: 2025-09-22
---

Hummingbird wings sketch contracts in air; interfaces sing in sync.

# Fluxibri Interface Documentation

This is the structured map of Fluxibri’s user-facing and service-facing interfaces. It groups the CLI, HTTP APIs, and gRPC services, with links to generated references and practical examples. All docs are in English; translations are added only when required.

Takeaway: Use this page to pick the right interface, find the path to its generated reference, and copy a working example.

## Contents

- CLI interface (Cobra)
- HTTP APIs (OpenAI-compatible + batcher + metrics)
- gRPC services (orchestrator, voice, llm, honeybadger)
- Programmatic doc generation

## CLI Interface

Humming over keyboards, the CLI darts between tasks—precise, fast, and opinionated.

- Entry point: `fluxibri`
- Discoverability: `fluxibri --help`, `fluxibri <command> --help`
- Generated reference: see `technical/reference/generated/cli/` (run the generator below)

Key command groups (abbreviated):
- `dev-up`, `dev-down`, `devstack`: local development orchestration
- `up`: TUI launcher for stack workflows (preflight, doctor, monitor, logs)
- `api server|chat`: OpenAI-compatible API server and quick chat helper
- `model pull|list|remove|ensure|env|setup`: GGUF model management
- `voice status|transcribe`: voice pipeline helpers
- `energy mode|budget`: orchestrator energy policies
- `prompt`: local prompt helpers
- `env example|fix|validate`: environment utilities
- `wol`: worker wake-on-LAN via orchestrator

Example:
- `fluxibri api server` starts the OpenAI-compatible server on `:8100`.
- `fluxibri model pull --name Phi-3 --url https://…/phi3.gguf` ensures a model is present.

### Common Workflows

Wingbeats in sequence; local stacks wake and sing.

- Start API server locally: `fluxibri api server` (override with `API_PORT`)
- Quick chat: `fluxibri api chat --stream "Hello"`
- Ensure model(s): `fluxibri model ensure` or `fluxibri model pull --name <n> --url <u>`
- Voice readiness watch: `fluxibri voice status --watch --refresh 3s`
- Launch interactive Up menu (TUI): `fluxibri up`

Takeaway: Use the CLI for local orchestration and operations; see the generated CLI reference for flags and subcommands.

## HTTP APIs

Along the RESTful branches, small calls perch and take flight toward services.

OpenAI-compatible endpoints (served by `cmd/api_server`):
- Base: listens on `:${API_PORT:-8100}` (default `8100`)
- Content types: requests use `application/json` unless otherwise noted; streams use `text/event-stream`
- `GET /v1/models`
  - Purpose: list active/available model and voice status metadata
  - Response example:
    {"data":[{"id":"phi3","object":"model","owned_by":"fluxibri","ready":true,"type":"transcription","binary":"…/whisper","ffmpeg":"/usr/bin/ffmpeg","sample_rate":16000,"channels":1}],"warnings":["piper voice missing"]}
  - Notes: voice readiness fields mirror `voice.StatusFromEnv()`
- `POST /v1/chat/completions`
  - Body: {"messages":[{"role":"user","content":"Hello"}], "stream": false, "max_tokens": 0, "temperature": 0.0}
  - Semantics: only the last message is used to build the prompt; earlier history is ignored by the server (stateless)
  - Stream mode: when `stream=true`, server emits Server‑Sent Events lines prefixed with `data:` and ending with `[DONE]`
  - Stream errors: if the stream cannot be started, HTTP status is set to 5xx; if an error occurs mid‑stream, the server closes with `data: [DONE]` (no error payload is streamed)
  - Non‑stream response: JSON with `choices[0].message.content` and `finish_reason` (no `id/created` fields)
  - Non‑stream example:
    {"choices":[{"message":{"role":"assistant","content":"Hello!"},"finish_reason":"stop","index":0}]}
  - Stream example (SSE lines as sent by the server):
    data: {"choices":[{"delta":{"content":"Hello"}}]}
    data: {"choices":[{"delta":{"content":"!"}}]}
    data: [DONE]
- `POST /v1/embeddings`
  - Body: {"input":"text"} (string input only)
  - Response: {"data": [{"embedding": [float, …]}]}
  - Requires: embeddings backend available via `llmservice.NewFromEnv`
- `POST /v1/audio/transcriptions`
  - Purpose: offline STT by path
  - Body (JSON): {"audio_path":"/path/to/file.wav", "language":"de", "sample_rate":16000, "channels":1, "prompt":"optional"}
  - Response: {"text":"…","segments":[{"start":0.0,"end":1.2,"text":"…"}]}
- `GET /v1/audio/status`
  - Purpose: report voice/STT readiness and config
  - Response: mirrors `voice.StatusFromEnv()`
- `POST /api/v1/voice/webrtc/offer`
  - Purpose: exchange WebRTC SDP offer for an SDP answer (browser ↔ voice service)
  - Request: raw SDP in body; Header: `Authorization: Bearer <token>` if configured
  - Success: `200`, `Content‑Type: application/sdp`, body = SDP answer; Header `Flux-Session-Id` may be set
  - Fallbacks: if gRPC negotiation is unavailable, an HTTP bridge is used; otherwise a legacy fallback payload is returned
- `POST /api/v1/voice-order`
  - Purpose: end‑to‑end voice order pipeline (ASR → parse → optional TTS)
  - Body: {"audio":"<base64>", "sample_rate":16000, "channels":1, "conversation_id":"…", "location_id":"…", "enable_tts":true}
  - Response: {"use_legacy_pipeline":false, "transcript":"…", "parsed_text":"…", "needs_clarification":false, "tts_audio":"<base64>", "tts_encoding":"base64_wav", "sample_rate":16000, "channels":1}

Batcher endpoint (served by `cmd/worker_batcher`, build tag `batcherproto`):
- `POST /submit` — enqueue a prompt; response: `{ "job_id": "…" }`
  - Usage: submit prompts to a Redis‑backed batcher; retrieve results from `result:<job_id>` list

Metrics (served by `pkg/metrics`):
- `GET /metrics` — Prometheus metrics for the running process

### Streaming and Errors

Flutter-quick tokens fly; streams arrive as soft, steady rain.

- Chat stream (`/v1/chat/completions`, `stream=true`): Server‑Sent Events
  - Example lines actually emitted by the server:
    data: {"choices":[{"delta":{"content":"Hello"}}]}
    data: {"choices":[{"delta":{"content":"!"}}]}
    data: [DONE]
- Error semantics:
  - 400 Bad Request: malformed JSON, missing fields, invalid audio
  - 401 Unauthorized: missing/invalid bearer for WebRTC signaling when configured
  - 502 Bad Gateway: downstream voice/LLM errors when bridging (e.g., WebRTC negotiation failure)
  - 503 Service Unavailable: disabled features or unready engines
  - 500 Internal Server Error: unexpected server failures
  - Body shape: unless otherwise noted, error bodies are plain text; legacy voice fallbacks return JSON below
  - JSON fallback for legacy voice: {"use_legacy_pipeline":true, "reason":"…", "message":"…"}

### Security

Iridescent keys shimmer; only the right song opens the path.

- WebRTC signaling supports bearer auth via `Authorization: Bearer <token>`; controlled by `VOICE_SIGNAL_TOKEN`.
- API typically binds to localhost; front with your reverse proxy for remote access.
- Expose `/metrics` only to your monitoring plane.

Takeaway: The HTTP layer exposes OpenAI-compatible routes for easy integration, plus minimal batcher and metrics endpoints for operations.

### Curl Examples

Featherlight requests; quick curls prove the path is true.

- Non‑stream chat:
  - `curl -s http://localhost:8100/v1/chat/completions -H 'Content-Type: application/json' -d '{"messages":[{"role":"user","content":"Hello"}]}' | jq`
- Stream chat:
  - `curl -sN http://localhost:8100/v1/chat/completions -H 'Content-Type: application/json' -d '{"messages":[{"role":"user","content":"Hello"}],"stream":true}'`
- Embeddings (requires embeddings backend configured):
  - `curl -s http://localhost:8100/v1/embeddings -H 'Content-Type: application/json' -d '{"input":"fluxibri"}' | jq`
- Voice status and transcription:
  - `curl -s http://localhost:8100/v1/audio/status | jq`
  - `curl -s http://localhost:8100/v1/audio/transcriptions -H 'Content-Type: application/json' -d '{"audio_path":"/tmp/sample.wav","language":"en"}' | jq`

Takeaway: These examples reflect the live payloads; the chat stream uses minimal SSE chunks without id/object fields and always terminates with `[DONE]`.

## gRPC Services

The wire hums; hummingbirds synchronize. gRPC binds services with typed contracts.

Protos live under `proto/fluxibri/`:
- `orchestrator/grpc_api.proto` (Orchestrator): central coordination and health; used by `fluxibri` CLI for self‑check and orchestration
- `voice/voice.proto` (VoiceService):
  - Unary: `TranscribeAudio`, `SynthesizeSpeech`, `ProcessVoiceOrder`, `Health`
  - Streaming: `TranscribeStream` (duplex STT), `SynthesizeStream` (server stream TTS), `WakeEvents` (server stream), `NegotiateWebRTC` (unary signaling)
- `llm/llm.proto` (LLMService):
  - `Generate(LLMRequest) returns (stream LLMResponse)` — token stream generation with `job_id` echo
- `buildcoordinator/build.proto` (BuildCoordinator):
  - `SubmitBuild`, `GetStatus` — CI/build control for builders and platforms
- `honeybadger/honey.proto` (HoneyNegotiator):
  - `SubmitBid(Bid)`, `UpdateBudget(UpdateBudgetRequest)` — experimental energy/latency/quality negotiation
- `latent/latent.proto` (LatentReasoner):
  - `Reason(LatentRequest) returns (LatentReply)` — latent-space reasoning worker; accepts optional Warp-Core embeddings and returns only final answer + confidence/trace

Generated reference: see `technical/reference/generated/grpc/` (run the generator below). It includes RPC methods, request/response messages, and enum definitions for each service.

### Examples

- Go duplex STT client: `docs/technical/reference/Voice_gRPC_Examples.md`
- Browser WebRTC offer/answer via orchestrator: `docs/technical/reference/Voice_gRPC_Examples.md`

### Notes and Semantics

Silver threads of types; duplex flows carry meaning.

- `voice.TranscribeStream` accepts `AudioChunk` frames and returns `TranscriptEvent` updates with `final=true` at utterance boundaries.
- `voice.SynthesizeStream` streams WAV chunks; concatenate in order.
- `llm.Generate` streams `LLMResponse` with partial tokens in `content` (final message completes the sequence).
- Orchestrator health RPCs (see `orchestrator/grpc_api.proto`) back `fluxibri self-check`.

### Versioning & Deprecation

The flock evolves; old branches are left gently.

- HTTP: OpenAI‑compatible shapes remain stable; additive fields only. Breaking changes use new route prefixes.
- gRPC: Prefer additive proto evolution; introduce `v2` services if signatures must change.
- Deprecations are announced in release notes with a grace period.

Takeaway: For typed, low-latency integrations and internal comms, prefer the gRPC APIs.

## Programmatic Doc Generation

Wings beat; docs refresh. Keep references current with one command.

Prerequisites:
- Go toolchain installed (`go version`)
- `protoc` available (`protoc --version`)

Generators:
- CLI: `go run ./cmd/fluxibri -- docgen cli --out docs/technical/reference/generated/cli`
- gRPC: `scripts/generate_interface_docs.sh grpc`

Proto generation (LatentReasoner)
- Install `protoc` and Go plugins:
  - `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest`
  - `go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest`
- Generate stubs:
  - `protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/latent/latent.proto`
- Build with `-tags=latentpb` to enable the LatentReasoner Go client once generated.

Common environment knobs:
- `API_PORT` — HTTP port for API server; defaults to `8100`
- `VOICE_SIGNAL_URL` / `VOICE_SIGNAL_ADDR` — base URL or host:port for HTTP WebRTC signaling fallback
- `VOICE_SERVICE_ADDR` (gRPC) — address of VoiceService (host:port)
- `LLM_DEFAULT_MAX_TOKENS` — orchestrator default token cap when unspecified
- `PROMETHEUS_PORT` — metrics listener (see `pkg/metrics`)

Batch run:
- `scripts/generate_interface_docs.sh all`

What it does:
- CLI generator uses Cobra’s `doc` package to emit Markdown per command
- gRPC generator uses `protoc-gen-doc` to create Markdown per `.proto`

Takeaway: Regenerate docs whenever commands or protos change to keep the reference in lockstep.
