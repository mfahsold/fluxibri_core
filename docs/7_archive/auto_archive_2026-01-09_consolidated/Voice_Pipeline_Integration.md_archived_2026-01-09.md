---
title: "# Overview"
updated: 2026-01-09
---

*A bright trill threads speech into action.*

# # Overview

*One Pi, many melodies, no cloud.*

-   Offline-first voice: Capture → STT (Whisper.cpp) → optional
    Translate (Argos/LibreTranslate) → Parse (grammar-first) → optional
    LLM fallback → optional TTS (Piper).
-   Kiosk UX: push-to-talk, live transcript, order cart; mobile queue
    via SSE. SQLite persists orders and KPIs locally.
-   Resilience: Each stage can stub/skip when assets are missing; logs
    and `/metrics` expose latency and confidence.

Takeaway: Keep latency low and control local---voice stays usable
without Internet.

# # Encapsulation

*Domain words perch outside the core.*

-   Extract foodtruck lexicons (tokens, quantities, aliases) into
    data/config so core parsing stays domain-agnostic.
-   Treat kiosk UI as a plug-in module with replaceable assets and
    flows; keep backend interfaces stable.

Takeaway: Separate "voice engine" from "menu domain" to reuse the
pipeline in new verticals.

# # gRPC API

*Clear calls bind hummingbirds in flight.*

-   Service: `VoiceService` with `TranscribeAudio`, `SynthesizeSpeech`,
    `ProcessVoiceOrder`, `Health`.
-   Proto: `proto/fluxibri/voice/voice.proto` (Go package `voicepb`).
-   Messages: `AudioBlob` (WAV/LINEAR16), transcript + confidence,
    structured `OrderItem`, status flags.

Takeaway: Stable gRPC makes the voice unit swappable and scalable.

# # Phased Plan

*Short hops, steady gains.*

1)  Modularize domain
    - Move hardcoded food tokens and quantities to config/tables; add
        loader.
2)  Add gRPC server (Go)
    - Wrap existing REST flow; share model loaders; expose `/metrics`.
3)  K3s packaging
    - Helm/Kustomize manifests for orchestrator, voice, retriever,
        Redis; mount FluxShare (`/mnt/fluxibri-models`).
4)  Orchestrator routing
    - Handle `QueueVoice` with confidence-based grammar→LLM fallback;
        Honey Badger budget gating.
5)  Preload models
    - Script that fetches Whisper GGML/GGUF, Piper voices, Argos packs
        with checksums.
6)  Rollout and retire
    - Switch default to gRPC; keep REST behind flag; refine TUI ops
        and health.

Takeaway: Start with a working CPU-first voice service on Pi 5; layer
scheduling and kiosk extraction next.
