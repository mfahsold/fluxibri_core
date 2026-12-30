---
title: "Models"
description: "Local model packs, installation details, and dated Fluxibri measurements for Apple MLX, Jetson CUDA, Hexagon NPU, and Raspberry Pi."
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Models</div>

# Models

Local model packs, installation details, and dated Fluxibri measurements for Apple MLX, Jetson CUDA, Hexagon NPU, and Raspberry Pi.

</div>

Each worker holds its weights and uses its native runtime. Powergate selects
a channel per request. In the reference deployment, the workstation's unified
MLX server (`mac-text` / `mac-vision`) serves text and vision alongside the
on-demand GGUF code worker (`mac-code`). Jetson CUDA (`jetson-text`) serves
small text and voice language inference. The ThinkPad T14s offers a declarative
Hexagon HTP v73 3-HTP NPU lane (`t14s-npu`, Qwen 3.5 4B), an on-demand Oryon
CPU lane (`t14s-cpu`, Qwen4 35B-A3B `AD-IQ2-Quality-v3`), and an on-demand 3D
lane (`t14s-3d`), while a dedicated 16 GB Raspberry Pi 5 (`pi-worker-cpu`,
`fluxibri-cpu.service`) serves Qwen4 35B-A3B on Tarkh v2.4.1 with DFlash2
adaptive speculative decoding alongside room Pi 5 NPU vision (`pi-vision`),
ASR, and TTS (`pi-voice`).
These workers can carry different requests or workflow stages. The reference
deployment serves each model call on a single worker. [Architecture](architecture.md)

## Catalog

This catalog describes the documented reference routing, not a live fleet
inventory. Model freshness is reviewed separately; dated benchmark sections
below record the exact host, runtime, pack, and measurements.

| Tier / Channel | Host & Runtime | Model | Weights | Why |
|---|---|---|---|---|
| `gpu-text` (burst `large` / `code` / swarm) | GPU Server (`fluxibri-server`, RX 7900 XT 20 GiB, ROCm `llama-server` `:8088`) | `unsloth/Qwen4-35B-A3B-GGUF` `UD-IQ3_S` (`qwen4-35b-a3b`, Apache 2.0) | 27.83 GiB (17.10 GiB core in VRAM + 10.73 GiB lazy PLE mmap) | Two 16K `q8_0` KV slots (`--ctx-size 32768 --parallel 2`, `-fa on`, `-ot per_layer_token_embd=CPU`, built-in `--spec-type draft-mtp --spec-draft-n-max 2`); **5/5 (5.00/5.00)** realistic dev suite, **118–180 tok/s** decode (89.7 % MTP accept), 2.6 s load, 18.03 GiB VRAM / 1.01 GiB RAM (~6 W idle; hardware rail `Wh/req` OPEN) |
| `mac-text` (`default: true`) & `mac-vision` (unified) | Mac (M2 Pro 16 GB, Unsloth Core MLX `:8090`) | `mlx-community/gemma-4-12B-it-4bit` (`gemma4_unified`, Apache 2.0) | 6.77 GB | Unified multimodal model: strong German reasoning, native `gemma4` tool calling, and vision in one resident MLX process (replaces separate `bonsai-27b` + `Qwen2.5-VL-3B`) |
| `mac-code` (`code` / swarm GGUF) | Mac (M2 Pro 16 GB, Metal `llama-server` `:8095`, `com.fluxibri.code`) | `SmolSwarm-9B-Mixed-Q4_K_XL` (`smolswarm-9b`) | 5.97 GB | 32K Apple Silicon fallback with native tools and clean refactoring (24.4 tok/s decode) |
| `jetson-text` (`small` / voice brain) | Jetson Orin Nano Super (8 GB, CUDA `llama-server` `:8080`) | `Uni-Merge-Qwen3.5-2B-DomainMix-16in1-Q8_0` (`qwen3.5-2b-unimerge`) | ~2.1 GiB | Two 8K `q8_0` KV slots (`--ctx-size 16384 --parallel 2`, `-fa on`, `--reasoning off`); 36.1 tok/s decode, 1,479 tok/s prefill, 0.0081 Wh/req, ~3.1 GiB RAM (`unsloth/Qwen3.5-4B-GGUF:UD-Q4_K_XL` retained on disk for rollback) |
| `t14s-npu` (fast NPU 4B) | ThinkPad T14s (Snapdragon X Elite, Hexagon HTP v73 3-HTP `:8087`, `fluxibri-worker@npu.service`) | `Qwen3.5-4B-Q4_0` (`qwen3.5-4b`, Apache 2.0) | 2.5 GiB | Three virtual HTP sessions (`-ts 3,3,2 -sm layer`); 11.1 tok/s decode, 148–204 tok/s prefill, 16K context, native tool calling (4-HTP 9B `:8098` retired as Pareto-dominated) |
| `t14s-cpu` (on-demand 35B MoE) | ThinkPad T14s (Oryon ARM64 CPU + NVMe lazy PLE mmap `:8089`, `fluxibri-worker@cpu.service`) | `unsloth/Qwen4-35B-A3B-GGUF` `UD-IQ3_S` (`qwen4-35b-a3b`, Apache 2.0) | 27.83 GiB (17.10 GiB core + 10.73 GiB lazy PLE mmap) | Stopped at boot; built-in `--spec-type draft-mtp --spec-draft-n-max 1` (91.2 % accept); **4/5 (4.60/5.00)** realistic dev suite (including valid T4 PM DAG in 817 tokens), 11.1–15.8 tok/s decode, 6.25 s warm load, 21.8 GiB RSS (replaces `AD-IQ2-Quality-v3`; hardware rail `Wh/req` OPEN) |
| `t14s-3d` (on-demand 3D model) | ThinkPad T14s (Oryon ARM64 CPU `llama-cpp` `:8096`, `fluxibri-worker@3d.service`) | `dust-research-v1-9b` (`Q4_K_M` + `mmproj-Q8_0`) | ~5.8 GiB | On-demand `model3d` lane tunneled on workstation loopback `:8097` (`host_group: "t14s"`) |
| `pi-worker-cpu` (on-demand 35B MoE) | Dedicated Raspberry Pi 5 (16 GB, Tarkh v2.4.1 `:8191`, `fluxibri-cpu.service`) | `Qwen4-35B-A3B-Tarkh-v2-M` + `DFlash2 prexon-v9 sel-q4` (`qwen4-35b-a3b-tarkh`) | 13.3 GiB (8.0 GiB core + 5.1 GiB PLE + 213 MiB draft) | Adaptive speculative decoding (`--spec-adaptive`); 9.1–18.3 tok/s decode on Cortex-A76 CPU at 27 W |
| `pi-voice` (released split chain) | Pi 5 (CPU `:8086` / `:8085`, `io_host_group: "pi"`) → Jetson (`:8080`) | Vosk `de-0.21` (ASR) → `jetson-text:qwen3.5-2b-unimerge` (brain via gate; `qwen3.5-4b` rollback) → `tiny-voca-de` v0.1.2 + Vocos big (TTS) | 3.2 GB + 2.1 GiB + 19.5 MB | The workstation coordinates this placement. Powergate grants the voice session. |
| German TTS (reference development) | Pi 5 (CPU `:8186`, `sanotts` 0.7.0) | Ampixa sanoTTS `de-nano` (Thorsten) | About 215 KB for the voice package | Local 24 kHz mono synthesis. Both German voice aliases select the same speaker. |
| German TTS (development option) | Pi 5 (CPU `:8185`, `ptts` 0.9.0) | Gradium Phonon 40M German Q8 (CC BY-NC 4.0) | 74.6 MB | Qualified for new reference Voice sessions with injected audio. The released TTS endpoint remains available for saved sessions. |
| `pi-vision` (`ax-vision`) | Pi 5 (Axera AX8850 NPU `:8082`) | YOLOv5s detection and MobileNetV2 classification | AXCL model files | 0.73 s median end-to-end on the five-image loopback panel |
| `pi-cluster` (candidate) | 4 × Raspberry Pi 5 (4 GB) over 1 GbE, `pi-infer` `:9900` | `Qwen4-35B-A3B` q4, experts split per node (3.8 GB each) | 29 GB total | Not in the reference deployment yet. External measurement: 9.7 tok/s decode, ~85 tok/s prefill one Pi (`pi-infer`, MIT). Needs draw per node before it can carry a household budget, see [the decision](decisions.md) |

> **Legacy ternary Bonsai packs (archived / rollback):** `prism-ml/Ternary-Bonsai-2.5-27B`
> (workstation) and `Ternary-Bonsai-2-9B` (Jetson, kept as a local rollback file)
> remain documented below for historical measurements. **Ollama cannot serve
> ternary Bonsai GGUFs** — it loads the tensors and emits gibberish instead of
> failing. Always use a ternary-capable `llama.cpp` build or MLX.

## Qwen4-35B-A3B Unsloth Dynamic v3.5 (`UD-IQ3_S` + built-in MTP) A/B benchmark (2026-12-30)

Measured sequentially (`concurrency=1`, `temperature=0`, SSE streaming,
`enable_thinking=false`) on **2026-12-30** against the same five deterministic
dev tasks (`T1`–`T5`, `max_tokens=2048` matching production
`large_max_tokens=4096`) with isolated per-host `llama-server` probes (`--load-mode mmap --lazy-mode on -ot per_layer_token_embd=CPU`). **Hardware rail energy (`Wh/req`) remains OPEN** (no electrical rail metering attached during these runs).

### Speculative decoding & memory footprint (`UD-IQ3_S`)

| Host & runtime | Spec mode | Load time | VRAM / RSS | Code probe decode | Draft accept | Decision |
|---|---|---:|---:|---:|---:|---|
| `fluxibri-server` (RX 7900 XT 20 GiB, ROCm `llama-server` 1.2.0-dev `5090ef2`, 1×16K) | none | 2.63 s | 17.08 GiB VRAM / 0.90 GiB RAM | 80.3 tok/s | — | Baseline |
| `fluxibri-server` (RX 7900 XT 20 GiB, ROCm, 1×16K) | built-in `draft-mtp` (`n_max=2`) | 3.38 s | 17.68 GiB VRAM / 0.98 GiB RAM | 153.8 tok/s | 192 / 214 (89.7 %) | Best VRAM headroom, 0 extra files |
| `fluxibri-server` (RX 7900 XT 20 GiB, ROCm, 1×16K) | external `draft-dflash` Q8_0 (412 MiB) | 2.69 s | 18.00 GiB VRAM / 1.03 GiB RAM | 158.2 tok/s | 211 / 350 (60.3 %) | +2.8 % faster, +348 MiB VRAM & extra file |
| `fluxibri-server` (RX 7900 XT 20 GiB, ROCm, **2×16K** `--parallel 2`) | **built-in `draft-mtp` (`n_max=2`)** | **2.60 s** | **18.03 GiB VRAM / 1.01 GiB RAM** | **118–180 tok/s** (T1–T5) | — | **Promoted to `rocm-llama.service`** (1.97 GiB VRAM free) |
| `t14s` (Oryon ARM64 CPU, 30 GiB RAM, `llama-server` `b13146`, 1×8K) | none | 15.23 s (cold) | 20.73 GiB RSS | 13.9 tok/s | — | Baseline |
| `t14s` (Oryon ARM64 CPU, 1×8K) | **built-in `draft-mtp` (`n_max=1`)** | **6.25 s** (warm) | **21.81 GiB RSS** | **15.8 tok/s** | **104 / 114 (91.2 %)** | **Promoted to `t14s/workers/cpu.json`** (+19 % vs old IQ2) |
| `t14s` (Oryon ARM64 CPU, 1×8K) | built-in `draft-mtp` (`n_max=2`) | 6.25 s (warm) | 21.97 GiB RSS | 15.8 tok/s | 138 / 160 (86.3 %) | Equivalent speed, slightly more RAM |

### 5-task realistic dev & PM results (`UD-IQ3_S` + built-in MTP, `max_tokens=2048`)

| Host & promoted config | Pass | Weighted | T1 Bugfix (6 tests) | T2 Security Review | T3 SoC Refactor (AST+5) | T4 PM DAG | T5 Native Tool |
|---|---:|---:|---|---|---|---|---|
| `fluxibri-server` (`gpu-text`, 2×16K `draft-mtp n=2`) | **5/5** | **5.00 / 5.00** | PASS 6/6 (156.5 tok/s, 3.52 s) | PASS 4/4 (132.1 tok/s, 5.12 s) | PASS 5/5 (152.5 tok/s, 6.50 s) | PASS valid DAG (118.4 tok/s, 12.85 s) | PASS exact (179.9 tok/s, 0.69 s) |
| `t14s` (`t14s-cpu`, 1×8K `draft-mtp n=1`) | **4/5** | **4.60 / 5.00** | PASS 6/6 (14.3 tok/s, 45.7 s) | PASS 4/4 (12.5 tok/s, 71.8 s) | 0.60 (3/5 tests, 13.1 tok/s) | PASS valid DAG in 817 tok (11.1 tok/s) | PASS exact (14.9 tok/s, 17.4 s) |

Retired after passing A/B qualification (inventoried in ignored `~/.fluxibri/model-inventory.json` before deletion):
- `fluxibri-server`: `Uni-Merge-Qwen3.5-9B-DomainMix-16in1-Q8_0.gguf` (9.2 GiB; strictly dominated: 3/5 at 73.9 tok/s vs 5/5 at 118–180 tok/s) plus unused external draft trials (`dflash`/`mtp`, 1.9 GiB).
- `t14s`: `qwen4-ad-iq2-quality-v3` (22.6 GiB; superseded by `UD-IQ3_S` 4.60/5.00 at 15.8 tok/s with T4 passing in 817 tokens), unused external `mtp` draft (1.5 GiB), and unreferenced legacy `llama.cpp` backups (4.7 GiB).

## Live 8-lane realistic dev & PM benchmark (2026-12-29)

Measured sequentially (`concurrency=1`) on **2026-12-29** at checkout `HEAD`
`b9c53e5f6` through the workstation Rust Powergate with `POWERGATE_MODE=off`
(`source=development`, simulated `9900 W` surplus), `temperature=0`,
`max_tokens=1024`, SSE streaming, and `--suppress-thinking`
(`reasoning_budget_tokens=0`). To respect the 16 GiB workstation memory
ceiling, all other local Mac workers were unloaded via `session.sock` before
and after each Apple Silicon lane (`smolswarm` and `text`) and on exit cleanup.
**Hardware rail energy (`Wh/req`) remains OPEN** — this campaign used
development supply simulation without electrical rail telemetry.

Five deterministic tasks were scored per lane after one cold-start warm-up
request:

- **T1 (Python bugfix):** fail-closed admission helper evaluated against 6
  isolated unit tests.
- **T2 (Security/leak code review):** recall `>= 3/4` seeded security and
  resource-leak defects in structured JSON.
- **T3 (Pure/impure SoC refactor):** AST purity check + wrapper delegation +
  5 behavioral tests.
- **T4 (Software PM DAG):** strict JSON 4-week milestone DAG (`<= 4w`
  makespan, acyclic, valid critical path).
- **T5 (Native tool calling):** exact OpenAI `tools` call (`read_file`,
  `finish_reason=tool_calls`).

| Lane & model (host / runtime / ctx) | Cold TTFT | Warm TTFT avg | Warm decode | Pass | Weighted score | Task breakdown |
|---|---:|---:|---:|---:|---:|---|
| `t14s-cpu` · `qwen4-35b-a3b` (ThinkPad T14s Oryon CPU, 8K) | 10.2 s | 13.2 s | 13.3 tok/s | **4/5** | 4.00 / 5.00 | T1 6/6, T2 4/4, T3 5/5, T4 FAIL (`finish_reason=length` at 1024 tok), T5 PASS native |
| `t14s-lfm3` · `qwen3.5-4b` (ThinkPad T14s 3-HTP NPU, 16K) | 2.3 s | 1.54 s | 11.2 tok/s | **3/5** | **4.33 / 5.00** | T1 5/6, T2 2/4, T3 5/5, T4 PASS, T5 PASS native (highest weighted score) |
| `rocm` · `qwen3.5-9b-unimerge` (RX 7900 XT GPU, 16K) | 4.4 s | **322 ms** | **73.9 tok/s** | **3/5** | 4.07 / 5.00 | T1 4/6, T2 4/4, T3 2/5, T4 PASS, T5 PASS native |
| `smolswarm` · `smolswarm-9b` (Apple M2 Pro 16 GB, **32K**) | 12.2 s | 2.67 s | 24.4 tok/s | **3/5** | 3.82 / 5.00 | T1 1/6, T2 3/4, T3 5/5, T4 0.90 (`critical_path_is_longest`), T5 PASS native |
| `t14s-npu` · `qwen3.5-9b` (ThinkPad T14s 4-HTP NPU, 16K) | 5.7 s | 2.58 s | 6.8 tok/s | **3/5** | 3.35 / 5.00 | T1 0/6, T2 3/4, T3 3/5, T4 PASS, T5 PASS native (Pareto-dominated on `t14s` by `t14s-lfm3` + `t14s-cpu`) |
| `text` · `mlx-community/gemma-4-12B-it-4bit` (Apple M2 Pro 16 GB MLX, 8K) | 20.9 s | 3.82 s | 16.9 tok/s (est) | **2/5** | 3.33 / 5.00 | T1 5/6, T2 2/4, T3 syntax err, T4 PASS, T5 PASS native |
| `jetson` · `qwen3.5-2b-unimerge` (Orin Nano CUDA, 8K) | 34.1 s | 671 ms | 30.8 tok/s | **2/5** | 2.25 / 5.00 | T1 0/6, T2 1/4, T3 FAIL, T4 PASS, T5 PASS native |
| `pi-worker` · `qwen4-35b-a3b-tarkh` (RPi 5 CPU, 4K) | 2.5 s | 24.3 s | 11.2 tok/s | **2/5** | 2.08 / 5.00 | T1 2/6, T2 3/4, T3 syntax err, T4 PASS, T5 HTTP `400 unsupported_capability` in 2 ms |

**Empirical routing & policy takeaways:**

- **Raise large completion cap (`large_max_tokens: 4096`):** `t14s-cpu` passed
  every code, review, refactor, and native tool task cleanly (T1 6/6, T2 4/4,
  T3 5/5, T5 PASS) and missed T4 solely by hitting `finish_reason=length` at
  the 1,024-token benchmark cap.
- **`code` pool priority (`gpu-text -> mac-code -> t14s-npu -> t14s-cpu`):**
  `gpu-text` (measured as `rocm`) leads interactive speed (322 ms warm TTFT,
  73.9 tok/s, 4.07/5.00), `mac-code` (measured as `smolswarm`) provides the 32K
  Apple Silicon fallback with clean SoC refactoring (5/5) and native tools,
  `t14s-npu` (measured as `t14s-lfm3`) delivers the top weighted score
  (4.33/5.00) at 16K on low-draw 3-HTP NPU, and `t14s-cpu` provides the highest
  exact pass count (4/5) for difficult fixes. The earlier 4-HTP 9B `:8098` lane
  was retired as Pareto-dominated on the ThinkPad T14s by `t14s-npu` +
  `t14s-cpu`.
- **Evidence gap:** per-request rail energy (`Wh/req`) across all 8 lanes
  under metered solar/grid supply remains **OPEN** (tracked under M2/M3).

## Context and KV budget (2026-12-16)

> **Active fleet context windows:** In the current fleet catalog above,
> `fluxibri-server` ROCm (`gpu-text`, `qwen3.5-9b-unimerge`, `:8088`) runs **two 16,384-token `q8_0` KV slots** (`--ctx-size 32768 --parallel 2`, `-fa on`),
> Jetson CUDA (`jetson-text`, `qwen3.5-2b-unimerge`, `:8080`) runs **two 8,192-token `q8_0` KV slots** (`--ctx-size 16384 --parallel 2`, `-fa on`),
> ThinkPad T14s Hexagon NPU (`t14s-npu`, `fluxibri-worker@npu.service`, `:8087`, `qwen3.5-4b`, 3-HTP) runs **16,384 tokens**,
> T14s CPU (`t14s-cpu`, `fluxibri-worker@cpu.service`, `qwen4-35b-a3b` `AD-IQ2-Quality-v3`, `:8089`) runs **8,192 tokens** (`-c 8192`), Pi 5 Tarkh v2.4.1 (`pi-worker-cpu`, `:8191`) runs **4,096 tokens** (`--ctx 4096` via `TARKH_CONTEXT=4096` in `deploy/hosts/pi5-worker/fluxibri-cpu.service`),
> and Mac Unsloth Core MLX (`mac-text`, `gemma-4-12B-it-4bit`, `:8090`) runs **8,192 tokens** (`--max-kv-size 8192`).
> The dated `2026-12-16` analytical table below preserves the original KV-per-token derivation from the mid-December qualification pass.

The effective window of one conversation is the **smallest** of: the model's
context, the KV memory the host can spare, and the harness's own session
budget. Today the model setting is the binding limit; the Pi session grows
without compaction, so raising model windows without a session budget would
only move the cliff.

For full-attention layers, KV capacity can be estimated from checkpoint metadata
(`kv_bytes = layers × 2 × kv_heads × head_dim × bytes_per_element`; q8_0 is
1.0625 B/element, f16 is 2). Measured architecture values:

| Model (host) | Layers / KV heads / head dim | KV type | KV per token | Context now | KV at context | Next step |
|---|---|---|---|---|---|---|
| `qwen4-35b-a3b` (T14s CPU) | 41 / 2 / 256 | f16 | **82 KiB** | 8,192 | 656 MiB (estimate) | Profile long prefill before another window increase |
| `lfm3-1.7b` (T14s NPU) | 24 / 16 / 128 | f16 | **192 KiB** | 24,576 | 4.5 GiB (estimate) | Repeat long prompts under mixed load and monitor the Hexagon IOVA envelope |
| `gemma4-e2b` (Jetson) | 35 / 1 / 512 (256 SWA) | q8_0 | **37 KiB** (upper bound; SWA is window-bounded) | 2 × 20,480 | ≤740 MiB per slot | Measure concurrent long and voice requests with a supply meter |
| `gemma-4-12B-it-4bit` (Mac MLX) | 48 / 8 sliding + 1 global / 256 (512 global) | f16 (supports `--kv-bits`) | 14 KiB global + sliding window | 8,192 (`--max-kv-size`) | footprint 6.7 GiB total | Repeat the 12K test under steadier memory pressure |

Qualify window changes with a prompt longer than the old window, an exact
answer check and real memory measurements. A warm short request can confirm
startup without exercising the additional space. For shared slots, include
concurrent requests. [Long-context qualification](#long-context-qualification-2026-12-16)

### Sharing working context across workers

The harness can pass a saved request, confirmed source excerpts and the
next work step to any eligible model. The receiving worker builds its own
prompt within its input window and the completion allowance from Powergate.
For routine recall, rank the relevant facts and excerpts, skip individual
entries that exceed the remaining budget, and reserve room for the current
task and answer. Try this before adding a topic graph or widening every
worker's context.

A local document follow-up can use the same approach as a dossier. Keep a
conversation-scoped receipt for the file and excerpt, including the page
range and a version or content fingerprint. Check the current file before
reusing an excerpt as evidence about it. Ask for clarification if two
documents fit a reference such as “the invoice”. Promotion into reviewed
household memory requires an explicit approval.
[Research on source freshness](https://arxiv.org/abs/2610.05281) ·
[Intent-aware memory retrieval](https://aclanthology.org/2026.findings-acl.584/)

Worker-local prefix caching is a separate optimization for compatible model
and runtime identities. Benchmark repeat prompts against a cold baseline.
[llama.cpp server cache options](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md)
· [LMCache cache identity](https://docs.lmcache.ai/client/index.html)

Research on transferring model internals is moving quickly. CacheBridge
evaluates calibrated KV translation between model pairs. CrossReplay
reconstructs recurrent state for two hybrid Qwen3.5 models. Universal
Neuralese reports cross-family gains on a routing task and a smaller benefit
for retrieval and synthesis. These results have yet to qualify a transfer
between the reference fleet's Qwen, Gemma and Liquid models.
[CacheBridge](https://arxiv.org/abs/2609.00891v2) ·
[CrossReplay](https://arxiv.org/abs/2612.10955) ·
[Universal Neuralese](https://arxiv.org/abs/2612.08683)

### Worker-counted context budgets

On December 16, 2026, the text context panel compared the four-character
estimate with the worker's count. The table shows the same synthetic dense
invoice with its original appendix, before trimming. Each run reserved
512 tokens for a reply.

| Worker and pack | Slot window | Estimated input | Worker-counted input |
|---|---:|---:|---:|
| Mac M2 Pro, Gemma 4 12B IT 4-bit (MLX-VLM 0.8.1) | 8,192 | 4,251 | 14,032 |
| Jetson Orin Nano Super, Gemma 4 E2B QAT UD-Q4_K_XL (llama.cpp CUDA) | 16,384 | 4,251 | 14,028 |
| ThinkPad T14s Snapdragon X Elite, LFM3-1.7B QAD Q4_0 (llama.cpp Hexagon) | 16,384 | 4,251 | 9,717 |

On the Mac, the estimated arm admitted two prompts that the worker counted
above the input allowance. Exact packing fit all four and retained every
required reference. For the invoice with two appendices it kept one
appendix and the due date in 4,991 input tokens. With the Mac window capped
at 2,048 in the panel, exact packing also kept the required dossier source
and recovered the due date that the estimate had skipped. The median exact
packing time ranged from 2.4 to 18.8 ms over 21 repeats per case at 8,192.
All four unchanged inputs fit on the Jetson and T14s at 16,384. Their
11-repeat results include SSH forwarding, so they do not isolate tokenizer
CPU time. In a separate synthetic Mac follow-up pinned to the same worker
through Powergate in development mode, the count endpoint and generation
usage both reported 119 input tokens, and the reply gave the expected due
date. The panel itself measures prompt fit and retained evidence.
[Run the context panel](operations.md#compare-context-budgets-against-a-worker)

### Long-context qualification (2026-12-16)

The test placed a known code near the beginning of a synthetic ledger and
asked for it at the end. Generation ran through Powergate in development
mode. These are measurements of recall, latency and system memory, with
electrical draw still unmeasured.

| Worker and pack | Trial → installed window | Result |
|---|---:|---|
| T14s Hexagon, LFM3-1.7B QAD Q4_0 | 24,576 → 24,576 | An isolated worker and a subsequent live request both returned the expected code. The live request used 19,481 input tokens and took 11.35 s. Its Responses count was one token below generation usage in the isolated check. |
| Jetson Orin Nano Super, Gemma 4 E2B QAT UD-Q4_K_XL with q8_0 KV | 2 × 20,480 → 2 × 20,480 | Both concurrent requests returned their respective codes, with 17,777 and 17,768 input tokens in 22.40 and 25.42 s. Minimum host `MemAvailable` sampled during the run was about 1.44 GiB. System swap usage fell by about 1.5 MiB. |
| T14s CPU, Qwen4-35B-A3B UD-IQ2_XS | 16,384 → 8,192 | The expanded worker started. The long request exceeded the 180 s qualification deadline, so the operator profile was restored. |
| Mac M2 Pro, Gemma 4 12B IT MLX 4-bit | 12,288 → 8,192 | The 9,784-token prompt returned the expected code in 78.57 s. System-wide swap-outs increased by about 27.3 GiB over the restart and trial, so the operator profile was restored. That counter includes other processes. |

Both Raspberry Pis had model packs on disk. Neither was serving a registered
text channel during the initial inventory. The dedicated Pi now has a named,
on-demand text pilot with a 4,096-token worker slot. The shared speech and
vision Pi stays available for those roles.
[Pi pilot results](#raspberry-pi-5-tarkh-pilot-2026-12-15)

In an isolated session store, Ask continued a synthetic invoice conversation
first on the T14s NPU and then on the Jetson. Both answered with the due date
and cited `D77` at row 77. A subsequent follow-up after changing the file
returned `document_changed`. The deployed Mac channel rejected a separate
14,032-token prompt before generation with `context_window` and HTTP 413.

#### Short-context recovery checks

On the reference Mac M2 Pro with 16 GiB RAM and the same Gemma 4 12B IT 4-bit
pack, a 226-token exact-code check completed in 33.80 s on MLX-VLM 0.8.1
and in 3.89 s on 0.8.5 with a 512-token prefill step. The 0.8.5 worker
also returned the expected code for a 1,546-token input in 10.12 s.
System-wide swap-outs during those three requests were 5.97 GiB, zero, and
1.00 GiB respectively. Runtime version, prefill size and host memory
conditions varied between the runs. Keep the 8,192-token slot while
qualifying longer requests. After installing 0.8.5 into the main service,
a separate 1,469-token text check returned the correct code in 43.99 s
while local verification was running. A blue image returned the expected
color in 2.16 s. [MLX-VLM release](https://github.com/Neywa-Labs/mlx-vlm/releases/tag/v0.8.5)

The T14s CPU running Qwen4-35B-A3B UD-IQ2_XS spent 85.24 s on prefill for
3,661 uncached tokens in a 4,644-token prompt. With a completion limit of
24 tokens, the default template used its budget for reasoning without
returning the expected final code. A 531-token control showed the same
behavior. With template thinking disabled, the 532- and 1,501-token
requests both returned the expected code. A separate three-case panel of
arithmetic, a grounded date and exact text passed one of three with default
thinking and three of three with thinking disabled at the same limit.
This setting helps short responses surface their result. The sample
does not qualify long-prompt responsiveness or reasoning quality.
[llama.cpp release](https://github.com/ggml-org/llama.cpp/releases/tag/v1.2.0)

#### Fleet rollout check (2026-12-16)

Each pinned text worker answered four cases twice through Powergate before
and after the rollout. The cases checked an exact identifier, arithmetic,
a due date and evidence recall in a longer prompt. The larger cases used
873 to 1,095 input tokens. Each request had a 32-token completion limit.
The installed gate stayed in development mode.

| Worker and pack | Exact before → after | Median elapsed before → after |
|---|---:|---:|
| Jetson Orin Nano Super, Gemma 4 E2B QAT UD-Q4_K_XL (CUDA) | 8/8 → 8/8 | 0.46 → 0.37 s |
| Mac M2 Pro, Gemma 4 12B IT MLX 4-bit (MLX-VLM 0.8.5) | 8/8 → 8/8 | 2.13 → 1.30 s |
| T14s Snapdragon X Elite, Qwen4-35B-A3B UD-IQ2_XS (CPU) | 8/8 → 8/8 | 1.09 → 0.73 s |
| T14s Snapdragon X Elite, LFM3-1.7B QAD Q4_0 (Hexagon NPU) | 0/8 → 6/8 | 0.90 → 0.29 s |
| Raspberry Pi 5 16 GiB, Qwen4-35B-A3B Tarkh v2 M (Tarkh 2.1.4) | 8/8 → 8/8 | 3.15 → 3.13 s |

With the earlier Hexagon profile, all eight calls exhausted the completion
budget in reasoning and produced empty visible answers. Disabling template
thinking recovered all identifier, date and evidence checks. Both arithmetic
attempts still omitted the final addition. This supports the concise default
on the named channel. Callers can opt in to reasoning. The Pi took up to
43.48 s for the longer prompt. CPU prefix-cache hits and workstation memory
pressure varied, so the latency samples describe the installed fleet during
the campaign. Electrical energy was unmetered.

The Mac named the blue image correctly and the Pi Axera YOLOv8n worker
reported an empty white image in both rounds. Each vision check used one
fixture. Across the 42 requests per round, the total was 34/42 before and
40/42 after. [Acceptance paths](operations.md#fleet-rollout-acceptance-2026-12-16)

In a targeted Ask follow-up, four cases that failed the Jetson panel were
run twice in alternating order against Gemma and the T14s CPU's Qwen4.
Qwen passed 4 of 8 attempts and Gemma passed 0 of 8 in this comparison.
Qwen recovered the calculation and invoice date cases. Both models still
failed the surplus and strict JSON cases. Qwen took 30.92 elapsed seconds
per success including failed attempts. The sample was selected for known
failures and does not qualify a routing change.

### T14s Qwen context smoke check

Separate CPU workers on the T14s used Qwen4-35B-A3B UD-IQ2_XS and llama.cpp
build `13146` (`ade310008`), with eight threads and one slot. A local
Powergate admitted the same 1,090-token synthetic record lookup at 8K,
16K and 32K using simulated solar. Each window returned the correct record
code on its single measured attempt. The test read the server's actual
context setting and the Linux process high-water RSS during each run.

| Configured context | First token | Full answer | Peak RSS |
|---|---:|---:|---:|
| 8,192 | 22.06 s | 22.67 s | 14.41 GiB |
| 16,384 | 25.91 s | 26.45 s | 14.59 GiB |
| 32,768 | 27.38 s | 28.04 s | 14.77 GiB |

High-water RSS includes resident model pages and excludes pages that the
short fixture left untouched. The largest context had about 5.7 MiB of
process swap at the final sample. An initial 3,066-token run at 8K returned
the correct code with a first token after 62.92 s. Its 16K counterpart left
no usable measurement under that run's deadline. These runs used separate
low-priority test processes with the existing workers present. They leave
full-window paging, repeat latency and electrical draw unmeasured. Keep the
8K default until larger inputs improve a grounded task such as an
interrupted dossier or a long-document follow-up.

## Photo Booth image rendering on the workstation (2026-12-14)

One cold request per condition ran on the **M2 Pro, 16 GB unified memory**
with MFLUX 0.24.0 and the community **FLUX.2 [klein] 4B Q4** pack
at revision `794cd159538149ad9830848508c31f0ea7088e58`. Powergate used a
synthetic meter. A 1536×1536 backdrop took 116.4 seconds. A separate
1024×1024 reference edit took 103.4 seconds. In both paths, the native
compositor produced a 4096×4096 PNG from a square test photo.

The backdrop uses seed `104` and the prompt “A hand-painted vintage alpine
travel poster, mountains and twilight sky, empty foreground, no text, no
people.” The reference edit uses a Vision cutout of the scikit-image
astronaut sample flattened onto gray, seed `107`, and asks to preserve the
face and helmet in a hand-painted 1970s travel poster. [Test portrait](https://scikit-image.org/docs/stable/api/skimage.data.html#skimage.data.astronaut)

The 2048×2048 backdrop completed in 299.4 seconds. During that run, the
system wrote about 14.8 GiB to swap, measured from the change in `vm_stat`
swap-out pages. This counter covers the whole Mac. The booth uses the
1536-pixel render size for routine work and the larger size remains an
operator-configured test. Energy draw and webcam capture are separate
acceptance checks. [Worker setup](operations.md#run-the-optional-mac-image-worker)

## Unsloth Core MLX text pilot on the workstation (2026-12-23)

Measured on **Apple M2 Pro, 16 GB unified memory**, macOS 27.3.1, Python
3.12.16, `unsloth==2026.12.14`, `unsloth_zoo==2026.12.11`,
`mlx-lm==0.32.2`, offline (`HF_HUB_OFFLINE=1`), model
`mlx-community/Llama-3.2-1B-Instruct-4bit`. Other workstation background
services were present; this is a smoke run, not a controlled energy or
quality benchmark.

| Check | Result |
|---|---|
| Worker cold process start to `/healthz` | 3.9 s warm OS cache (6.1 s first run after download) |
| Worker RSS after requests | ~978 MiB |
| Non-stream reply (7 generated tokens, temperature 0) | 0.31 s first request |
| Streamed reply (same 7 tokens) | 0.12 s |
| Tool-call reply (17 generated tokens) | 0.18 s; parsed into OpenAI `tool_calls` |
| On-demand proxy first request / idle stop | 5.2 s cold through `on_demand.py`; backend gone after 1 s idle test window |
| 4-step LoRA smoke (8 examples, 256-token limit, rank 8, batch 1) | 10.3 s training / 15.8 s total, peak training memory 1.05 GB, 22.5 MB `adapters.safetensors` |
| Adapter reload | 1.42 s offline reload onto the base model; generated a reply |
| GGUF export (`fast_quantized`, Q8_0) | 52.4 s on first run (builds the pinned llama.cpp helper), 1.23 GB GGUF, ~1.8 GB peak RSS |

The 4-step training smoke verifies the MLX pipeline and export only; it is
not a convergence or task-quality result. Contract tests cover health,
models, non-stream chat, SSE streaming, tool calls, text-only rejection,
context errors and request limits. Fine-tuning data comes from the central
opt-in `scripts/unsloth_dataset.py` export over local Sessiond turns and
explicit feedback labels; `scripts/unsloth_train.py` consumes its train/eval
split and writes an `artifact.json` manifest for MLX adapters and llama.cpp
GGUF artifacts. The pilot is not the production `:8090` Gemma worker; no
quality, throughput or energy comparison against Gemma 12B is claimed. See
[operations](operations.md#run-the-unsloth-core-mlx-workers-unified-gemma-text-pilot)
and [the worker README](https://github.com/mfahsold/fluxibri_core/blob/main/workers/unsloth-text/README.md).

## Unified Gemma 4 12B on the workstation (2026-12-08; runtime migrated 2026-12-23)

On **2026-12-23** the `:8090` backend moved from `mlx_vlm server` to the
bare-metal Unsloth Core MLX worker in `workers/unsloth-text/server.py` (same
model pack `mlx-community/gemma-4-12B-it-4bit`). It keeps the same text +
vision contract, `logit_bias`, Gemma 4 tool parsing, data-URL images, token
count endpoints and on-demand lifecycle. The table below is the historical
`mlx-vlm 0.8.1` baseline; Unsloth-runtime smoke numbers are recorded in
[Unsloth Core MLX migration measurements](#unsloth-core-mlx-migration-measurements-2026-12-23).

Measured before the runtime migration on **Apple M2 Pro, 16 GB unified memory**, `mlx-vlm 0.8.1`, `mlx 0.32.5`,
serving `mlx-community/gemma-4-12B-it-4bit` (`gemma4_unified`, 6.77 GB, Apache 2.0)
on `127.0.0.1:8090` with `--max-num-seqs 1 --max-kv-size 8192`. One resident
server backs both the `text` (`MODEL_LARGE`) and `vision` (`MODEL_VISION`)
Powergate channels on the same base URL while preserving separate capability
policies (`decide` vs `decide_vision`).

| Configuration (M2 Pro 16 GB, `mlx-vlm 0.8.1`) | Warm decode | Tool call | Vision (64×64 PNG) | `<audio\|>` leak check | Status |
|---|---|---|---|---|---|
| **Plain 4-bit + `logit_bias` (`258882`/`258883: -100`)** | **10.7 tok/s** (79 tok / 7.37 s) | native `gemma4` (`finish=tool_calls`) | **3.52 s** (accurate DE description) | **0 leaks** (`"problemlos aufgefangen."`) | **Active production default** |
| Plain 4-bit without `logit_bias` | 13.1–17.2 tok/s (`de_logic` 13.1, DE general 17.2) | 1.96 s | — | occasional inline `<audio\|>` leak | Not used without `logit_bias` |
| Plain 4-bit + MTP assistant (`gemma-4-12B-it-qat-assistant-4bit`, `--draft-kind mtp`) | 15.3–23.9 tok/s | 1.42 s | 3.02 s | **still leaks `<audio\|>`** | **Opt-in (`MLX_DRAFT_MODEL`) until upstream fix** |

**Important upstream caveat (`mlx-vlm 0.8.1`):** `gemma4_unified` declares
`suppress_tokens: [258882, 258883]` (`<image|>`, `<audio|>`) in
`generation_config.json`, which `mlx-vlm 0.8.1` does not apply automatically,
producing occasional inline `<audio|>` tokens in German prose. Powergate
suppresses both tokens reliably on the workstation `text` and `vision` channels
via `"params": {"logit_bias": {"258882": -100, "258883": -100}}`. Testing the
MTP assistant draft model (`--draft-kind mtp`) delivered a strong speedup
(15.3–23.9 tok/s), but `mlx_vlm/speculative/` currently bypasses
`logits_processors`/`logit_bias` during verification. MTP therefore stays
opt-in via `MLX_DRAFT_MODEL` in `workers/apple-vision/start.sh` until upstream
propagates `logits_processors` into speculative decoding.

A workstation probe on the M2 Pro (16 GB, same Gemma pack and runtime)
received its first token after about 60 seconds under system memory
pressure. The worker reported under one second for prefill compute once it
ran. System swap-ins increased by about 16 GiB during the wait. This is a
latency observation under competing workloads. Evaluate residency before
changing token limits or adding a retry.

## Unsloth Core MLX migration measurements (2026-12-23)

Measured on **Apple M2 Pro, 16 GB unified memory**, Unsloth 2026.12.14,
`mlx-vlm 0.8.5`, offline (`HF_HUB_OFFLINE=1`), serving
`mlx-community/gemma-4-12B-it-4bit` through `workers/on_demand.py` on a
loopback proxy. Other workstation background services were present; this is a
contract/migration smoke run, not a controlled benchmark.

| Check | Result |
|---|---|
| On-demand cold start (`/v1/models` through proxy) | 10.2 s |
| First text reply after load (23 prompt tokens, 1 completion token) | 7.25 s including first-request initialization |
| Vision request (blue circle, 27 completion tokens) | 3.04 s, accurate German description |
| Tool call | Gemma 4 `<|tool_call>` parsed into OpenAI `tool_calls` |
| `logit_bias` (`258882`/`258883: -100`) | forwarded to `mlx_lm` logits processors |
| Token counters | `/v1/responses/input_tokens` and `/v1/chat/completions/input_tokens` return `input_tokens`; Gemma 4 sample counts matched the `mlx_vlm 0.8.5` baseline exactly (15, 18 with `enable_thinking=true`, 24 with a developer instruction) |
| Idle lifecycle | backend stopped after idle; `/_fluxibri/unload` released it |

The production text/vision channels remain on the same base URL and model id.
The historical `mlx-vlm 0.8.1` numbers above are retained for comparison; no
quality, throughput or energy advantage over them is claimed from this smoke
run.

## Fleet load and performance campaign (2026-12-23)

Measured end-to-end through the workstation Powergate on **2026-12-23**, with
the simulated plant temporarily in development bypass for the load phase and
the production policy restored for refusal checks. Mac is an **Apple M2 Pro,
16 GB**; remote nodes are the reference Jetson Orin Nano Super, T14s Snapdragon
X Elite and Raspberry Pi 5 described above. Workers were unloaded between
stages so large models did not overlap in memory. These are smoke/load timings
on the named hardware, not a controlled electrical-energy benchmark.

| Test | Measured result |
|---|---|
| Powergate control plane (`/healthz`, `/power`, `/channels`) | p95 **0.54–0.83 ms**; `/power` load test 50 req / 4 concurrent = **2,312 rps**, p95 **4 ms**, 0 errors |
| Mac Gemma 4 12B cold load through on-demand proxy | **11.78 s** |
| Mac warm hard German task, 384 completion tokens | **30.63 s** (~12.5 tok/s) |
| Mac SSE streaming | first content **0.611 s**, complete **3.99 s** |
| Mac tool call (`power_status`) | **1.61 s**, structured `tool_calls` |
| Mac long context (4,798 prompt tokens) | **23.97 s**, exact code retrieval |
| Mac vision (shapes, colours and `42`) | **5.85 s**, all elements correct |
| Mac context overflow (12,014 tokens) | **413** in **0.116 s**, no generation |
| Mac 2 concurrent requests on one slot | one `200` in 5.74 s, one `429` with `Retry-After: 5` |
| Jetson Gemma 4 E2B cold load | **36.32 s** |
| Jetson warm hard task, 256 completion tokens | **7.68 s** (~33 tok/s); stream first content **0.095 s**, total **2.23 s** |
| Jetson 2 concurrent requests (two slots) | both `200`, **0.50–0.53 s** |
| T14s LFM3 NPU hard task, 256 tokens | **6.68 s** (~38 tok/s); tool **0.43 s**; 4,697-token context **1.85 s** |
| T14s Qwen3-8B NPU hard task, 256 tokens | **34.70 s** (~7.4 tok/s); tool **3.04 s**; stream first content **0.305 s**, total **13.19 s** |
| T14s Qwen4-35B CPU hard task, 256 tokens | **22.01 s** (~11.6 tok/s); tool **6.71 s** |
| Pi NPU vision (`ax-vision`) | **0.755 s**; synthetic shape image had no COCO detections, as expected |
| Pi sanoTTS / Phonon TTS | **0.524 s** / **1.275 s** for 4.5 s / 4.1 s German audio |
| Pi Vosk ASR round trip | **1.22 s**, transcript correct, word similarity **0.987** |
| Full managed voice probe (TTS input → ASR → gate/brain → TTS output) | **38.05 s**, correct transcript and spoken reply audio (1.89 s) |
| Mac MFLUX FLUX.2 Klein generate / edit | **52.71 s** (1024×1024 PNG) / **74.81 s** (768×768 edit) |
| PxlTshirt high-detail pixel-art (`native_size=128`, target 2048) | **0.436 s**, 16× integer scale, RGB canvas + RGBA cutout layer, 32-colour palette |
| Dust 3D source generation + Sand3D render | **60.86 s** (833-char source) + **3.63 s** (17 KB GLB, 7 KB PNG) |
| Production refusal: background job / vision | `503 background_wait` (Retry-After 900) in 13 ms / `503 insufficient_surplus` (Retry-After 120) in 2 ms |

**Known cold-start observation:** these campaign requests were measured
with the earlier 5-second context-count timeout, where the first gated
request after an on-demand idle period could return `503 context_unavailable`
while the worker was still loading (11.8 s Mac, 36.3 s Jetson). After the
backend was warm, or after a retry, all requests succeeded. Powergate now
reports that on-demand timeout as `503 model_loading` with `loading: true`,
`Retry-After: 5` and `retry_after_s: 5`, and the shipped CLI/harness
clients retry within a bounded 90-second loading window with a starting
message. The accepted cold-start latency itself is unchanged: unloading is
the intended energy-saving behavior, so measure it separately from warm
figures.

## Rust Powergate cutover benchmark (2026-12-24)

Host: Apple M2 Pro, 16 GB, release checkout `34cc1e7b2` (Rust Powergate on
`:8091`, Python stdlib reference started in a separate process on an alternate
loopback port with the same operator env and simulated plant). No model
inference was started; workers stayed unloaded. This is a control-plane and
refusal/error-path comparison, not an inference-throughput or energy claim.

| Measurement | Rust Powergate | Python reference |
|---|---|---|
| Process RSS (`ps`, idle after warm-up) | **6.1 MB** | **26.1 MB** |
| Sequential GET 100× avg / p95: `/healthz` | 0.31 / 0.36 ms | 0.32 / 0.44 ms |
| Sequential GET 100× avg / p95: `/power` | 0.19 / 0.29 ms | 0.39 / 0.49 ms |
| Sequential GET 100× avg / p95: `/channels` | 0.20 / 0.29 ms | 0.54 / 0.66 ms |
| Sequential GET 100× avg / p95: `/network` | 0.14 / 0.18 ms | 0.28 / 0.39 ms |
| Load 50 req / 4 concurrent, median of 3: `/power` | **3,768 rps**, p50 0.71 ms, p95 3.86 ms | **2,628 rps**, p50 1.27 ms, p95 3.84 ms |
| Load 50 req / 4 concurrent, median of 3: `/channels` | **3,047 rps**, p50 1.02 ms, p95 3.77 ms | **1,715 rps**, p50 1.92 ms, p95 4.67 ms |
| Invalid `POST /v1/session` (400), 30 req / 4 concurrent, single trial | 2,346 rps, p50 0.92 ms, p95 5.95 ms | 2,062 rps, p50 1.54 ms, p95 3.45 ms |

Both gates answered all requests with expected statuses and zero transport
errors; the Python reference was stopped after the trial and `:8091` remained
on the Rust gate. Results are single-host, simulated-plant measurements; repeat
on the target release host before making broader performance claims.

### High-detail pixel-art post-processing (2026-12-23)

Measured locally on the **M2 Pro, 16 GB** with the real `PixelArtServer`
request path (synthetic 1024/2048 px reference and mask, 32-colour palette,
binary-alpha RGBA cutout, `include_legacy_cutout_alias: false`, base64 reply;
this measures post-processing and transport only, not MFLUX inference):

| Native grid → target | Request time | Reply size | Output |
|---|---|---|---|
| `1000 → 4000` (4×) | **0.74 s** | **2.94 MiB** | 4000×4000 RGB + RGBA cutout |
| `2000 → 4000` (2×) | **1.44 s** | **7.75 MiB** | 4000×4000 RGB + RGBA cutout |
| `2000 → 4096` (2× with 48 px padding) | **1.63 s** | **7.96 MiB** | 4096×4096 RGB + RGBA cutout |

The actual detail is the native grid, not the canvas: use a base render at
least as large as `native_size` and inspect `render_settings.source_grid` /
`source_limited`.

## Local PDF and OCR extraction benchmark (2026-12-24)

Measured on the **M2 Pro, 16 GB** with the installed local tools
(`pdftotext`, `pdfinfo`, `pdftoppm`, `tesseract`). Fixtures are generated
temporarily by `python3 scripts/benchmark_pdf.py` (text PDFs with optional
Flate-compressed streams; scanned PDFs are rasterized text images); each row
extracts with `pages_limit=0`, `char_limit=4000` and reports the bounded
excerpt, not full model input. No model call or network transfer occurs.

| Case | Bytes | Tool path | Pages read | Chars extracted | Time |
|---|---:|---|---:|---:|---:|
| Short text (1 page) | 928 | `pdftotext` | 1/1 | 228 | **0.021 s** |
| Long text (50 pages, 30 lines/page) | 130,206 | `pdftotext` | 50/50 | 72,029 | **0.031 s** |
| Dense text (100 pages, 45 lines/page, compressed) | 69,919 | `pdftotext` | 100/100 | 217,739 | **0.050 s** |
| Extreme text (500 pages, compressed) | 191,101 | `pdftotext` | 500/500 | 118,959 | **0.050 s** |
| Scanned 2 pages (large print) | 112,702 | `pdftoppm+tesseract deu` | 2/2 | 67 | **0.633 s** |

The short/long/dense cases exercise page-count and character bounds;
extreme exercises 500-page page-tree handling. Scanned OCR is capped at
**8 pages / 150 dpi / 16 MiB per page / 180 s** and reports the capped
`pages_read`. Hybrid PDFs OCR only empty pages in the requested window.
These are local CPU smoke measurements, not an energy or OCR-quality claim.

## Jetson Orin Nano Super 4-way A/B (2026-12-08)

All four candidates were measured on **Jetson Orin Nano Super (7.4 GiB usable
unified RAM, JetPack 6 / R36.5.2, CUDA `llama-server`)** using identical
prompts: German voice answer (`de_voice`), German arithmetic
(`de_logic`: `3 × 2.4 kWh × 75% = 5.4 kWh`), and an OpenAI `tool_call` schema,
with power sampled on the onboard **INA3221 `VDD_IN`** rail.

| Candidate (Jetson Orin Nano Super, CUDA) | Weights / ctx | `de_voice` (wall / pp) | `de_logic` (`5.4 kWh`) | `tool_call` (wall / pp) | Avg `VDD_IN` | `tok/J` | Peak RSS / avail RAM | Verdict |
|---|---|---|---|---|---|---|---|---|
| **`gemma-4-E2B-it-qat-UD-Q4_K_XL`** | **2.5 GiB / 16384 (q8 KV)** | **33.61 tok/s** (1.76 s / pp 489) | **37.10 tok/s** (0.90 s, **OK**) | **36.32 tok/s** (**0.39 s** / pp 1113, `tool_calls`) | **12.35–16.27 W** | **2.23–2.72** | **3407 MiB / 1710 MiB avail** | **Active winner (deployed)** |
| `bonsai-9b` (previous baseline) | 2.4 GiB / 16384 | 17.20 tok/s (4.83 s) | OK (`5.4 kWh`) | 16.65 tok/s (4.06 s / pp 243) | 14.5–15.3 W | 1.13–1.15 | 3713 MiB / ~1.2 GiB avail | Retired (kept on disk as rollback) |
| `gemma-4-E4B-it-qat-UD-Q4_K_XL` | 4.0 GiB / 8192 (q8 KV) | 18.99 tok/s (3.60 s) | OK | 20.58 tok/s (1.35 s / pp 463) | 14.2–15.3 W | 1.34–1.35 | **4893 MiB / 97 MiB avail** | Rejected (OOM risk; MTP swapped 578 MiB → 11.8 tok/s) |
| `gemma-4-E4B-it-qat-UD-Q2_K_XL` | 3.0 GiB / 16384 (q8 KV) | 11.60 tok/s (11.46 s) | **FAIL** (`1.8 kWh`) | 11.91 tok/s (1.65 s) | 11.8–12.9 W | 0.92–0.98 | 4094 MiB / 1062 MiB avail | Rejected (slow & math regression) |

`gemma-4-E2B-it-qat-UD-Q4_K_XL` doubles warm decode throughput over `bonsai-9b`,
cuts OpenAI tool-call wall time **10×** (4.06 s → 0.39 s), reaches **2.72 tok/J**
on these voice-turn samples (2.4× higher energy efficiency), solves the explicit
German calculation fixture,
and leaves 1.7 GiB of free RAM with zero swap growth.

## Jetson native concurrency (2026-12-10)

Tested `gemma-4-E2B-it-qat-UD-Q4_K_XL` on Jetson Orin Nano Super (7,607 MiB,
`MAXN_SUPER`, CUDA 12.6 / L4T R36.5.2, llama.cpp `8d0323c`). Both profiles
offloaded all layers to CUDA and used `q8_0` KV with continuous batching.
Each profile received two bursts of two simultaneous streaming requests with
128 completion tokens per request. Latency and throughput were observed at
the client through Powergate in development mode. Module power was sampled
every 500 ms on the INA3221 `VDD_IN` rail and integrated over the burst.

| Profile | Aggregate completion tok/s | Median first token | Median completion | Module W median / peak | Completion tok/J |
|---|---:|---:|---:|---:|---:|
| `--ctx-size 16384 --parallel 1` | 36.83 tok/s | 3.56 s | 6.94 s | 17.28 / 17.40 | 2.14 |
| `--ctx-size 32768 --parallel 2 --no-kv-unified` | 61.64 tok/s | 0.18 s | 4.15 s | 18.21 / 18.66 | 3.41 |

The two-slot run peaked at 6,000 MiB used and 56 °C on the GPU, with no
swap growth. Two simultaneous 11.6K-token prompts returned distinct expected
codes without errors. A 16K shared KV pool ran out of context on those same
prompts. The benchmark profile reserved 16K independently per slot and the
Powergate example estimates 20 W for the Jetson channel. The throughput and
power comparison covers the four short requests at each setting.
[llama.cpp server batching](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README-dev.md#batching)

The installed unit was also checked after restart. A separate two-stream
canary through Powergate delivered 256 tokens at 53.49 tok/s across both
streams. Two simultaneous 11.6K-token prompts again returned their distinct
reference codes. The worker had about 1.4 GiB available after the test.

## Bounded task latency and Jetson energy (2026-12-11)

The placement example's status role uses time to a correct structured call.
A German prompt requested either the time or the power status. The request
offered and forced just that tool. Success required the expected channel
and model, a tool-call finish, the correct function and empty JSON arguments.
The separate lookup task required an exact order code from a one-line label.
The panel stops at the model reply. It does not execute the tool or time TTS.

Four measured pairs per task and host followed a warm-up pair. Requests
had temperature zero and a 64-token cap, with alternating order of channel
defaults and `chat_template_kwargs.enable_thinking=false`. Entries show
**correct / 4 and median wall seconds among correct replies**. The baseline
gate had no tool-specific defaults. The real workers ran through Powergate
in development mode. Plant admission and whole-house power were not measured.

| Host and pack | Lookup, default | Lookup, thinking off | Forced call, default | Forced call, thinking off |
|---|---:|---:|---:|---:|
| Jetson Orin Nano Super, Gemma 4 E2B QAT UD-Q4_K_XL (CUDA) | 4/4 · 0.226 | 4/4 · 0.225 | 4/4 · 0.305 | 4/4 · 0.306 |
| ThinkPad T14s Snapdragon X Elite, LFM3-1.7B QAD Q4_0 (Hexagon) | 0/4 | 4/4 · 0.229 | 2/4 · 1.186 | 4/4 · 0.315 |
| Same T14s, Qwen4-35B-A3B UD-IQ2_XS (CPU) | 0/4 | 4/4 · 1.193 | 4/4 · 6.108 | 4/4 · 4.571 |
| Apple M2 Pro 16 GB, Gemma 4 12B IT 4-bit (MLX) | 4/4 · 0.955 | 4/4 · 0.959 | 4/4 · 1.450 | 4/4 · 1.585 |

All eight failed default lookups on the T14s reached the token cap. The
Qwen CPU service reported llama.cpp build `b13146-ade310008`, and the Jetson
reported `b1-8d0323c`. Both T14s example channels now disable thinking for
the two named forced calls. Other requests use their existing defaults.
The lookup result is evidence for similarly bounded extraction experiments.
This panel did not test reasoning quality, cold-start performance or the
time to answer a general question. Models and packs differ between hosts.

A separate rollout check exercised the channel defaults through the gate.
Each setting had one warm-up per tool, then four scored calls alternating
between power and time. The T14s Hexagon LFM3 pack in the table returned
2/4 correct calls before the change and 4/4 after it. The median among
correct replies was 1.21 s and 0.29 s respectively. On the same T14s,
the Qwen4 CPU pack returned 4/4 in both runs, with medians of 2.53 s
and 1.07 s. These short runs included a service restart between settings.
They establish that the installed defaults worked for both tools. Use the
paired benchmark below for comparisons under controlled load.

**Concurrency and power.** On the two-slot Jetson, 32 alternating pairs
per setting used the default lookup task. Each pair carried the same two
codes in the serial and concurrent conditions. All 128 timed requests passed.

| Jetson lookup | Median pair wall | Median individual wall | Mean module W during requests | Gross module J / correct lookup |
|---|---:|---:|---:|---:|
| Two requests in sequence | 0.450 s | 0.224 s | 15.24 | 3.44 |
| Two concurrent requests | 0.297 s | 0.291 s | 15.22 | 2.38 |

For energy, sample the INA3221 channel labelled `VDD_IN` on the Jetson.
Multiply millivolts by milliamps and divide by one million for watts. Here
the sampler ran over one persistent SSH connection with a 25 ms sleep
(median inter-sample arrival 26 ms, maximum 46 ms). Integrate by trapezoids
over each client-timed pair, interpolating at its endpoints. Divide summed
joules by successful lookups. The module figure includes its idle draw
during requests and excludes other machines, network power and time between
pairs. Sensor update rate and transport timing limit precision on these
short windows. A separate eight-pair run without rail polling also favored
concurrency for pair wall time (0.353 s versus 0.452 s).

**Load and portability.** Twelve more Jetson pairs per setting used the two
forced status calls. All 48 requests passed. The individual median rose
from 0.303 s alone to 0.402 s at two clients, while the pair finished sooner
(0.418 s versus 0.604 s). The idle NPU's 0.315 s therefore falls between the
two Jetson measurements. This supports retaining the NPU as a qualified
alternative when the GPU is busy. The idle GPU and NPU medians are only about 10 ms apart
in four trials. Changing the GPU entry to 0.320 s in the example already
moves that role to the NPU. Enumerating all 16 online/offline combinations
of its four nodes assigns the role to GPU in eight, NPU in four, MLX in
two and leaves it unplaced in two. These are scenario counts, not failure
probabilities. An independent rail-sampled run of 16 pairs per setting also
passed every forced call. Module energy per correct call was 4.75 J serial
and 3.05 J concurrent, with median individual latency of 0.301 and 0.355 s. The static placement report has no live queue information. On a different machine, re-run the panel with its actual
pack, prompt, context, concurrency and power rail before using its median.

To repeat on an explicitly named local channel:

```bash
python3 scripts/benchmark_placement.py --model jetson:gemma4-e2b --pairs 4
python3 scripts/benchmark_placement.py --model jetson:gemma4-e2b --pairs 32 --burst-comparison
python3 scripts/benchmark_placement.py --model jetson:gemma4-e2b --pairs 12 --burst-comparison --burst-workload forced-status
```

The script emits one JSON line per trial or pair and marks warm-up as index
zero. Burst rows include both endpoints on the client's monotonic clock for
alignment with an external rail sampler. If a channel already applies a tool
default, the default arm measures that configuration.

## Vision response checks on Apple Silicon (2026-12-14)

The Mac M2 Pro 16 GB with Gemma 4 12B IT 4-bit and `mlx-vlm` 0.8.1
returned four HTTP successes through a gate with simulated surplus.
It gave exact answers for blue and yellow, called green “Dark green,”
and called red “Black.” The red error also occurred on direct requests
in PNG and JPEG, with and without the server's token suppression
parameters. The same worker read the printed code 274 on synthetic red and
white cards, directly and through the gate. These checks cover separate
visual tasks. The Pi NPU serves object detection and scene classification.

Run the four colour checks on an instruction-following vision channel
with enough power for a grant:

```bash
python3 scripts/benchmark_placement.py --vision \
  --model vision:mlx-community/gemma-4-12B-it-4bit
```

The panel prints the routed model, expected colour, reply, and elapsed time.
It exits with a failure if any route or answer misses the match.

On the Pi AX650, the Darknet reference dog photo returned dog, car and
bicycle through Powergate as PNG and JPEG. The astronaut portrait reached
the person threshold as JPEG but missed it as PNG. Chelsea the cat remained
below the detection threshold in all three encodings. This small panel
shows input sensitivity. A format conversion alone cannot qualify the
detector for a new task.
[Reference dog photo](https://github.com/pjreddie/darknet/blob/master/data/dog.jpg)
· [scikit-image example photos](https://scikit-image.org/docs/stable/api/skimage.data.html)

## SmolSwarm-9B multi-agent worker on the workstation (2026-12-17)

- Host: Apple M2 Pro (16 GB), macOS 27.2.1. Pack
  `models/smolswarm-9b/SmolSwarm-9B-Mixed-Q4_K_XL.gguf` (5.97 GB, mixed
  Q4_K_XL), runtime `workers/gguf-text/start.sh` (Homebrew `llama-server`,
  jinja template, flash attention, q8 KV cache).
- Profiles: gentle default 2 slots × 32,768 (keeps the workstation
  responsive), batch profile `GGUF_SLOTS=4 GGUF_CTX=262144` (4 × 65,536)
  opt-in for scheduled background runs.
- Decode (measured 2026-12-17 with a foreign TypeScript build holding about
  two cores): serial 6.6 / 16.1 / 16.5 tok/s (median 16.1). Two parallel
  members: 8.2 and 8.5 tok/s each, 16.5 tok/s aggregate — parallel slots do
  not scale on this host; the four-slot profile reached 13.9 tok/s aggregate
  under heavier load and buys no throughput here.
- Contract: `chat_template_kwargs.enable_thinking=false` is part of the
  model's contract and set by the channel (`params`); with thinking on, a
  completion burns its cap silently and returns empty `content`.
- The gate's counted-context check works against llama.cpp:
  `POST /v1/chat/completions/input_tokens` returns `input_tokens`; the
  channel declares a 32,768 per-slot window.
- Model load is mmap-fast (~0.4 s to `model loaded`); the first prompt pays
  warmup (~0.6 s per token before graphs are reused).

## Team runs on the workstation (2026-12-17)

- Host: Apple M2 Pro (16 GB), macOS 27.2.1. Model `smolswarm-9b` through
  the `fleet` alias, gentle profile 2 slots × 32,768. The alias answered
  with `X-Power-Model: smolswarm:smolswarm-9b`; every member of a run goes
  through the gate, no member names a worker.
- Two members plus a verifier, one file each: 344 s wall clock, outcome
  `done`, one sign-off, no failed tool call. Tokens per member: 5,106
  (worker), 6,303 (worker), 6,479 (verifier), 8,184 (coordinator). The
  second commit landed after the first push was refused, so the rebase
  path was exercised in a real run.
- The same task before the prompt layer was repaired: 421 s, outcome
  `stopped`, the test member silent for 7 minutes in a refused push, the
  verifier signing off twice, and `swarm_wait` run as a shell command.
- Four members (three workers plus a verifier) do not fit the gentle
  profile: the worker served the members one after another and the run
  needed more than 20 minutes. The gate log shows 41 requests served by
  `smolswarm` and 7 by `t14s-cpu` (qwen4-35b-a3b) while the local slots
  were busy, all with status 200 — the alias fallback works, and the wait
  was throughput, not routing. The batch profile (4 slots) is the opt-in
  for such a run.
- A member that no post names never wakes up. In the four-member run one
  worker never started: zero turns, no session, no model request in the
  gate log. The board wakes a member only when a post mentions it, so
  every brief has to carry the member's own name.
- One model call on this host took 5:26 (68 s to the first token, 325 s
  total) with a growing context, while a foreign qemu virtual machine
  held the CPU at 103 %. A team on this host is a time budget, not a
  speed-up: three workers plus a verifier need 20 minutes or more with
  the gentle profile.
- Context of the fleet workers, measured on 2026-12-18: `t14s-cpu`
  (qwen4-35b-a3b) reports `n_ctx` 8192 with one slot and silently truncated
  a ~20k-token prompt to 4031 tokens; `jetson` (gemma4-e2b) reports 20480
  with two slots and answered the same prompt. A team member carries 100+
  messages, so the 8192 window is the limit for a team on the T14s.
- The local 9B worker is weak as an agent, not as an answerer. With the
  prompt layer repaired it still parked after its claim instead of
  writing the file, and it called `swarm_wait` when it meant to create
  one. The 35B worker on the T14s (qwen4-35b-a3b) posted the same claim
  eight times in a row. Both are agent failures, not routing failures:
  a team needs a model that holds a plan over several turns.
- Planning a run through the coordinator costs several turns before the
  board exists: seven model calls and about ten minutes for a two-file
  task. The harness does not pay that price: one planning turn at the gate
  (9.4 s on the loaded host) returned one instruction per file — "Define a
  function alpha_sum(a, b) that returns a + b" and the same for beta —
  and the coordinator only coordinates. The batch profile (4 slots) and an
  idle host are the levers for the work itself, not a better prompt.

## Voice on the workstation and Pi 5

A dated split-chain benchmark ran on the Raspberry Pi 5's four Arm CPU cores
for Vosk ASR and `marselnenaj/tiny-voca-de` TTS. On synthetic German test
speech, Vosk `de-0.21` int8 measured 1.4 s for 6 s of speech with 0 % word
difference on that test set (whisper-base int8: 4.5 s/~10 %; whisper-small:
10.8 s/7 %). The closed-vocabulary Vosk alternative was faster but missed
some test words. The TTS model has 4.5 M parameters (code v0.1.2, model v0.1.1)
and uses Vocos big to reduce metallic artifacts; plain ONNX measured 22×
realtime and the filter stage about 24× on that device. The workstation-side
orchestrator holds no model weights. A gated end-to-end voice timing was
measured at 2.5–3.4 s for the earlier `bonsai-9b` host/runtime combination;
with `jetson:gemma4-e2b` the brain stage drops further (1.76 s voice turns and
0.39 s tool calls measured directly). Powergate grants a voice session as
minutes of continuous draw (`voice_*` policy keys, alias `VOICE_ALIAS=voice:chain`)
and does not proxy the frame stream.

### Synthetic German ASR (2026-12-11)

The same 20 clips were passed to Mac ASR and the Pi 5 ASR endpoint. The Mac
used the M2 Pro GPU and `mlx-community/parakeet-tdt-0.6b-v3` through
`parakeet-mlx` 0.8.0. The Raspberry Pi 5 used Vosk `de-0.21` on CPU.
Mac timing includes 48 kHz to 16 kHz conversion, features and decoding
after model warm-up. Pi timing includes its client conversion and LAN
request to the running worker.

| Recognizer | Median time | Target terms | B-Movie | Word edits |
|---|---:|---:|---:|---:|
| Parakeet, default greedy decoder | 96 ms | 18/26 | 3/6 | 22/172 |
| Vosk | 977 ms | 19/26 | 4/6 | 26/172 |

Target terms were B-Movie, A-Film, C-Movie, PDF, CC-BY, USB-Stick,
Mockumentary, Roadmovie, DAB-Antenne and UKW-Radio. Both scores ignore case
and punctuation and count `Road Movie` and `D A B` as `Roadmovie` and
`DAB`. Parakeet beam search with a beam of two, boxcar resampling and a
97-tap low-pass resampler each still recognized 3/6 B-Movie instances.
Parakeet also produced `D-Movie` with a higher score on the incorrect
letter than on one correctly recognized `B`. The runtime uses the existing
Pi fallback for an empty local transcript. On a direct replay, the Pi
recovered words from the local empty result and misheard one phrase in
that sentence. These clips exercise recognizer behavior on synthetic audio.

Use the German Anna and Reed voices with macOS `say` for each of the
following lines and convert each clip to mono 48 kHz float32 PCM. Use the
runtime's regular audio conversion for each recognizer.

```text
Wir schauen heute Abend einen B-Movie.
Welchen B-Movie würdest du empfehlen?
War das ein A-Film oder ein B-Movie?
Die Reihe beginnt mit einem C-Movie und endet mit einem A-Film.
Zeig mir bitte das PDF mit der CC-BY-Lizenz.
Nimm für den nächsten Test den USB-Stick.
Ist dieser Film ein Mockumentary oder ein Roadmovie?
Die DAB-Antenne steht neben dem alten UKW-Radio.
Spiele bitte die dritte Folge des deutschen Hörspiels.
Wie lange dauert der Film im kleinen Kino?
```

### Pi 5 shared voice CPU (2026-12-10)

An isolated A/B/A HTTP canary on a four-core Raspberry Pi 5 used
`tiny-voca-de` v0.1.2 with the v0.1.1 ONNX model, Vocos big, ONNX Runtime
1.32.0 and the live Vosk `de-0.21` endpoint. Each profile handled
eight TTS calls alone and eight paired with simultaneous ASR. The
candidate kept the default worker counts and disabled ONNX intra-op
thread spinning.

| Profile | Solo TTS p50 | Paired TTS p50 / max | Paired ASR p50 | TTS process CPU time per 16 requests |
|---|---:|---:|---:|---:|
| Default pools, first baseline | 281 ms | 607 / 718 ms | 595 ms | 18.80 s |
| ONNX spinning disabled | 239 ms | 441 / 671 ms | 581 ms | 12.93 s |
| Default pools, repeated baseline | 264 ms | 611 / 731 ms | 557 ms | 18.60 s |

The candidate cut paired synthesis latency by about 27% and consumed
about 31% less TTS process CPU time. A two-thread limit improved some
paired timings and slowed solo synthesis, while one thread slowed both
synthesis cases. A separate six-fixture TTS-to-Vosk check across both
German voices recognized all 52 reference words in every arm. WAV
format and sample counts matched, with no clipping. Repeated synthesis
produced variable PCM in the baseline as well. The test did not meter
rail energy or judge listening quality. [ONNX Runtime thread management](https://onnxruntime.ai/docs/performance/tune-performance/threading.html#thread-spinning-behavior)

In a December 15 loopback test, the optional Phonon worker used
`ptts` 0.9.0 with public Phonon 31M English Q8 on CPU. Four synthetic
utterances ran four times after the first request. Complete WAV response
time was 195 ms p50 and 290 ms p95 on Apple M2 Pro, and 745 ms p50
and 1049 ms p95 on Raspberry Pi 5. Both returned 24 kHz mono PCM16.
The Mac test also passed through Fluxibri's 48 kHz resampler.

On the Pi 5, a subsequent LAN A/B test used Phonon 40M German Q8 with
`ptts` 0.9.0. Four German sentences across two voices gave eight requests
per worker. Phonon took 752 ms median and 1259 ms maximum to return a
complete WAV. Tiny-voca-de with Vocos big took 244 ms median and 545 ms
maximum. Pi Vosk found the expected words in all eight utterances from
each worker. A short Phonon cue took 713 ms while Vosk transcribed a
separate clock question. This test did not meter energy or score listening
preference. [Phonon worker setup](operations.md#run-the-optional-phonon-speech-worker)

On the Pi 5, `sanotts` 0.7.0 with `de-nano` produced 24 kHz German audio
for twelve warm requests over four synthetic phrases. The in-process
median was 3 ms to the first audio chunk and 41 ms to complete synthesis.
The probe loaded the voice from disk and blocked network connections.
These times cover synthesis, excluding the HTTP service, player and dialogue
stages. The installed service returned 12 complete WAV responses over
the LAN in 68 ms median and 361 ms maximum for four synthetic phrases.
A managed clock turn with injected audio exercised Pi Vosk, the voice brain
and the new worker, producing 6.56 seconds of 48 kHz client audio.
[sanoTTS worker setup](operations.md#run-the-sanotts-speech-worker)

The retired end-to-end Haru-4B tier is archived under `archive/` and is
**not** a fallback. It has no installed entry point and is not part of
`fluxibri voice`.

The voice client is half-duplex: a committed turn is one utterance, and only
a non-empty transcript proceeds to the brain. The native client's turn
machine uses layered noise rejection in `voice/client/Shared/Audio.swift`:

1. **adaptive noise floor** trained only in unambiguous listening time,
   with a 0.5 s hold after the model stops (its tail must not train it);
   `threshold = max(0.015, floor × 4)` — in silence the quiet-voice base
   stays, a noisy room raises its own bar.
2. **crest factor** (peak/RMS per 20 ms window): voiced syllables sit near
   1.4–2, fricatives under 5, a click or key strike above 10 because one
   sample carries the energy. Energy alone cannot tell a knock from a word
   — the same conclusion Deepgram's barge-in guide publishes.
3. **five consecutive voice-shaped windows (100 ms)** to open a turn,
   not three energy windows (60 ms).
4. **0.25 s of registered voice to commit**, not just 0.3 s of buffer —
   this closes the worst path: a turn accumulated during a model pause was
   sent the moment the model resumed, which is what "reacts and interrupts
   mid-answer" looked like.

Every threshold lives in one marked tuning block in `Audio.swift`; the
server's word gate stays the last line of defense. For device acceptance,
follow the microphone test in `voice/README.md`: background sounds must not
interrupt a response, while quiet speech should still start a turn.

### Opt-in local neural turn detection (experimental, 2026-12-27)

Two local CPU ONNX turn-detection models are integrated as opt-in experiments
behind `profile.voice.turn_detector` in the isolated workstation sidecar
(`voice/turn_worker_process.py`, default `"dsp"`). Neither runs on the Pi 5
(where continuous audio inference would contend with resident Vosk `:8086`,
TTS `:8186/:8185/:8085`, and vision `:8082`), and neither is promoted to
default without passing `scripts/bench_turn_detection.py`.

| Candidate | License &amp; artifact | Architecture &amp; invocation | Upstream claims (not local measurements) | Fluxibri Mac M2 Pro (16 GB) status |
|---|---|---|---|---|
| **`pipecat-ai/smart-turn-v3`** (`smart_turn_v3`) | BSD-2-Clause; ~8–11 MB INT8 ONNX | Whisper-tiny-style log-mel encoder; **23 languages incl. German**; invoked **only on speech pauses** over trailing up to 8 s (16 kHz mono); **no AEC required** | ~12–20 ms CPU per pause check (upstream) | **OPEN (unmeasured):** step p50/p95 ms, RSS, CPU %, watt draw, German premature-EOT rate |
| **`anandh8x/ATD-Nano`** (`atd_nano`) | Apache-2.0 (head) + BSD-2-Clause (frozen Smart Turn v3 encoder); **34.71 MB FP32 ONNX** (8.59M params: 7.79M frozen encoder + 0.80M pooled/16-prosody/GRU head) | Streaming **exact 320 ms (5,120-sample @ 16 kHz mono)** chunks + boolean `assistant_playing`; stateful (`reset()`); 8 classes → `stop_playback` &amp; `commit_turn`; **requires external AEC** (`profile.audio.aec: true`) | ~91 ms / 320 ms chunk (~3.5× RT laptop CPU); *Full-Duplex-Bench v1.5* (498 English clips): stop ≤0.64 s 48.50%, ≤1.0 s 78.00%, ≤1.6 s 98.00%; **false stops: 77.00% side-talk, 36.00% background speech, 31.63% backchannel** (48.21% avg); **`commit_turn` unmeasured**; zero German eval | **OPEN (unmeasured):** step p50/p95 ms, RSS, CPU %, watt draw, German barge-in &amp; EOT accuracy |

**Key caveats before promotion (Rule 6):**

- **All local numbers are OPEN (unmeasured).** Apple M2 Pro (16 GB) p50/p95
  step latency, sidecar RSS, CPU %, electrical watt draw, and German household
  accuracy (complete questions, German verb-final pauses, German backchannels,
  and room side-talk/noise) have not yet been measured on Fluxibri hardware.
- **ATD-Nano household false-stop and AEC limits:** ATD-Nano accepts only the
  boolean `assistant_playing` flag (not speaker reference audio), so running
  barge-in on loudspeakers without Core Audio `VoiceProcessingIO` AEC triggers
  self-interruption. Its upstream English false-stop rates (77% side-talk,
  36% background speech, ~32% backchannel) and unmeasured `commit_turn` make
  it unsuitable as a household default unless local German evaluation passes
  the PRD gates.
- **Sources:** [Smart Turn v3 model card](https://huggingface.co/pipecat-ai/smart-turn-v3) ·
  [Smart Turn repository](https://github.com/pipecat-ai/smart-turn) ·
  [ATD-Nano model card](https://huggingface.co/anandh8x/ATD-Nano) ·
  [Operations runbook](operations.md#opt-in-neural-turn-detection)

## Names

The gate sends whatever `MODEL_SMALL` / `MODEL_LARGE` / `MODEL_VISION` say
(for the consolidated fleet: `jetson:gemma4-e2b`,
`mlx-community/gemma-4-12B-it-4bit`, and
`vision:mlx-community/gemma-4-12B-it-4bit`). They must match the `--alias` or
served model ID of the upstream worker, otherwise the upstream rejects the
rewritten request.

## Historical measurements (archived / superseded packs)

The reference measurements below were captured on earlier packs before the
2026-12-08 Gemma 4 consolidation. Wall time includes prefill unless noted.

### Earlier Apple M2 Pro (16 GB, MLX) — Ternary Bonsai & Qwen2.5-VL

| Config | Decode | Note |
|---|---|---|
| Bonsai 2.5 27B text pack, warm | 7.5–10.3 tok/s | 96-token answer, 9.2 s (2026-11-25) |
| Bonsai 2.5 27B text pack, cold | ~3.5 tok/s | first call pays model load and kernel compilation |
| Bonsai 2.5 27B vision tower loaded | 1.1 tok/s | pushes a 16 GB host into swap |
| Bonsai 2 9B multimodal | 6–27 tok/s | image input via `ask.py --image` |
| Bonsai MTP draft head | 0.5 tok/s | slower than plain decoding at these sizes; leave it off |
| `Qwen2.5-VL-3B-Instruct-4bit` (3.1 GB, `:8081`) | — | retired standalone MLX vision worker; replaced by unified Gemma 4 12B on `:8090` |

### Earlier Jetson Orin Nano Super (8 GB, CUDA) — Bonsai 2 9B power sweep

A dated Jetson Orin Nano Super (JetPack 6 / R36.5.2) measurement used
llama.cpp v1.1.0 with CUDA (`sm_87`) serving `prism-ml/Ternary-Bonsai-2-9B-gguf`
Q2_0 (2.56 GB) at `--ctx-size 8192 --parallel 2 -ngl 99` (34.3 KB KV per token):
15 W mode = 10.4 tok/s at 10.7 W; 25 W mode = 16.1 tok/s at 14.9 W;
MAXN_SUPER = 17.4 tok/s at 15.4 W (1.13 tok/J). Superseded by `gemma4-e2b`
above.

### Raspberry Pi 5 Tarkh pilot (2026-12-15)

The shared 16 GiB Pi 5 served Nanbeige 4.3 3B in the Tarkh v2 format
(`Tarkh v2.1.4`, 4,096 context, two Cortex-A76 threads and a 3 GiB
cgroup limit). Its model registry answered after 1.0 seconds. A streamed
96-token reply reached its first visible text after 4.40 seconds and
finished in 28.84 seconds under concurrent ASR and TTS calls. The worker
used no swap. It missed all three checks that required returning an
exact order code. On three synthetic audio samples each, median local
Vosk latency rose from 0.69 to 0.80 seconds and Phonon synthesis from
0.70 to 1.37 seconds during text generation. This worker stays out of
the automatic text pool on the shared board.

On the dedicated 16 GiB Pi 5, Qwen4-35B-A3B-M ran at 4,096 context on four
Cortex-A76 threads. In a paired JSON check with identical prompts,
temperature and token limits, automatic speculation returned one of
three order codes exactly and produced a four-token fragment for a
German question. With `--no-spec` it returned three of three codes and
produced a 72-token reply to the same question. Median code latency was
1.75 versus 1.78 seconds. This is a small workload check. The initial
model registry opened in 14.0 seconds. A later socket-activated request
with cached files completed in 3.9 seconds. The active process used
about 7.9 GiB RSS and zero swap. It exited after 60 seconds with no
open connections.

A separate socket test used a seven-second SSE stream and a three-second
idle interval. The engine stayed available until the connection closed,
then the next request got a new backend process. An isolated Powergate
test dispatched three simultaneous requests to three mock workers and
refused the third before forwarding when simulated surplus was lower.
On December 16 the dedicated Pi's installed Tarkh 2.1.4 profile returned
three of three fresh order codes through an isolated Powergate at simulated
surplus. The first request took 4.06 s from an unloaded model and the next
two took 1.86 and 2.04 s. A low-power refusal left the model unloaded. The
worker became inactive again after the proxy's 60-second idle interval.
The installed gate lists only a named, text-only pilot over a loopback SSH
forward. A request on that named route returned the expected code in
3.54 s. Its 27 W accounting value is an estimate. Active and standby draw
have yet to be metered. Tarkh 2.2.0 is a separate qualification candidate
for the same pack.
[Tarkh release](https://github.com/RubenTorney/tarkh/releases/tag/v2.1.4) ·
[Tarkh 2.2.0](https://github.com/RubenTorney/tarkh/releases/tag/v2.2.0) ·
[Nanbeige weights](https://huggingface.co/RTorney/Nanbeige4.3-3B-Tarkh-v2/tree/ed456612f96b53ddac4354051764ad718ec215da) ·
[Qwen4 weights](https://huggingface.co/RTorney/Qwen4-35B-A3B-Tarkh-v2/tree/d7699cd5daac4abd898c9ce9550af52d5d04d8ce)

#### Ternary candidates for the dedicated Pi

Loyal 6GB ships a 6.16 GB GGUF with documented CPU execution on a pinned,
patched llama.cpp. PrismML Bonsai 2.5 27B ships a 7.67 GB Q2_0 pack for
upstream llama.cpp b11556 or newer. Its 5.99 GB PTQ1_0 pack uses PrismML's
fork. Both are candidates for the dedicated 16 GiB Pi. The file size is
one input to qualification along with context memory, swap, cold-start
latency and correctness on the same plain-text tasks as the Tarkh pilot.
[Loyal release](https://huggingface.co/LoyalAI/loyal-6gb) ·
[Bonsai release](https://huggingface.co/prism-ml/Ternary-Bonsai-2.5-27B-GGUF)

### Earlier Raspberry Pi 5 CPU text (retired 2026-12-08)

- `Ternary-Bonsai-2-4B-gguf` Q2_0 (1.21 GB, `pi-llama.service` on `:8083`, 32k
  ctx, 4 threads): warm decoding measured 4.4–4.8 tok/s (~0.44 tok/J). Retired
  on 2026-12-08 so the Pi 5 stays dedicated to AX650 NPU vision, ASR, and TTS.
- `Inkling-2-Mini-GGUF` UD-IQ2_XXS (8.49 GB, `pi-inkling.service` on `:8084`):
  ~1.4 tok/s warm; retired.

### Pi 5 AX8850 vision (2026-12-10)

The Pi 5 used AXCL host 3.6.6, the vendor `axcl_sample_yolov5s` and
`axcl_sample_classification` programs, `yolov5s.axmodel`, and
`mobilenetv2.axmodel`. Overlapping the two commands for one image reduced
the median loopback HTTP time from 1,202 to 726 ms. The response JSON matched
exactly in 20 paired requests across five fixtures. Eight requests in pairs
also matched, with the second request waiting for the first image to finish.
In the resource canary, aggregate worker and subprocess RSS peaked at 62 MiB,
up from 46 MiB. The Pi retained at least 11.95 GiB available memory and the
CPU reached 48 °C during that run.
During rollout, five requests through Powergate in simulated-sun mode matched
exactly, with median response time changing from 1,127 to 709 ms.

An isolated resident PyAXEngine prototype on the same weights reached a 59 ms
median on 25 warmed requests for one image. Its five-image comparison changed
some box coordinates and classification rankings and missed a small person
detection in one fixture. The prototype used OpenCV 5.1.0 while the vendor
programs embed OpenCV 4.5.5 and their own preprocessing. Process shutdown also
reported cleanup errors when it released AXCL sessions outside their owning
thread. The supported worker uses the vendor programs.

### Earlier candidate comparison on Mac (2026-12-02)

`unsloth/Qwen3.5-9B-GGUF` UD-Q4_K_XL (5.97 GB, temporary `llama-server` on
`127.0.0.1:8087`) was compared against `jetson:bonsai-9b` at `temperature 0`:
1-word batch 0.3–0.9 s vs 2.0–2.7 s, summary 2.6 s vs 6.8 s, voice turn
4.3–9.0 s vs 8.0 s, 5/5 then 6/8 logic on both. This experiment introduced
`CHAIN_TEMPERATURE=0.0` and the persona rule that no search is announced
without an actual tool call.

## External measurement: Qwen4-35B-A3B on four Pi 5 (2026-12-11)

The pi-infer team split a 35B mixture-of-experts model across four Raspberry
Pi 5 boards with 4 GB each, connected by gigabit Ethernet. Each board loads a
3.8 GB shard. The first board serves the request.
[Upstream benchmark and configuration](https://github.com/mfranzon/pi-infer/blob/f453043de406d8f968887a3ceadcde3fde495168/docs/PLAN.md)

| quantity | value | scope |
|---|---|---|
| decode | 9.7 tok/s, ~9 tok/s in chat | stated by the author for the four-node arrangement |
| prefill, LFM3-1.7B q4 | ~85 tok/s | one Pi 5 |
| decode, one Pi 5, LFM3-1.7B q4 | ~11.7 tok/s | one Pi 5 |
| draw per node | **unmeasured** | — |

The result demonstrates that the model fits across these boards. Comparing
energy per answer requires a measurement covering all four boards and their
network connection. [Worker admission decision](decisions.md)

## BigMoeOnEdge as an external worker reference

[BigMoeOnEdge](https://github.com/Helldez/BigMoeOnEdge) offers a local
OpenAI-compatible server for mixture-of-experts models. Its streaming mode
keeps frequently used experts in memory and loads missing experts on demand.
Cache hits and misses therefore incur different storage costs.

Fluxibri has no serving-power measurement for this runtime on a reference
host. A comparison would need the host, pack, cache conditions, task quality,
elapsed time and whole-system joules per completed task. Throughput alone
cannot determine whether streaming saves energy. BigMoe is documented here
as an engine reference and has no configured channel or power-budget entry.

## Draw table (for the Wh budget)

`draw_w` is what the upstream burns while serving, charged per second of
proxied request time. One row is measured on the rail; the rest are
estimates, marked as such, and all err high — an overstated draw spends
the day's budget sooner, which is the safe direction:

| channel | draw_w | tok/s warm | tok/J | how known |
|---|---|---|---|---|
| **jetson `gemma4-e2b`** | **20.0 W** (18.66 W observed peak) | **61.64** aggregate at concurrency 2 | **3.41** | **measured**, INA3221 `VDD_IN`, two short simultaneous requests at a time (2026-12-10) |
| **mac `gemma-4-12b` (`text`)** | **35.0 W** | **10.7** (13.1–17.2 raw; 15.3–23.9 MTP) | ~0.31 | estimate, Apple M2 Pro package power band under MLX decode |
| **t14s `lfm3-1.7b` (Hexagon HTP v73)** | **15.0 W** | **45.2** | ~3.0 | estimate, conservative laptop NPU ceiling; hardware rail meter not yet calibrated |
| **npu `ax-vision`** | **5.0 W** | — | — | estimate, hat + chip + PCIe; NPU itself ~1–2 W |
| **mac `vision` (`gemma-4-12b`)** | unset (`0`) | — | — | deliberately: forward passes are not budgeted yet |
| **pi-cluster `qwen4-35b-a3b` (external candidate)** | unconfigured | 9.7 (external) | — | Whole-system power has yet to be measured on the reference installation. |
| *retired: jetson `bonsai-9b`* | 15.4 W | 17.4 | 1.13 | measured, INA3221 `VDD_IN` (superseded by `gemma4-e2b`) |
| *retired: pi `bonsai-4b`* | 10.0 W | 4.4 | 0.44 | estimate, Pi 5 supply ceiling (retired 2026-12-08) |
| *retired: mac `bonsai-27b`* | 40.0 W | 7.5–10.3 | 0.22 | estimate, M2 Pro package power band (superseded by `gemma-4-12b`) |

The tok/J values illustrate why throughput alone is not enough for this
design. Re-measure on the target host before calibrating a household budget.
A background request aimed at a channel with `draw_w` 0 is refused, not
guessed — see [decisions.md](decisions.md).

## Install and serve (Apple Silicon — unified Gemma 4 12B MLX)

Prerequisites: macOS on Apple Silicon with 16 GB unified memory or more, `uv`,
and ~7 GB of disk for the 4-bit MLX pack.

```sh
workers/unsloth-text/start.sh prepare                      # uv venv + pinned unsloth
workers/unsloth-text/start.sh fetch                        # explicit model download
workers/apple-vision/start.sh                              # compatibility wrapper, :8090
# production path: scripts/setup.py --install-gate renders com.fluxibri.vision
```

For persistent operation, render and bootstrap
`deploy/hosts/workstation/com.fluxibri.vision.plist.template` as LaunchAgent
`com.fluxibri.vision` (`~/Library/Logs/vision.log`) with
`python3 scripts/setup.py --install-gate`. The worker defaults to
`mlx-community/gemma-4-12B-it-4bit` on `127.0.0.1:8090` behind
`workers/on_demand.py` and waits for `/health` to report `"model_ready": true`.
`workers/apple-vision/start.sh` is a compatibility wrapper that delegates to
the Unsloth environment. The old MTP speculative helper (`MLX_DRAFT_MODEL`)
belonged to the retired `mlx_vlm server` backend and is not used by the
Unsloth worker.

Configure Powergate's `text` and `vision` channels on `http://127.0.0.1:8090/v1`
with `"params": {"logit_bias": {"258882": -100, "258883": -100}}` (see
`deploy/hosts/workstation/powergate.env.example`). Do not point editor
integrations directly at `:8090`; the workstation ACP default is the gate on
`:8091`.

> **Legacy `workers/apple-text/` (Bonsai MLX):** The older `mlx_server.py`
> worker and its plist template remain in the repository for operators who
> still serve ternary Bonsai packs manually, but they are no longer the
> default workstation worker and have no active installer or `make` target.

## Boundaries

- On 16 GB unified memory, one resident `gemma-4-12B-it-4bit` (6.77 GB) with
  the prompt budget capped at 8,192 tokens stays comfortably resident without
  swap pressure under the on-demand proxy.
- One generation at a time. A second request waits for the lock; the gate's
  token caps exist to keep that wait short.
- Model weights are third-party artifacts with their own licenses; check the
  pack before redistributing anything derived from it.
- Treat any new host number as unmeasured until it appears in the draw table
  above with its how-known column filled.

## Snapdragon X Elite (T14s — active Hexagon NPU worker + native CPU/Vulkan lane)

All measurements below were made on the ThinkPad T14s Snapdragon X Elite
(12-core Oryon CPU, Adreno X1-85 GPU, Hexagon HTP v73 NPU, 30 GiB usable
unified RAM, kernel `7.2.0-18-qcom-x1e`, firmware
`CDSP.HT.2.9.c1-00078-HAMOA-1`, Mesa `26.0.8` turnip at measurement time,
Ubuntu 26.04.1). On 2026-12-22 the host was upgraded to Mesa
`26.2.4-1ubuntu1~26.04.1`; the older table rows below remain dated
measurements, see the Adreno notes for the updated Rusticl check.
Hardware rail power telemetry is not yet calibrated on this host; `draw_w`
remains a conservative estimate (`15.0 W`) until measured on the rail.

### Earlier Hexagon NPU channel: `LFM3-1.7B-QAD-Q4_0` (historical, 2026-12-08)

`LiquidAI/LFM3-1.7B-QAD-Q4_0.gguf` (1.0 GiB, tool-calling and reasoning
compact model) originally ran on the T14s Hexagon HTP v73 NPU via the patched
`libcdsprpc` (Queue Monitor support and FastRPC log/launcher fixes; see
[operations.md](operations.md) and the T14s FastRPC patch notes) as a
user systemd service (then `fluxibri-lfm3.service` on `:8087`, alias
`lfm3-1.7b`), routed behind the workstation Powergate as channel `t14s-lfm3`.
The `:8087` lane has since been upgraded to `Qwen3.5-4B-Q4_0` and consolidated
under the declarative `fluxibri-worker@lfm3.service` template
(`deploy/hosts/t14s/workers/lfm3.json`).

| Backend / tuning (`LFM3-1.7B-QAD-Q4_0`, T14s) | pp512 | tg128 | Note |
|---|---|---|---|
| Hexagon HTP v73 baseline (`-fa 1`) | 3722 tok/s | 40.6 tok/s | default Hexagon env |
| **Hexagon HTP v73 tuned (`OPPOLL=1`, `OPBATCH=512`, `FA_SELECT=3`, `-fa 1`)** | **3679–3753 tok/s** | **45.2 tok/s** | **+11.5% decode, zero variance; active config** |
| Hexagon HTP v73 without Flash Attention (`-fa 0`) | 1137 tok/s | 28.4 tok/s | keep `-fa on` mandatory |
| Adreno X1-85 Vulkan (`turnip`, `-fit off`) | — | 34.4 tok/s | slower than Hexagon NPU |

Serving notes (verified 2026-12-08):

- **IOVA stability envelope:** `-ub 512 -c 16384 -fit off` with
  `GGML_HEXAGON_MBUF="256M,256M"` restarts cleanly; `-ub 1024` at `-c 16384`
  hits `ggml-hex: fastrpc_mmap failed` during warmup.
- **Reasoning budget:** `--reasoning-budget 96` balances German arithmetic and
  structured tool calls (`finish_reason=tool_calls` verified on a solar-status
  schema) against Powergate's small-tier cap (512 tokens since the 2026-12-17
  budget raise).
- **Gate & thermal checks:** `fluxibri doctor` reports `ok channel
  t14s-lfm3/text`, fail-closed `503` + `Retry-After: 120` verified when PV=0 W,
  and DSP thermals stay around 54–55 °C at idle/light load.

On 2026-12-10, the single-slot Hexagon profile delivered 42.77 aggregate
tok/s with two clients. An experimental two-slot profile delivered
42.70 aggregate tok/s and nearly the same median completion time
(8.23 s vs 8.21 s), while reducing each context from 16,384 to 8,192
tokens. The deployed profile keeps one full slot. Current-time and
solar-status requests through Powergate produced the expected forced
tool call. The fleet example admits LFM3 for those calls under load on
the CUDA worker. General answers and synthesis use their configured
primary routes.

### Qwen3-8B multi-session NPU lane (2026-12-22)

The T14s Hexagon backend can spread one model across virtual HTP sessions
(`GGML_HEXAGON_DEVICES=3`, `--device HTP0,HTP1,HTP2 -ts 3,3,2 -sm layer`).
Each session has its own 32-bit FastRPC IOVA window (about 3.5 GiB usable),
so the layer split gives an 8B model enough address space while sharing the
same physical NPU. On the current ARM64 build (`c0bdc41`) the active
`t14s-npu` lane runs `Qwen3-8B-Q4_K_M` at `:8098` through the on-demand
proxy (backend `:18098`, 900 s idle).

| Pack (T14s, HTP v73) | Sessions / context | pp128 | tg32 | Server check |
|---|---|---:|---:|---|
| `Qwen3-4B-Q4_K_M` (2.32 GiB) | 1 / 8,192 | 600.96 tok/s | 18.31 tok/s | Works; 16,384 fails HTP0 mapping (~325 MiB) |
| `Qwen3-8B-Q3_K_M` (3.84 GiB) | 3 / 32,768 | 390.49 tok/s | 8.80 tok/s | Works; cold start 5.1 s; tool call verified |
| **`Qwen3-8B-Q4_K_M` (4.68 GiB)** | **3 / 16,384** | **352.09 tok/s** | **7.79 tok/s** | **Active pack; cold start 7.1 s; short German answer 8.0 tok/s; 32,768 fails HTP2 mapping (~128 MiB)** |

Common flags: `GGML_HEXAGON_MBUF=",256M"`, `GGML_HEXAGON_HOSTBUF=0`,
`--no-host`, `-ub 128`, `-ctk q8_0 -ctv q8_0`, `-fa on -fit off -ngl 99`,
`-t 2 --parallel 1`, and `--jinja`. `--no-host` is required: host-buffer
mappings for CPU-assigned tensors otherwise consume the per-session IOVA
and make even 4B fail with `ggml-hex: fastrpc_mmap failed`. The launchers
share one `cdsprpcd` daemon started with `setsid` only when absent; this
keeps LFM3 alive when the on-demand 8B backend stops. LFM3 and the 8B lane
ran concurrently, and stopping the 8B backend left LFM3 serving. Qwen4 CPU
and the 8B lane also loaded together on the 30 GiB host (about 11 GiB
available after both), but they still share the same RAM and are best kept
as explicit channels rather than forced concurrent residents. `draw_w` for
`t14s-npu` is a conservative 20 W estimate until rail power is calibrated.

### Earlier Hexagon NPU & native Vulkan measurements (2026-12-08)

| Model / pack | Backend (T14s) | Prompt | Decode | Status / note |
|---|---|---|---|---|
| `Qwen2.5-0.5B-Instruct` Q4_0 | Hexagon HTP v73 | ~133 tok/s | ~103 tok/s | minimal smoke verification path |
| `LFM2.5-1.2B-Thinking` Q4_K_M (731 MB) | Hexagon HTP v73 | ~73 tok/s | ~65 tok/s | coherent; superseded by `LFM3-1.7B-QAD-Q4_0` |
| `Qwen2.5-0.5B-Instruct` Q4_0 | Vulkan (`Adreno X1-85`, `-fit off`) | 106.3 tok/s | 65.0 tok/s | native `llama.cpp` `-DGGML_VULKAN=ON` |
| `Qwen3-4B` Q4_K_M | Vulkan (`Adreno X1-85`, `-fit off`) | 38.4 tok/s | 12.5 tok/s | native Vulkan benchmark only |
| `Qwen2.5-Omni-7B` Q4_K_M (4.7 GB) | Hexagon HTP v73 | — | — | **unsupported**: compute graph hits `fastrpc_mmap failed` (32-bit SMMU IOVA limit) |
| `Qwen3.6-35B-A3B` UD-Q4_K_M (22.1 GB) | Hexagon HTP v73 | — | — | **unsupported**: `token_embd.weight` (~540 MB) exceeds per-session 32-bit SMMU IOVA |

**Adreno X1-85 Vulkan/OpenCL notes:** Adding the service user to the `render`
group resolves the `/dev/dri/renderD128` permission denial
(`VK_ERROR_INCOMPATIBLE_DRIVER` before the fix). With Mesa `26.0.8` OpenCL
exposed no device; after the 2026-12-22 upgrade to Mesa
`26.2.4-1ubuntu1~26.04.1`, `clinfo -l` reports the Adreno X1-85 via Rusticl
(with a warning that upstream, non-patched Mesa libclc is in use) and an
OpenCL vector-add kernel on 4096 elements returned `compute=ok`
(`driver=26.2.4-1ubuntu1~26.04.1`). `RUSTICL_ENABLE=freedreno` was needed to
expose the device on the old Mesa and no longer was on the upgraded host.
llama.cpp GPU compute still uses Vulkan (`turnip` Mesa 26.0.8 at measurement
time, `23581 MiB` heap). Always pass `-fit off` on T14s Vulkan builds to avoid
a `common_fit_params` graph-split crash. Turnip exposes 32 KB shared memory
and no matrix cores, so small models run faster on Hexagon NPU and large MoE
models with big vocabularies run faster on the 12-core Oryon CPU.

### `Qwen4-35B-A3B` evaluation on T14s (2026-12-08; verified on-demand)

`unsloth/Qwen4-35B-A3B-GGUF` `UD-IQ2_XS` (two shards: 12.95 GB core + 11.52 GB
`IQ4_NL` per-layer n-gram/engram table = 24.47 GB total) was built and measured
natively on the T14s (`llama.cpp` master with `-DGGML_VULKAN=ON
-DGGML_OPENMP=OFF -DGGML_NATIVE=ON`). Using SSD-backed lazy loading
(`--load-mode mmap --lazy-mode on -ot per_layer_token_embd=CPU`) keeps the
11.52 GB engram shard paged on NVMe instead of exhausting 30 GiB RAM, leaving
13–14 GiB available RAM with zero swap growth while `fluxibri-lfm3.service`
remains active on the Hexagon NPU (`41.1 tok/s` verified concurrently).

| Mode (`Qwen4-35B-A3B UD-IQ2_XS`, T14s, `-c 8192 -fa on -fit off`) | Ready | DE logic (tg) | Long prompt 864t (pp / tg) | Tool call (tg) | Peak RSS / avail RAM |
|---|---|---|---|---|---|
| **CPU (`-ngl 0 -t 8 -tb 10`, FP16 KV)** | **3 s** | **11.8 tok/s** | **42.3 / 10.9 tok/s** | 10.4 tok/s | **13.85 GiB** / 14 GiB |
| **CPU + MTP (`--spec-type draft-mtp`, FP16 KV)** | **3 s** | **11.9 tok/s** (53.9% acc) | 40.0 / 9.2 tok/s (38.6% acc) | **15.0 tok/s** (87.5% acc, **+44%**) | 14.55 GiB / 13 GiB |
| CPU + MTP (`--spec-draft-n-max 2`, `-ctk q8_0 -ctv q8_0`) | 4 s | 10.0 tok/s | 40.8 / 8.1 tok/s | 12.8 tok/s | slower due to ARM64 Q8 KV dequant |
| Hybrid Vulkan (`--device Vulkan0 --cpu-moe` + MTP) | 4 s | 5.0 tok/s | 40.7 / 4.7 tok/s | 7.4 tok/s | 13.50 GiB + 2.5 GiB shared / 12 GiB |
| Full Vulkan (`-ngl 99 --device Vulkan0`, CLI short prompt) | 20.7 s | — | 11.7 / 8.2 tok/s | — | slower than Oryon CPU |

Key findings:

- **Eliminating OpenMP (`-DGGML_OPENMP=OFF -DGGML_NATIVE=ON`)** improved Oryon
  CPU decode from `10.65–11.15 tok/s` to `11.44–11.8 tok/s`; `-t 8 -tb 10`
  avoids contention with background system services (12 threads dropped to
  `5.83 tok/s`).
- **Quality & tool calling:** Fixed German PV-surplus arithmetic (4200 W − 900 W
  − 1500 W = 1800 W vs 2000 W washer → −200 W deficit) and native `--jinja`
  OpenAI tool calling (`get_solar_status`, `finish_reason=tool_calls`) both
  passed cleanly.
- **Thermals & status:** Peak CPU sensors reached 82–86 °C during back-to-back
  benchmarks. Installed on T14s as an **on-demand** user systemd unit
  (`fluxibri-worker@qwen4.service` driven by `deploy/hosts/t14s/workers/qwen4.json`
  on `:8089`, superseding the retired standalone `fluxibri-qwen4.service`). The
  reference installer manages the NPU lanes; CPU service enablement is an
  operator choice.
- **Gate lane:** the on-demand server is a named text channel (`t14s-cpu`,
  model `qwen4-35b-a3b`, `draw_w` 35 W estimated until rail telemetry exists).
  A client asks for `qwen4-35b-a3b` explicitly; Powergate still decides
  whether the surplus pays, and a 502 means the unit is off. First turn after
  idle pays the prefill (194 tokens at 6.8 tok/s = 28.5 s measured
  2026-12-09); follow-ups reuse the prefix cache (4-token prefill, 12.2 tok/s
  decode). It is a heavy/background lane, not a voice brain.

- **Newer llama.cpp build.** The installed T14s server is build 13146
  (`218c576`, 2026-12-08). The AtomicChat card reports +6 % for current
  master and lists a per-layout table; that is a rebuild, not a pack choice,
  and stays open.

Sources: [Qwen4 model card](https://huggingface.co/Qwen/Qwen4-35B-A3B),
[Qwen4 announcement](https://huggingface.co/blog/qwen4),
[llama.cpp Qwen4 support](https://github.com/ggml-org/llama.cpp/pull/33626).

#### Qwen4 pack benchmark across the fleet (2026-12-11)

Measured the day after the AtomicChat `December 7` baseline was superseded by
the `MTP-v2` packs (repository `lastModified` 2026-12-10). Client, prompts and
greedy settings were identical on every host: three German/arithmetic/tool
questions, `temperature 0`, `seed 1`. Decode rate is `completion_tokens /
wall clock`, so it includes prefill; one warm-up request preceded the timed
request unless a row says *cold*.

| Channel / pack (host) | German prose | Arithmetic with distractors | JSON answer | Tool call | Cold first request |
|---|---|---|---|---|---|
| `qwen4-35b-a3b` · `UD-IQ2_XS` (T14s CPU) | 10.8–14.6 tok/s | 12.1–12.2 tok/s | 10.7 tok/s + code fence | 15.0 tok/s | — |
| `qwen4-35b-a3b` · `AD-IQ2-Quality-v3` (T14s CPU) | 13.5 tok/s | 13.6 tok/s + a different reading | 11.3 tok/s bare | 13.4 tok/s | 8.4 tok/s |
| `qwen4-35b-a3b` · `AD-IQ2_XS` (T14s CPU) | 14.6 tok/s | 13.4 tok/s | 11.8 tok/s bare | **14.3 tok/s** | — |
| `gemma4-e2b` (Jetson CUDA) | 29.4–30.9 tok/s | 29.6 tok/s, wrong sum | — | fast forced call | — |
| `lfm3-1.7b` (T14s Hexagon NPU) | 36.7–39.4 tok/s | — | answer truncated at the cap | — | — |
| `mlx-community/gemma-4-12B-it-4bit` (Mac MLX) | 1.7 → 8.7 → 17.6 tok/s | — | — | — | 1.7 tok/s |

What the benchmark changed:

- **Qwen4 pack.** The 23.33 GB `AD-IQ2-Quality-v3` produced 13.5 tok/s on
  German prose, inside the 10.8–14.6 tok/s range of `UD-IQ2_XS`. It was
  faster on the arithmetic prompt and slower on the tool call. The arithmetic
  answers interpreted the question differently. These trials establish
  task-specific timings and leave the choice of a new default open.
- **`AD-IQ2_XS` is not adopted.** It is the pack of the published 8/12/16 GB
  cross-prefetch preset: those numbers need a patched `llama.cpp`
  (`aq-cross.h`, expert read-ahead, GGUF sidecar layout) and a forced 8–16 GB
  cgroup. This host has 30 GiB RAM and 12 threads, so the patch would
  benchmark a constraint the plant does not have.
- **Reasoning budget.** Every pack emits a hidden reasoning block by
  default (`reasoning_content`). `chat_template_kwargs: {"enable_thinking":
  false}` removed it and cut the JSON request from 184 generated tokens to
  11 (15 s -> 2.6 s wall) on both Unsloth and AtomicChat packs. The Jetson
  accepts the same setting. The separate bounded task panel above qualified
  the two T14s channels for named status calls.
- **Prefill.** A 400-token prompt costs 16.8 s cold and 7.8 s on the repeat
  (396/400 tokens cached). The table includes that time, so prompt length
  and reuse both affect the reported rate.

Short requests on the same pack spread over 6.2–14.6 tok/s (7.96 s, 6.56 s
and 6.73 s wall for the identical 43-token prompt). A single run is not a
serving number; the range is what a caller will see. The first request
after the unit starts also pays the model load: a 14-token answer returned
in 1.0 s while the server was still paging, then 8.4-13.8 tok/s warmed.

#### Research latency under simulated power (2026-12-11)

One German film recommendation through Ask and Pi took 176 s wall-clock.
The answer came from Qwen4-35B-A3B UD-IQ2_XS on the ThinkPad T14s CPU.
The model cited the one page it read and flagged conflicting dates in the
excerpt. The run is a text check under simulated power. The elapsed time
is close to the managed voice turn's 180 s Pi deadline before the answer is
sent to speech synthesis.

### Playbook transfer experiments on T14s (2026-12-08)

Three tests from a public consumer-GPU MoE tuning playbook were repeated on
the T14s with `Qwen4-35B-A3B UD-IQ2_XS` (`-t 8 -tb 10 -c 8192`, greedy,
200-token answers, three fixed prompts: German prose, Python code, JSON tool
call). Decode numbers are single runs; treat deltas under 5 % as noise.

| Test | Setup | Result |
|---|---|---|
| Page cache | Dropped all 24.5 GB of GGUF pages (`posix_fadvise(DONTNEED)` with the service stopped, verified by `fincore`), restarted, first run vs warm runs | Decode 14.58 / 14.18 / 13.77 tok/s cold vs 13.66 / 13.33 / 13.21 tok/s warm: inside the noise band. The engram shard is sparse - only ~1.9 MB of its 11.5 GB were resident after earlier runs. Lazy mmap costs nothing measurable here; do not chase `O_DIRECT`. |
| Prompt cache | One 1,661-token prefix, sent twice, then a 45-token append | 33.75 s prefill cold → 0.18 s on the repeat (`cache_n=1670`) → 1.52 s for the append. In agent work the prefix cache is worth more than any prefill optimization. |
| MTP | Same prompts with `QWEN4_MTP=0/1` | +3 % prose, +7 % code, +10 % JSON (accepted drafts 49-69 %). MTP is **not output-equivalent**: greedy hashes differ from plain decode, while two MTP runs are bit-identical. Keep it opt-in and validate tool-call quality separately. |

Cost model from the same numbers: dropping the weight-miss rate from ~0 % to
100 % moved decode by nothing, so `time ≈ constant + misses × cost` is
constant-dominated on this host. The levers are threads, attention and kernel
work, not weight placement. Revisit when the model, thread count or storage
changes; THP runs in `madvise` mode and the server holds 2.4 GiB of anonymous
huge pages with no file-backed PMD mappings.

### How memory numbers are reported

"Available RAM" alone hides which of four different things moved. Every memory
claim in this document names them separately where the host exposes them:

| Number | Source | Why it is separate |
|---|---|---|
| RSS | `/proc/<pid>/status` `VmRSS` | what the process actually holds |
| pinned | `VmLck` per process, `Mlocked` system-wide | cannot be reclaimed or swapped |
| cgroup | `memory.current`, `memory.stat` (`anon`, `file`) | the charge the service manager enforces |
| page cache | `/proc/meminfo` `Cached + SReclaimable`, cgroup `file` | clean file pages, evictable under pressure |

`scripts/memory_report.py --pid <pid>` prints them side by side and says
`n/a` where a platform does not expose one; `make memory-report PID=…` runs it.
A cell that says only "avail" is a summary, not a measurement.

### KV-cache quantization needs an exactness gate

A KV-cache quantization is not accepted because it is faster. Greedy decoding
is deterministic, so the same panel must produce identical tokens with and
without the change - and only a panel of at least 2,048 prompt tokens exercises
the cache at the length where quantized KV is known to drift. The script counts
prompt tokens on the server side, fingerprints each answer, and refuses to
record a shorter baseline:

```bash
python3 scripts/quality_gate.py --model voice:chain --panel panel.jsonl --record kv-fp16.json
python3 scripts/quality_gate.py --model voice:chain --panel panel.jsonl --check kv-fp16.json
```

Q8 KV remains "slower, quality unverified" until it passes this check over a
2K panel. With `--logprobs` the same run also records per-token logprobs: the
NLL delta is exact everywhere, and the top-k KL is computed on the
intersection of both distributions (renormalized), so a non-zero value is a
certificate of difference, while zero is only necessary - mass outside the
top-k stays invisible. `scripts/kv_lab.py` is the dependency-free playground
for the mechanism: a seeded tiny transformer with an exact KV cache, useful
for testing the metric itself, not for certifying a model.

### Syzygy Mach-1 Small evaluation on T14s (2026-12-09; runs, too slow)

`SyzygyResearch/Mach-1-Additive-35B-GGUF` `Mach-1-Additive-35B.mach1.gguf`
(7.87 GB, 35B-A3B MoE, 262k context, Apache-2.0) was built from
`llama.cpp-mach` `31261ba` with `-DGGML_VULKAN=ON -DGGML_NATIVE=ON` and run on
the T14s. This is the one model of the family whose runtime fits our hardware:
the newer Majorana-1 ships only as a vLLM/CUDA materialization with a
Trainium-native codec.

| Backend | Result |
|---|---|
| Vulkan (Adreno X1-85, turnip) | **fails graph allocation**: `cache_k_l3 ... cannot run the operation (NONE)`; `-nkvo` moves the failure to `output.m1_qp`; `-fa on` does not help |
| CPU NEON, 10 threads (`llama-bench`) | **pp64 6.64 t/s, tg16 2.52 t/s** |

The CPU numbers are the verdict on this host: the existing T14s lanes do
11.8 tok/s (Qwen4-35B-A3B IQ2_XS, CPU) and 45.2 tok/s (LFM3-1.7B, Hexagon NPU),
so Mach-1 Small is ~4.7x slower than the 35B we already run and ~18x slower
than the NPU model, at 7.3 GiB of weights. The additive codec's promise is
memory density, not speed on a general-purpose CPU. A quality evaluation
(German, tool calling, exactness panel) is not warranted until a backend runs
it at a usable rate; the GGUF and checkout stay on the T14s for that check.

### Magnitude.dev evaluation (no installation or migration)

Magnitude's current compatibility matrix supports Linux ARM64 CPU inference,
but explicitly excludes Qualcomm Adreno X/Snapdragon X from its Vulkan GPU
backend because the hardware lacks the required subgroup/layout features. The
T14s Vulkan display test therefore does **not** make it a supported Magnitude
GPU. A CPU-only run might be possible but has not been installed, measured, or
power-gated here. Magnitude does expose a local OpenAI-compatible API at
`http://127.0.0.1:10100/inference/v1`; an adapter could in principle put
Powergate in front of it, but that routing, refusal behavior, and absence of
bypass paths are not verified. Upstream describes the repository as Apache 2.0
and had CLI release 0.3.19 on 2026-12-06. It remains an evaluation candidate,
not a Fluxibri runtime choice.

Sources: [Magnitude compatibility matrix](https://github.com/magnitudedev/magnitude/blob/main/inference/docs/compatibility.md),
[local API](https://docs.magnitude.dev/api/overview),
[Linux support](https://docs.magnitude.dev/installation/linux),
[license](https://github.com/magnitudedev/magnitude/blob/main/LICENSE),
[releases](https://github.com/magnitudedev/magnitude/releases).

## Runtime Bounds, Security Controls & Tuning Levers

### Resource-heavy runtime paths

| Path | Primary resource | Bound / mitigation |
|---|---|---|
| `workers/apple-vision` (Unsloth Core MLX) | Resident RAM | Single active sequence, bounded KV cache (`--max-kv-size 8192`), unloaded after idle window |
| `workers/gguf-text` (`llama-server`) | Resident RAM | Opt-in service; stop when not running multi-agent swarms |
| `workers/apple-image` (MFLUX) | GPU / RAM during render | Lazy load per request; 600 s ceiling; mutual exclusion with concurrent heavy loads |
| `workers/sand3d` (Blender in Docker) | CPU + temp RAM | Hard container caps: 2 CPUs, 1.5 GiB RAM, 96 PIDs, 130 s timeout, `--max-inflight 1` |
| `fluxibri-on-demand` (standby proxy) | Resident RAM across 14+ standby ports | Bare-metal static-musl / Mach-O binary (`0.44–1.7 MiB` per port); `workers/on_demand.py` remains alongside for stdlib rollback |
| `harness/swarm.py` | Subprocesses + Git worktrees | Budget-gated runs (default 1800 s) routed exclusively through Powergate |
| `powergate/` / `rust-gate/` context checks | Short HTTP probe | Bounded by per-channel `context_window`, native worker token count, and margin check |
| `fluxibri/store.py` (SQLite) | Disk I/O | WAL mode with bounded local storage |

### Stability and security controls

- **Fail-closed gate:** uncertain, stale, or missing power telemetry always produces an explicit refusal (`503` / `429` with `Retry-After`).
- **Atomic host-group reservations:** concurrent requests sharing a physical device respect combined draw (`draw_w`) and `max_inflight` slots; voice sessions hold time-bounded leases.
- **Bounded request surfaces:** image and `model3d` endpoints require loopback clients; Sand3D renders run offline (`--network none`, `--read-only`, `--cap-drop ALL`, UID/GID `65532`) with GLB/PNG validation.
- **Constant-time bypass checks:** optional `BYPASS_TOKEN` comparison uses `hmac.compare_digest` (and constant-time byte comparison in `rust-gate`); channel tables are validated before binding a port.

### Tuning levers

- **KV cache & attention:** configure `--max-kv-size` on MLX (`8192` default) and quantized KV (`q8_0`) + flash attention (`-fa on`) on GGUF workers.
- **On-demand heavy workers and co-residency:** keep optional large packs (`gguf-text`, `qwen4-35b-a3b`) behind `fluxibri-on-demand` so they sleep at `~0.5 MiB` when unused. On a 16 GiB Mac, do not keep Gemma 4 12B MLX (~6.8 GB) and SmolSwarm 9B GGUF (~9.6 GB) resident simultaneously — stop or unload one backend before waking or benchmarking the other.
- **Context fit:** declare `context_window` per channel so Powergate caps completion room or reroutes oversized prompts to a wider peer before a worker silently truncates them.
- **Retry pacing:** Powergate returns `Retry-After` guidance (120 s interactive, 900 s background, 300 s scarcity) so schedulers and external consumers back off cleanly instead of polling.
