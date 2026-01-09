---
title: "# 1. Architecture Overview"
updated: 2026-01-09
---

*A patient hummingbird charts every wingbeat before the hover begins.*

Takeaway: This guide captures the full kiosk stack---from Pi-hosted
services to future cloud extensions---so the flock can iterate with
confidence.

# # 1. Architecture Overview

*A scouting hummingbird maps each blossom before sipping data.*

The kiosk lives in a monorepo with three primary layers on a Raspberry
Pi 5: a SvelteKit UI (kiosk touchscreen plus mobile queue), a Go
orchestrator with REST/gRPC APIs and SQLite storage, and the Fluxibri
voice service bundling Whisper STT, LibreTranslate, and Piper TTS.
Optional remote execution lets the Pi proxy audio to a Fluxibri cluster
via `VOICE_GRPC_TARGET`, yet every path retains a local fallback for
offline continuity.

  ------------------------------------------------------------------------
  Component                  Function                Runtime
  -------------------------- ----------------------- ---------------------
  Kiosk UI (SvelteKit)       Push-to-talk ordering   Raspberry Pi browser
                             UI and cart management  

  Mobile Queue UI            Guest ticket view with  Raspberry Pi browser
                             SSE updates             

  Go Orchestrator            Menu logic, queue,      Raspberry Pi (Go)
                             SQLite edge DB,         
                             REST/gRPC               

  Voice Service              Whisper STT, Silero     Raspberry Pi (Go +
                             VAD, LibreTranslate,    binaries)
                             Piper                   

  Fluxibri Cloud (optional)  Remote STT/TTS          Fluxibri cluster
                             workloads via gRPC      

  SQLite Edge DB             Orders, sales, KPIs     Raspberry Pi
                                                     filesystem

  Prometheus/Grafana         Optional telemetry      Raspberry Pi or
                             bundle                  controller
  ------------------------------------------------------------------------

Takeaway: A single Pi hosts the full stack by default, while clean APIs
make cloud offload and fleet scaling straightforward.

# # 2. Audio Flow: Microphone to Confirmation

*A hummingbird loops nectar to nest in one unbroken swoop.*

Push-to-talk starts capture with `getUserMedia`, the UI posts an SDP
offer, and the backend relays it through `NegotiateWebRTC`. Successful
WebRTC sessions stream Opus frames to Pion for decode, Silero VAD
segments utterances, Whisper emits partial transcripts, LibreTranslate
normalizes languages, domain parsers build structured orders, and Piper
streams TTS back over the same peer connection. If signaling fails or
browsers block WebRTC, the UI falls back to uploading a WAV blob to
`/api/v1/voice-order`, guaranteeing an offline-safe path even when
streaming breaks.

Takeaway: Dual transports---streaming-first with a legacy upload
fallback---keep the user journey resilient under calm or stormy
networks.

# # 3. WebRTC & gRPC Status

*A vigilant hummingbird tests every thermal before committing the
glide.*

The voice service exposes `TranscribeStream`, `SynthesizeStream`, and
`ProcessVoiceOrder`; the orchestrator provides
`/api/v1/voice/webrtc/offer` to mediate SDP and ICE. Front-end feature
flags (`VITE_KIOSK_ENABLE_WEBRTC`) gate adoption, while a response flag
`use_legacy_pipeline` flips clients back to HTTP when required.
Outstanding hardening includes richer error metrics, token-authenticated
signaling, jitter soak tests, and performance tuning on the Pi to hold
end-to-end voice latency under roughly two seconds.

Takeaway: WebRTC is production-capable but ships behind flags until soak
data says the flock can switch defaults.

# # 4. Speech Recognition & VAD Engines

*A keen hummingbird filters wind before decoding the song.*

Whisper.cpp (typically `ggml-small` quantized to Q5_1) runs locally with
multi-threading, partial transcription, and domain priming prompts; it
delivers robust recognition without cloud ties. Silero VAD on ONNX
Runtime segments 16 kHz mono audio using tuned thresholds (\~0.55) and
padding windows so whisper only processes speech-filled buffers. Build
tags (`-tags silero_vad`) enable the neural VAD; absence triggers
simpler energy-based gating.

Takeaway: Pairing Silero VAD with Whisper keeps recognition accurate and
on-device, even when the truck court gets loud.

# # 5. Text-to-Speech Pipeline

*A hummingbird answers with a clear trill tuned to its grove.*

Piper synthesizes confirmation audio with offline ONNX voices (e.g.,
`de_DE-thorsten-medium.onnx`), streaming MP3 or WAV chunks back to the
kiosk. The backend preloads models, exposes audio both via WebRTC
downlink and Base64 payloads for legacy clients, and can expand into
additional voices or languages by swapping model files and parameters
(`PIPER_MODEL_PATH`, `PIPER_OUTPUT_FORMAT`).

Takeaway: Fast, local TTS guarantees audible confirmations without
waiting on cloud voices or violating privacy.

# # 6. Multilingual Handling

*A migratory hummingbird translates nectar across blooming borders.*

Whisper detects input languages when `--language` is unset; when a known
locale dominates (e.g., German), pinning reduces inference time.
LibreTranslate with Argos models bridges detected speech into the
orchestrator's target language (often English today), letting downstream
parsers operate on a single vocabulary before responding in the kiosk's
preferred locale. Extending to more languages requires installing
additional Argos models and Piper voices, plus expanding menu synonym
maps.

Takeaway: Language detection plus deterministic translation keeps the
order parser simple while welcoming multilingual guests.

# # 7. Dialogue Management & Clarifications

*A thoughtful hummingbird hovers until intent becomes crystal clear.*

The voice processor favors rule-based intents over generative chat:
parsed items, modifiers, and quantities map directly to order mutations.
Confidence scores below \~0.55 trigger `needs_clarification`, prompting
templated follow-up questions rendered in text and optional TTS.
Session-bound state machines continue conversations across utterances
until the basket is confirmed or abandoned, keeping the exchange
predictable while retaining voice convenience.

Takeaway: Structured dialog with explicit clarifications prevents
phantom orders and keeps human trust intact.

# # 8. Context & State Management

*A returning hummingbird remembers each bloom in its flight log.*

Each kiosk interaction carries a `conversation_id` that the orchestrator
persists in SQLite alongside order rows, queue tickets, and
clarification state. The SvelteKit store mirrors cart contents for
snappy UI updates, while backend truth ensures recovery after reloads
and associates clarifications with the correct partial order.
Conversations close on checkout or cancellation, leaving durable sales
and KPI entries for analytics.

Takeaway: Lightweight session tracking lets multi-turn voice feel
natural without sacrificing transactional integrity.

# # 9. UI Interaction & Feedback

*A guiding hummingbird signals every beat with luminous wings.*

The kiosk UI features a large press-and-hold button, mic-level
animations during capture, interim transcript overlays with language
badges, and a cart panel that updates as the backend confirms items.
Clarification prompts surface as buttons plus voice, SSE drives mobile
queue updates, and fallback messaging guides guests to touch interaction
whenever voice falters. TTS playback synchronizes with visual summaries
so the experience remains accessible amid ambient noise.

Takeaway: Continuous visual feedback and multimodal fallbacks keep
guests confident even when they miss the chirps.

# # 10. Hardware Integration & Noise Resilience

*A resilient hummingbird nests its mic where the wind breaks softly.*

Recommended hardware includes a Pi 5 (8 GB), active cooling, a
directional or beamforming USB mic, weather-safe touch display, and
focused speakers---optionally pausing background music during capture.
Silero thresholds, optional RNNoise filters, and physical shrouding
mitigate street noise; GPIO-connected buttons or LEDs can mirror
push-to-talk and recording status for tactile feedback. Telemetry flags
repeated VAD or STT issues so crews know when hardware attention is
needed.

Takeaway: Purposeful audio hardware plus software gating lets the kiosk
thrive amid sizzling grills and city rumble.

# # 11. Backend & External Integrations

*A collaborative hummingbird shares nectar across the wider grove.*

The orchestrator already owns REST hooks for orders, queue tickets, and
metrics; optional integrations can push confirmed carts to POS systems,
mirror inventory to ERP backends, or stream KPIs to a cloud dashboard.
Payment links via QR codes are live today, while deeper card
integration, loyalty identity, or central fleet management can layer in
through webhooks or gRPC once stability goals are met.

Takeaway: Clean APIs make it easy to graft the kiosk into existing
business tooling without endangering offline independence.

# # 12. Error Handling & Fallbacks

*A cautious hummingbird always knows the next branch to rest upon.*

Confidence lows and unmatched menu items flip the workflow into
clarification mode; repeated confusion yields touch-based prompts so
guests can finish manually. Technical issues---mic permissions,
signaling failures, model cold starts---surface as structured errors,
trigger fallback transports, and emit Prometheus counters for ops.
Legacy REST ordering remains fully supported until WebRTC metrics prove
the flock is safe to migrate.

Takeaway: Layered fallbacks turn unpredictable inputs into recoverable
detours instead of lost sales.

# # 13. Task Separation: Frontend vs Fluxibri Stack

*A coordinated hummingbird pair shares lift between wings and tail.*

Browsers handle capture, SDP negotiation, UI state, and audio playback;
the Pi backend executes VAD, STT, translation, parsing, cart mutation,
persistence, and TTS. Remote Fluxibri services can absorb heavy ML
workloads, yet the contract keeps the kiosk functional without them.
This separation simplifies updates: UI tweaks never require retraining
models, while backend ML upgrades deploy without altering the touch
experience.

Takeaway: Dividing sensory UX from ML cognition keeps releases agile and
failures contained.

# # 14. Test Strategy & Validation

*A meticulous hummingbird rehearses every loop before public flight.*

Unit tests cover parser mapping, VAD thresholds, and transcript event
ordering; integration suites exercise WebRTC streams with simulated
jitter, gRPC handlers, and legacy fallbacks. E2E tests on Pi hardware
measure latency (\<\~5 s for final confirmation), confirm multilingual
orders, and verify cart persistence. Load and soak tests ensure
hours-long service without leaks, while Prometheus metrics validate
performance baselines.

Takeaway: Layered testing---from logic to live audio---keeps regressions
grounded before they reach the kiosk.

# # 15. Roadmap & Post-MVP Extensions

*A visionary hummingbird plots new nectar routes beyond the first
bloom.*

Near-term priorities include integrated payments, richer analytics
dashboards, fleet management tooling, expanded language packs, and
smarter recommendation prompts. Later phases can explore LLM-assisted
upsell, CRM personalization, or remote inference hubs once reliability
is proven. All expansions retain offline-first safeguards, ensuring
kiosks continue serving even when wide-area links wobble.

Takeaway: Iterating from solid MVP foundations lets the flock introduce
advanced capabilities without sacrificing resilience.
