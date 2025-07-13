---
title: Voice Stack
summary: Offline and realtime voice pipeline ideas
updated: 2026-12-13
---

*A cheerful hummingbird sings across airwaves and wires.*

Fluxibri's voice features combine web-based WebRTC with local fallbacks. The realtime path streams audio through GPT‑4o using ephemeral tokens, as described in [WebRTC Realtime API](WebRTC_Realtime_API.md). When connectivity fails, we rely on local speech models so conversations continue offline.

## Pipeline sketch

```mermaid
flowchart TD
  mic["Microphone"] --> stt["Whisper or Riva STT"]
  stt --> llm["LLM via orchestrator"]
  llm --> tts["Bark/Piper TTS"]
  tts --> speaker["Speaker"]
```

Each component can run on CPU-only nodes. GPU nodes speed up the STT and TTS stages when power is ample.

**Takeaway:** A modular voice stack keeps chat fluent even without the cloud.
