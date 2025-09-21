---
title: "Fluxi Kiosk ↔ Fluxibri: Next Iteration Integration Plan"
summary: End-to-end plan to complete WebRTC streaming (STT/TTS), gRPC control, kiosk UX, fallbacks, and LLM/RAG validation
updated: 2025-09-21
---

*A nimble hummingbird stitches sound to sense in flight.*

**Current Progress**
- WebRTC scaffold exists: Pion-based ingest behind `-tags webrtc`, Opus→PCM16 decode, minimal VAD, HTTP signaling endpoint `/webrtc/offer`, demo at `/demo`.
- Voice gRPC in place: `TranscribeAudio`, `SynthesizeSpeech`, `ProcessVoiceOrder` (proto); streaming RPCs (`TranscribeStream`, `SynthesizeStream`, `WakeEvents`) drafted.
- Orchestrator reachable over gRPC with metrics/health; legacy REST WAV upload remains as fallback.
- Front-end has a preliminary `VoiceClient` skeleton for offer/answer but does not stream real audio yet.

Takeaway: The rails are laid; the next hop is wiring media streams, UI feedback, and reliable fallbacks.

**Objectives (This Iteration)**
- Deliver low-latency, duplex voice on LAN: mic→STT partials under ~1.5s, TTS begin under ~2.5s on Pi 5.
- Ship kiosk UI with live transcript overlay, clear states (listening → thinking → confirming), and seamless fallback to WAV upload.
- Finalize the gRPC/WebRTC contract and implement server streaming handlers with metrics.
- Validate LLM + RAG paths end-to-end, including memory across session_id.

Takeaway: Reach a usable streaming MVP with production-feel reliability on local hardware.

**Kiosk Front‑End**
*Feather-light UX, fast feedback, firm fallbacks.*
- WebRTC media handling
  - Implement `RTCPeerConnection` creation, SDP negotiation via backend POST `/api/v1/voice/webrtc/offer`.
  - Capture mic via `getUserMedia`, encode Opus, attach track; open an ordered data channel for transcript events.
  - Add optional remote audio track playback for TTS when provided.
- Live transcript UI
  - Overlay/modal shows partial text (onPartialTranscript), highlights final segments, confidence indicator, language hint.
  - States: listening (wave/mic anim) → thinking (spinner) → confirming (order summary with CTA).
- Error handling & fallback
  - Detect unsupported WebRTC or failed ICE; auto-fallback to legacy WAV upload (REST). Show brief notice: “Using legacy mode due to connection issue.”
  - Handle mid-stream loss: reset UI, prompt retry; emit telemetry to backend.
- Voice workflow
  - State machine drives voice flow, supports clarifications (e.g., “Did you mean X or Y?”) and follow-ups reusing session_id.
- Naming & config
  - Adopt “Fluxi Kiosk” naming; keep legacy env/localStorage keys for compatibility (e.g., `speakeasy_*`) but update UI labels.

Takeaway: The kiosk graduates from blob uploads to streaming conversation with graceful degradation.

**Fluxibri Backend**
*A steady perch orchestrates every flutter.*
- gRPC API finalization
  - Confirm message shapes for `AudioChunk`/`TranscriptEvent`, settle enums/rates (16 kHz mono standard), and fields (`final`, timing).
  - Add WebRTC negotiation RPC (e.g., `NegotiateWebRTC(Offer)→Answer`) for orchestrator↔voice service bridging when needed.
- Streaming handlers (Go `cmd/voice_service`)
  - Implement `TranscribeStream`: buffer PCM frames from WebRTC, feed Whisper; emit partial `TranscriptEvent` promptly; set `final=true` at VAD end‑of‑speech.
  - Implement `SynthesizeStream`: stream Piper chunks as `AudioChunk` while simultaneously feeding a WebRTC return track if active.
  - Initialize models once at startup (Whisper.cpp, Piper); reuse contexts per request; add structured logs and Prometheus metrics (active streams, p95 per‑utterance latency).
- WebRTC signaling bridge (orchestrator)
  - POST `/api/v1/voice/webrtc/offer` → gRPC `NegotiateWebRTC` on voice service; return SDP answer (+ ICE) to browser. Add auth hooks (token) and timeouts.
  - Maintain legacy `POST /api/v1/voice-order`; internally call `ProcessVoiceOrder` for convergence; gate deprecation via feature flag.
- LLM inference integration
  - Verify Retriever wiring and LLM call path (local micro/remote); add tests for general Q&A and low-confidence order fallback.
  - Honor `session_id` to preserve short‑term memory across turns.
- RAG for kiosk domain
  - Ensure menu/ingredients/allergens/FAQ are indexed; refine chunking; raise similarity threshold; filter low‑relevance context.

Takeaway: One contract, two transports—gRPC for control and WebRTC for audio—backed by a warmed model stack.

**WebRTC Implementation Notes**
*The air is thin; keep packets light.*
- Data channel: ordered, reliable for transcript events with `final` flags.
- Opus→PCM: use Pion + libopus to decode; resample to 16 kHz mono; handle jitter with Pion buffers.
- VAD: prefer Silero (ONNX) at ~30 ms frames; tune silence padding (≈0.3–0.5 s) to avoid early cutoffs.
- ICE: on-LAN may work without STUN; otherwise configure STUN. Keep signaling path protected (token).

Takeaway: Tight loops on decode/VAD/transcripts keep UX snappy.

**Performance (STT/TTS)**
*Small wings, swift beats.*
- Whisper: prefer base/small ggml/gguf quantized (q5_0); limit languages when known; greedy/low beam for speed; thread count = cores.
- TTS: Piper preloaded; stream small chunks; choose a fast voice; consider 16 kHz output.
- Parallelism: decouple ingest, STT, and TTS via goroutines; avoid re‑init within handlers.

Takeaway: Quantize, constrain, and stream to hide latency.

**Answer Quality (LLM)**
*A clear call, a precise reply.*
- Prompting: kiosk‑specific system prompt; keep answers under ~30 words; avoid hallucinations.
- Use retrieved facts: post‑process retrieval into concise bullet facts inside the prompt.
- Clarifications: only when parser/flags indicate ambiguity.

Takeaway: Domain‑tuned prompts + clean context yield crisp, trustworthy answers.

**Milestones & Exit Criteria**
*Short hops define the path home.*
- M1: WebRTC mic upstream with partial transcripts in UI (<1.5 s P90). Demo verified on Pi 5.
- M2: TTS returns as streamed audio track; kiosk plays immediately; UI syncs with playback.
- M3: Orchestrator endpoint bridges SDP offer/answer with auth + timeout; fallback REST works.
- M4: LLM + RAG integration tests pass (orders + Q&A); session memory persists across turns.

Takeaway: Hitting M1–M4 confirms readiness for pilot kiosks.

**Validation & Tests**
*Trust the path; test every glide.*
- Unit: VAD thresholds; Opus decode; transcript event ordering.
- Integration: end‑to‑end WebRTC loop (simulated jitter); gRPC streaming handlers; REST fallback.
- Benchmarks: transcript latency, TTS start time, CPU/memory on Pi 5.

Takeaway: Bench + tests guard regressions as streaming lands.

**Telemetry & Metrics**
*We watch the wind to guide flight.*
- Counters: active gRPC streams, active WebRTC peers, SDP negotiation failures.
- Histograms: STT partial latency, utterance finalization time, TTS first‑audio time.
- Events: fallback activations, mid‑stream disconnects, VAD end‑of‑speech marks.

Takeaway: Metrics make bottlenecks visible on small hardware.

**Risks & Mitigations**
*Storms pass when routes are clear.*
- Early cutoff or long tails → tune VAD padding; add user‑visible “hold to speak” option.
- Packet loss spikes → increase jitter buffer; retry transcription windows.
- Model cold starts → warm‑up routine at service start.

Takeaway: Parameterize and observe; prefer robust defaults for kiosks.

**Config & Flags**
*Simple switches set steady flight.*
- Feature flags: `ENABLE_WEBRTC`, `ENABLE_VOICE_REST_FALLBACK`.
- Env: model paths under `/mnt/fluxibri-models`, `VOICE_SIGNAL_ADDR`, `VOICE_SERVICE_ADDR`.
- Orchestrator: auth token for `/api/v1/voice/webrtc/offer`.

Takeaway: A small, clear surface makes ops predictable.

**Security**
*Quiet trust at the edge.*
- Secure signaling endpoint (token, origin checks); plan for mTLS gRPC intra‑cluster later.
- Privacy: keep audio on‑device/LAN; log transcripts only when explicitly enabled.

Takeaway: Default‑safe signaling with an upgrade path to full mTLS.

**Rollout**
*Soft landings, wider skies.*
- Start on one Pi 5 kiosk; measure; iterate thresholds; expand to multiple kiosks.
- Keep legacy REST path until WebRTC stabilizes; mark deprecation window in docs.

Takeaway: Controlled rollout ensures smooth adoption without regressions.

References: see `docs/technical/guides/Speakeasy_Integration_Plan.md` and `docs/technical/guides/WebRTC_Audio_Ingest.md`.

