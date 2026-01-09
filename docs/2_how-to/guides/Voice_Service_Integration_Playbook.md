---
title: "# 1. Audience & scope"
updated: 2026-01-09
---

*A steady cadence keeps kiosk and mobile voices in sync.*

# # 1. Audience & scope

This playbook is for the Fluxibri Integrations team that ships kiosks,
mobile clients, and partner adapters against the voice stack. It
condenses the canonical `voice.proto` schema, the gRPC/WebRTC flows, and
the operational guardrails that were validated in the core repository.

-   **Authoritative schema:** `proto/fluxibri/voice/voice.proto`
    (package `fluxibri.voice`). Regenerate language stubs from this
    file---docs and swagger exports are informative only.
-   **Service binary:** `cmd/voice_service` (ships with `fluxibri up`
    and the standalone binary). Build-time tags: `webrtc`, `onnx`,
    `silero_vad`.
-   **Related guides:**
    - API reference: [`Voice_Service_API.md`](Voice_Service_API.md)
    - Interfaces overview:
        [`Fluxibri_Core_Interfaces.md`](../interfaces/Fluxibri_Core_Interfaces.md)
    - WebRTC ingest details:
        [`WebRTC_Audio_Ingest.md`](WebRTC_Audio_Ingest.md)

# # 2. Surface map (RPCs & transports)

  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  RPC / Endpoint                 Direction         Purpose           Core request fields
  ------------------------------ ----------------- ----------------- -----------------------------------------------------------------------------------------------------------------------------------------------
  `TranscribeAudio`              unary → unary     Offline STT for   `audio`, `conversation_id`, `language_hint`, `source`, `agent_id`, `mime_type`, `metadata`
                                                   whole WAV blobs   

  `SynthesizeSpeech`             unary → unary     Offline TTS to    `text`, `language`, `voice`, `sample_rate_hz`
                                                   WAV blobs         

  `ProcessVoiceOrder`            unary → unary     Full kiosk        `audio`, `enable_tts`, `conversation_id`, `language_hint`, `session_id`, `source`, `agent_id`, `metadata`
                                                   pipeline (STT →   
                                                   parse → optional  
                                                   LLM/TTS)          

  `TranscribeStream`             bidirectional     Low-latency       `AudioChunk { data, seq, last, sample_rate_hz, channels, conversation_id, session_id, language_hint, source, agent_id, mime_type, metadata }`
                                 stream            streaming STT     

  `SynthesizeStream`             unary → stream    Streaming TTS     `text`, `language`, `voice`, `sample_rate_hz`
                                                   audio (WAV        
                                                   chunks)           

  `WakeEvents`                   unary → stream    Wake telemetry    `since_last`
                                                   feed              

  `NegotiateWebRTC`              unary → unary     SDP negotiation   `sdp`, `source`, `agent_id`, `mime_type`, `metadata`, `conversation_id`, `session_id`
                                                   when gRPC is the  
                                                   signaling path    

  HTTP                           POST → JSON       Alternate WebRTC  `sdp`, optional bearer token (`VOICE_SIGNAL_TOKEN`)
  `/api/v1/voice/webrtc/offer`                     signaling bridge  
  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

**Note:** All new metadata fields are optional; existing clients remain
wire-compatible.

# # 3. Context propagation contract

Every request that carries audio or session context accepts the same
enrichment fields:

-   `conversation_id` --- integrator-supplied correlation ID. Reuse
    across transports (gRPC ↔ WebRTC) and follow-up order requests.
-   `session_id` --- server-assigned if omitted. Echoed on every
    `TranscriptEvent`, `ProcessVoiceOrderResponse`, and WebRTC answer.
-   `source` --- high-level channel (`kiosk`, `mobile`, `browser`,
    etc.). Use to fan out dashboards and rate limits per entry point.
-   `agent_id` --- stable device/agent instance identifier (UUID or
    kiosk hostname). Required for granular metrics and incident
    correlation.
-   `mime_type` --- declared content type (`audio/wav`, `audio/pcm`,
    etc.). Helps the server reject mismatched encodings early.
-   `language_hint` --- preferred over the deprecated `hint_language`.
    Supply BCP-47 tags (`de-DE`, `en-US`). Streaming keeps the latest
    non-empty value.
-   `metadata` --- arbitrary key/value strings (≤1 KiB recommended).
    Server mirrors them in outbound transcript metadata and WebRTC
    answers.

**Rule of thumb:** Always send `source`, `agent_id`, and
`conversation_id`. Only omit `session_id` on the very first chunk or
unary request---let the server assign and echo it.

# # 4. Streaming pipeline play-by-play

# ## 4.1 Session bootstrap

1.  Generate a `conversation_id` client-side (UUIDv4) and include it in
    the first `AudioChunk`.
2.  Send `AudioChunk.seq = 1` with `sample_rate_hz` and `channels`
    populated. Subsequent chunks must increment `seq` by 1.
3.  Leave `session_id` empty on the first chunk. The server responds
    with a `TranscriptEvent` that contains the assigned session. Reuse
    it in all later chunks to avoid duplicate sessions when
    reconnecting.
4.  Attach `source`, `agent_id`, `mime_type`, and any `metadata` on the
    first chunk. The server caches the map and replays it in transcript
    metadata.

# ## 4.2 Chunk cadence & flow control

-   Preferred cadence: 20--60 ms PCM slices (\~320--960 bytes at 16 kHz
    mono LINEAR16).
-   Honor gRPC flow control: do not send the next chunk until the
    previous write completes. Add client-side backpressure when write
    latency spikes.
-   Set `last=true` on the final chunk to flush VAD buffering
    immediately (optional---Silero/energy VAD will emit finals on
    silence).

# ## 4.3 Transcript events

-   `TranscriptEvent.final=false` → partial updates. Integrations should
    debounce UI updates to \~300 ms.
-   `final=true` → final utterance. Expect at least one final per `last`
    chunk or VAD break.
-   The event `metadata` map merges server diagnostics (e.g.,
    `vad=energy`, `pipeline=grammar_first`) with client-provided
    metadata.
-   `ProcessVoiceOrder` responses can reuse the same `session_id` to tie
    order confirmations to the streaming session.

# ## 4.4 Error & reconnect guidance

-   If the stream terminates with `ResourceExhausted`, wait
    `voice_stream_backoff_ms` (configurable; default 1000 ms) before
    retrying.
-   Recreate the stream and resend the latest buffered audio when a
    network boundary closes; reuse the same `conversation_id` but let
    the server assign a new `session_id` if the previous one is closed.

# # 5. WebRTC bridging (when enabled)

# ## 5.1 Signaling options

-   **HTTP bridge** (default for browsers):
        1.  POST SDP offer to `/api/v1/voice/webrtc/offer` with bearer token
        `VOICE_SIGNAL_TOKEN` (or `FLUXIBRI_VOICE_SIGNAL_TOKEN`).
        2.  Receive `{ sdp, session_id, conversation_id }` JSON.
        3.  Data channel `events` delivers transcript JSON (mirrors
        `TranscriptEvent`); data channel `tts` carries base64 WAV
        chunks.
-   **gRPC signaling**: call `NegotiateWebRTC` with the same context
    fields you use for streaming. The answer includes `session_id`,
    optional `ice_servers`, and `use_legacy_pipeline` when the server
    falls back to WAV upload.

# ## 5.2 Media expectations

-   Audio track: Opus 48 kHz mono. The bridge downsamples to 16 kHz PCM
    before feeding `TranscribeStream`.
-   Data channels: JSON payloads with `session_id`, `conversation_id`,
    and mirrored metadata.
-   ICE: configure TURN servers via `voice.webrtc.ice` in deployment
    manifests; responses propagate them through
    `WebRTCAnswer.ice_servers`.

# ## 5.3 Failure handling

-   `FailedPrecondition`: WebRTC disabled (`VOICE_WEBRTC_ENABLED=0`) or
    no libopus build tag.
-   `InvalidArgument`: malformed SDP or unsupported codecs.
-   `ResourceExhausted`: peer limit reached; obey exponential backoff
    and surface a friendly kiosk error.
-   Always close the PeerConnection when gRPC streaming ends to free
    server resources.

# # 6. Observability guardrails

# ## 6.1 Prometheus metrics

  -------------------------------------------------------------------------------------------------
  Metric                                 Type              Labels              Description
  -------------------------------------- ----------------- ------------------- --------------------
  `voice_streams_active`                 Gauge             `transport`         Live streaming
                                                           (`grpc`/`webrtc`)   sessions

  `voice_webrtc_peers_active`            Gauge             none                Active WebRTC peers

  `voice_stream_first_partial_seconds`   Histogram         `transport`         Latency to first
                                                                               transcript chunk

  `voice_stream_completion_seconds`      Histogram         `transport`         Utterance completion
                                                                               latency

  `voice_stream_fallback_total`          Counter           `reason`            Count of pipeline
                                                                               fallbacks (e.g.,
                                                                               `tts_unavailable`)

  `voice_wake_events_total`              Counter           `source`            Wake-word triggers
                                                                               per device

  `voice_wake_latency_seconds`           Histogram         `source`            Wake detection
                                                                               latency
  -------------------------------------------------------------------------------------------------

# ## 6.2 Logging & tracing

-   Structured logs emit `conversation_id`, `session_id`, `source`,
    `agent_id` for every chunk and transcript. Ensure kiosk/mobile logs
    capture these for correlation.
-   When OpenTelemetry exporters are enabled (see `pkg/telemetry`), the
    server annotates spans with the same identifiers. Propagate
    `metadata` keys you want to see in traces.

# # 7. Error taxonomy & resilience

  -----------------------------------------------------------------------
  Status                  Typical triggers        Integrator action
  ----------------------- ----------------------- -----------------------
  `InvalidArgument`       Missing audio bytes,    Validate payload
                          unsupported             locally; fail fast in
                          `mime_type`, malformed  UI
                          SDP                     

  `FailedPrecondition`    Models not loaded,      Surface maintenance
                          WebRTC disabled, TURN   banner; hit `/health`
                          misconfigured           for readiness

  `ResourceExhausted`     Stream/peer limit       Retry with jitter;
                          exceeded, bandwidth     implement queue/backoff
                          caps                    per kiosk

  `Internal`              Unexpected pipeline     Log incident with
                          error, decoder crash    session metadata;
                                                  escalate to core team

  `Unavailable`           Service offline or      Use circuit breaker;
                          restarting              re-route to fallback
                                                  voice path

  `Unauthenticated` /     Missing/invalid bearer  Renew credentials;
  `PermissionDenied`      token or mTLS cert      highlight
                                                  misconfiguration
  -----------------------------------------------------------------------

**Backpressure:** The service currently relies on gRPC flow control plus
fronting proxies (Envoy/NGINX) for per-IP throttles. Integrations should
cap concurrent streams per kiosk and emit telemetry when approaching
global limits.

# # 8. Configuration checklist

  --------------------------------------------------------------------------------
  Variable                        Default                 Purpose
  ------------------------------- ----------------------- ------------------------
  `VOICE_SERVICE_ADDR`            `127.0.0.1:7105`        gRPC endpoint for
                                                          kiosk/mobile clients

  `VOICE_WEBRTC_ENABLED`          `0`                     Enable WebRTC ingest and
                                                          signaling

  `VOICE_SIGNAL_ADDR`             unset                   Bind address for HTTP
                                                          signaling bridge

  `VOICE_SIGNAL_TOKEN`            unset                   Bearer token for HTTP
                                                          signaling

  `FLUXIBRI_VOICE_SIGNAL_TOKEN`   unset                   Upcoming prefix; treated
                                                          as override when present

  `VOICE_PARTIAL_INTERVAL_MS`     `800`                   Minimum delay between
                                                          partial transcripts

  `VOICE_STREAM_MAX_PER_AGENT`    unset (planned)         Optional
                                                          limiter---integrations
                                                          should be ready to
                                                          honour it when exposed

  `WHISPER_BIN`,                  see quickstart          Required for STT; ensure
  `WHISPER_MODEL_PATH`                                    kiosk images ship the
                                                          binaries

  `PIPER_BIN`, `PIPER_MODEL_PATH` optional                Required when enabling
                                                          TTS confirmations

  `SILERO_VAD_MODEL_PATH`         optional                Enables low-latency VAD
                                                          (`-tags onnx`)
  --------------------------------------------------------------------------------

Document these in deployment charts and kiosk `.env` files; keep HTTP
and gRPC transports aligned on credentials.

# # 9. Client stub generation recipes

-   **Go:**

    ``` bash
    protoc \
      --go_out=. --go_opt=paths=source_relative \
      --go-grpc_out=. --go-grpc_opt=paths=source_relative \
      proto/fluxibri/voice/voice.proto
    ```

-   **TypeScript (ts-proto):**

    ``` bash
    protoc \
      --plugin=./node_modules/.bin/protoc-gen-ts_proto \
      --ts_proto_out=fluxi-integrations/packages/voice-sdk/src \
      --ts_proto_opt=esModuleInterop=true,outputServices=grpc-js \
      proto/fluxibri/voice/voice.proto
    ```

-   **Buf (multi-language pipelines):** mirror the `buf.gen.yaml` used
    in `fluxi-integrations` when available. Keep the schema version
    pinned via git submodule or copy to avoid drift.

Always regenerate stubs whenever `CHANGELOG.md` announces Voice API
updates. Commit regenerated code alongside the proto bump in the
integrations repo.

# # 10. Validation checklist before shipping

1.  **Health probes** --- poll `Health` until `ready=true`, and verify
    individual flags (`stt_ready`, `tts_ready`, `vad_ready`).
2.  **Streaming smoke** --- run
    `go run ./fluxi-integrations/packages/voice-sdk/cmd/transcribe_stream`
    against staging. Confirm session metadata and partial cadence in
    logs.
3.  **WebRTC loop** --- for browser/kiosk front-ends, complete a full
    SDP offer/answer and capture transcript JSON on the `events`
    channel.
4.  **Order pipeline** --- invoke `ProcessVoiceOrder` with
    `enable_tts=true` and inspect `items`, `needs_clarification`, and
    `low_stock_notices` handling.
5.  **Metrics scrape** --- ensure Prometheus sees `voice_streams_active`
    and `voice_stream_completion_seconds` for test sessions.
6.  **Error drills** --- simulate invalid MIME types and missing models
    to validate kiosk/mobile error UX.

# # 11. Migration notes & roadmap

-   **Deprecated field:** `TranscribeAudioRequest.hint_language` is
    retained for backward compatibility but should be removed from new
    clients.
-   **Streaming v3 (planned):** Future iterations may replace the
    `TranscriptEvent` stream with a `oneof` response carrying
    transcripts and order payloads. Track the backlog item `VOICE-24`
    and the Future Idea "Streaming v3 exploration" for design updates.
-   **Config prefix switch:** `FLUXIBRI_VOICE_*` variables will replace
    legacy `VOICE_*` keys. Ship clients that can read either prefix so
    rollouts stay smooth.

Takeaway: follow this playbook to keep kiosk and partner deployments
aligned with the hardened voice surface, and feed any gaps back into
`docs/2_how-to/guides/Voice_Service_API.md` plus the backlog.
