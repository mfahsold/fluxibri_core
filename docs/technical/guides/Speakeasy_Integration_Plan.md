---
title: "Speakeasy ↔ Fluxibri Integration"
summary: "WebRTC + gRPC plan, current status, and next steps"
updated: 2025-09-21
---

Our hummingbird listens, then answers in a breath.

## Snapshot
Fluxibri exposes a modular voice stack over gRPC and prepares a WebRTC audio ingress for low‑latency UX. Speakeasy (the kiosk UI) becomes a thin client that streams microphone audio and renders partial transcripts, while Fluxibri handles STT/LLM/TTS locally on the edge.

## What’s in place
- gRPC Voice API: `VoiceService` with `Health`, `TranscribeAudio` (blob), streaming RPC stubs in proto.
- Whisper pipeline: CPU‑first STT via Whisper.cpp + ffmpeg normalization; CLI/TUI status shows readiness.
- Orchestrator: gRPC with keepalive/backoff; Redis queues for workers; token streaming to clients.
- WebRTC scaffold: Pion‑based ingest behind `webrtc` build tag with SDP offer/answer handshake.

## Gaps to close
- Streaming STT: implement `TranscribeStream` for chunked audio → partial transcripts.
- WebRTC media: decode Opus → 16‑kHz mono PCM and feed the pipeline continuously; add VAD.
- TTS: `SynthesizeSpeech` (Piper) + optional return track over WebRTC.
- End‑to‑end: `ProcessVoiceOrder` (grammar‑first + LLM fallback) with domain lexicons decoupled from code.

## Front‑end (Speakeasy) plan
- Signaling: POST browser SDP offer to Fluxibri (HTTP), receive SDP answer, set up `RTCPeerConnection`.
- Media: add mic track; open data channel to receive `{partialTranscript: …}` live updates.
- Output: initially fetch WAV for TTS; later receive a server audio track via WebRTC for real‑time playback.
- Config: point the UI to Fluxibri endpoints via env/config; no embedded API keys required offline.

## Backend steps
1) Finish `TranscribeStream` and wire partials to gRPC/WebRTC datachannel.
2) Add Opus decode + resample; integrate Silero VAD to delimit utterances.
3) Implement Piper TTS and `SynthesizeSpeech`; add optional return audio track.
4) Implement `ProcessVoiceOrder` with domain config (menu lexicon, etc.) and LLM fallback.
5) Latency: reduce Redis XREAD block, flush tokens every ~50–80 ms, keepalive tuned (already set).

## Deployment (Pi 5 / K3s)
- Images: orchestrator, voice service (`-tags webrtc`), UI; mount shared model volume.
- Redis: cluster‑internal with password; metrics via Prometheus (optional).
- Automation: Ansible for K3s install, model sync, YAML apply; idempotent updates.

## Takeaway
We have the joints and sinew; next we wire the nerves. Implement streaming/VAD/Opus, finish the TTS and order path, and Speakeasy will hum with live transcripts and snappy replies over local gRPC/WebRTC.

