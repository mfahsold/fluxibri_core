---
title: "When Your AI Follows the Sun: Building a Local, Solar-Aware Inference Fleet"
description: "Why we built Fluxibri — an open-source, fail-closed local inference layer that routes text, vision, voice, 3D, and multi-agent work across heterogeneous home hardware using live solar power and Lean 4 proofs."
updated: 2026-12-24
social_image: "assets/blog/fluxibri-vision-hero.png"
social_image_width: 1600
social_image_height: 900
social_image_alt: "Fluxibri architecture overview showing solar telemetry and open clients feeding Powergate (:8091), routing to Mac MLX, Jetson CUDA, Snapdragon Hexagon NPU, and Raspberry Pi 5 workers."
---

# When Your AI Follows the Sun: Building a Local, Solar-Aware Inference Fleet

*Why local AI needs an energy and hardware contract — not a silent cloud fallback or a lowest-common-denominator cluster.*

![Fluxibri architecture and product vision](../assets/blog/fluxibri-vision-hero.png)

Most AI software assumes two things that stop being true the moment you run models in your own home: **infinite power** and **uniform hardware**.

In a cloud data center, every prompt hits an always-on rack that hides its wattage behind a per-token invoice. At home — especially in a solar-powered household — neither energy nor compute is flat. At 08:00, rooftop photovoltaics might barely cover morning coffee and a 20-watt edge model. At 12:30, the roof is exporting over a kilowatt of free surplus — enough to wake a 12-billion-parameter multimodal workstation model, synthesize speech across the living room, render pixel art or Blender 3D assets, and chew through a queued research dossier. By 21:00, solar production is zero, the household battery is guarding overnight baseload, and batch compute should wait for sunrise.

And the computers in a real home or studio are never identical blades. You might have an Apple Silicon Mac on your desk, an NVIDIA Jetson tucked near a shelf, a Snapdragon laptop whose Hexagon NPU sips single-digit watts, and a Raspberry Pi 5 handling microphones, speakers, and camera vision.

**Fluxibri** exists to turn that uneven solar power and mixed hardware into **one predictable, auditable local contract**.

- **Canonical article URL:** <https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/>
- **Source code (MIT):** <https://github.com/mfahsold/fluxibri_core>

---

## 1. The Thesis: Energy as a First-Class Inference Input

Local model servers like Ollama, `llama.cpp`, and MLX are great at loading weights and serving tokens. Home automation platforms like Home Assistant are great at reading inverters and switching appliances. Between them sits an architectural gap: **deciding whether a model request can run right now, which local machine should take it, how many tokens it can afford, and how work pauses and resumes when the sky changes.**

Fluxibri is not another wrapper UI around cloud APIs, and its goal is not to hide the machines or pretend the biggest model is always available. Its thesis rests on four commitments:

1. **Energy is a first-class input.** The exact same prompt can be admitted immediately at midday, routed to a low-draw NPU or edge GPU in late afternoon, deferred to a sunnier window if it is background batch work, or refused when meter telemetry goes stale.
2. **Heterogeneity is normal.** An Apple Silicon Mac running Unsloth Core MLX, a Jetson Orin Nano running CUDA `llama.cpp`, a ThinkPad T14s running Snapdragon Hexagon NPU sessions, and a Raspberry Pi 5 running an Axera NPU plus split ASR/TTS each contribute through their **native** runtimes — never a lowest-common-denominator container layer.
3. **Fail closed, degrade explicitly.** There is **no silent cloud fallback**, no hidden background queue that pretends to be real-time, and no unannounced model downgrade when a caller declares a quality floor (`X-Required-Tier: large`). When the house cannot afford a request, Fluxibri returns a structured HTTP `503` or `429` with a machine-readable reason and `Retry-After` guidance.
4. **Evidence and proofs over enthusiasm.** Core admission, dynamic multi-node scheduling, context-window packing, swarm coordination, tool authorization, and artifact rollback rules are formally proved in **Lean 4** and checked against the live implementations. Every benchmark in the repository names its host, model pack, context window, warm/cold state, and power source.

![A day in a solar-aware AI household](../assets/blog/fluxibri-solar-day-decisions.png)

---

## 2. One Authority: How Powergate Works

At the center of Fluxibri sits **Powergate** (`:8091`), a small, loopback-only OpenAI-compatible gateway. In production it runs as a locked-dependency Rust binary (`fluxibri-gate --production` in `rust-gate/`), paired with a zero-dependency Python standard-library reference implementation (`powergate/`) kept in bit-for-bit contract parity for instant rollback.

Every request — whether it comes from the terminal (`fluxibri`), the native macOS menu-bar app, a voice session, an editor over ACP, or a multi-agent coding swarm — passes through the same sequence:

```mermaid
flowchart LR
    Solar["Solar + Battery Meter\n(/energy JSON)"] --> Gate["Powergate :8091\n(Rust Authority)"]
    Client["Client / Voice / Swarm\n(OpenAI HTTP, ACP, MCP)"] --> Gate
    Gate -->|"1. Energy & Wh Ledger"| Policy["Interactive vs.\nBackground Policy"]
    Policy -->|"2. Lean 4 Scheduler\n+ Read-Only WarmProbe"| Mac["Mac M2 Pro (MLX)\nGemma 4 12B + MFLUX"]
    Policy -->|"Low-draw / Fast stream"| Jetson["Jetson Orin Nano (CUDA)\nGemma 4 E2B (2x 20K)"]
    Policy -->|"NPU / On-Demand MoE"| T14s["ThinkPad T14s (Hexagon)\nLFM3 1.7B / Qwen3 8B"]
    Policy -->|"Split Audio & Edge Vision"| Pi["Raspberry Pi 5\nAX8850 NPU + ASR/TTS"]
    Policy -.->|"Deficit or Stale Telemetry"| Refuse["Explicit 503 / 429\nReason + Retry-After"]
```

### Live verdicts you can inspect

Powergate never asks clients to guess why something ran or waited. Querying `GET /power` during low afternoon sun (`182.7 W` net surplus) shows the exact split across capabilities:

- **Interactive text** (`gemma4-e2b` small tier, `512` token grant): **allowed** — 183 W easily covers a 20 W edge GPU turn.
- **Single vision turn** (`150 W` threshold): **allowed**.
- **Continuous voice session** (`300 W` threshold): **refused** (`insufficient_surplus`, `retry_after_s: 120`).
- **Background batch queue** (`GET /power?class=background`, `900 W` threshold): **deferred** (`background job waits for batch surplus`, `retry_after_s: 900`) so batch jobs never drain the household battery.

![Captured Powergate JSON verdicts and Lean verification output](../assets/blog/fluxibri-powergate-verdict.png)

### Dynamic pools, real warm state, and worker-counted context

Static routing tables break down as soon as devices sleep or run concurrent tasks. Powergate's dynamic routing layer solves three subtle problems that usually bite local setups:

- **Read-only `WarmProbe` + 1.7 MiB Rust standby proxies:** Heavy workers sleep behind `workers/on_demand.py`, which hands off in-place via `os.execv` to `fluxibri-on-demand` — a 428 KiB Rust binary occupying just **1.7 MiB of idle RAM** per port (down from 19.3 MiB in Python). Powergate probes `/healthz` in ~0.20 ms without waking sleeping weights, preferring already-warm boards for single turns and spilling parallel swarm waves onto sleeping nodes only when resident slots fill up.
- **Exact context-window fitting:** Character-per-token heuristics regularly miscount dense tables or German prose by 2–3×. Before forwarding a chat request to a bounded slot, Powergate queries the worker's native token counter, caps completion room via `X-Power-Tokens`, or transparently reroutes to a wider eligible peer before truncation can happen.
- **Voice I/O yield & image exclusivity:** When an active voice grant is using a Raspberry Pi's audio pipeline or a Mac is rendering a local image, co-located burst workers yield automatically so speech never stutters and unified memory never thrashes into swap.

---

## 3. A Swarm of Native Workers — Not Just Text Chat

Because Powergate enforces contracts at the HTTP seam rather than forcing every model into one Python process, a household fleet can compose specialized local capabilities cleanly:

| Node & Accelerator | Runtime | Reference Workloads | Measured Highlight |
|---|---|---|---|
| **Apple Silicon Mac** (M2 Pro 16 GB) | Unsloth Core MLX + MFLUX | Unified `gemma-4-12B-it-4bit` text + vision (`:8090`), MFLUX image generation/edits (`:8094`), Photo Booth | **0.61 s** first stream token; **5.85 s** vision turn; **6.1 MB** Rust gate RSS |
| **NVIDIA Jetson Orin Nano Super** (8 GB) | CUDA `llama-server` | `gemma-4-E2B` QAT (`:8080`, two 20K context slots), low-latency voice brain & tool calls | **0.095 s** first stream token; **~33 tok/s** warm decode |
| **ThinkPad T14s** (Snapdragon X Elite 32 GB) | Hexagon HTP v73 NPU + Oryon CPU | `LFM3-1.7B` NPU (`:8087`), 3-session `Qwen3-8B` NPU (`:8098`), on-demand `Qwen4-35B-A3B` CPU (`:8089`), Dust 3D source | **45.2 tok/s** NPU decode (~3,700 tok/s prefill); 8B & 35B on-demand lanes |
| **Raspberry Pi 5** (+ Axera AX8850 NPU) | AXCL NPU + CPU audio | YOLOv5s / MobileNetV2 vision (`:8082`), Vosk German ASR (`:8086`), `sanoTTS` / Phonon TTS (`:8186` / `:8185`) | **0.524 s** `sanoTTS` audio; **0.755 s** NPU vision; **1.22 s** ASR round trip |
| **Local Creative & 3D Workers** | Composable pipelines + isolated Docker | High-detail PxlTshirt pixel-art & RGBA cutouts (`:8096`), offline Blender Sand3D GLB/PNG export (`:8097`) | **0.436 s** 2048×2048 pixel-art + cutout; **3.6 s** locked-down GLB render |

![Measured fleet performance and Rust control-plane footprint](../assets/blog/fluxibri-fleet-benchmarks.png)

### Split-device voice (`fluxibri voice`)

Voice assistants usually force a binary choice: stream your living-room microphone to a cloud vendor, or buy a single expensive box to run ASR, LLM, and TTS together. Fluxibri splits the stages across the rooms and boards you already own. A Raspberry Pi 5 captures speech with Vosk and synthesizes replies with `sanoTTS` or Phonon, while Powergate leases time-bounded energy grants and routes language turns to the Jetson or Mac — adapting TTS quality tiers as solar surplus fluctuates.

### Durable background work, household memory, and recursive swarms

When work takes minutes or hours instead of seconds, Fluxibri makes durability explicit:

- **Solar scheduler (`harness/scheduler.py`):** Queued research dossiers, receipt comparisons (`fluxibri task --receipts`), and memory reviews wait for `GET /power?class=background` and a projected Theil–Sen solar window long enough to finish the step. If clouds roll in mid-dossier, progress is checkpointed to disk and resumed cleanly on the next grant.
- **Reviewed two-tier household memory:** Facts and episodes live locally in SQLite/JSONL. Nothing silently mutates long-term memory without an inspectable review proposal (`fluxibri memory review`).
- **Multi-agent coding swarms (`harness/swarm.py`):** A coordinator plans multi-file changes, parallel workers execute in isolated Git worktrees using the logical `fleet` alias, and a verifier signs off. Every model call rides Powergate: when power is tight, waiting agents consume zero model slots. After each run, lessons are extracted into bi-temporal memory and tested via contrastive prompt probes.
- **Local fine-tuning with proved rollback:** Opt-in session feedback exports clean training manifests (counts and SHA-256 hashes only), trains LoRA/QLoRA adapters on Unsloth MLX, exports GGUF for Jetson and Snapdragon nodes, and promotes weights only after passing contract checks — with automatic hash-verified rollback if qualification fails.

---

## 4. Why Formal Verification (Lean 4) and Rust Matter at Home

"Home lab" software often earns a reputation for fragility: a silent tensor mismatch, a runaway Python process eating 16 GB of swap, or a subtle scheduler bug that wakes three heavy models during a battery deficit.

We took the opposite engineering path:

- **Seven Lean 4 proof suites (`verification/`):** Admission policy (`Powergate.lean`), dynamic multi-node fleet dispatch (`FleetDispatch.lean`), token-budgeted memory packing (`MemoryPack.lean`), swarm state transitions (`Swarm.lean`), receipt checkpoints (`ReceiptWork.lean`), tool access (`ToolAccess.lean`), and artifact promotion/rollback (`ArtifactPromotion.lean`) are mathematically proved and continuously differential-tested against thousands of Python and Rust cases (`make verify-lean`).
- **Incremental Rust control plane with stdlib Python rollback:** Both the production gateway (`fluxibri-gate`, **6.1 MB RSS**, **3,768 req/s** on `/power`) and the standby worker proxy (`fluxibri-on-demand`, **1.7 MiB RSS**) are compiled with `--locked` Cargo manifests, loopback-only network guards, and redacted logs that never record prompts or private query strings. Yet the dependency-free Python stdlib implementations stay right next to them in the tree, tested by the exact same contract suites, so any operator can audit the logic in five minutes or roll back with a single environment variable.

---

## 5. Deliberate Limits: Where Fluxibri Fits (and Where It Doesn't)

Good systems name their boundaries:

- **Single always-on model?** If you have one desktop plugged into flat-rate grid power running one model, run `llama-server`, MLX, or Ollama directly. You don't need an energy gate.
- **Switching relays or heaters?** Use Home Assistant or your inverter's EMS. Fluxibri reads household energy telemetry to govern *compute*; it never actuates physical electrical loads.
- **Hard real-time SLAs or multi-tenant cloud?** Fluxibri is built for a household, studio, or small team that owns its hardware and prefers honest `503 Retry-After` pauses over cloud bills and data leaks.

---

## 6. Try the Solar Policy in 60 Seconds (No Model Downloads Required)

You don't need a rooftop inverter, a Jetson, or 20 GB of model weights to see Powergate think. With Git, Make, Python 3.9+, `curl`, and Cargo, you can run a compressed 24-hour simulated solar household day on loopback right now:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power | python3 -m json.tool
```

Watch `decision.allowed`, `decision.tier`, `decision.reason`, and `voice.allowed` shift as the simulated sun rises, hits a midday cloud front, and sets into evening battery protection — then stop everything cleanly with `make down`.

If you want your AI to respect your hardware, your privacy, and the sun on your roof:

- **Explore the docs & measurements:** [Start here](../index.md) · [Vision](../vision.md) · [Fleet benchmarks](../models.md) · [Architecture](../architecture.md)
- **Read or star the repository:** <https://github.com/mfahsold/fluxibri_core>
