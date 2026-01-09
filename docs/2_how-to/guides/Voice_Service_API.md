---
title: "# Service overview"
updated: 2026-01-09
---

*A common tongue for swift replies.*

# # Service overview

The voice service exposes synchronous RPCs for blob-based STT/TTS,
structured order handling, and streaming endpoints for low-latency
conversational flows:

-   `TranscribeAudio(TranscribeAudioRequest) → TranscribeAudioResponse`
    - Input:
        `AudioBlob { data, encoding=LINEAR16, sample_rate_hz, channels }`,
        optional context such as `conversation_id`, `location_id`,
        `source`, `agent_id`, `mime_type`, `metadata`, and
        `language_hint` (preferred over the deprecated `hint_language`).
    - Output: `transcript`, `detected_language`, `confidence`,
        `latency_ms`.
-   `SynthesizeSpeech(SynthesizeSpeechRequest) → SynthesizeSpeechResponse`
    - Input: `text`, `language` (BCP‑47), optional `voice`,
        `sample_rate_hz`.
    - Output: `audio` as WAV `AudioBlob`, `latency_ms`.
-   `ProcessVoiceOrder(ProcessVoiceOrderRequest) → ProcessVoiceOrderResponse`
    - Full pipeline: STT → (Translate) → Grammar parse → (LLM
        fallback) → (optional) TTS confirmation.
    - Input extends the STT request context with `enable_tts`,
        optional `session_id`, `source`, `agent_id`, `mime_type`,
        `metadata`, and `language_hint`.
    - Output includes structured items, clarification prompts,
        optional synthesized confirmation, low-stock notices,
        `metadata`, and `session_id` echoing any live stream.
-   `Health(HealthRequest) → HealthResponse`
    - Readiness booleans (`stt_ready`, `vad_ready`, `tts_ready`,
        `translate_ready`) plus diagnostic `message`.
-   Streaming (v2):
    - `TranscribeStream(↔ AudioChunk/TranscriptEvent)` --- duplex
        streaming STT with metadata propagation.
    - `SynthesizeStream(SynthesizeSpeechRequest) → stream AudioChunk`
        --- server streamed TTS audio.
    - `WakeEvents(WakeEventsRequest) → stream WakeEvent` --- telemetry
        feed for wake-word sources.
    - `NegotiateWebRTC(WebRTCOffer) → WebRTCAnswer` --- optional gRPC
        SDP negotiation alongside the HTTP bridge.

See `proto/fluxibri/voice/voice.proto` or the generated docs under
"Reference → Generated → gRPC → Voice" for the canonical schema.

# # Message highlights

-   `AudioChunk`
    - Fields: `data`, `seq`, `last`, `sample_rate_hz`, `channels`,
        `conversation_id`, `session_id`, `language_hint`, `source`,
        `agent_id`, `mime_type`, `metadata`.
    - `language_hint` supersedes the legacy `hint_language` field.
        Keep `seq` monotonic and set `last=true` for explicit final
        chunks.
-   `TranscriptEvent`
    - Fields: `text`, `final`, optional `start`/`end`,
        `conversation_id`, `session_id`, `language`, `agent_id`,
        `metadata`.
    - The service automatically injects `session_id` and merges
        `source`/`mime_type` into the metadata map.
-   `ProcessVoiceOrderResponse`
    - Adds `metadata` for downstream diagnostics (e.g., parser model,
        fallback path) and `session_id` when invoked as part of a live
        stream.
-   `WebRTCOffer` / `WebRTCAnswer`
    - Offers now accept optional `source`, `agent_id`, `mime_type`,
        `metadata`, `conversation_id`, and `session_id`. Answers echo
        the session, return optional STUN/TURN entries (`ice_servers`),
        include the resolved `conversation_id`, and set
        `use_legacy_pipeline=true` only if the ingest falls back to WAV
        upload paths.
-   Deprecations
    - `TranscribeAudioRequest.hint_language` remains for compatibility
        but is marked deprecated; use `language_hint` everywhere.
    - Existing clients remain valid---new fields are optional and
        default to empty.

# # Streaming semantics (STT v2)

-   Chunk cadence: 20--60 ms PCM slices work well. Set
    `sample_rate_hz`/`channels` on the first chunk and keep `seq`
    monotonically increasing.
-   Correlation:
    - Provide a stable `conversation_id` for cross-transport tracing
        (gRPC ↔ WebRTC) and reuse it for voice order RPCs.
    - The server assigns a `session_id` when none is supplied; every
        `TranscriptEvent` includes it.
    - Set `source` (e.g., `kiosk`, `mobile`, `browser`) and `agent_id`
        (device instance UUID) so metrics and logs can slice activity
        per endpoint.
-   Metadata:
    - Attach small key/value hints in `AudioChunk.metadata` (e.g.,
        `floor=bar`, `campaign=summer`). The server merges them into
        outgoing transcripts and WebRTC negotiation responses.
-   Finalization:
    - Voice VAD ends an utterance automatically; you can also send
        `last=true` to flush remaining audio immediately.
-   Backpressure & limits:
    - gRPC flow control throttles slow consumers. Add client-side
        jittered retries when reads stall.
    - Server-side concurrency guards are on the roadmap; today
        operators should front the service with an Envoy/NGINX limit or
        orchestrator-side admission control. Track the backlog item
        `VOICE-24` once the limiters land.

# # WebRTC negotiation

-   HTTP bridge (browser default): `POST /api/v1/voice/webrtc/offer` →
    `{ sdp, session_id, conversation_id }`.
-   gRPC signaling: call `NegotiateWebRTC` with the SDP offer and
    optional context fields. The answer echoes the `session_id` and
    merges `metadata` + `source`/`mime_type` so dashboards can attribute
    peers.
-   The negotiated session forwards PCM into `TranscribeStream` and
    relays `TranscriptEvent` updates over the `events` data channel. TTS
    responses piggyback on the same channel with base64 WAV chunks and
    matching session metadata.
-   Authentication: reuse the same bearer token/mTLS policies as other
    internal services. When exposing the gRPC signaling port, ensure
    `VOICE_SIGNAL_TOKEN` (HTTP) or the gRPC interceptors enforce
    identity. Prefer TLS termination in front of both transports.

# # Observability & hardening

-   Prometheus metrics:
-   `voice_streams_active{transport}` --- live STT streams broken down
    by transport (grpc/webrtc).
-   `voice_webrtc_peers_active` --- active WebRTC peers.
-   `voice_stream_first_partial_seconds{transport}` --- latency to first
    partial.
-   `voice_stream_completion_seconds{transport}` --- full utterance
    latency.
-   `voice_stream_fallback_total{reason}` --- e.g., `tts_unavailable`,
    `vad_energy`.
-   Suggested alerts: sustained `ResourceExhausted` spikes, rising
    `voice_stream_fallback_total{reason="internal"}`, or
    `voice_webrtc_peers_active` plateauing at the configured maximum.
-   Logs now include `session_id`, `agent_id`, and `source` on every
    chunk and transcript, simplifying triage.

# # Error handling & limits

-   Common status codes:
    - `InvalidArgument` --- missing audio/text, malformed SDP,
        unsupported MIME type.
    - `FailedPrecondition` --- required binaries/models absent, WebRTC
        disabled, or STUN/TURN misconfigured.
    - `ResourceExhausted` --- stream/session limits exceeded
        (per-agent or global) or negotiated bitrates exceed
        `FLUXIBRI_VOICE_MAX_KBPS`.
    - `Internal` --- processing/IO failures, unexpected pipeline
        errors.
    - `Unavailable` --- service offline or dependent model loader
        unavailable.
    - `Unauthenticated`/`PermissionDenied` --- invalid signaling token
        or gRPC credentials.
-   Clients should retry idempotent operations with jitter and
    exponential backoff; for streaming reconnect with a fresh
    `session_id`.

# # Configuration reference

  -----------------------------------------------------------------------------
  Variable                      Default                 Description
  ----------------------------- ----------------------- -----------------------
  `VOICE_WEBRTC_ENABLED`        `0`                     Enable WebRTC ingest
                                                        and gRPC signaling.

  `VOICE_SIGNAL_ADDR`           *unset*                 Bind address for the
                                                        HTTP signaling bridge
                                                        (and source for the
                                                        gRPC proxy).

  `VOICE_SIGNAL_TOKEN`          *unset*                 Bearer token required
                                                        for HTTP signaling
                                                        (also reused by gRPC
                                                        interceptors).

  `VOICE_PARTIAL_INTERVAL_MS`   `800`                   Minimum delay between
                                                        partial transcripts
                                                        while speech is
                                                        detected.

  `FLUXIBRI_VOICE_*`            *planned*               Upcoming prefix once
                                                        config helpers grow
                                                        aliases; keep existing
                                                        `VOICE_*` vars until
                                                        then.
  -----------------------------------------------------------------------------

Keep `.env` files and deployment manifests aligned---new fields default
safely but need rollout planning when you tighten limits.

# # Versioning & migration

-   The gRPC package remains `fluxibri.voice` but the schema now exposes
    a self-contained v2 surface with additive fields only.
-   Clients should regenerate stubs to pick up the new getters
    (`GetLanguageHint`, `GetSessionId`, `GetMetadata`, etc.). Older
    stubs continue to work but cannot send the richer context.
-   Track breaking changes in `CHANGELOG.md` and reference this guide in
    release notes. Mention `AGENTS.md` in PR descriptions to confirm
    compliance with documentation policies.
-   Future work: evaluate a streaming v3 (`TranscribeStreamResponse`
    oneof) and publish migration stubs before flipping the service
    signature.

Takeaway: The v2 schema now standardises identity/context fields across
blob, streaming, and WebRTC paths so kiosks, mobile apps, and browser
clients can share a hardened interface without sacrificing
observability.
