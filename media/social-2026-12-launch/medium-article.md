# Medium Syndication Edition — Fluxibri Launch Essay

> **Medium Publishing Checklist**
> - **Title:** When Your AI Follows the Sun: Building a Local, Solar-Aware Inference Fleet
> - **Subtitle:** Why we built Fluxibri — an open-source, fail-closed Rust & Lean 4 inference layer for heterogeneous home hardware and real rooftop solar power.
> - **Canonical Link (Story Settings → Advanced Settings → Customize Canonical Link):** `https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/`
> - **Recommended Medium Topics (up to 5):** `Artificial Intelligence`, `Local AI`, `Rust`, `Solar Energy`, `Open Source`
> - **Images to upload from `docs/assets/blog/`:**
>   1. `fluxibri-vision-hero.png` (Cover image)
>   2. `fluxibri-solar-day-decisions.png`
>   3. `fluxibri-powergate-verdict.png`
>   4. `fluxibri-fleet-benchmarks.png`

---

# When Your AI Follows the Sun: Building a Local, Solar-Aware Inference Fleet

### Why local AI needs an energy and hardware contract — not a silent cloud fallback or a lowest-common-denominator cluster.

*(Upload image: `docs/assets/blog/fluxibri-vision-hero.png` — Caption: "Fluxibri routes OpenAI, voice, media, and multi-agent requests through Powergate (:8091), matching live solar surplus against 6 native nodes: RX 7900 XT ROCm, Mac M2 Pro MLX/Metal, ThinkPad T14s Hexagon NPU, Jetson Orin Nano CUDA, and dual Raspberry Pi 5 boards.")*

Most AI software assumes two things that stop being true the moment you run models in your own home: **infinite power** and **uniform hardware**.

In a cloud data center, every prompt hits an always-on rack that hides its wattage behind a per-token invoice. At home — especially in a solar-powered household — neither energy nor compute is flat.

At 08:00, rooftop photovoltaics might barely cover morning coffee and a 20-watt edge model. At 12:30, the roof is exporting over a kilowatt of free surplus — enough to wake a 12-billion-parameter multimodal workstation model, synthesize speech across the living room, render pixel art or Blender 3D assets, and chew through a queued research dossier. By 21:00, solar production is zero, the household battery is guarding overnight baseload, and batch compute should wait for sunrise.

And the computers in a real home or studio are never identical rack blades. You might have an Apple Silicon Mac on your desk, an NVIDIA Jetson tucked near a shelf, a Snapdragon laptop whose Hexagon NPU sips single-digit watts, and a Raspberry Pi 5 handling microphones, speakers, and camera vision.

**Fluxibri** is an open-source (MIT) inference layer built to turn that uneven solar power and mixed hardware into **one predictable, auditable local contract**.

---

## Energy as a First-Class Inference Input

Local model servers like Ollama, `llama.cpp`, and MLX are great at loading weights and serving tokens. Home automation platforms like Home Assistant are great at reading inverters and switching appliances.

Between them sits an architectural gap: **deciding whether a model request can run right now, which local machine should take it, how many tokens it can afford, and how long-running work pauses and resumes when a cloud passes over your roof.**

Fluxibri is built around four sharp commitments:

1. **Energy is a first-class input.** The exact same prompt can be admitted immediately at midday, routed to a low-draw NPU or edge GPU in late afternoon, deferred to a sunnier window if it is background batch work, or refused when meter telemetry goes stale.
2. **Heterogeneity is normal.** An Apple Silicon Mac running Unsloth Core MLX, a Jetson Orin Nano running CUDA `llama.cpp`, a ThinkPad T14s running Snapdragon Hexagon NPU sessions, and a Raspberry Pi 5 running an Axera NPU plus split ASR/TTS each contribute through their **native** runtimes.
3. **Fail closed, degrade explicitly.** There is **no silent cloud fallback**, no hidden queue pretending to be real-time, and no unannounced downgrade when a caller sets a quality floor (`X-Required-Tier: large`). When the house cannot afford a request, Fluxibri returns an explicit HTTP `503` or `429` with a clear reason and `Retry-After` guidance.
4. **Proofs and measurements over hype.** Admission rules, dynamic multi-node scheduling, context packing, swarm state machines, and artifact rollbacks are formally proved in **Lean 4** and checked against live Rust and Python code.

*(Upload image: `docs/assets/blog/fluxibri-solar-day-decisions.png` — Caption: "How Powergate adapts model tiers, voice grants, and durable background queues across a 24-hour household solar curve.")*

---

## One Authority: Inside Powergate (`:8091`)

At the center of Fluxibri sits **Powergate**, a small, loopback-only OpenAI-compatible gateway. In production it runs as a locked-dependency Rust binary (`fluxibri-gate --production`), paired with a zero-dependency Python standard-library reference implementation kept in bit-for-bit contract parity for instant rollback.

```text
Solar + Battery JSON (/energy) ──┐
                                 ▼
Clients (OpenAI / ACP / MCP) ──► Powergate (:8091, Rust Authority)
                                 ├─► Admitted ──► Mac M2 Pro (Unsloth Core MLX + MFLUX)
                                 ├─► Admitted ──► Jetson Orin Nano (CUDA 2x 20K slots)
                                 ├─► Admitted ──► ThinkPad T14s (Hexagon NPU / 35B MoE)
                                 ├─► Admitted ──► Raspberry Pi 5 (AX8850 Vision + ASR/TTS)
                                 └─► Refused  ──► HTTP 503 / 429 + Reason + Retry-After
```

Powergate never asks clients to guess why something ran or waited. Querying `GET /power` during low afternoon sun (`182.7 W` net surplus) shows the live split across capabilities:

- **Interactive text** (`qwen3.5-4b` small tier, `512` token grant): **allowed** — 183 W easily covers a 20 W edge GPU turn.
- **Single vision turn** (`150 W` threshold): **allowed**.
- **Continuous voice session** (`300 W` threshold): **refused** (`insufficient_surplus`, `retry_after_s: 120`).
- **Background batch queue** (`900 W` threshold): **deferred** (`background job waits for batch surplus`, `retry_after_s: 900`) so batch jobs never drain the household battery.

*(Upload image: `docs/assets/blog/fluxibri-powergate-verdict.png` — Caption: "Live JSON verdicts from the production Rust Powergate at 182.7 W surplus alongside explainable decision logs and Lean 4 verification suites.")*

Under the hood, three details keep the fleet responsive without wasting idle power:

- **0.44-0.55 MiB Rust standby proxies + read-only `WarmProbe`:** Heavy backends sleep behind `fluxibri-on-demand` (invoked seamlessly via `workers/on_demand.py`). Each standby port occupies **0.44–0.55 MiB** (static musl Linux) or **0.6–1.7 MiB** (macOS) (11× smaller than a 19.3 MiB Python interpreter) and answers `/healthz` in **0.20 ms** without waking model weights. Powergate prefers already-warm nodes for single requests and spills parallel swarm waves onto sleeping boards only when resident slots fill up.
- **Worker-counted context budgets:** Rough character heuristics miscount dense tables and non-English text by 2–3×. Powergate queries the reserved worker's actual token counter, fits `X-Power-Tokens` to remaining room, or reroutes to a wider peer before silent truncation can happen.
- **Voice I/O yield & image exclusivity:** When a Raspberry Pi is carrying live speech audio or a Mac is rendering an image, co-located burst text lanes yield automatically so voice never stutters and unified memory never swaps.

---

## Beyond Chat: Voice, Media, Swarms, and Durable Work

Because Fluxibri enforces clean HTTP contracts at the seams rather than locking everything into one monolith, a home fleet can compose very different workloads:

- **Split-device local voice (`fluxibri voice`):** A Raspberry Pi 5 handles Vosk speech recognition and `sanoTTS` (`0.524 s`) or Phonon speech synthesis in the living room, while Powergate leases energy-bounded grants and routes language turns to Jetson CUDA (**17.8 tok/s**, `0.43 s` warm TTFT), Mac MLX (**22.9 tok/s**, `0.37 s` TTFT) / `SmolSwarm-9B` Metal (**26.3 tok/s**, `0.13 s` TTFT), or the new `fluxibri-server` RX 7900 XT ROCm (**45.8 tok/s**, `94 ms` warm TTFT, ~6 W idle).
- **Snapdragon Hexagon NPU acceleration:** A ThinkPad T14s runs `Qwen 3.5 4B` (3-HTP, **11.0 tok/s** baseline) and `Qwen 3.5 9B` (4-HTP, **6.8 tok/s**) on Hexagon HTP v73, waking `Qwen4-35B-A3B` CPU MoE (**12.9 tok/s** baseline) on demand with automatic idle sibling handoff.
- **Local creative & 3D pipelines:** MFLUX Apple Silicon image generation/editing (`:8094`), composable high-detail PxlTshirt pixel-art and RGBA cutouts (`0.436 s` for 2048×2048 on `:8096`), and Sand3D Blender GLB/PNG rendering inside an offline, zero-network container (`3.6 s` on `:8097`).
- **Solar-scheduled dossiers & recursive coding swarms:** Background dossiers and receipt comparisons checkpoint progress to disk across cloud transients. Multi-agent coding runs (`harness/swarm.py`) plan, implement in isolated Git worktrees via the `fleet` alias, verify, and extract lessons into reviewed local household memory.

*(Upload image: `docs/assets/blog/fluxibri-fleet-benchmarks.png` — Caption: "Live 2026-12-25 benchmarks across all 6 native nodes, including a 5-host concurrent swarm wave (96.6 tok/s combined decode, 0 errors) and bare-metal Rust control-plane footprints.")*

---

## Try the Solar Policy in 60 Seconds (No Model Downloads)

You don't need a solar inverter, four computers, or 20 GB of model weights to watch Powergate make decisions. With Git, Make, Python 3.9+, `curl`, and Cargo, run a compressed 24-hour simulated solar household day on loopback:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power | python3 -m json.tool
```

Watch `decision.allowed`, `decision.tier`, and `decision.reason` shift as the simulated sun rises, hits a midday cloud front, and settles into evening battery protection — then stop everything cleanly with `make down`.

- **Canonical essay & full documentation:** [mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/](https://mfahsold.github.io/fluxibri_core/blog/solar-aware-local-ai/)
- **GitHub repository (MIT):** [github.com/mfahsold/fluxibri_core](https://github.com/mfahsold/fluxibri_core)
