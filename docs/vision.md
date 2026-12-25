---
title: "Vision & Product Thesis"
description: "Why Fluxibri makes household solar energy and mixed local silicon first-class inputs to AI — our product thesis, seven design principles, and deliberate boundaries."
updated: 2026-12-25
---

# Vision & Product Thesis

> **In one sentence:** Fluxibri turns a home's uneven solar power and mixed personal computers into **one private, honest, formally verified AI system** — agile like a hummingbird on low-watt nectar when clouds pass, and unlocking full multimodal studio compute when the roof is bathed in sunlight.

Most AI systems are built around two data-center illusions: **infinite electricity** and **identical server racks**. Neither holds inside a real home or independent studio:

1. **Energy rises and falls across the day.** Rooftop photovoltaics, household appliances, and battery state of charge shift continuously from morning coffee to midday surplus to overnight reserve.
2. **Home hardware is naturally heterogeneous.** An Apple Silicon Mac on a desk, a compact NVIDIA Jetson on a shelf, a Snapdragon laptop with an ultra-efficient NPU, and a 5-watt Raspberry Pi 5 in the living room each excel at different tasks and wattages.

Fluxibri makes both realities **first-class inputs to every AI request**. A person or client asks once; **Powergate** (`:8091`) checks the live energy budget, required quality floor, context window, and sleeping/warm silicon across the house to decide *whether* and *where* the work runs right now.

---

## Product thesis

Fluxibri is a **local, energy-aware inference and workflow layer** — not a cloud wrapper and not a cluster orchestrator. The goal is never to hide your hardware or keep the largest possible model pinned in RAM 24/7. The goal is to make every admitted turn **private, explainable, bounded, and genuinely affordable** at the exact moment your house runs it.

<div class="grid cards" markdown>

-   :material-solar-power-variant-outline:{ .lg .middle } **1. Energy Is a First-Class Input**

    The exact same prompt can run on a 12B workstation model during midday surplus, route to a 15 W NPU or 20 W edge GPU in late afternoon, queue for tomorrow's sun if it is batch work, or fail closed when meter telemetry goes stale.

-   :material-chip:{ .lg .middle } **2. Heterogeneity Is Normal**

    Apple MLX, NVIDIA CUDA, Qualcomm Hexagon HTP NPU, Axera AX8850 PCIe NPU, and ARM64 CPU workers contribute through their **native** runtimes — never forced through a lowest-common-denominator container abstraction.

-   :material-shield-lock-outline:{ .lg .middle } **3. Local & Legible by Default**

    Prompts, files, voice audio, and household notes remain on your hardware. There is **no silent cloud fallback**. Refusals, model provenance (`model · channel · time`), and queued checkpoints are shown plainly in the Mac menu-bar app and terminal.

-   :material-check-decagram-outline:{ .lg .middle } **4. Proofs & Measurements Over Hype**

    Core admission, multi-node routing, context fitting, memory packing, swarm transitions, and artifact rollback invariants are proved in **Lean 4** (`verification/`). Models earn promotion through fixed-task benchmarks and hash-verified qualification.

</div>

---

## Seven product principles

1. **One authority.** Powergate (`fluxibri-gate` on `:8091`, with 100% parity-tested Python `powergate/` rollback) decides admission, capacity, and routing; every client, voice session, scheduler, and agent honors its verdict.
2. **Fail closed, degrade explicitly.** Never fall back to a cloud API, hide a slow queue behind a synchronous call, or silently downgrade below an explicit quality floor (`X-Required-Tier: large`).
3. **Contracts at the seams.** OpenAI-compatible HTTP, `/power` JSON telemetry, `/healthz` non-waking `WarmProbe`, `~/.fluxibri/session.sock`, ACP, and read-only MCP allow clients, models, and devices to evolve independently.
4. **Born local, near-zero idle cost.** Heavy backends sleep behind sub-megabyte Rust `fluxibri-on-demand` standby listeners and unload automatically after idle windows. Web search and model downloads happen only when explicitly requested.
5. **Durable useful work.** Conversations, multi-section research dossiers, receipt comparisons, 3D builds, and voice sessions survive power pauses and resume from confirmed local checkpoints.
6. **Measured, not assumed.** Every published number names its host, model pack, context window, concurrency, warm/cold state, and power source; unmeasured paths stay explicitly labeled.
7. **Boring operations.** One small Rust gate, native OS service managers (`launchd` and `systemd`), declarative host profiles (`deploy/hosts/*`), idempotent SSH rollouts, and one-command release audits (`make release-audit`) beat orchestration complexity.

---

## One swarm of native workers

Instead of treating local AI as a single chat box tied to one GPU, Fluxibri composes specialized silicon across the house through configured channels and dynamic model pools (`MODEL_POOLS_JSON`):

- **Interactive & multimodal turns:** Unified `Gemma 4 12B` on Apple Silicon Unsloth Core MLX (`:8090`) handles high-nuance German/English reasoning, tool calls, and image understanding, while `Qwen 3.5 4B` on Jetson CUDA (`:8080`) and `Qwen 3.5 4B` / `Qwen 3.5 9B` on Snapdragon Hexagon HTP v73 (`:8087` / `:8098`) serve fast, low-watt everyday turns, and on-demand `Qwen4 35B-A3B` (`:8089` Oryon CPU and `:8191` Tarkh v2.4.1 DFlash2 Pi 5) adds deep MoE capacity when surplus allows.
- **Room-to-room split voice (`fluxibri voice`):** A 5 W Raspberry Pi 5 captures room speech with Vosk (`:8086`) and speaks replies via `sanoTTS` (`:8186`) or Phonon (`:8185`), while Powergate leases time-bounded energy grants (`/v1/session`) and routes reasoning turns to an eligible brain node.
- **Local creative & 3D studio:** Lazy-loaded MFLUX image synthesis (`:8094`), sub-second PxlTshirt 2048 px pixel-art & RGBA cutouts (`:8096`), isolated networkless Blender Sand3D `.glb` generation (`:8097`), and offline 3D maps (`:8789`) share the same energy budget and native macOS workspace.
- **Recursive multi-agent coding swarms (`harness/swarm.py`):** A coordinator plans multi-file work, parallel members execute in isolated Git worktrees via the `fleet` alias, and a verifier signs off. Waiting agents hold zero model slots when energy is tight, and post-run lessons are written as bi-temporal facts into household memory and validated with contrastive probes. [Architecture](architecture.md)

---

## Who Fluxibri is built for

- **Solar households & studios** who want a private everyday assistant (voice, documents, receipts, research, photos, 3D) that runs on hardware they already own and respects rooftop sunshine and battery reserves. [Household guide](guide.md) · [Everyday examples](user-journey.md)
- **Systems operators** who run mixed Apple, ARM64, Jetson, Snapdragon, and Raspberry Pi hardware and want deterministic admission, near-zero standby RAM, and clear refusal diagnostics. [Operations runbook](operations.md)
- **Tool & agent integrators** building on OpenAI-compatible HTTP (`:8091`), `/power` energy verdicts, ACP editor bridges (`fluxibri acp`), or read-only MCP status tools (`fluxibri mcp`). [Harness contract](harness-contract.md) · [Integration guide](integration-guide.md)

<a id="where-fluxibri-fits"></a>

## Where Fluxibri fits — and deliberate boundaries

Good products state their non-goals as clearly as their features:

| Ecosystem / Need | Role Compared to Fluxibri |
|---|---|
| **[Ollama](https://docs.ollama.com/faq) / [LocalAI](https://localai.io/docs/start/overview/index.html) / `llama.cpp` / MLX** | Great model servers for a single endpoint. Use them directly if you run one always-powered desktop on flat grid power. Fluxibri sits *in front of* native workers when energy budgets, sleep/wake memory, and multi-device routing matter. |
| **[Home Assistant Energy](https://www.home-assistant.io/docs/energy/solar-panels/) & [Assist](https://www.home-assistant.io/voice_control)** | Home Assistant visualizes home energy and switches physical relays, lights, and appliances. Fluxibri consumes solar/battery telemetry to govern *AI inference and creative compute* — it never actuates physical electrical loads. |
| **24/7 SLA APIs, emergency services & multi-tenant cloud** | Out of scope by design. Workloads that cannot pause during a power deficit or serve untrusted multi-tenant internet traffic belong on continuously powered server infrastructure. |
| **Cluster orchestrators & runtime web dashboards** | Deliberately excluded. Fluxibri ships a native macOS menu-bar app, a fast terminal TUI/CLI, and local JSON/HTTP/socket contracts — zero web-server attack surface in the runtime path. |

You can exercise the full solar policy on any laptop before connecting a physical smart meter: [Try the simulated solar day](index.md#try-the-energy-policy-without-models).

---

## What "works" means

1. **Transparent provenance:** Every admitted turn runs on an eligible local worker and stamps the served model, channel, and elapsed time on the reply.
2. **Actionable refusals:** Missing, stale, or insufficient energy telemetry produces a structured refusal (`HTTP 503` / `429`) with a clear human explanation and machine-readable `Retry-After` guidance.
3. **Workload separation:** Interactive turns can use solar surplus, a configured battery reserve, or an explicitly enabled cheap tariff; background batch tasks wait strictly for solar surplus within a daily Wh ledger.
4. **Confirmed durability:** Conversations, notes, dossiers, and tasks appear as saved only after local writes succeed, and resume cleanly from their last confirmed checkpoint.
5. **Open seams:** The exact same local inference and energy contracts work from the Mac menu-bar app, terminal TUI, curl, ACP editors, and MCP clients.

---

## Near-term engineering direction

1. **Live plant & physical room-audio calibration:** Expand recorded traces on physical inverter telemetry alongside simulated solar baselines, including full microphone-to-speaker voice refusal and recovery drills and hardware rail power calibration across shared hosts.
2. **Sustained native-silicon profiling:** Continue characterizing long-context KV envelopes and concurrent thermal behavior across Apple MLX (`Gemma 4 12B`), Jetson CUDA (`Qwen 3.5 4B`), Snapdragon Hexagon HTP v73 (`Qwen 3.5 4B` 3-HTP & `Qwen 3.5 9B` 4-HTP) + Oryon CPU (`Qwen4 35B-A3B AD-IQ2-Quality-v3`), and Raspberry Pi 5 (`fluxibri-ax-vision` + `Tarkh v2.4.1` DFlash2).
3. **Evidence-driven routing & recursive harnessing:** Refine model quality floors, context margins, and contrastive prompt probes from reviewed real-world task outcomes — never promoting packs from vendor release notes alone.
4. **Calm, legible native client craft:** Keep saved artifacts, live routing stages, energy state, and recovery actions effortless to read in both the native Rust/AppKit macOS workspace and terminal TUI.

Acceptance criteria, dated measurements, and architectural decisions live in [Status & roadmap](prd.md), [Hardware, models & measurements](models.md), [Operations](operations.md#acceptance-evidence), and [Decisions (ADR)](decisions.md).

## What we measure

Every evaluation tracks the share of requests completed within the household solar budget alongside refusal reasons, time to first token, end-to-end completion time, output quality on fixed rubrics, and watt-hours per completed task — always reporting workload, host, model pack, and power source together.
