<p align="left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/fluxibri-wordmark-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/fluxibri-wordmark-light.svg">
    <img alt="Fluxibri — Solar-Powered Local AI" src="docs/assets/brand/fluxibri-wordmark-light.svg" width="540">
  </picture>
</p>

# Fluxibri — Private Local AI That Follows Your Roof's Sun

Fluxibri turns the computers in your home into one private, solar-aware AI assistant and creative studio. Compute scales automatically with live photovoltaic generation and battery reserve — **zero cloud fallback, zero API subscriptions, and zero private data leaving your hardware**.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Overview](#how-it-works-at-home) ·
[Vision](docs/vision.md) ·
[Household Guide](docs/guide.md) ·
[Architecture](#architecture-and-fleet) ·
[Benchmarks](docs/benchmarks.md) ·
[Install](docs/install.md#workstation-macos-apple-silicon)

[![Rust Powergate](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-00f5be?style=flat-square&labelColor=071b29)](rust-gate/)
[![Live Swarm](https://img.shields.io/badge/Swarm%20c%3D6-19%2F24%20%C2%B7%209.46%20s%20%C2%B7%200%20err-ff6b9d?style=flat-square&labelColor=071b29)](docs/benchmarks.md)
[![Lean 4 Proofs](https://img.shields.io/badge/Lean%204-7%20verified%20suites-ffd166?style=flat-square&labelColor=071b29)](verification/)
[![Native Silicon](https://img.shields.io/badge/Silicon-ROCm%20%C2%B7%20MLX%20%C2%B7%20CUDA%20%C2%B7%20Hexagon%20%C2%B7%20AX8850-c084fc?style=flat-square&labelColor=071b29)](docs/models.md)
[![License: MIT](https://img.shields.io/badge/license-MIT-00e5ff?style=flat-square&labelColor=071b29)](LICENSE)

![Fluxibri — Solar-Aware Local AI Overview](docs/assets/blog/fluxibri-vision-hero.png)

---

## How It Works at Home

Cloud AI hides both its electricity draw and your private files in remote data centers. Typical self-hosted setups keep data local, yet pin heavy models in memory 24/7 even after sunset. **Fluxibri follows your home's real energy rhythm:**

- **Sunny hours (rooftop surplus):** Your full fleet unlocks — deep multimodal answers, **3-stage solar-burst swarms** with cross-family verification, spoken room-to-room voice, images, 3D, and cited research dossiers.
- **Passing clouds or evening:** Everyday turns route to quiet 5–20 W edge silicon while heavy background jobs pause cleanly at a saved checkpoint.
- **Low battery at night:** Fluxibri explains honestly why heavy work waits and when to retry — never silently escalating to a cloud API.

![How Fluxibri schedules AI across a 24-hour solar day](docs/assets/blog/fluxibri-solar-day-decisions.png)

| Fact | In Everyday Use |
|---|---|
| **100% Local & Private** | Chats, photos, PDFs, Office files, voice audio, and notes stay on your hardware. Web access runs only when you explicitly ask. |
| **Solar- & Battery-Aware** | Reads live PV/load/battery meters — or runs a built-in simulated solar day with zero hardware setup. |
| **Honest Grounding** | Flags unverified links (`find_unverified_urls`) instead of presenting guessed URLs as facts, and shows live cold-start status (`GET /channels -> active`). |
| **One Mac to a Fleet** | Works standalone on Apple Silicon or pools Pi 5, Jetson, Snapdragon NPU, and ROCm GPU nodes behind one interface. |
| **Near-Zero Standby** | Models wake `on_demand` behind sub-megabyte Rust standby proxies (`0.44–1.7 MiB RSS`) and unload when idle. |
| **MIT Open Source** | No accounts, no monthly fees, no API keys, and zero external telemetry. |

### Everyday Capabilities

- **Ask, Read & Compare:** Native **macOS menu-bar app** (streaming progress, live cold-start status, `/clear`, Markdown/LaTeX, Copy/Share) and `fluxibri` CLI for photos, PDFs, Office docs, and receipt comparisons. [Guide](docs/guide.md)
- **Solar-Burst Research & Living Notebooks:** When solar surplus `>= 500 W`, complex public research runs across heterogeneous models (`draft -> cross-family verify -> synth`, **3.6–10.6 s** vs **145.5 s** on NPU) and optionally exports to an external **EdgeEver** collaborative MCP notebook (`@fluxibri` comments, AGPL-isolated). [Optional EdgeEver setup](deploy/optional/edgeever/README.md)
- **Household Memory & Cited Dossiers:** Reviewable two-tier facts/episodes (`fluxibri memory review`) and multi-section web research dossiers that survive solar pauses. [Examples](docs/user-journey.md)
- **Fluxibri Voice:** Hands-free split ASR → LLM → TTS across rooms (`fluxibri voice`). [Talk to the house](docs/guide.md#talk-to-the-house)
- **Solar Task Queue & Creative Studio:** Queue reports, receipt checks, MFLUX images / Photo Booth (`/cheese`), 2048 px transparent print pixel-art, validated `.glb` 3D objects (`fluxibri 3d`), and offline 3D maps (`fluxibri map`). [Media pipelines](docs/pixelart-pipeline.md)

| Need | Best Tool |
|---|---|
| Private home AI across devices governed by solar & battery power | **Fluxibri** |
| Switching physical relays, heaters, or wallboxes | **Home Assistant** / inverter EMS *(Fluxibri governs compute only)* |
| Serving one model 24/7 on flat-rate grid power | **MLX / `llama-server` / Ollama** directly |

Full thesis and boundaries: [Vision & thesis](docs/vision.md).

---

## Architecture and Fleet

### 1. Control Plane & Single Decision Authority

1. **Powergate (`rust-gate/` on `:8091`) — Production Authority:** Single Rust binary (`fluxibri-gate --production`, **6.1 MB peak RSS / ~1.3 MiB idle**, zero cloud SDKs). Evaluates live telemetry with strict staleness guards and **fails closed** (`HTTP 503`/`429` + `Retry-After`). Keeps `interactive` and `background` (solar-only daily Wh ledger) separate, manages voice leases (`/v1/session*`), and exposes live `active` cold-start request state in `GET /channels`. Dependency-free Python `powergate/` stays in 100% parity (`make verify-rust`) for auditability and instant rollback.
2. **Dynamic Model-Pool Arbitration & Non-Waking `WarmProbe`:** Resolves `fleet`, `small`, `large`, `swarm`, `agent`, `quiet`, `vision:*`, and `image:*` via capability, tier `floor`, exact context token counting, `host_group` contention avoidance, EWMA latency, circuit breakers, Voice I/O yield, and a cached read-only `/healthz` `WarmProbe` (**1.4 ms median**, 0 false wakes).
3. **Bare-Metal Rust Standby Proxy (`workers/on-demand-rust/`):** **0.6–1.7 MiB RSS** on macOS arm64 and **0.44–0.55 MiB RSS** static `aarch64-unknown-linux-musl` on Linux arm64 (11–37× smaller than Python), with SSE/chunked streaming, idle process-group reaping, and `POST /_fluxibri/unload`.

### 2. Heterogeneous Native Silicon Fleet

| Node | Silicon & Runtime | Production Role |
|---|---|---|
| **GPU Server (`fluxibri-server`)** | ROCm 7.2.4 `llama.cpp` (`gfx1100`) | Ryzen 7 7800X3D + RX 7900 XT (20 GiB VRAM), `qwen3.5-9b-unimerge` Q8_0 (`:8088`, two 16K `q8_0` KV slots, ~6 W idle; `gemma-4-12B` rollback) |
| **Apple Silicon Mac** | Unsloth Core MLX, Metal `llama.cpp`, MFLUX, XPixel, Docker Sand3D | Unified `Gemma 4 12B` text + vision (`:8090`), `SmolSwarm-9B` (`:8095`), images (`:8094`), pixel-art (`:8096`), isolated Blender 3D (`:8097`), `fluxibri-sessiond`, Powergate `:8091` |
| **NVIDIA Jetson Orin Nano** | CUDA `llama.cpp` | Low-watt text, voice brain & tools (`qwen3.5-2b-unimerge` Q8_0, `:8080`, two 8K `q8_0` KV slots, 20 W budget; `qwen3.5-4b` rollback) |
| **ThinkPad T14s (Snapdragon X Elite)** | Qualcomm Hexagon HTP v73 NPU + Oryon CPU | 15 W NPU text (`qwen3.5-4b` `:8087`, `qwen3.5-9b` `:8098`), `Qwen4-35B-A3B` MoE (`:8089`) & Dust 9B (`:8096`) with idle handoff |
| **Raspberry Pi 5 (Edge I/O)** | Rust `fluxibri-ax-vision` + AX8850 NPU & CPU audio | 5 W single-turn vision (`:8082`), Vosk German ASR (`:8086`), adaptive sanoTTS / Phonon TTS (`:8186` / `:8185`) |
| **Raspberry Pi 5 (Worker)** | Tarkh v2.4.1 ARM64 | Dedicated 16 GiB speculative MoE node (`Qwen4-35B-A3B` + DFlash2, `:8191`, ~27 W burst) |

### 3. Solar-Burst Swarm, Telemetry & Skill Evaluation

- **3-Stage Solar-Burst Swarm (`harness/burst_swarm.py`):** Activates automatically on `surplus_w >= 500 W` with `>= 2` healthy text workers `> 4B`, `floor="large"`, and public `web_search` allowed (never on private context or writes). Uses thread-safe parallel search (`SourceCollector`), `host_group`-aware worker ordering (`rocm` draft → cross-family `text:gemma-4-12B` verifier → `rocm` synth), optional **EdgeEver** MCP workspace export (`fluxibri/edgeever_bridge.py`), and a native macOS `WKWebView` **More → Workspace (EdgeEver)…** window in `Fluxibri.app` with **Kommentare abarbeiten**.
- **Prompt-Free Telemetry (`fluxibri/routing_evidence.py`, `scripts/stats.py`):** `ask.py` logs bounded, zero-PII `ask.done` events (`~/.fluxibri/state/ask-events.jsonl`, opt-out `FLUXIBRI_ASK_LOG=0`) capturing `served_channel`, `elapsed_ms`, `swarm_burst`, `unverified_urls_count`, and `workspace_note`. `scripts/stats.py` merges voice + ask logs with Powergate stats and live `/channels`.
- **Upgraded Skill Eval (`harness/skill_eval.py`):** Runs offline reference/NOP contracts and gated model trials with `find_unverified_urls()` hallucination rejection, best-effort `estimated_energy_wh` from live `draw_w` (strictly separate from metered `energy_wh: null`), `with_skill` vs `without_skill` pass-rate deltas, and `--out` / `--pretty` report export.
- **Pareto Model Hygiene (`fluxibri/model_selector.py`):** Ranks candidates across quality (Empirical Bayes + Wilson 95 % LCB), latency, and `Wh/req` with `--emit-pools`.

### 4. Formal Verification (7 Lean 4 Suites in `verification/`)

All core invariants are formally proved and parity-checked against Python and Rust (`make verify-lean`):
`Powergate.lean` (1,130 cases) · `FleetDispatch.lean` (528 dynamic multi-node cases) · `Memory.lean` (6,943 cases) · `Swarm.lean` (3,456 cases) · `ReceiptWork.lean` (256 cases) · `ToolAccess.lean` (640 cases) · `ArtifactPromotion.lean` (144 cases).

### 5. Measured Production Benchmarks

Measured on the live six-node fleet (2026-12-25, simulated solar plant, competing Mac workers unloaded on 16 GiB workstation):

![Measured fleet and Rust control-plane benchmarks](docs/assets/blog/fluxibri-fleet-benchmarks.png)

| Subsystem / Node | Measured Result |
|---|---|
| **Rust Powergate (`fluxibri-gate`, `:8091`)** | **6.1 MB peak RSS** (vs 26.1 MB Python); `/power` **3,768 rps**, `/channels` **3,047 rps** (0 err) |
| **Rust Standby Proxy (`fluxibri-on-demand`)** | **0.6–1.7 MiB RSS** (macOS) / **0.44–0.55 MiB** (static Linux arm64); `WarmProbe` **1.4 ms median** |
| **3-Stage Solar-Burst Swarm (`ask.py`)** | `rocm` draft/synth **3.6–10.6 s** (vs **145.5 s** `t14s-npu:9b`), cross-family `text:gemma-4-12B` verify |
| **`fluxibri-server` — Uni-Merge 9B Q8_0 (ROCm)** | **73.5 tok/s** decode / **3,038 tok/s** prefill; **18/24 (75 %)**, **0.52 s** p50, **0.0359 Wh/req**, ~6 W idle |
| **Mac M2 Pro — MLX & Metal (`16 GiB`)** | Gemma 4 12B **22.9 tok/s** (0.37 s TTFT, 5.85 s vision); `SmolSwarm-9B` **26.3 tok/s** (0.13 s TTFT) |
| **Jetson Orin Nano — Uni-Merge 2B Q8_0 (CUDA)** | **36.1 tok/s** decode / **1,479 tok/s** prefill; **15/24 (63 %)**, **1.47 s** p50, **0.0081 Wh/req** |
| **ThinkPad T14s — Hexagon NPU & CPU MoE** | `qwen3.5-4b` NPU **148.5 / 11.0 tok/s** (~15 W); `qwen3.5-9b` **93.1 / 6.8 tok/s** (0 leaks); `qwen4-35b-a3b` **12.9 tok/s** warm |
| **Raspberry Pi 5 — Edge I/O & Tarkh Worker** | AX8850 vision **0.75 s** (5 W); sanoTTS **0.524 s**; Vosk ASR **1.22 s**; Tarkh v2.4.1 `Qwen4-35B-A3B` **9.7 tok/s** (**19.2** burst) |
| **Live Swarm (`model: "swarm"`, `c=6`, 24 tasks)** | **19/24 (79 %)** in **9.46 s** (**5.17× speedup**, p50 **1.51 s**, **0/24 errors**) |
| **Mac Media & 3D** | PxlTshirt 2048² RGBA **0.436 s**; MFLUX 1024² **52.7 s**; isolated Sand3D GLB + PNG **3.6 s** |

Full methodology & tables: [docs/benchmarks.md](docs/benchmarks.md) · [docs/models.md](docs/models.md) · [docs/resource-hotspots.md](docs/resource-hotspots.md).

### Try the Energy Policy Without Models

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. [Install guide](docs/install.md#workstation-macos-apple-silicon)

### Verification & Repository Map

```bash
make verify-local  # Python gate, harness, session, ACP, Rust parity, links, ports
make verify-lean   # All 7 Lean 4 proof suites + parity checkers
make doctor        # Live health across Powergate, sessiond, scheduler, fleet channels
python3 scripts/stats.py --since 24h
python3 harness/skill_eval.py --pretty
```

| Path | Responsibility |
|---|---|
| `rust-gate/`, `powergate/` | Production Rust Powergate (`:8091`) & dependency-free Python parity fallback |
| `workers/on-demand-rust/`, `workers/` | Rust standby proxy, `fluxibri-ax-vision`, and native MLX/Metal/MFLUX/XPixel/Sand3D/TTS workers |
| `fluxibri/` | `fluxibri-sessiond`, turn planning, `routing_evidence.py`, `answer_sources.py`, `edgeever_bridge.py`, `model_selector.py` |
| `harness/` | `ask.py`, `burst_swarm.py`, `skill_eval.py`, two-tier memory, solar scheduler, Git-worktree coding swarm |
| `voice/`, `app/`, `clients/control/`, `bridges/` | Split ASR→LLM→TTS, native macOS menu-bar app, Rust MCP server, ACP editor bridge |
| `deploy/optional/edgeever/` | External `AGPL-3.0` Docker Compose profile for optional living notebooks (no AGPL code in repo) |
| `verification/`, `docs/` | Lean 4 proofs & GitHub Pages documentation (MkDocs Material, melty-light pop-neon theme) |

### License

Fluxibri's core runtime is **MIT-licensed**. Optional external services (e.g. EdgeEver `AGPL-3.0`) and third-party model weights keep their own licenses. [LICENSE](LICENSE) · [docs/licenses.md](docs/licenses.md) · [CHANGELOG.md](CHANGELOG.md)
