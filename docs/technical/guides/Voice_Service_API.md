---
title: Voice Service API
summary: gRPC methods and payloads for offline and streaming voice services
updated: 2025-09-23
---

*A common tongue for swift replies.*

## Methods
- `TranscribeAudio(TranscribeAudioRequest) → TranscribeAudioResponse`
  - Input: `AudioBlob { data, encoding=LINEAR16, sample_rate_hz=16000, channels=1 }`, optional `hint_language`, `conversation_id`, `location_id`.
  - Output: `transcript`, `detected_language`, `confidence`, `latency_ms`.

- `SynthesizeSpeech(SynthesizeSpeechRequest) → SynthesizeSpeechResponse`
  - Input: `text`, `language` (BCP‑47), optional `voice`, `sample_rate_hz`.
  - Output: `audio` as WAV `AudioBlob`, `latency_ms`.

- `ProcessVoiceOrder(ProcessVoiceOrderRequest) → ProcessVoiceOrderResponse`
  - Runs the full pipeline: STT → (Translate) → Grammar parse → (LLM fallback) → (TTS).
  - Output: `transcript`, `parsed_text`, `items[] (id, name, qty, confidence)`, `needs_clarification`, `prompt`, optional `tts` AudioBlob, `parse_confidence_avg/min`.

- `Health(HealthRequest) → HealthResponse`
  - Output: readiness booleans (`stt_ready`, `vad_ready`, `tts_ready`, `translate_ready`) and diagnostic `message`.

- Streaming (v2):
  - `TranscribeStream(↔ AudioChunk/TranscriptEvent)`
    - Duplex streaming STT: clients push small audio chunks and receive partial transcripts until finalization.
  - `SynthesizeStream(SynthesizeSpeechRequest) → stream AudioChunk`
    - Server-streamed TTS: emits WAV chunks as synthesized.
  - `WakeEvents(WakeEventsRequest) → stream WakeEvent`
    - Server-streamed wake events for dashboards/UIs.
  - `NegotiateWebRTC(WebRTCOffer) → WebRTCAnswer`
    - Optional gRPC-based SDP signaling for WebRTC ingest; alternative to HTTP signaling.

 
## Message shapes (selected)

- `AudioBlob`
  - bytes `data`, `AudioEncoding encoding` (LINEAR16/WAV), `sample_rate_hz` (e.g., 16000), `channels` (e.g., 1)

- `AudioChunk` (streaming input/output)
  - bytes `data`, int64 `seq`, bool `last`, int32 `sample_rate_hz`, int32 `channels`,
    string `conversation_id` (optional), string `language_hint` (optional)

- `TranscriptEvent` (streaming output)
  - string `text`, bool `final`, optional floats `start`/`end`, string `conversation_id`, string `language`

- `WakeEvent`
  - int64 `unix_ms`, string `source`, string `kind`

For the complete schema see `proto/fluxibri/voice/voice.proto` and the generated reference under “Reference → Generated → gRPC → gRPC: Voice”.

## Streaming semantics (STT v2)

- Chunk cadence: 20–60 ms PCM slices work well; keep `seq` monotonically increasing.
- Finalization:
  - Server emits `TranscriptEvent{final=true}` when VAD detects end-of-speech or the client sends `AudioChunk{last=true}`.
- Language and session hints:
  - Set `AudioChunk.language_hint` to bias detection (e.g., "en", "de").
  - Populate `AudioChunk.conversation_id` to correlate events across transports (gRPC/WebRTC).
- Backpressure:
  - The server uses gRPC flow control; if sends stall, slow down `AudioChunk` production accordingly.

## WebRTC signaling and ingest

There are two ways to negotiate WebRTC for browser/device audio:

- HTTP bridge (recommended for browser apps):
  - `POST /api/v1/voice/webrtc/offer` (in `api_server`) with JSON `{ sdp: "<offer>" }` → `{ sdp: "<answer>", session_id: "..." }`
  - Configure `VOICE_SIGNAL_URL` for the API server to reach the voice service (or run the voice service with `VOICE_SIGNAL_ADDR`).
  - Protect with `VOICE_SIGNAL_TOKEN` in dev/prod.

- gRPC (internal/server-to-server):
  - `NegotiateWebRTC(WebRTCOffer{sdp}) → WebRTCAnswer{sdp, session_id}` on `VoiceService`.

In both cases, the WebRTC session forwards decoded PCM into the exact same `TranscribeStream` implementation, and partial/final transcripts are also sent to the browser via a data channel (`label: events`).

## Observability and metrics

Prometheus metrics (labels shown in parentheses):

- `voice_streams_active{transport}` — current active STT streams (grpc/webrtc)
- `voice_webrtc_peers_active` — live WebRTC peer connections
- `voice_stream_first_partial_seconds{transport}` — time from stream start to first partial
- `voice_stream_completion_seconds{transport}` — time from stream start to final transcript
- `voice_stream_fallback_total{type}` — count of fallbacks (e.g., `tts_unavailable`)
- `voice_wake_events_total{label}` — wake events observed (via `VOICE_WAKE_FILE` watcher)

View metrics at `http://localhost:$PROM_PORT/metrics` (see Environment guide for `PROM_PORT`).

## Error codes

- `InvalidArgument` — missing audio/text, invalid SDP
- `FailedPrecondition` — missing models/binaries, WebRTC disabled
- `Internal` — processing/IO failures
- `Unavailable` — service down

## Notes

- Use 16‑kHz mono WAV for STT and TTS defaults.
- For offline calls, keep messages small: prefer short utterances. For low-latency UX, prefer streaming.
- Proto evolution: we add fields additively. Some integrators requested `agent_id`, `mime_type`, and generic `metadata`; these are planned as optional fields in a future revision without breaking changes.

Takeaway: A minimal, stable API lets Fluxibri route voice work cleanly across devices.

