---
title: Future Ideas
summary: Playful sketches for upcoming Fluxibri experiments.
updated: 2026-10-23
---

# Future Ideas

*A hummingbird dreams of future blossoms.*

## Fluxibri Speakeasy Fusion
*Iridescent wings whisper of new harmonies.*

- **Predictive energy duet** – feed Honey Badger solar telemetry and tariff forecasts so mode switches pre-empt power dips and swing GPU nodes online only when the flock can spare the watts.
- **Multimodal worker roost** – add vision and diffusion workers that plug into the existing gRPC fabric, letting voice flows branch into image or sensor-based responses without new orchestration code.
- **Voice kit packaging** – publish the Speakeasy-derived voice worker plus kiosk reference manifests as a reusable bundle so other verticals can adopt Fluxibri audio UX quickly.
- **Datachannel humming** – shuttle `TranscriptEvent` payloads and TTS markers over a resilient WebRTC data channel so kiosks stay reactive even when media tracks hiccup.
- **Edge device enlistment** – prototype Android/Mac joiners that can register as opportunistic workers, donating cycles when on trusted Wi-Fi and healthy battery levels.
- **Developer flight school** – ship a Fluxibri SDK with gRPC stubs, sample apps, and energy-aware coding guides so partners can build domain services atop the shared cluster.
- **Warp-Core WASM retriever bridge** – compile a lightweight Memvid query client to WebAssembly so browser agents can fetch long-term context offline-first and sync deltas when connected.

Takeaway: Investing in energy-astute orchestration, resilient kiosk streaming, multimodal services, and approachable kits keeps the merged ecosystem agile for future products.

- **Meaningful friction puzzle** – small challenge before posting to discourage bots.
- **Accessible modal controls** – add focus trapping and Escape key handling to `GuestbookModal` for better keyboard navigation.
- **Pixel graffiti jams** – 24h themed events to spark return visits.
- **"Stamp" signature layer** – optional mini NFT or hashed sticker per entry.
- **Decentral seed** – experiment with a JSON + PNG bundle so other PxlGb instances can sync.
- **Ethical onboarding** – manifesto screen clarifying community expectations.
- **Long-term open protocol** – explore federation between multiple guestbooks.
- **Noise controls for shader** – expose frequency and animation speed knobs for the new displacement noise.
- **Headless WebGL harness** – wire up a lightweight WebGL context so shader workers can be unit-tested without skips.

- **Passphrase generator** – offer optional strong passphrase generation with `autocomplete="new-password"` for improved security.
- **Subresource integrity for third-party scripts** – consider pinning or proxying hCaptcha assets to reduce the trust surface.

- **Exponential reconnect backoff** – reduce server load during repeated SSE failures.
- **Cross-origin isolation diagnostics** – expose a small UI indicator or e2e test that asserts `self.crossOriginIsolated` stays true and reports misconfigurations.
- **COEP `require-corp` evaluation** – explore switching from `credentialless` to `require-corp` once third-party assets can be served with proper CORS or CORP headers.
- **Minimal shader test page** – provide a standalone `/test-shader` route that runs the worker in isolation for easier debugging.
- **Test-friendly texture pipeline** – offer a stub or WASM-based `toktx` alternative so CI can run without native binaries.
- **Lightweight SvelteKit API layer** – mirror additional Go endpoints in-memory so the frontend can run entirely without the Go service during prototypes.
- **Automated dependency audits** – depcheck runs in CI; consider removing `node_modules` from version control to slim the repo.
- **Regular dependency freshness checks** – schedule `npm outdated` in CI to surface update opportunities early.
- **Network preflight diagnostics** – scriptable checks for proxy, certificate and general connectivity to surface issues before dependency installs.
- **pnpm workspaces** – explore migrating from npm to pnpm workspaces to streamline local package linking.

- **Pixel image moderation** – apply open-source NSFW detection to pixel uploads before storage.
- **WebGL capability telemetry** – record which WebGL versions clients support to guide adaptive rendering and a future WebGPU rollout.

## Voice Pipeline — Research & Roadmap
*A bright chorus learns to listen better, sooner, clearer.*

This section distils an end‑to‑end plan to harden and extend Fluxibri’s offline‑first voice handling for LLM applications, informed by current code, CLI/TUI affordances and broad research across STT/VAD/NS/AEC/TTS.

### Current Snapshot (in‑repo)
*Tiny wings map today’s roost before new perches.*
- STT backend: whisper.cpp via a minimal process wrapper.
  - Code: `pkg/voice/whisper_mini.go:13` (config), `pkg/voice/pipeline.go:12` (normalisation and callout).
  - Env: `WHISPER_BIN`, `WHISPER_MODEL_PATH`, `WHISPER_THREADS`, `WHISPER_ARGS`.
- Audio normalisation: ffmpeg to `16 kHz` mono WAV when inputs differ.
  - Code: `pkg/voice/pipeline.go:48` (ffmpeg path), `pkg/voice/pipeline.go:103` (conversion args).
  - Env: `FFMPEG_BIN`, `VOICE_SAMPLE_RATE` (default 16000), `VOICE_CHANNELS` (default 1), `FLUXIBRI_TMP`.
- Transcript repair (optional): lightweight LLM corrector.
  - Code: `pkg/voice/corrector_llm.go:12` (env), `pkg/voice/corrector_llm.go:46` (service init), `pkg/voice/corrector_llm.go:73` (Generate).
  - Env: `VOICE_CORRECTOR=llm|none`, `VOICE_CORRECTOR_MODEL_PATH` (falls back to `SMALL_MODEL_PATH`), `VOICE_CORRECTOR_PROMPT`, `VOICE_CORRECTOR_MAX_TOKENS`.
- Wake events: file‑based watcher; surfaces last wake timestamp and events.
  - Code: `pkg/voice/wake_watcher.go:19` (env `VOICE_WAKE_FILE`), `pkg/voice/status.go:41` (reported fields).
- Status & ops: CLI prints a probe; TUI panel watches readiness.
  - CLI: `cmd/fluxibri/main.go:1862` adds `voice` command with `status|transcribe`.
    - Flags: `--json`, `--watch`, `--refresh`, `--lang`, `--prompt`, `--sample-rate`, `--channels`, `--timeout`.
  - TUI: `cmd/fluxibri/tui_voice.go:70` renders Voice Status with issues list and wake info.
- Worker: Redis stream consumer executes the pipeline and streams segments.
  - Code: `cmd/worker_voice/main.go:20` (entry), `pkg/voiceworker/worker.go:20` (queue/env), `pkg/voiceworker/worker.go:240` (segment streaming).

Takeaway: STT runs via whisper.cpp with ffmpeg pre‑processing, optional LLM correction and a wake‑file watcher; operators get CLI/TUI status and a `transcribe` CLI that currently calls the orchestrator’s `LLMService.Transcribe` with a local path.

### Internet Research Highlights
*New flowers for clearer songs and faster returns.*
- VAD (voice activity detection)
  - Silero VAD (ONNX) — fast, CPU‑friendly, robust; ideal for 20–30 ms chunk gating before STT. Ref: snakers4/silero‑vad.
  - WebRTC VAD — tiny, C‑based; complements AEC/NS pipelines when we adopt WebRTC audio processing.
- Noise suppression & AGC
  - RNNoise — neural denoiser that runs in real‑time on CPUs; pairs well with VAD. Ref: xiph/rnnoise.
  - WebRTC NS + AGC — battle‑tested DSP for far‑field mics; improves endpointing and STT stability.
- Echo cancellation (AEC)
  - WebRTC AEC3 — modern echo canceller suitable for kiosk speakers near mics; reduces feedback loops for confirmation TTS.
- STT engines & modes
  - whisper.cpp — keep for offline CPU; prefer base/small quantised GGML/GGUF on ARM with threads pinned.
  - Faster‑Whisper (CTranslate2) — optional GPU/AVX2 acceleration and streaming APIs when a beefier node is available.
  - Distil‑Whisper — smaller models for low‑latency commands; evaluate accuracy loss for home‑automation phrase sets.
- TTS engines
  - Piper — fast, local, many voices (e.g., `de_DE`); stream WAV chunks for immediate playback. Ref: OHF‑Voice/piper1‑gpl.
  - XTTS‑v2 / Kokoro — consider for multilingual, higher‑fidelity voices on GPU nodes.
- Diarisation & speakers
  - pyannote.audio — accurate but heavier; keep as optional batch step; prefer light heuristics (energy + VAD) for kiosk single‑speaker.
- Streaming
  - Chunked STT (VAD‑gated) yields partial transcripts within ~150–300 ms; prefer duplex gRPC for live UI.

Takeaway: Add low‑overhead VAD/NS/AEC front‑end, keep whisper.cpp for offline STT, adopt Piper for TTS, and expose streaming RPCs so kiosks react instantly while full transcripts finish.

### Proposed Module Structure
*A modular trellis lets each bloom grow freely.*
- `pkg/voice`
  - `stt/whispercpp` — current wrapper, evolve to support partials and word timestamps.
  - `vad/silero` — ONNX Runtime driver + ring buffer API; fallback to WebRTC VAD.
  - `noise/rnnoise` — optional NS stage; build tags to disable on tiny targets.
  - `aec/webrtc` — AEC3 hook (speaker reference optional).
  - `tts/piper` — local synthesis with streamable WAV output.
  - `stream` — chunking, backpressure and partial aggregation utilities.
  - `service` — gRPC server plumbing (health, streaming, unary endpoints).
- `pkg/kiosk` (domain)
  - `menu` — items, options, pricing hooks.
  - `parse` — grammar‑first parser + LLM fallback.
  - `session` — conversation state for clarifications.
  - `pos` — integration shims (POS/KDS/receipt).

Takeaway: Keep audio DSP and STT/TTS in `pkg/voice/*` and move domain logic into `pkg/kiosk/*` so UI/transport remains thin and replaceable.

### gRPC Interfaces (first pass)
*A clear dialect for swift exchanges.*

Augment `proto/fluxibri/voice/voice.proto` with streaming endpoints while keeping existing unary methods:

```proto
service VoiceService {
  // Existing
  rpc TranscribeAudio(TranscribeAudioRequest) returns (TranscribeAudioResponse);
  rpc SynthesizeSpeech(SynthesizeSpeechRequest) returns (SynthesizeSpeechResponse);
  rpc ProcessVoiceOrder(ProcessVoiceOrderRequest) returns (ProcessVoiceOrderResponse);
  rpc Health(HealthRequest) returns (HealthResponse);

  // New: low-latency streaming
  rpc TranscribeStream(stream AudioChunk) returns (stream TranscriptEvent);
  rpc SynthesizeStream(SynthesizeSpeechRequest) returns (stream AudioChunk);
  rpc WakeEvents(WakeEventsRequest) returns (stream WakeEvent);
}

message AudioChunk { bytes data = 1; int64 seq = 2; bool last = 3; int32 sample_rate_hz = 4; int32 channels = 5; }
message TranscriptEvent { string text = 1; bool final = 2; float start = 3; float end = 4; }
message WakeEventsRequest { bool since_last = 1; }
message WakeEvent { int64 unix_ms = 1; string source = 2; string kind = 3; }
```

Migration notes:
- Map `fluxibri voice transcribe` from orchestrator `LLMService.Transcribe` (path‑based) to `VoiceService.TranscribeAudio` (blob‑based) to remove remote path coupling.
- Expose `VoiceService.Health` inside the API server at `/v1/audio/status` (already referenced) and mirror it in the TUI.

Takeaway: Stream transcripts and audio; keep unary calls for batch jobs; unify health and move file‑path transcribes to binary-safe blobs.

### Cafe/Kiosk/Foodtruck Modularisation Plan
*Many counters, one calm kitchen behind the wall.*

Objective: decouple UI and device‑level audio from inference and domain logic, then replace ad‑hoc “kiosk” code with stable Fluxibri gRPC services.

Phases
- P0 Wiring — adopt the new `VoiceService` from clients (CLI, kiosk app). Keep current Redis job flow behind the server for continuity.
- P1 Parse Service — add `KioskParser.ParseOrder(transcript, locale)` with a grammar‑first parser and confidence gating; fall back to LLM when needed.
- P2 Menu/Pricing — factor `MenuService` (CRUD, availability) and `PricingService` (tax, offers) so `ProcessVoiceOrder` composes them.
- P3 TTS Confirm — route confirmations to `VoiceService.Synthesize(…)/SynthesizeStream(…)` with AEC active on kiosks.
- P4 POS/KDS Shims — create narrow adapters for common POS systems and a local KDS stub for demos.
- P5 Observability — emit per‑stage latency, ASR confidence and wake‑to‑speech metrics; surface in the TUI.

Service boundaries
- `VoiceService` — STT/TTS/VAD health; optional streaming.
- `KioskParser` — transcript→items with confidences, plus clarifying prompts.
- `MenuService` — snapshot menus by `location_id`; diff events for out‑of‑stock.
- `OrderService` — orchestrates parse→confirm→submit and persists sessions.

Takeaway: Break kiosk flows into small, composable services; start by swapping STT/TTS to `VoiceService`, then slide parsing/menu/pricing behind gRPC so frontend apps remain simple.

### Configuration Matrix (env & CLI)
*Operators get clear knobs, birds keep flying.*
- STT env: `WHISPER_BIN`, `WHISPER_MODEL_PATH`, `WHISPER_THREADS`, `WHISPER_ARGS`, `VOICE_STT_BACKEND`.
- Audio env: `FFMPEG_BIN`, `VOICE_SAMPLE_RATE`, `VOICE_CHANNELS`, `FLUXIBRI_TMP`.
- Corrector env: `VOICE_CORRECTOR`, `VOICE_CORRECTOR_MODEL_PATH`, `VOICE_CORRECTOR_PROMPT`, `VOICE_CORRECTOR_MAX_TOKENS`, fallback `SMALL_MODEL_PATH`.
- Wake env: `VOICE_WAKE_FILE`.
- Worker env: `VOICE_QUEUE`, `REDIS_HOST`, `REDIS_PORT`, `REDIS_DB`, `REDIS_PASSWORD`, `WORKER_NAME`.
- CLI: `fluxibri voice status [--json|--watch --refresh N]`; `fluxibri voice transcribe <audio.wav> [--lang --prompt --sample-rate --channels --timeout]`.

Takeaway: Keep today’s env and CLI stable; add new `PIPER_*`/`VAD_*` keys as features land, and route CLI transcribes to the dedicated `VoiceService`.

## Takeaway
Invest in VAD/NS/AEC front‑end, streaming gRPC, and a clean split between voice (audio) and kiosk (domain). This preserves offline‑first strengths while cutting round‑trip time and reducing coupling so multiple “counters” (Cafe/Kiosk/Foodtruck) can adopt the same reliable kitchen.
