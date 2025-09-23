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

 
## Types

- `AudioBlob` encodes audio bytes and basic format metadata.
- `AudioEncoding` supports `LINEAR16` (WAV PCM 16‑bit) initially.

## Notes

- Use 16‑kHz mono WAV for STT and TTS defaults.
- For offline calls, keep messages small: prefer short utterances. For low-latency UX, prefer streaming.

Takeaway: A minimal, stable API lets Fluxibri route voice work cleanly across devices.

