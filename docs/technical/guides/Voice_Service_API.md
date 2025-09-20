---
title: Voice Service API
summary: gRPC methods and payloads for offline voice services
updated: 2025-09-21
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

## Types
- `AudioBlob` encodes audio bytes and basic format metadata.
- `AudioEncoding` supports `LINEAR16` (WAV PCM 16‑bit) initially.

## Notes
- Use 16‑kHz mono WAV for STT and TTS defaults.
- Keep messages small: prefer short utterances; streaming may follow in a future v2.

Takeaway: A minimal, stable API lets Fluxibri route voice work cleanly across devices.

