[![Fluxibri — Local AI at the rhythm of your sun · fast, private, yours](docs/assets/brand/fluxibri-banner.svg)](https://mfahsold.github.io/fluxibri_core/)

[![Rust Powergate](https://img.shields.io/badge/Powergate-Rust%20%2B%20Python%20parity-ff2bd6?style=flat-square&labelColor=0a0518)](rust-gate/)
[![Live Swarm](https://img.shields.io/badge/Swarm%20c%3D6-19%2F24%20%C2%B7%209.46%20s%20%C2%B7%200%20err-ff6a00?style=flat-square&labelColor=0a0518)](docs/benchmarks.md)
[![18 Tools](https://img.shields.io/badge/Tools-18%20harmonized%20%C2%B7%204%20skills-fff200?style=flat-square&labelColor=0a0518)](fluxibri/tools.json)
[![Lean 4 Proofs](https://img.shields.io/badge/Lean%204-7%20verified%20suites-c6ff00?style=flat-square&labelColor=0a0518)](verification/)
[![Native Silicon](https://img.shields.io/badge/Silicon-ROCm%20%C2%B7%20MLX%20%C2%B7%20CUDA%20%C2%B7%20Hexagon%20%C2%B7%20AX8850-00f0ff?style=flat-square&labelColor=0a0518)](docs/models.md)
[![License: MIT](https://img.shields.io/badge/license-MIT-8a2bff?style=flat-square&labelColor=0a0518)](LICENSE)

# Fluxibri — Private Local AI That Follows Your Roof's Sun

**Local AI at the rhythm of your sun — fast, private, and completely yours.** Fluxibri pools the computers you already own into one personal AI assistant, voice companion, creative studio, and research swarm that scales effortlessly with live rooftop solar generation and battery reserve — keeping every file, conversation, and creative tool strictly on your own hardware.

[Website & Docs](https://mfahsold.github.io/fluxibri_core/) ·
[Story & Essay](docs/blog/solar-aware-local-ai.md) ·
[How It Works](#how-it-works-at-home) ·
[18 Tools & EdgeEver](#harmonized-tools-skills-living-notebooks) ·
[Architecture](#architecture-and-fleet) ·
[Benchmarks](#5-measured-production-benchmarks) ·
[Install](docs/install.md#workstation-macos-apple-silicon)

![Fluxibri — Solar-Aware Local AI Overview](docs/assets/blog/fluxibri-vision-hero.png)

---

## How It Works at Home

Cloud AI hides both its electricity draw and your private files in remote data centers. Typical self-hosted setups keep data local, yet pin heavy models in memory 24/7 even after sunset. **Fluxibri follows your home's real energy rhythm:**

- **Sunny hours (rooftop surplus):** Your full fleet unlocks — deep multimodal answers, **3-stage solar-burst swarms** with cross-family verification, spoken room-to-room voice, local images, 3D models, document exports, and cited research dossiers.
- **Passing clouds or evening:** Everyday turns route to quiet 5–20 W edge silicon while heavy background jobs pause cleanly at a saved checkpoint.
- **Low battery at night:** Fluxibri explains honestly why heavy work waits and when to retry — never silently escalating to a cloud API.

![How Fluxibri schedules AI across a 24-hour solar day](docs/assets/blog/fluxibri-solar-day-decisions.png)

| Fact | In Everyday Use |
|---|---|
| **100% Local & Private** | Chats, photos, PDFs, Office files, voice audio, notes, and exports stay on your hardware. Web access runs only when you explicitly ask. |
| **Solar- & Battery-Aware** | Reads live PV/load/battery meters — or runs a built-in simulated solar day with zero hardware setup. |
| **Honest Grounding** | Flags unverified links (`find_unverified_urls`), rejects unbacked write claims via shared `find_unbacked_work_claims()` (Ask, Voice, and skill eval), and exposes live cold-start state (`GET /channels -> active`). |
| **One Mac to a Fleet** | Works standalone on Apple Silicon or pools Pi 5, Jetson, Snapdragon NPU, and ROCm GPU nodes behind one local interface. |
| **Near-Zero Standby** | Models wake `on_demand` behind sub-megabyte Rust standby proxies (`0.44–1.7 MiB RSS`) and unload automatically when idle. |
| **MIT Open Source** | No accounts, no monthly fees, no API keys, and zero external telemetry. Optional EdgeEver (`AGPL-3.0`) runs strictly externally over HTTP/MCP. |

### Everyday Capabilities

- **Ask, Read & Compare:** Native **macOS menu-bar app** (streaming progress, live cold-start status, `/clear`, Markdown/LaTeX, per-bubble Copy/Share) and `fluxibri` CLI for photos, PDFs, Office docs, and receipt comparisons. [Guide](docs/guide.md)
- **Solar-Burst Research:** When solar surplus `>= 500 W`, complex public lookups run across heterogeneous models (`draft -> cross-family verify -> synth`, **3.6–10.6 s** draft/synth vs **145.5 s** on NPU) with parallel source collection. [Capabilities](docs/features.md)
- **Living Notebooks (EdgeEver):** Optional self-hosted **EdgeEver** workspace (`AGPL-3.0`, external Docker) docked **side by side** right next to `Fluxibri.app` with Light/Dark theme sync, Keychain login copy, `@fluxibri:` comment resolution, and automatic mirroring of dossiers, images, and 3D assets. [Setup](deploy/optional/edgeever/README.md)
- **Household Memory & Cited Dossiers:** Reviewable two-tier facts/episodes (`fluxibri memory review`, OKF 0.3 Vault export) and checkpointed multi-section dossiers (configurable up to 200,000 words / 256 sections) that survive solar pauses. [Examples](docs/user-journey.md)
- **Local Document Export:** Turn household notes or structured JSON straight into **`docx`, `odt`, `rtf`, `html`, `pdf`, `xlsx`, `csv`, `svg`, or `drawio`** — zero cloud upload, zero model call.
- **Fluxibri Voice:** Hands-free split ASR → LLM → TTS across rooms (`fluxibri voice`) with adaptive speech tiers (`Economy` vs. `Quality`) and shared workspace awareness. [Talk to the house](docs/guide.md#talk-to-the-house)
- **Solar Task Queue & Creative Studio:** Queue reports, receipt checks, MFLUX images / Photo Booth (`/cheese`), 2048 px transparent print pixel-art (**0.436 s**), validated `.glb` 3D objects (`fluxibri 3d`, **3.6 s** isolated Blender), and offline 3D maps (`fluxibri map`). [Media pipelines](docs/pixelart-pipeline.md)

| Need | Best Tool |
|---|---|
| Private home AI across devices governed by solar & battery power | **Fluxibri** |
| Switching physical relays, heaters, or wallboxes | **Home Assistant** / inverter EMS *(Fluxibri governs compute only)* |
| Serving one model 24/7 on flat-rate grid power | **MLX / `llama-server` / Ollama** directly |

Full thesis and boundaries: [Vision & thesis](docs/vision.md) · [Essay: When Your AI Follows the Sun](docs/blog/solar-aware-local-ai.md).

---

## Harmonized Tools, Skills & Living Notebooks

Fluxibri exposes **18 harmonized tools** ([`fluxibri/tools.json`](fluxibri/tools.json)) and **4 workspace skills** (`.agents/skills/`) behind one strict authorization and routing contract (`60 s` Python bridge timeout / `62 s` TS socket timeout, `tool_budget = 4` for `list -> read -> write` chains, and explicit `large`-tier routing for web and workspace writes):

| Category | Tools | What Makes It Reliable |
|---|---|---|
| **Web, Weather & Public Research** | `web_search`, `web_fetch`, `weather_forecast`, `browser_open` | `weather_forecast` fetches structured BrightSky (DWD) / Open-Meteo forecasts with optional installation `location` config; `web_fetch` returns a compact `smart_digest` outline for long pages so follow-up reads target exact `section` slices; `find_unverified_urls()` flags guessed links. |
| **System & Time** | `current_time`, `power_status`, `system_status` | Live energy verdicts, model tiers, and fleet overview — sleeping on-demand nodes stay asleep. |
| **Memory & Local Notes** | `memory_save`, `memory_search`, `note_list`, `note_read`, `note_write`, `document_read` | Explicit disambiguation between local household notes (`~/.fluxibri/notes/`) and external EdgeEver memos; reviewable two-tier memory with `--memory-only` mode. |
| **Exports & Dossier Tuning** | `document_export`, `dossier_settings` | Local export across **9 formats** (`docx`, `odt`, `rtf`, `html`, `pdf`, `xlsx`, `csv`, `svg`, `drawio`) plus live swarm/dossier length tuning (`auto` / `swarm` / `sequential`). |
| **EdgeEver Workspace (MCP)** | `workspace_list`, `workspace_read`, `workspace_write` | Revision-safe writes (`expected_revision`), notebook whitelist, v2.43+ `contentMarkdown` parity, receipt IDs, and Ask→EdgeEver `large` routing — including modal writes (*"kannst du eine Notiz anlegen?"*) and short confirmations (*"ja gerne"*). |

**4 built-in skills (`.agents/skills/`):** `dossier-note` · `household-research` · `llm-wiki` · `solar-status`.

### Side-by-Side EdgeEver Workspace (`Fluxibri.app`)

- **Auto-docking & toolbar:** Opening **More → Workspace (EdgeEver)…** places EdgeEver directly beside `Fluxibri` (10 px gap, fits from 1280 px wide) with **`⇄ Fluxibri`**, **`↻`**, **`Login`** (macOS Keychain one-click password copy), **`URL`**, **`↗`**, and **`Kommentare`** (`⌘⇧R`).
- **Clean & readable out of the box:** Follows macOS Light/Dark appearance with high-contrast styling; `EDGE_EVER_LOCAL_DEMO_SEED=false` prevents cluttered sample notes on fresh installs. EdgeEver's own AI chat sidebar stays collapsed and hidden in the macOS Workspace, keeping Fluxibri's Ask/Voice chat as the single visible chat surface.
- **`@fluxibri` comment loop (SPA-safe & loop-free):** Write `- [ ] @fluxibri: shorten day 5` in any note and click **Kommentare**. Because EdgeEver's SPA keeps `window.location` at `/`, the bridge automatically scans the notebook (`process_notebook_comments()`), resolves via Powergate with `expectedRevision`, strips self-mentions to prevent reply loops, and enforces an honesty guard so unexecuted writes are never claimed.
- **Cross-capability mirroring:** Dossiers, MFLUX images (`workspace.export_image`), and validated Sand3D models (preview + `.glb` + `source.py`) can mirror cleanly into EdgeEver; Ask and Voice share live workspace awareness (`workspace_system_note()`).

---

## Architecture and Fleet

### 1. Control Plane & Single Decision Authority

1. **Powergate (`rust-gate/` on `:8091`) — Production Authority:** Single Rust binary (`fluxibri-gate --production`, **6.1 MB peak RSS / ~1.3 MiB idle**, zero cloud SDKs). Evaluates live telemetry with strict staleness guards and **fails closed** (`HTTP 503`/`429` + `Retry-After`). Separates `interactive` and `background` (solar-only daily Wh ledger), manages voice leases (`/v1/session*`), and exposes live `active` cold-start state in `GET /channels`. Dependency-free Python `powergate/` stays in 100% parity (`make verify-rust`) for auditability and instant rollback.
2. **Dynamic Model-Pool Arbitration & Non-Waking `WarmProbe`:** Resolves `fleet`, `small`, `large`, `swarm`, `agent`, `quiet`, `vision:*`, and `image:*` via capability, tier `floor`, exact context token counting, `host_group` contention avoidance, EWMA latency, circuit breakers, Voice I/O yield, and a cached read-only `/healthz` `WarmProbe` (**1.4 ms median**, 0 false wakes).
3. **Bare-Metal Rust Standby Proxy (`workers/on-demand-rust/`):** **0.6–1.7 MiB RSS** on macOS arm64 and **0.44–0.55 MiB RSS** static `aarch64-unknown-linux-musl` on Linux arm64 (11–37× smaller than Python), with SSE/chunked streaming, idle process-group reaping, and `POST /_fluxibri/unload`.

### 2. Heterogeneous Native Silicon Fleet

Fluxibri abstracts model onboarding behind Powergate's routing contract — bring or swap any local MLX, GGUF, CUDA, ROCm, or NPU model via capability aliases (`fleet`, `small`, `large`, `swarm`, `vision:*`, `image:*`) without changing clients. See [docs/models.md](docs/models.md) and [docs/benchmarks.md](docs/benchmarks.md) for measured reference packs.

| Node | Silicon & Pluggable Runtime | Capability Role |
|---|---|---|
| **GPU Server** | ROCm `llama.cpp` (GGUF) | High-throughput burst text & swarm lane (`:8088`, dual 16K KV slots, ~6 W idle, pluggable primary + rollback pack) |
| **Apple Silicon Mac** | MLX, Metal `llama.cpp`, MFLUX, XPixel, Docker Sand3D | Pluggable multimodal text + vision (`:8090`), secondary swarm text (`:8095`), images (`:8094`), pixel-art (`:8096`), isolated Blender 3D (`:8097`), `fluxibri-sessiond`, Powergate `:8091` |
| **NVIDIA Jetson Orin Nano** | CUDA `llama.cpp` (GGUF) | Compact 20 W interactive text, voice brain & tool lane (`:8080`, dual 8K KV slots, pluggable primary + rollback pack) |
| **ThinkPad T14s (Snapdragon X Elite)** | Qualcomm Hexagon HTP NPU + Oryon CPU | Quiet 15 W multi-HTP NPU text (`:8087`, `:8098`) & CPU MoE / auxiliary text (`:8089`, `:8096`) with idle handoff |
| **Raspberry Pi 5 (Edge I/O)** | Rust `fluxibri-ax-vision` + AX8850 NPU & CPU audio | 5 W single-turn vision (`:8082`), Vosk German ASR (`:8086`), adaptive sanoTTS / Phonon TTS (`:8186` / `:8185`) |
| **Raspberry Pi 5 (Worker)** | Tarkh ARM64 | Dedicated 16 GiB speculative ARM64 MoE burst worker (`:8191`, ~27 W burst, pluggable local pack) |

### 3. Solar-Burst Swarm, Central Telemetry & Skill Evaluation

- **3-Stage Solar-Burst Swarm (`harness/burst_swarm.py`):** Activates automatically on `surplus_w >= 500 W` with `>= 2` healthy large-tier text workers, `floor="large"`, and public `web_search` allowed (never on private context or writes). Uses parallel `SourceCollector` searches and `host_group`-aware ordering (fast burst draft → cross-family verifier on a distinct model family/host → synthesis), with optional fail-safe EdgeEver export.
- **Prompt-Free Central Telemetry (`scripts/stats.py`):** Merges **4 local redacted logs** — Gate log, Voice log, Ask `ask.done` log (`~/.fluxibri/state/ask-events.jsonl`, opt-out `FLUXIBRI_ASK_LOG=0`), and EdgeEver log (`~/.fluxibri/state/edgeever-events.jsonl`, mode `0600`, zero passwords/tokens/note content) — tracking served channels, latencies, swarm-burst stages, unverified-URL flags, EdgeEver `export` / `resolve` / `search` / `read` / `health` counts, and Gate mode (`normal` vs. `test`).
- **Upgraded Skill Eval (`harness/skill_eval.py`):** Offline reference/NOP contracts and gated model trials with `find_unverified_urls()` hallucination rejection, `find_unbacked_work_claims()` rejection of note/EdgeEver/export claims without successful tool calls, best-effort `estimated_energy_wh` from live `draw_w` (strictly separate from metered `energy_wh: null`), `with_skill` vs. `without_skill` pass-rate deltas, and `--out` / `--pretty` report export.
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
| **3-Stage Solar-Burst Swarm (`ask.py`)** | `rocm` draft/synth **5.9 / 8.4 s** p50 (vs **145.5 s** `t14s-npu:9b`); **5/5** runs verified, **15** sources |
| **`fluxibri-server` — Uni-Merge 9B Q8_0 (ROCm)** | **73.5 tok/s** decode / **3,038 tok/s** prefill; **18/24 (75 %)**, **0.52 s** p50, **0.0359 Wh/req**, ~6 W idle |
| **Mac M2 Pro — MLX & Metal (`16 GiB`)** | Gemma 4 12B **22.9 tok/s** (0.37 s TTFT, 5.85 s vision); `SmolSwarm-9B` **26.3 tok/s** (0.13 s TTFT) |
| **Jetson Orin Nano — Uni-Merge 2B Q8_0 (CUDA)** | **36.1 tok/s** decode / **1,479 tok/s** prefill; **15/24 (63 %)**, **1.47 s** p50, **0.0081 Wh/req** |
| **ThinkPad T14s — Hexagon NPU & CPU MoE** | `qwen3.5-4b` NPU **148.5 / 11.0 tok/s** (~15 W); `qwen3.5-9b` **93.1 / 6.8 tok/s** (0 leaks); `qwen4-35b-a3b` **12.9 tok/s** warm |
| **Raspberry Pi 5 — Edge I/O & Tarkh Worker** | AX8850 vision **0.75 s** (5 W); sanoTTS **0.524 s**; Vosk ASR **1.22 s**; Tarkh v2.4.1 `Qwen4-35B-A3B` **9.7 tok/s** (**19.2** burst) |
| **Live Swarm (`model: "swarm"`, `c=6`, 24 tasks)** | **19/24 (79 %)** in **9.46 s** (**5.17× speedup**, p50 **1.51 s**, **0/24 errors**) |
| **Mac Media & 3D** | PxlTshirt 2048² RGBA **0.436 s**; MFLUX 1024² **52.7 s**; isolated Sand3D GLB + PNG **3.6 s** |

**Live telemetry snapshot (`python3 scripts/stats.py`, 2026-12-25 22:44, all-time local logs):** `4,638` Gate requests (`3,803` allowed, `835` refused, `0` bypass; note: `264` normal mode · `4,090` test mode — mostly qualification/dev runs), `3,706/3,943` HTTP `200` upstream (`94.0 %`), `11` Ask turns (`5/5` solar-burst verified, `10` unverified URLs flagged across `2` turns), EdgeEver `4/4` resolves and `10/10` health checks (`p50 17 ms`). Full methodology & tables: [docs/benchmarks.md](docs/benchmarks.md) · [docs/models.md](docs/models.md) · [docs/resource-hotspots.md](docs/resource-hotspots.md).

---

## Try the Energy Policy Without Models

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up
curl -fsS http://localhost:8091/power
```

Stop cleanly with `make down`. [Install guide](docs/install.md#workstation-macos-apple-silicon) · [Connect a real solar meter](docs/power-signals.md)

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
| `fluxibri/` | `fluxibri-sessiond`, turn planning, `tools.json` (18 tools), `weather.py`, `exports.py`, `routing_evidence.py`, `answer_sources.py`, `edgeever_bridge.py`, `model_selector.py` |
| `harness/` | `ask.py`, `burst_swarm.py`, `skill_eval.py`, `dossier.py`, `model3d.py`, two-tier memory, solar scheduler, Git-worktree coding swarm |
| `voice/`, `app/`, `clients/control/`, `bridges/` | Split ASR→LLM→TTS, native macOS menu-bar app + `EdgeEverPanel.swift`, Rust MCP server, ACP editor bridge |
| `.agents/skills/` | 4 reusable local skills (`dossier-note`, `household-research`, `llm-wiki`, `solar-status`) |
| `deploy/optional/edgeever/` | External `AGPL-3.0` Docker Compose profile for optional living notebooks (no AGPL code in repo) |
| `verification/`, `docs/` | 7 Lean 4 proof suites & GitHub Pages documentation (MkDocs Material) |

### License

Fluxibri's core runtime is **MIT-licensed**. Optional external services (e.g. EdgeEver `AGPL-3.0`) and third-party model weights keep their own licenses. [LICENSE](LICENSE) · [docs/licenses.md](docs/licenses.md) · [CHANGELOG.md](CHANGELOG.md)
