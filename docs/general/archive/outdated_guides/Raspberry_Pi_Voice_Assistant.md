---
title: Raspberry Pi Voice Assistant
summary: Assemble the open-source voice pipeline for Fluxibri on Raspberry Pi 5 hardware.
updated: 2027-05-09
---

*A nimble hummingbird fortifies its Pi-side nest.*

## Step 1 – Hardware And OS Prep
*A vigilant hummingbird tests every wire before take-off.*
Set up a Raspberry Pi 5 (8 GB RAM) with a 64-bit Linux distribution, wired Ethernet where possible, and a USB microphone plus speakers. Lock the system audio sample rate to 16 kHz mono to match the speech stack. Install build dependencies (`cmake`, `clang`, `portaudio19-dev`) so `whisper.cpp`, `llama.cpp`, and Piper can compile locally. Mount a shared model cache or ensure you have at least 6 GB free storage for voice assets.

## Step 2 – Wake Word Listener
*A patient hummingbird waits for the call “Flux”.*
Deploy a low-power wake-word daemon such as Picovoice Porcupine or the fully open-source rustpotter. Run it as a systemd service that streams brief audio buffers over a Unix socket once the chosen keyword fires. As a lightweight bridge, let the service `touch` a shared flag file every time it detects “Flux” and export `VOICE_WAKE_FILE=/run/fluxibri/wake.flag`. For example:

```bash
sudo install -d -m 755 /run/fluxibri
sudo touch /run/fluxibri/wake.flag
export VOICE_WAKE_FILE=/run/fluxibri/wake.flag
```

The voice worker watches this path, increments `voice_wake_events_total`, and records the activation timestamp so latency shows up in the CLI status and the TUI panel. Keep idle CPU usage under 5 % by pausing the downstream capture logic until the file flips.

## Step 3 – Speech-To-Text Stage
*A focused hummingbird decodes breezes into text.*
Compile `whisper.cpp` with ARM NEON optimisations and fetch the `ggml-base-q5_1.bin` weights for a balanced accuracy/speed mix. On the Pi 5 the base model transcribes short commands in ~2 s, while Tiny trades accuracy for sub-second latency. Keep optional grammar files handy to bias results toward Fluxibri verbs. Granite-Speech 3.3 is a future upgrade: once a 4-bit build fits in memory you can swap binaries via the pipeline factory.

## Step 4 – Transcript Repair
*A gentle hummingbird smooths rough syllables.*
Run a compact correction model—either the same LLM used for dialog or a 3–4 B distilled variant—to score multiple Whisper hypotheses. Enable it with:

```bash
export VOICE_CORRECTOR=llm
export VOICE_CORRECTOR_MODEL_PATH=/opt/models/mistral-7b-instruct-v0.3.Q4_K_M.gguf
export VOICE_CORRECTOR_MAX_TOKENS=96
# Optional: tighten or expand the correction behavior
export VOICE_CORRECTOR_PROMPT="You are Fluxibri's transcript corrector."
```

`mistral-7b-instruct-v0.3.Q4_K_M` balances accuracy and a ≈3.9 GB footprint; it runs comfortably on the Pi 5 when paired with `WHISPER_THREADS=4`. For ultra-tight RAM budgets, swap in `gemma-2-2b-it-Q4_K_M.gguf` or another ≤3 B instruction model—just keep the file on a fast NVMe/USB 3 drive. Normalise numbers, expand shorthand, and flag uncertain phrases for confirmation. The repairer reduces background-noise slips and feeds a cleaner command string into the next stage.

## Step 5 – Command LLM And Tools
*A decisive hummingbird maps chirps to actions.*
Load a quantised 7–13 B parameter model with `llama.cpp` (Llama 2 7B, Mistral 7B, or Granite-3.3-Instruct) using `llama-run` or the existing `worker_micro` process. Provide a system prompt describing Fluxibri APIs and the markup schema (`<action>turn_on_light</action>`, JSON payloads, etc.). Hook the tool calls into Fluxibri via the orchestrator or local REST endpoints so actions like device control, calendar queries, or status lookups run without manual parsing.

## Step 6 – Text-To-Speech Reply
*A joyful hummingbird sings the answer back.*
Install Piper or Mimic 3 with a German or English voice pack; both run comfortably on the Pi 5 CPU. For quick smoke tests `espeak` remains available, though its robotic tone is best reserved for diagnostics. Feed optional style tags (e.g. `<happy>` or `<calm>`) alongside the text so the TTS output reflects dialog intent, and cache generated audio snippets for repeated confirmations.

## Step 7 – End-To-End Loop And UX
*A choreographing hummingbird keeps latency in rhythm.*
Wire the wake listener, STT worker, repairer, LLM, and TTS into a single pipeline script. Stream partial Whisper results to the UI, play an audible chime when the wake word fires, and surface confidence scores before executing high-impact actions. On the Pi 5 the goal is a 2–3 s round trip for short commands; profile each segment and trim buffer sizes or model context when latency climbs.

## Step 8 – Future Optimisations
*An inventive hummingbird sketches tomorrow’s duet.*
Track research on discrete speech tokens (Meta EnCodec, Microsoft VALL-E) to compress audio for faster streaming between services. Explore lightweight full-duplex strategies so the assistant can listen while speaking, and evaluate multimodal add-ons—camera frames, sensor data—once the Pi pipeline stabilises. Feed lessons back into the WebRTC realtime path to keep both modes aligned.

**Takeaway:** With a wake-word guard, Whisper-based transcription, LLM-powered intent parsing, and Piper replies, Fluxibri now speaks and listens entirely on a Raspberry Pi 5 using an open, swappable toolkit.
