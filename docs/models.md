---
title: "Models"
summary: "What runs where, how it is installed, and how fast it actually goes"
updated: 2026-12-02
---

# Models

Two text tiers, plus voice and vision channels the gate routes to. The gate
picks one per request and never loads or swaps a model itself. On the Jetson
the text tiers are served by llama.cpp; on the workstation by
[mlx_server.py](../workers/apple-text/server.py), which exposes the
same OpenAI surface on the same port. Voice runs as a session, not a proxied
request — see [decisions.md](decisions.md) and the voice row below.

## Catalog

| Tier | Model | Weights | Why |
|---|---|---|---|
| large | Bonsai 2.5 27B (ternary, PrismML) | ~7.3 GB text pack | Best quality per watt; decoding is bandwidth-bound, which suits a small host |
| small | Bonsai 2 9B | ~3.4 GB | Cheaper per token for short answers |
| micro (optional) | Qwen3-0.6B (`llm.asm`, Q8_0) | 0.61 GB `.asmbin` | Very fast short answers on CPU; lives behind a relay, see [Micro tier](#micro-tier-optional) |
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

Measured 2026-12-01, the split chain (decision: docs/decisions.md, "the
voice chain splits"). Pi 5 (8-core ARM, no GPU): ear — Vosk
`vosk-model-de-0.21` int8, 1.4 s for 6 s of speech, 0 % word difference on
the TTS round-trip bench (whisper-base int8: 4.5 s/~10 %, whisper-small:
10.8 s/7 % — the small Vosk model is faster still but its closed vocabulary
cuts real words); mouth — `marselnenaj/tiny-voca-de` ONNX (4.5 M params,
code v0.1.2 + model v0.1.1, the current marked voice), with the **Vocos big
post-filter active** to reduce the metallic edge on small speakers.
Plain ONNX: 4.5 s of audio in 0.20 s (22× realtime); the Vocos big filter stage measured
about 24× realtime on the same Pi. The vendor's 270× was 4 threads on
desktop silicon, ours is ours. Workstation: **no weights at all**; the
Fluxibri Voice orchestrator (`voice.fluxibri_voice`) converts 48 kHz float frames and nothing
else. Full spoken round trip (ear 0.5 s + brain 1.6–2.8 s + mouth 0.1–0.2 s
+ pacing): **2.5–3.4 s**, one turn visible per log line.
The gate grants a voice session as minutes of continuous draw (`voice_*`
policy keys, alias `VOICE_ALIAS=voice:chain` — a session of workers, not a
model) and never proxies the frame stream.

The retired end-to-end tier (Haru-4B, MLX 8-bit, 9.8 GB: load 2.9–3.2 s,
52–57 ms per frame step) is archived under `archive/` and is **not** a
fallback. It has no `--native` switch, no installed entry point and no place
in `fluxibri voice`. The chain's ear replaced it with 500 MB of RSS on the Pi
and no GPU argument.

The voice is half-duplex walkie-talkie (client-side since 2026-12-01, and
it survived the split): a committed turn leaves the microphone as one
utterance, and only a transcript with words continues into the brain — noise
can no longer hallucinate a conversation. The chain logs each turn
(`chain ... turn: asr 0.50s brain 2.80s tts 3.36s`) and logs the drop when
the ear hears nothing — a silent swallow once hid a sample-rate bug for a
whole session.

The turn machine itself refuses noise four times over since 2026-12-01
(live complaint: smallest background noises still opened turns amid the
answer). Evidence first: that session's log shows **zero** noise turns
reaching the server — two utterances, both real speech — so the leak was
client-side, in `voice/client/Shared/Audio.swift`:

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

Every number lives in one marked tuning block in `Audio.swift`; the server's
word gate stays the last line of defense. Live acceptance protocol: while
the model answers, clap / type / strike a cushion — none may pull it off
its answer; open with a whisper — a turn must still start.

Measured 2026-12-01, session 14:21, against the same GPU already leased to
another speech app: an 8 s commit (2 s pre-roll + 2.5 s speech + 3.5 s tail
and wait) took the ASR **12 s** (spec 0.25 s per 10 s) and was fed to the
model 80 % dead air — the reply degenerated into repetition for a clean
greeting. Three fixes shipped the same day (`409004b`): turns are trimmed
to their speech with an utterance-relative floor (`trim_turn_silence`, same
audio for ASR and model), endpointing shortened to 1.0 s tail + 2.0 s
confirm, and the adaptive floor capped at 0.018 so it can never silence a
quiet voice. Every turn open now prints `trigger: level … crest … floor …
threshold … streak …` in the client — future complaints arrive as numbers.
GPU tenants remain the dominant latency term: measure voice with the
GPU otherwise idle.

## Vision on the workstation

Measured 2026-11-30, MacBook Pro M2 Pro (16 GB),
`mlx-community/Qwen2.5-VL-3B-Instruct-4bit` (3.1 GB) served by mlx-vlm on
`:8081`, routed by the gate (`MODEL_VISION`), a 320×200 test image with a
short German answer: the first vision turn after server start takes
**15.3 s** (image prefill into the vision tower plus cold kernels); warm
turns run **0.64–0.69 s** end to end through the gate. The model loads
per-request memory, so unlike the 27B vision-tower row below this one does
not live next to the 27B resident — bring it up, use the window, put it
away. That is what the forward energy class is for: one image in, one
answer out, watts accounted once.

## Names

The gate sends whatever `MODEL_SMALL` / `MODEL_LARGE` say (defaults
`bonsai-9b`, `bonsai-27b`). They must match the `--alias` the llama.cpp
server was started with, otherwise the upstream rejects the rewritten request.
The MLX server answers to both names.

## Measured

Apple M2 Pro, 16 GB, MLX, unless noted. The number is wall time divided by
generated tokens, so it includes prefill — that is what a turn feels like, not
a kernel benchmark.

For the micro tier, see its own table in [Micro tier](#micro-tier-optional);
it is a different runtime (x86-64 emulation, CPU-only) and is not comparable
to the MLX rows without that caveat.

| Config | Decode | Note |
|---|---|---|
| 27B text pack, warm | 7.5–10.3 tok/s | 96-token answer, 9.2 s (2026-11-25) |
| 27B text pack, cold | ~3.5 tok/s | first call pays model load and kernel compilation |
| 27B vision tower loaded | 1.1 tok/s | pushes a 16 GB host into swap |
| 9B multimodal | 6–27 tok/s | image input via `ask.py --image` |
| MTP draft head | 0.5 tok/s | slower than plain decoding at these sizes; leave it off |

These agree with third-party benchmarks for the same pack (7.7–9.0 tok/s on a
32 GB M2 Pro; published 12–21 tok/s figures are estimates that assume no
memory pressure). The real lever is swap: a 16 GB host with the model resident
has roughly 1 GB left, and every pageout is a stalled token.

Jetson Orin numbers now exist, measured on an Orin Nano Super 8 GB
(JetPack 6 / R36.5.2, MAXN_SUPER): llama.cpp v1.1.0 built with CUDA (sm_87)
serving `prism-ml/Ternary-Bonsai-2-9B-gguf` Q2_0 (2.56 GB) at
`--ctx-size 8192 --parallel 2 -ngl 99` (window doubled 2026-12-01; 34.3 KB KV per
context token measured, so 8192 reserves ~280 MB on this box) decodes **16–17 tok/s
warm** — re-measured at 17.2 tok/s after the raise. The 27B
pack does not fit an 8 GB device, so the documented small-tier fallback
(`MODEL_LARGE` → the 9B alias) is the real configuration here. One warning,
measured the hard way: when CUDA init fails, llama.cpp falls back to CPU
**silently** and the same pack runs 3.1 tok/s — roughly 5× the joules per
token. `deploy/hosts/jetson/llama.service` therefore preflights the device and
refuses to start without it. A power-mode sweep on the same box and pack
(same prompt, `temperature 0`, board watts from the INA3221 `VDD_IN` rail):
15 W mode = 10.4 tok/s @ 10.7 W, 25 W mode = 16.1 tok/s @ 14.9 W, MAXN_SUPER
= 17.4 tok/s @ 15.4 W. Super wins on tokens **per joule** (1.13 vs 0.97) —
the extra clock pays for itself in a shorter request — so it is the mode to
keep; on battery, drop to 15 W for the lower absolute draw.

The Pi 5 (16 GB, 4× Cortex-A76, no GPU path) runs llama.cpp CPU builds. Its
role is the cheap tier, not the fast one: `Ternary-Bonsai-2-4B-gguf` Q2_0
(1.21 GB) at `--ctx-size 32768 --threads 4` (window raised 2026-12-01: KV measured
at 34.3 KB per context token — VmSize 1471 MB @ 2048 vs 2500 MB @ 32768, so the full
window costs ~1.0 GB of this box's 16) decodes **4.4 tok/s** warm (4.8 re-measured
after the raise; decode speed is independent of the window) —
fine for background summaries the scheduler can chew on in a long window,
wrong for anything with a human waiting. The same box's Axera AX650 hat
detects on yolov5s in **1.0 s round trip** (`npu_server.py` around the
vendor sample), of which the NPU itself spends ~8 ms — the cheapest vision
forward pass in the house by an order of magnitude, metered as a vision
channel. Host and pack as named in `deploy/hosts/pi5/`.

The Pi also **parks the big-model pilot the Mac cannot hold**: 2026-12-01
moved `Inkling-2-Mini-GGUF` UD-IQ2_XXS (8.49 GB, MoE 128×1.8B, active
3.4 B) to `/opt/llama/inkling-iq2.gguf` as `pi-inkling.service` on `:8084`
(load on demand, `systemctl stop` gives the RAM back). First numbers: **1.4
tok/s** warm, `reasoning_effort low`, answers correct (`611`, *Mars*,
clean German summaries) — the shape is a **batch worker**, chewing agent
tasks overnight at ~8 W, not a conversation path. The Mac's 16 GB never
fit it beside the resident models; here 11 GiB remain free after loading.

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

The Jetson's local gate, meanwhile, got a real sun: its `ENERGY_ENDPOINT`
had pointed at a dead `:9100` on the workstation; it now reads the demo
plant's `:9123` (LAN-bound via `make demo-hold BIND=0.0.0.0`) and answers
`allowed, tier large` on its own verdict (2026-12-01) — the second house
in the fleet that decides before it burns a watt.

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

The tok/J column is the quiet argument of the whole design: the Orin earns
a token for **five times** less energy than the Mac's 27B does (1.13 vs
0.22). Speed per request is not the scarce quantity in this house — joules
per day are. Numbers as measured 2026-11-29/30, hosts and packs as named
above; `make doctor` on the Jetson re-reads the rail, the Mac figures come
from the MLX log line that prints its own decode rate.

One more reference under the same protocol, Qwen3-4B on the Jetson with the
CUDA build (`--n-gpu-layers 99`, outside the gate as capability evidence):
18.3 tok/s decode, 660 tok/s prefill — 13x/44x the Pi 5 CPU figures. The Orin
is the fast box; its channel stays on Bonsai-9B because a 9B that fits in
8 GB beats a 4B on quality. The number exists to show what the Omarchy
catalog cannot currently express: NVIDIA on aarch64 (see `deploy/hosts/omarchy/`).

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

The ACP bridge needs an OpenAI-compatible endpoint; on this workstation that is
`mlx_server.py`, which answers `/v1/chat/completions` straight from the MLX
packs (one generation at a time, model stays loaded):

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

`make doctor` checks this server and lists the models it answers to.

The agent holds roughly 7–10 GB of unified memory while running. Stop it before
memory-heavy work; `KeepAlive` restarts it on the next boot regardless. Logs
land in `~/Library/Logs/bonsai-serve.log`.

The bridge defaults to the same port, so no provider configuration is needed.
On the Jetson, port 8090 belongs to the power gate instead — same port,
different component behind it.

## Micro tier (optional)

A third, optional tier for very short, deterministic answers: Qwen3-0.6B in
Q8_0, served by [llm.asm](https://github.com/alesha-pro/llm.asm) — a 14 KB
static x86-64 Linux ELF with no libc. The binary cannot run on macOS natively;
it lives inside the `fluxibri-llm` Lima VM (vz, 4 vCPU, 4 GB) and runs under
macOS 27's Intel-binary translation (Rosetta), which does execute the
AVX2+FMA+F16C kernels the engine needs. A standard-library relay
([relay.py](../workers/asm-relay/relay.py)) wraps the engine's `--chat`
REPL as an OpenAI-compatible HTTP endpoint; Lima forwards guest port 8099 to
the host.

Measured on the same host (Apple M2 Pro 16 GB, macOS 27.2.1, Lima 2.3.0,
Ubuntu 26.10 guest, `FAST_Q8=1`, `.asmbin` v2 fp16 scales, Rosetta, model on
guest-local disk), 25-token prompt, 53-token answer, greedy:

| Threads | Decode | Full wall | RSS |
|---:|---:|---:|---:|
| 1 | 9.0–9.4 tok/s | ~7.6 s | 647 MB |
| 2 | 17.8–18.3 tok/s | ~3.9 s | 647 MB |
| 4 | 34.0–34.3 tok/s | ~2.1 s | 647 MB |

Kernel unit tests pass with the README's error bounds under Rosetta; the
[verify_ref](https://github.com/alesha-pro/llm.asm/blob/main/scripts/verify_ref.py)
harness agrees with the published logit profile (cosine 0.99969 vs the exact
Q8_0 Python reference), so this is genuine FAST_Q8=1 behavior, not an
emulation artifact. Through the relay, a short two-turn exchange runs at
1.1–1.6 s per turn.

Setup (one-time), all inside the VM after creating it with
`limactl create --vm-type vz --rosetta --arch aarch64 --cpus 4 --memory 4 --disk 25
--mount-type virtiofs --mount-writable --name fluxibri-llm template://default`:

```sh
# guest: register rosetta binfmt (lima does this), then toolchain
sudo apt-get install -y nasm binutils-x86-64-linux-gnu make python3-numpy
mkdir -p ~/llm/bin && cd ~/llm
# host: export the weights (uv run --with numpy), then copy the .asmbin in
x86_64-linux-gnu-ld --gc-sections -s -z noexecstack \
  -o bin/asm-llm <objects>   # built with `make inference FAST_Q8=1` + a PATH shim for ld
cp <repo>/models/qwen3-0.6b-q8_0.asmbin .   # .asmbin artifact, never in Git
```

Day to day:

```sh
workers/asm-relay/start.sh        # boots the VM and the relay, checks /healthz
.venv/bin/python ask.py --model asm "Answer with the number only: 2 plus 2?"
.venv/bin/python ask.py --model asm    # interactive chat, server-side memory
workers/asm-relay/start.sh stop
```

In the editor the tier appears as the provider instance
`acpRegistry_local_acp_asm` ("Fluxibri asm (Qwen3-0.6B micro)"), the same ACP
bridge pointed at the relay with a 2000-character context budget,
`--max-steps 1` (no tool loop), `--max-tokens 256` and
`--reset-on-new-session`; see [harness-acp-bridge.md](harness-acp-bridge.md).
A short turn through the bridge takes 0.7–1.1 s end to end.

Behind the gate the relay is a channel like any other: a `text`-capability
entry in `CHANNELS_JSON` plus `MODEL_SMALL=micro:asm-qwen3-0.6b` makes the
assembly tier the small model of the budget — the cheapest tier then costs
almost nothing, and the 9B stays reachable through `MODEL_LARGE`. The
alias mechanism is documented in [architecture.md](architecture.md); the
numbers above are unchanged by the detour, the relay answers in the same
time with or without the gate in front of it.

### Boundaries of the micro tier

- **Context is prefill-bound, not memory-bound.** The KV cache costs 224 KiB
  per token; the export header caps it at 4096 (memory would allow ~10k in the
  4 GB VM). But prefill runs token-by-token at ~44 tok/s @ 4 threads — a
  2048-token prompt costs ~47 s. Keep prompts under ~1k tokens.
- **One conversation per engine.** The relay forwards only the newest user
  message; history lives in the engine's KV cache. A new ACP session clears it
  (~2 s), and restarting the relay forgets it.
- **No tool loop in the editor.** The micro tier registers with
  `--max-steps 1`: it answers text, it does not edit files. Qwen3-0.6B is too
  weak for the bridge's tool protocol, and a 12-step loop would take minutes.
- **No images, no HTTP streaming guarantees beyond SSE chunks**; the relay
  serves one request at a time.
- **Sampling is fixed at relay start** (greedy by default) and deterministic;
  the relay ignores temperature on purpose.
- The default build (`FAST_Q8=1`) deviates from the exact reference at
  near-tie tokens (see verify_ref above); the `FAST_Q8=0` exact path currently
  segfaults under Rosetta and cannot be used as a reference on this host.
- Two artifacts stay out of Git: `qwen3-0.6b-q8_0.asmbin` (guest `~/llm`)
  and `bin/asm-llm` (built from the llm.asm sources, MIT license).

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
