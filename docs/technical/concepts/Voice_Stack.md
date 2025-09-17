---
title: Voice Stack
summary: Offline and realtime voice pipeline ideas
updated: 2027-05-09
---

*A cheerful hummingbird threads its song between silicon leaves.*

Fluxibri's voice features combine web-based WebRTC with local fallbacks. The realtime path streams audio through GPT‑4o using ephemeral tokens, as described in [WebRTC Realtime API](WebRTC_Realtime_API.md). When connectivity fails, we rely on local speech models so conversations continue offline.

## Pipeline sketch
*A curious hummingbird hovers above a modular chorus.*
The Raspberry Pi 5 friendly stack now layers an offline wake word, lightweight speech-to-text, LLM understanding, and text-to-speech. Each block stays open-source so the flock can run without cloud access while still matching the realtime WebRTC bridge when bandwidth is plentiful.

```mermaid
flowchart TD
  wake["Wake Word (Porcupine / rustpotter)"] --> mic["Audio Capture"]
  mic --> stt["STT (whisper.cpp Base / Granite-Speech)"]
  stt --> fix["LLM Transcript Repair"]
  fix --> brain["Command LLM (Llama 2 7B / Mistral 7B / Granite 3.3)"]
  brain --> action["Fluxibri Action Bridge"]
  action --> speak["TTS (Piper / Mimic 3)"]
  speak --> ear["Speakers"]
```

Each component can run on CPU-only Raspberry Pi 5 nodes with 8 GB RAM. GPU workers accelerate larger Granite or multiturn dialog models when available but are not required for the baseline. The [Raspberry Pi Voice Assistant guide](../guides/Raspberry_Pi_Voice_Assistant.md) dives into the hands-on wiring and tuning steps for this configuration.

## Wake word trigger
*A vigilant hummingbird twitches when the hive whispers “Flux”.*
To conserve CPU, a small wake-word daemon (Porcupine, Picovoice-free alternatives, or rustpotter) listens continuously for the activation phrase. When the keyword fires it streams buffered audio into the recorder and signals the rest of the stack. The detector now updates a shared `VOICE_WAKE_FILE` (for example `/run/fluxibri/wake.flag`), which the voice worker watches via `fsnotify`. Each touch updates Prometheus counters (`voice_wake_events_total`), a timestamp gauge, and feeds latency measurements back into the job payload—so operators can see how long it took between “Flux” and the spoken reply in both the CLI and the TUI. Future profiles can swap the file watcher for DBus or gRPC triggers by extending the new wake watcher factory.

## Speech-to-text core
*A focused hummingbird decodes the breeze into letters.*
The speech worker prefers the Whisper Base GGML model via `whisper.cpp`, balancing accuracy and 1.5–3 s latency per command on the Pi 5. Operators can swap to Whisper Tiny for faster demos or experiment with IBM Granite-Speech 3.3 once 4-bit quantisation keeps memory under the 8 GB ceiling by wiring an alternate transcriber into the pipeline factory. `WHISPER_ARGS` supports constrained grammars so the assistant favours Fluxibri verbs. Streaming mode feeds partial transcripts to keep replies snappy.

## Transcript repair
*A patient hummingbird smooths gusty notes into melody.*
Before routing commands, a compact LLM (often the same dialog model) checks the Whisper output against common intents. Enable the stage with `VOICE_CORRECTOR=llm` and either point `VOICE_CORRECTOR_MODEL_PATH` to a local GGUF or reuse `SMALL_MODEL_PATH`. The helper defaults to a focused prompt that keeps short commands terse; tune it via `VOICE_CORRECTOR_PROMPT` and raise `VOICE_CORRECTOR_MAX_TOKENS` (default `64`) when longer confirmations are useful. The repair step ingests multiple hypotheses, normalises numbers, and fixes homophones, cutting misheard tokens roughly in half on noisy recordings. When the repairer raises a confidence flag, the UI prompts the operator to confirm before executing sensitive automations.

## Command LLM and action router
*A decisive hummingbird maps every chirp to motion.*
Fluxibri's dialog brain now loads local 7–13 B parameter models through `llama.cpp` or GGUF runners. Prompts encode the supported devices and API tool schema so replies arrive as structured `<action>` tags or JSON payloads. The orchestrator parses those tags, calls internal services, and posts the result back into the conversation stream alongside confidence scores for audit trails.

## Text-to-speech responses
*A joyful hummingbird sings back with coloured tones.*
Responses flow through Piper or Mimic 3 for natural German and English voices. Each engine accepts optional style tags so the LLM can request calmer or brighter inflections. During prototyping, `espeak` remains available for zero-dependency builds; production Pi images bundle the Piper voice selected in `VOICE_TTS_VOICE` to keep synthesis under one second per sentence.

## Future tokens and duplex dreams
*An inventive hummingbird sketches tomorrow’s duet.*
The roadmap tracks discrete speech tokens (Meta EnCodec, VALL-E) to shrink bandwidth and make full duplex dialogue feasible. Once tokenisation stabilises, the same LLM can hear and speak simultaneously, eliminating wake-word gaps and enabling multimodal context like camera frames or sensor feeds.

**Takeaway:** A modular, open-source voice loop keeps our hummingbird conversing offline on Raspberry Pi 5 hardware while leaving room for realtime upgrades and richer dialog flows.
