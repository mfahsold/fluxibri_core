---
title: "Models"
summary: "What runs where, how it is installed, and how fast it actually goes"
updated: 2026-12-07
---

# Models

Two text tiers, plus voice and vision channels the gate routes to. The gate
picks one per request and never loads or swaps a model itself. On the Jetson
the text tiers are served by llama.cpp; on the workstation by
[mlx_server.py](../workers/apple-text/server.py), which exposes the
same OpenAI surface on the same port. Voice runs as a session, not a proxied
request — see [decisions.md](decisions.md) and the voice row below.

## Catalog

This catalog describes the documented reference routing, not a live fleet
inventory. Model freshness is reviewed separately; dated candidate notes
record what was tested and what remains unknown.

| Tier | Model | Weights | Why |
|---|---|---|---|
| large | Bonsai 2.5 27B (ternary, PrismML) | ~7.3 GB text pack | Best quality per watt; decoding is bandwidth-bound, which suits a small host |
| small | Bonsai 2 9B | ~3.4 GB | Cheaper per token for short answers |
| voice (chain, since 2026-12-01) | **split workers**: Vosk `de-0.21` (ASR) → text tier over the gate (brain) → `tiny-voca-de` (TTS) | 3.2 GB + model's own + 19.5 MB, **none on the workstation** | ear :8086, mouth :8085 on the Pi 5; the workstation orchestrates only; gated as a session, see below |
| vision | Qwen2.5-VL 3B Instruct (4-bit MLX) | 3.1 GB | The forward-pass channel: one image in, one answer out; gated by `decide_vision`, served by mlx-vlm on `:8081` |

Both are Apache 2.0. The 27B pack is ternary (`{-1, 0, +1}` with group-128
FP16 scales, 1.76 bits per weight, Hadamard-rotated basis) on a Qwen3.8-27B
base, 262 144 token context, text and image input.

> **Ollama cannot serve the ternary 27B.** It loads the tensors and emits
> gibberish instead of failing. Use llama.cpp builds with ternary support
> (PrismML) or MLX on Apple Silicon. This is a silent-corruption trap, not a
> performance note.

## Voice on the workstation

A dated split-chain benchmark used a Raspberry Pi 5 (8-core ARM, CPU-only)
for Vosk ASR and `marselnenaj/tiny-voca-de` TTS. On synthetic German test
speech, Vosk `de-0.21` int8 measured 1.4 s for 6 s of speech with 0 % word
difference on that test set (whisper-base int8: 4.5 s/~10 %; whisper-small:
10.8 s/7 %). The closed-vocabulary Vosk alternative was faster but missed
some test words. The TTS model has 4.5 M parameters (code v0.1.2, model v0.1.1)
and uses Vocos big to reduce metallic artifacts; plain ONNX measured 22×
realtime and the filter stage about 24× on that device. The workstation-side
orchestrator holds no model weights. A gated end-to-end voice timing was
measured at 2.5–3.4 s for that host/runtime combination. These are dated,
test-set-specific observations, not live service availability or general
speech-quality guarantees. Powergate grants a voice session as minutes of
continuous draw (`voice_*` policy keys, alias `VOICE_ALIAS=voice:chain`) and
does not proxy the frame stream.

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

A dated synthetic-audio benchmark identified two sources of voice latency:
leading/trailing silence and competing GPU work. Turn audio is now trimmed to
speech and shared by ASR and the model; endpointing and adaptive-noise
thresholds are documented in the native client's tuning block. Evaluate
latency with the relevant accelerator otherwise idle and use the acceptance
procedure in `voice/README.md` for real microphone checks.

## Vision on the workstation

A dated workstation benchmark used `mlx-community/Qwen2.5-VL-3B-Instruct-4bit`
(3.1 GB) with mlx-vlm and a small test image. Cold and warm latency differed
substantially because startup includes model loading and kernel compilation.
The server loads per-request memory; use the forward energy class to account
for a single image request. Treat the values below as measurements of that
specific host/runtime tuple, not general performance guarantees.

## Names

The gate sends whatever `MODEL_SMALL` / `MODEL_LARGE` say (defaults
`bonsai-9b`, `bonsai-27b`). They must match the `--alias` the llama.cpp
server was started with, otherwise the upstream rejects the rewritten request.
The MLX server answers to both names.

## Measured

The reference workstation measurement used Apple M2 Pro, 16 GB, MLX, unless
noted. The number is wall time divided by generated tokens, so it includes
prefill — that is what a turn feels like, not a kernel benchmark. These are
historical measurements, not claims about current hardware availability.

| Config | Decode | Note |
|---|---|---|
| 27B text pack, warm | 7.5–10.3 tok/s | 96-token answer, 9.2 s (2026-11-25) |
| 27B text pack, cold | ~3.5 tok/s | first call pays model load and kernel compilation |
| 27B vision tower loaded | 1.1 tok/s | pushes a 16 GB host into swap |
| 9B multimodal | 6–27 tok/s | image input via `ask.py --image` |
| MTP draft head | 0.5 tok/s | slower than plain decoding at these sizes; leave it off |

These agree with third-party benchmarks for the same pack (7.7–9.0 tok/s on a
32 GB M2 Pro; published 12–21 tok/s figures are estimates that assume no
memory pressure). Memory pressure and swap materially affect latency; repeat
the measurement on the target host before using it for planning.

A dated Jetson Orin Nano Super (8 GB; JetPack 6 / R36.5.2) measurement used
llama.cpp v1.1.0 built with CUDA (sm_87), serving `prism-ml/Ternary-Bonsai-2-9B-gguf` Q2_0 (2.56 GB) at
`--ctx-size 8192 --parallel 2 -ngl 99` (window doubled 2026-12-01; 34.3 KB KV per
context token measured, so 8192 reserves ~280 MB on this box) decodes **16–17 tok/s
warm** — re-measured at 17.2 tok/s after the context increase. The 27B
pack does not fit an 8 GB device, so a larger-tier alias must fall back to the
9B alias where configured. CUDA initialization failure can silently fall back
to CPU; the example unit therefore preflights the device and refuses to start
without it. A power-mode sweep on the same host and pack used a fixed prompt
(`temperature 0`) and the INA3221 `VDD_IN` rail: 15 W mode = 10.4 tok/s at
10.7 W; 25 W mode = 16.1 tok/s at 14.9 W; MAXN_SUPER = 17.4 tok/s at 15.4 W.
The measured tokens-per-joule values were 1.13 and 0.97 for the compared
modes. Re-measure for another board, power profile or pack.

A dated Raspberry Pi 5 CPU benchmark used llama.cpp with
`Ternary-Bonsai-2-4B-gguf` Q2_0 (1.21 GB), a 32k context and four threads;
warm decoding measured 4.4–4.8 tok/s. This is a background-work reference,
not an interactive-speed promise. A separate AX650 test used the vendor
sample and YOLOv5s: about 1.0 s round trip, with roughly 8 ms attributed to
the NPU itself. These are hardware-specific measurements; see
`deploy/hosts/pi5/` for the deployment shape.

An optional Raspberry Pi 5 batch-worker measurement used
`Inkling-2-Mini-GGUF` UD-IQ2_XXS (8.49 GB) with `pi-inkling.service` on `:8084`.
Warm decoding measured about 1.4 tok/s, so this configuration is for queued
background work rather than interactive conversation. Load it only on demand
and verify memory headroom for the actual host.

### A second 9B head on the Mac (candidate, 2026-12-02)

`unsloth/Qwen3.5-9B-GGUF` UD-Q4_K_XL (5.97 GB, GGUF, Apache 2.0) was
measured against the resident `jetson:bonsai-9b` through the same chain
prompts (temperature 0, seed 42). It is **not a household service**: the
measurement setup was a temporary `llama-server --jinja --reasoning off
-c 16384` on `127.0.0.1:8087`, stopped again after the run.

| Measure | jetson:bonsai-9b | qwen3.5-9b (Mac) |
|---|---|---|
| batch task, 1 word | 2.0–2.7 s | 0.3–0.9 s |
| one-sentence summary | 6.8 s | 2.6 s |
| voice turn, short answer | 8.0 s | 4.3–9.0 s |
| voice turn, one tool | 11.6 s | 10.3–11.4 s |
| simple logic / instruction set | 5/5, then 6/8 | 5/5, then 6/8 |

The quality difference is small; the latency difference is large. Qwen's
cost is discipline: with the old persona it announced searches it never
performed, and at `temperature 0.4` it did so even for general knowledge.
The chain therefore gained `CHAIN_TEMPERATURE` (default **0.0**) and one
persona sentence: without a tool call, no research has happened. The A/B
files are not part of the gate contract; they are an operator decision:
keep the ternary head on the Jetson for the room, and consider the Qwen
head for text/background work where answer speed matters more than watts.

A dated Jetson gate check used a simulated energy exporter. It verified the
simulator-backed decision path only; it is not acceptance against a live
inverter and does not establish current worker availability.

## Draw table (for the Wh budget)

`draw_w` is what the upstream burns while serving, charged per second of
proxied request time. One number is measured on the rail; the rest are
estimates, marked as such, and all err high — an overstated draw spends
the day's budget sooner, which is the safe direction:

| channel | draw_w | tok/s warm | tok/J | how known |
|---|---|---|---|---|
| jetson `bonsai-9b` | 15.4 W | 17.4 | **1.13** | measured, INA3221 `VDD_IN` during decode |
| pi `bonsai-4b` | 10 W | 4.4 | 0.44 | estimate, Pi 5 supply ceiling; no rail meter on the board |
| mac `bonsai-27b` | 40 W | 7.5–10.3 | 0.22 | estimate, package power band under decode; battery telemetry here is unreliable and was not trusted |
| npu `ax-vision` | 5 W | — | — | estimate, hat + chip + PCIe; NPU itself ~1–2 W |
| omarchy VM `qwen3:4b` | 10 W | 25–29 | ~2.8 | estimate, 4 vCPU on shared host; VM has no rail meter |
| mac `vision` (MLX VL) | unset | — | — | deliberately: forward passes are not budgeted yet, and an unmeasured number is worse than none |

The tok/J values illustrate why throughput alone is not enough for this
design. These dated measurements describe the specific host and packs listed
above; the Jetson figure came from a rail measurement, while other entries
are estimates. Re-measure on the target host before calibrating a budget.

An additional dated capability test used Qwen3-4B with a CUDA build outside
the gate: 18.3 tok/s decode and 660 tok/s prefill on the tested Jetson host.
This was a runtime benchmark, not a production alias or an energy-acceptance
test. Confirm model quality and gated behavior separately before routing.

A background request aimed at a channel with `draw_w` 0 is refused, not
guessed — see [decisions.md](decisions.md).

## Install (Apple Silicon)

Prerequisites: macOS on Apple Silicon with 16 GB unified memory or more, `uv`,
and ~11 GB of disk for both packs.

```sh
cd workers/apple-text
uv venv .venv --python 3.12
uv pip install --python .venv/bin/python -r requirements.txt

.venv/bin/hf download prism-ml/Ternary-Bonsai-2-9B-mlx-2bit \
  --local-dir "$(git rev-parse --show-toplevel)/models/bonsai-9b-mlx"
.venv/bin/hf download prism-ml/Ternary-Bonsai-2.5-27B-mlx-2bit \
  --local-dir "$(git rev-parse --show-toplevel)/models/bonsai-25-mlx"
```

`models/` is ignored by Git. Weight files must never be committed.

### Derive the text pack from the full 27B pack

The published 27B pack carries an FP16 vision tower in addition to the language
model. On a 16 GB host that tower costs more memory than it returns, so the
text pack drops it:

1. Copy `models/bonsai-25-mlx` to `models/bonsai-25-text`.
2. Remove every `vision_tower.*` tensor from `model.safetensors`
   (333 tensors in the published pack) and keep the rest unchanged.
3. Set `components.vision` to `false` in `config.json`.
4. Install a schema-v2-capable loader at `models/bonsai-25-text/runtime/`;
   the loader shipped with the pack only understands the v1 schema.

The result is the same checkpoint without the tower. It produced identical
answers to the full pack and roughly tripled throughput on the reference host.

## Run

```sh
cd workers/apple-text
.venv/bin/python ask.py "Explain RLHF in two sentences"
.venv/bin/python ask.py                        # chat, model stays loaded
.venv/bin/python ask.py --model 9b --image shot.png "What is in this picture?"
.venv/bin/python ask.py --temp 0 -n 64 "Answer with the number only: 2 plus 2?"
```

`BONSAI_MODELS` overrides the model root, `BONSAI=9b` changes the default
pack. Answers stream token by token; `/reset` and `/exit` work in chat mode.

## Serve it

The MLX server is the workstation's local text worker. It answers
`/v1/chat/completions` from the MLX packs (one generation at a time, model
stays loaded); ACP and other clients must address Powergate, which routes
approved requests to the configured worker:

```sh
cd workers/apple-text
.venv/bin/python mlx_server.py            # 127.0.0.1:8090/v1
make serve                                # same, via make
```

For the DeepAI Code provider the server must be up whenever a prompt runs, so
it runs as a LaunchAgent that survives reboots and crashes:

```sh
launchctl bootstrap gui/$(id -u) \
  ~/Library/LaunchAgents/com.fluxibri.bonsai-serve.plist   # install
curl -s http://127.0.0.1:8090/healthz                     # check
launchctl bootout gui/$(id -u)/com.fluxibri.bonsai-serve  # stop
```

`make doctor` checks the worker and lists the models it answers to. Configure
Powergate's text channel to reach this loopback worker; do not point editor
integrations directly at `:8090`. The workstation ACP default is the gate on
`:8091`.

The agent holds roughly 7–10 GB of unified memory while running. Stop it before
memory-heavy work; `KeepAlive` restarts it on the next boot regardless. Logs
land in `~/Library/Logs/bonsai-serve.log`.

The worker is not an editor endpoint. Port `8090` is the workstation model
worker; on a Jetson it is the gate. Use the explicitly configured Powergate
URL for ACP, normally `http://127.0.0.1:8091/v1` on the workstation.

## Boundaries

- The 262K context window is theoretical on 16 GB; the KV cache outgrows the
  weights long before the window is full. Plan for 16K–32K in practice. At 16K
  the same host decodes ~15 % slower than at 1K.
- One generation at a time. A second request waits for the lock; the gate's
  token caps exist to keep that wait short.
- Both packs are third-party artifacts with their own licenses; check the pack
  before redistributing anything derived from it.
- The Pi 5 runs 4B-class only and will not run the 27B at interactive
  speed on CPU. Treat any new host number as unmeasured until it appears in
  the table above with its how-known column filled.

## Snapdragon X Elite (experimental; dated observation)

The T14s Snapdragon X Elite is not a production worker. No complete model
inference, sustained-load safety envelope or repeatable power measurement has
been established. Keep Hexagon artifacts isolated from existing runtimes and
services; do not route production traffic to this host.

The dated checks established only that one QNN MobileNetV2 graph produced an
output tensor, a short Vulkan presentation succeeded, and isolated llama.cpp
Hexagon binaries passed version checks. They did **not** establish model
loading, DSP execution through llama.cpp, text generation, sustained thermal
safety or a charger-supported load test. Resolve power telemetry and define
monitoring and abort criteria before considering a bounded hardware test.

### T14s findings (2026-12-08)

Four dated measurements pin down what this host can and cannot run today.
All of them were made on the `t14s` target (kernel `7.2.0-18-qcom-x1e`,
firmware `CDSP.HT.2.9.c1-00078-HAMOA-1`, Ubuntu 26.04.1, 32 GB unified RAM).

**0.5B on Hexagon (verified).** A patched libcdsprpc (Queue Monitor support,
see `operations.md`) with the 0.5B Qwen2.5 Q4 model loads and decodes
coherently: ~103 tok/s eval, ~133 tok/s prompt, exit 0. This is the one
configuration that has survived a full run.

**Vulkan GPU (verified, group fix).** `vulkaninfo --summary` on the T14s
after adding the service user to the `render` group (the node is
`root:render`) reports the Adreno X1-85 via the Mesa turnip driver
(`DRIVER_ID_MESA_TURNIP`, Mesa 26.0.8). Before the group change the render
node rejected access (`VK_ERROR_INCOMPLAPIBLE_DRIVER`, "Permission denied").
The open-source Adreno OpenCL ICD is absent (only rusticl, 0 devices);
Vulkan is the working GPU path. No `libggml-vulkan` exists in the deployed
build — the GPU is currently visible but not yet wired into llama.cpp.

**35B not supported (measured).** The Qwen3.6-35B-A3B UD-Q4_K_M (22.1 GB,
`qwen35moe`) aborts at load: `ggml-hex: fastrpc_mmap failed` / `failed to
map buffer, fd = N`. The kernel rejects large single-buffer maps
(`iommu_dma_map_sg` → `-ENOMEM` — the host IOMMU runs out of I/O VA for the
NPU session; each session is one SMMU context bank with a 32-bit DMA mask,
and the kernel aligns every buffer to the next power-of-two of its size).
The largest tensor (`token_embd.weight`, ~540 MB, indivisible) needs a ~1 GiB-aligned gap and cannot be split by `GGML_HEXAGON_MBUF`. A 10-session
`GGML_HEXAGON_DEVICES=10` attempt additionally fails in the ggml-side
`FASTRPC_RESERVE_NEW_SESSION` call (`error 0x8a` at virtual 3). Freeing RAM
helps the OOM side but not the per-session VA limit. Result: not adopted.

**7B Omni (measured).** The Qwen2.5-Omni-7B-Q4_K_M (`qwen2vl`, 4.7 GB) loads
but the compute graph fails with `ggml-hex: fastrpc_mmap failed` (the kernel
logs `failed to map buffer, fd = 21`). Not adopted.

**LFM2.5-1.2B-Thinking (verified on Hexagon, 2026-12-08).** A 1.2 B edge
model released in the last week (LiquidAI, Apache 2.0): Q4_K_M ≈ 731 MB,
`lfm2` hybrid shortconv, evaluated on this T14s against the same libcdsprpc
fix as the 0.5B. Coherent output, ~65 tok/s eval / ~73 tok/s prompt, exit 0,
no remoteproc reset needed after the run. The reference CPU numbers from the
upstream card (335 tok/s prefill / 70 tok/s decode on a Qualcomm Snapdragon
Gen4 phone, 2975 tok/s prefill on AMD Ryzen AI 9 HX 370) are for a different
host and are not comparable to the T14s NPU path; the T14s numbers above are
the relevant ones. Strong on-device fit for the T14s (one Hexagon session,
well under the ~3 GiB VA limit) and for the Pi 5 and Jetson lanes.

All of the above are not production aliases. The 0.5B is the only verified
run; any 3B-class candidate must be re-measured before routing traffic to
it.

### Qwen4-35B-A3B candidate review (2026-12-07; not adopted)

Qwen4 is now a model-review item, not an active household alias. Qwen4-35B-A3B
has around 3–3.8B active parameters per token, but the complete checkpoint and
its large per-layer n-gram embedding table mean **active parameter count is not
its memory footprint**. The official checkpoint supports Transformers, vLLM,
SGLang and TokenSpeed; llama.cpp commit `321f8bb` includes Qwen4 conversion
support. Neither fact proves a successful generation on our build or hardware.
Evaluate a specific checkpoint + quantization + engine/kernel + host tuple.

Plausible lanes are Qwen4 GGUF on the T14s Snapdragon path after the isolated
build is verified, and a separate Mac MLX evaluation only if the required
model support and memory fit are demonstrated. The 8 GB Jetson and Pi are not
presumed to fit the complete model. No candidate has replaced the current
Bonsai aliases; Powergate and live inference acceptance are unchanged.

For each candidate, record model/checkpoint and license, quantization and full
artifact size, required engine revision and accelerator kernels, peak RAM,
prompt/decode latency, fixed German task/tool quality, measured host power, and
Powergate refusal behavior. Release novelty or kernel work is not by itself an
adoption criterion.

Sources: [Qwen4 model card](https://huggingface.co/Qwen/Qwen4-35B-A3B),
[Qwen4 announcement](https://huggingface.co/blog/qwen4),
[llama.cpp Qwen4 support](https://github.com/ggml-org/llama.cpp/pull/33626).

### Magnitude.dev evaluation (no installation or migration)

Magnitude's current compatibility matrix supports Linux ARM64 CPU inference,
but explicitly excludes Qualcomm Adreno X/Snapdragon X from its Vulkan GPU
backend because the hardware lacks the required subgroup/layout features. The
T14s Vulkan display test therefore does **not** make it a supported Magnitude
GPU. A CPU-only run might be possible but has not been installed, measured, or
power-gated here. Magnitude does expose a local OpenAI-compatible API at
`http://127.0.0.1:10100/inference/v1`; an adapter could in principle put
Powergate in front of it, but that routing, refusal behavior, and absence of
bypass paths are not verified. Upstream describes the repository as Apache
2.0 and had CLI release 0.3.19 on 2026-12-06. It remains an evaluation
candidate, not a Fluxibri runtime choice.

Sources: [Magnitude compatibility matrix](https://github.com/magnitudedev/magnitude/blob/main/inference/docs/compatibility.md),
[local API](https://docs.magnitude.dev/api/overview),
[Linux support](https://docs.magnitude.dev/installation/linux),
[license](https://github.com/magnitudedev/magnitude/blob/main/LICENSE),
[releases](https://github.com/magnitudedev/magnitude/releases).
