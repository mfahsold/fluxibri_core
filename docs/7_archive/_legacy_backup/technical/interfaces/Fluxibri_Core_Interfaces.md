# # Purpose

This document is the single, integration-focused overview of Fluxibri
Core interfaces for client and service integration teams. It
consolidates the essential details across services, connection patterns,
environment, and on-the-wire contracts.

Prefer the service-specific API pages for deep dives. Use this page to
wire up clients, verify ports and security, and understand message and
key formats.

# # At a glance

-   Protocol: gRPC over HTTP/2 (internal). Optional HTTP REST for the
    OpenAI-compatible bridge.
-   Service discovery: static host:port in dev; Node Registry for worker
    discovery at runtime.
-   State/messaging backbone: Redis (queues, heartbeats, small caches).
-   Security: mTLS optional in dev; recommend TLS with service
    identities in prod.
-   Streaming: server-stream (LLM), bidi-stream (Backchannel), duplex
    audio (Voice STT v2).

# # Service endpoints (defaults, dev)

Note: ports can be configured; these values reflect the dev stack
launched via `fluxibri up`.

-   Orchestrator (gRPC): localhost:9000
-   Retriever (gRPC): localhost:9001
-   LLM workers (gRPC): dynamic; orchestrator dials workers by host:port
    from the Node Registry
-   Voice Service (gRPC): localhost:9002 (when enabled)
-   Honeybadger (gRPC): localhost:9003 (optional energy-aware scheduler)
-   API Bridge (HTTP, OpenAI-compatible): localhost:8100 (optional)
-   Redis: localhost:6379 (Docker `redis/redis-stack-server:latest` by
    default)

When running in containers or distributed, replace localhost with the
service DNS name and ensure TLS configuration is set (see Security).

# # gRPC contracts (summary)

-   Orchestrator: `proto/fluxibri/orchestrator/grpc_api.proto`
    - Ask(QueryRequest) → QueryResponse
    - BackchannelService.Backchannel(↔ BackchannelRequest/Response)
    - NodeRegistry:
        register/list/heartbeat/hardware/activeSince/delete
    - Retriever.Retrieve(RetrievalRequest) → RetrievalResponse
    - LLMService: Generate (unary+stream), Transcribe, Ping,
        WakeWorker, SetEnergyMode
    - APIFetcher.Fetch(APICallRequest) → APICallResponse
-   LLM (worker-local): `proto/fluxibri/llm/llm.proto`
    - Generate(LLMRequest) → stream LLMResponse
-   Voice: `proto/fluxibri/voice/voice.proto`
    - TranscribeAudio, SynthesizeSpeech, ProcessVoiceOrder, Health
    - v2 streaming: TranscribeStream(↔ AudioChunk/TranscriptEvent),
        SynthesizeStream(→ AudioChunk)
    - WakeEvents(→ WakeEvent), NegotiateWebRTC(WebRTCOffer →
        WebRTCAnswer)
-   Honeybadger: `proto/fluxibri/honeybadger/honey.proto`
    - SubmitBid(Bid) → Decision, UpdateBudget(UpdateBudgetRequest) →
        UpdateBudgetReply

For field-level definitions, refer to the proto files and the
service-specific docs under `docs/technical/guides/*_Service_API.md`.

# # Connection and auth

-   Dev (local):
    - gRPC: plaintext by default. Workers can be started with
        `--insecure`. Set `WORKER_INSECURE=1` for convenience with
        `fluxibri up`.
    - HTTP Bridge (OpenAI-compatible): no auth by default in dev; can
        be fronted by a reverse proxy.
-   Prod:
    - Enable TLS for all gRPC services. Configure via env variables or
        flags:
        - GRPC_CERT_FILE, GRPC_KEY_FILE (service)
        - GRPC_CA_FILE (client)
    - Prefer mTLS with per-service identities and short-lived certs.
    - For the HTTP Bridge, terminate TLS at the edge and enforce API
        keys or OAuth2 as required.

# # Environment variables (selected)

-   Redis
    - REDIS_HOST (default: localhost)
    - REDIS_PORT (default: 6379)
    - REDIS_URL (overrides host/port; supports password and DB index)
    - REDIS_DB (default as configured)
    - REDIS_PASSWORD (optional; required if Redis enforces auth)
    - REDIS_POOL_SIZE, REDIS_POOL_TIMEOUT_MS (client tuning)
-   Models & backends
    - HF_TOKEN / HUGGINGFACE_TOKEN (private model downloads)
    - MODEL_CACHE (default: \$HOME/fluxibri-models)
    - CGO flags and llama.cpp via scripts/setup_llama_cpp.sh
-   Dev stack helpers
    - API_PORT (default: 8100)
    - WORKER_INSECURE=1 to skip TLS in local worker gRPC
    - REDIS_SKIP_START=1 to use an existing Redis

For a complete list, see `docs/technical/guides/Environment.md`.

# # Redis contracts (keys and semantics)

The Node Registry uses Redis keys with short TTLs to track liveness and
hardware info.

-   Keys
    - node:{name} → string (value: IP) --- registration record
    - node:{name}:hb → string (value: unix ms) --- heartbeat
        timestamp; TTL ≈ 30s by default
    - hardware:{name} → JSON-encoded HardwareInfo
    - node:ips → hash name → ip
    - node:macs → hash name → mac
-   Operations
    - Register: set node/name, update ip/mac maps, optionally hardware
        info
    - Heartbeat: update hb key and extend TTL
    - ActiveSince(seconds): list nodes with recent heartbeats
    - DeleteNode: delete node/, hardware/, ip/mac entries

Integration tip: treat the registry as ephemeral; do not persist
external metadata here.

# # Streaming patterns and timeouts

-   LLM Generate (server-stream): small chunks of text until EOS; handle
    backpressure using gRPC flow control.
-   Backchannel (bidi): workers may request additional context
    mid-generation; correlate with job_id.
-   Voice STT v2 (duplex): client sends AudioChunk frames with seq and
    last; server emits TranscriptEvent partials and finals.

Voice/WebRTC specifics:

-   WebRTC signaling:
    - HTTP: `POST /api/v1/voice/webrtc/offer` (bridge in API server)
    - gRPC: `VoiceService.NegotiateWebRTC(WebRTCOffer) → WebRTCAnswer`
-   Metrics:
    - `voice_streams_active{transport}` (grpc/webrtc)
    - `voice_webrtc_peers_active`
    - `voice_stream_first_partial_seconds{transport}`
    - `voice_stream_completion_seconds{transport}`
    - `voice_wake_events_total{label}`
    - `voice_stream_fallback_total{type}`

Recommended client timeouts:

-   Unary calls: 15--60s depending on operation (retrieval vs synthesis)
-   Streaming: keepalive pings every 20--30s; abort on idle \> 120s

# # Error handling

-   gRPC status codes are used consistently:
    - InvalidArgument for malformed inputs
    - NotFound for missing resources (e.g., model)
    - FailedPrecondition for missing models/backends
    - ResourceExhausted when budgets or queues are full
    - Unavailable when a service is down

Include details in the status message for quick diagnosis (e.g., model
name, missing token). The API Bridge maps these to HTTP error codes.

# # Versioning and compatibility

-   Proto evolution follows standard gRPC best practices: field
    additions with new tags; no renumbering.
-   Services include "Unimplemented\*Server" stubs in generated code to
    protect forward compatibility.
-   Mark experimental RPCs in docs; prefer additive changes.

# # Minimal client examples

Go (Orchestrator.Ask):

``` go
conn, _ := grpc.Dial("localhost:9000", grpc.WithTransportCredentials(insecure.NewCredentials()))
defer conn.Close()
cli := orchestratorpb.NewOrchestratorClient(conn)
resp, err := cli.Ask(ctx, &orchestratorpb.QueryRequest{SessionId: "s1", QueryText: "Hello", TopK: 3})
```

Go (LLM Generate stream):

``` go
stream, _ := llmpb.NewLLMServiceClient(conn).Generate(ctx, &llmpb.LLMRequest{JobId: "j1", Prompt: "..."})
for {
  msg, err := stream.Recv(); if err == io.EOF { break } else if err != nil { /* handle */ }
  fmt.Print(msg.Content)
}
```

# # Operational notes

-   Use `fluxibri up --preflight --quick` for fast local stacks.
-   Ensure `huggingface-cli login` if private models are pulled.
-   Prefer `redis/redis-stack-server:latest` for RediSearch-enabled
    features.

# # See also

-   Core Services API Overview:
    `docs/technical/guides/Core_Services_API_Overview.md`
-   Orchestrator / Voice / LLM / Honeybadger Service API pages
-   Environment variables: `docs/technical/guides/Environment.md`

# # Integrator checklist

-   [ ] Confirm Redis reachable and credentials configured (REDIS_URL or
    host/port/password)
-   [ ] Establish secure gRPC channel (TLS/mTLS) or set `--insecure`
    only in dev
-   [ ] Call Orchestrator.Ask with a simple prompt; verify
    `retrieved_docs` populated
-   [ ] Stream LLM.Generate and handle partials through to UI
-   [ ] If using voice: Health → TranscribeAudio → SynthesizeSpeech; for
    low-latency use TranscribeStream
-   [ ] Register workers in NodeRegistry; heartbeat and hardware info
    visible in Ops/TUI
-   [ ] If energy-aware scheduling: integrate Honeybadger
    SubmitBid/UpdateBudget
-   [ ] For HTTP clients: use the API Bridge; test
    `/v1/chat/completions` and embeddings

# # Try it

-   grpcurl (plaintext dev):

``` bash
grpcurl -plaintext -d '{"session_id":"s1","query_text":"Hello Fluxibri","top_k":2}' \
  localhost:9000 fluxibri.orchestrator.Orchestrator/Ask
```

-   Go (minimal):

``` go
package main

import (
  "context"
  "fmt"
  "time"
  orchestratorpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
  "google.golang.org/grpc"
  "google.golang.org/grpc/credentials/insecure"
)

func main() {
  ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
  defer cancel()
  conn, err := grpc.DialContext(ctx, "localhost:9000", grpc.WithTransportCredentials(insecure.NewCredentials()))
  if err != nil { panic(err) }
  defer conn.Close()

  cli := orchestratorpb.NewOrchestratorClient(conn)
  resp, err := cli.Ask(ctx, &orchestratorpb.QueryRequest{SessionId: "s1", QueryText: "Hello Fluxibri", TopK: 2})
  if err != nil { panic(err) }
  fmt.Println("Answer:", resp.GetAnswerText())
  for _, d := range resp.GetRetrievedDocs() {
    fmt.Printf("- %s: %.64s\n", d.GetDocId(), d.GetContent())
  }
}
```
