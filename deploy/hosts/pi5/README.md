# Pi 5 deployment (CPU tier + Axera NPU hat)

A Pi 5 can contribute a CPU text model (background work, summaries, notes)
and an Axera AX650 NPU channel for detection. RAM capacity and memory
bandwidth vary by board configuration; choose model packs and context lengths
for the actual device.

## 1. Base

Use the host-specific bootstrap from a Fluxibri checkout. It is separate
from the application runtime, defaults to a read-only plan, and changes only
the service account and its home directory. Review the plan before applying:

```bash
ssh <admin-user>@<pi> 'sudo bash -s -- --plan' \
  < deploy/hosts/pi5/provision-account.sh
ssh <admin-user>@<pi> 'sudo bash -s -- --apply' \
  < deploy/hosts/pi5/provision-account.sh
```

The bootstrap does not alter existing model files, groups, ACLs, units or
services. Grant additional device groups only if the target driver requires
them; the provisioner must not infer or add them automatically. When using a
different service account, set `User=`/`Group=` in the units and
`TINY_VOCA_USER` for the TTS installer consistently.

Ubuntu 24.04 / Raspberry Pi OS (trixie) with the `axclhost` package
(`axcl_host` kernel module loaded, libs in `/usr/lib/axcl` — check
`ldconfig -p | grep axcl` after every package change: the shipped `.so`
symlinks pointed at missing `.so.1.0` files and needed relinking).

## 2. CPU llama

```bash
sudo install -d -o fluxibri -g fluxibri /opt/llama
sudo -u fluxibri git clone --depth 1 https://github.com/ggml-org/llama.cpp /opt/llama/llama.cpp
sudo -u fluxibri cmake -S /opt/llama/llama.cpp -B /opt/llama/llama.cpp/build \
  -DCMAKE_BUILD_TYPE=Release -DGGML_NATIVE=ON -DLLAMA_CURL=OFF
sudo -u fluxibri cmake --build /opt/llama/llama.cpp/build -j4 --target llama-server

sudo -u fluxibri curl -L -o /opt/llama/bonsai-4b.gguf \
  https://huggingface.co/prism-ml/Ternary-Bonsai-2-4B-gguf/resolve/main/Ternary-Bonsai-2-4B-Q2_0.gguf
```

`Q2_0` needs upstream llama.cpp b11556 or newer; the other packings need the
PrismML fork (see `docs/models.md`). Install `llama.service` after the build.
The units run as `fluxibri`; ensure downloaded models and build outputs are
readable by that account. For NPU access, grant only the device groups
required by the local driver.

## 3. NPU hat

`npu-vision.py` is not in this repository: it wraps the vendor samples and
lives with the box. The unit is here so the channel contract stays
reviewable. Detection answers in ~1 s per image, mostly model load; the
AX650 itself takes 8 ms.

## 4. Prove it

```bash
curl -s localhost:8083/v1/models | python3 -m json.tool   # bonsai-4b
curl -s localhost:8082/v1/models                              # ax-vision
python3 /path/to/fluxibri_core/scripts/doctor.py --url http://127.0.0.1:8083
```

From the workstation gate:

```bash
curl -s localhost:8091/v1/chat/completions -H "Content-Type: application/json" \
  -d '{"model":"bonsai-4b","messages":[{"role":"user","content":"ping"}]}'
```

## Second slot: Inkling-2-Mini parked from the Mac (`pi-inkling`)

`pi-inkling.service` (installed, **not** enabled) runs
`/opt/llama/inkling-iq2.gguf` on `:8084` — `--ctx-size 8192 --threads 8
--jinja`, `MemoryMax=10G`. The weights came from the Mac's pilot
(unsloth UD-IQ2_XXS, 8.49 GB): on the Pi the model answers **1.4 tok/s**
(160 tokens in 114 s, `reasoning_effort low`, 2026-12-01) — batch class,
never the voice path; the interactive slot stays `pi-llama` (4.8 tok/s).

```bash
ssh <user>@<pi> sudo systemctl start pi-inkling    # load
ssh <user>@<pi> sudo systemctl stop  pi-inkling    # unload, RAM back
```

Channel `pi-inkling` in the workstation gate routes by name
(`make ask MOD="pi-inkling:inkling-iq2"`). Test the route only when
Powergate grants the request.

## German voice: `pi-tts` on :8085 (tiny-voca-de)

`pi-tts.service` (installed, **enabled** — about 20 MB of speech model plus
the post-filter, roughly 0.4 GB RSS with Vocos big) serves
[marselnenaj/tiny-voca-de](https://github.com/marselnenaj/tiny-voca-de)
(Apache-2.0): 4.5 M parameters, two voices, no GPU, no cloud. The pinned
release pair is **code v0.1.2 + speech model v0.1.1 ONNX** — v0.1.2 adds
Vocos post-filters but no new base model. **Vocos big is active by default.**
It resynthesises the model's output to reduce the metallic 2–5 kHz edge that
small speakers bring forward. On the Pi it runs about **24× realtime**;
the small filter is about 96× but has more word errors. Both filters carry
the upstream AI-generated watermark, as does the unfiltered graph.

For reference, the plain ONNX mouth measured **4.5 s of audio in 0.20 s
(22× realtime)** on this Pi, short sentence 21 ms. Vocos adds its own
resynthesis to that path; the trade-off is quality against latency.

```bash
curl -s localhost:8085/tts -H "Content-Type: application/json" \
  -d '{"text":"Das Haus spricht jetzt mit einer kleinen deutschen Stimme.","voice":"DE-F"}' \
  -o stimme.wav   # voices: DE-F, DE-M; optional "speed": 0.8..1.3
```

The worker uses the repo's own phonemizer (`TINY_VOCA_FRONTEND=de`) and the
same German sentence rules as its inference helper. Vocos runs once over the
joined sentence audio, avoiding seams, and scales peaks above 0.99 instead of
clipping them. Two hardenings after the voice chain started using it in
earnest (2026-12-01): an **inference lock** (espeak-ng carries global C state
— two simultaneous `/tts` calls once wedged a request 30 s), and a
speakable-character filter (an emoji-laden model answer synthesised to a
header-only wav; the chain filters too, belt and braces). Weights live
outside Git (rule): `/opt/voice/tiny-voca-de/` (cloned repo + downloaded
release ONNX + both Vocos filters). `/health` reports code, model and the
active post-filter.

`TINY_VOCA_VOCOS` accepts `big` (default), `small`, `off`, or an absolute
path to a compatible `.pt` file. To change the running service:

```bash
sudo systemctl edit pi-tts
# [Service]
# Environment=TINY_VOCA_VOCOS=small
sudo systemctl restart pi-tts
```

Update on the Pi from a current checkout:

```bash
cd ~/fluxibri_core
sudo bash scripts/install_pi_tts.sh          # download, verify SHA-256, restart
bash scripts/install_pi_tts.sh --check     # running code/model pair
```

The installer verifies the upstream asset digests before replacing anything,
keeps the previous ONNX once, and installs both Vocos sizes so switching does
not need another download. It uses system site packages when available and
otherwise installs CPU PyTorch for the post-filter; the plain ONNX path can
still run with `TINY_VOCA_VOCOS=off` and does not import torch. The v0.1.2
filters are upstream-experimental and have no ONNX export; their performance
must be measured on each target device.

The active voice path is **ASR worker → brain over the gate → TTS worker**;
Haru-4B end-to-end speech is retired from the productive path (see
docs/decisions.md, "the voice chain splits").

## German ASR: `pi-asr` on :8086 (Vosk big model)

`pi-asr.service` (installed, **enabled**) serves
[vosk-model-de-0.21](https://alphacephei.com/vosk/models) — Kaldi, Apache-2.0,
3.2 GB on disk, ~500 MB RSS warm. The following dated measurements used
synthetic test sentences; they are not a general language-quality claim:

| candidate (Pi CPU) | median for ~3–6 s speech | word diff |
|---|---|---|
| vosk **de-0.21** (big) | **1.4 s** | **0 %** |
| vosk small-de-0.15 | 0.61 s | 4 % (closed vocab: cuts "Ohr", "Pi") |
| whisper base int8 | 4.5 s | ~10 % (norm. artifacts aside) |
| whisper small int8 | 10.8 s | 7 % |

The small model stays as a documented fallback for slow boots; the big one
takes ~90 s to load from SD before the port binds (RSS climbs, then drops) —
a resident service, so nobody waits for it after boot.

```bash
curl -s localhost:8086/asr -H 'Content-Type: audio/wav' --data-binary @sprache.wav
# -> {"text": "welcher planet ist der rote"}
```

A dated end-to-end voice test exercised ASR, a Powergate-routed text request
and TTS. Its timings are historical observations, not a live availability or
general acceptance claim; see [models.md](../../../docs/models.md) for the
benchmark context.
