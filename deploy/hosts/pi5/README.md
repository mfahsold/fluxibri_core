# Pi 5 deployment (Sensorik & I/O: Axera NPU vision + ASR + TTS)

In the consolidated Fluxibri fleet, the Raspberry Pi 5 is a dedicated
**Sensorik / I/O node** — no CPU text LLM runs here anymore:

| Service | Port | Role | Notes |
|---|---|---|---|
| `npu-vision.service` | `:8082` | Axera AXCL NPU vision (`ax-vision`) | ~5 W estimated, 0.73 s median per image in the AX8850 panel |
| `pi-tts.service` | `:8085` | German TTS (`tiny-voca-de` v0.1.2 + Vocos big) | ~0.4 GB RSS, ~24× realtime |
| `pi-asr.service` | `:8086` | German ASR (`vosk-model-de-0.21`) | ~0.5 GB RSS warm, 1.4 s / 6 s speech |

CPU LLM serving (`pi-llama` / `bonsai-4b` on `:8083` and `pi-inkling` on
`:8084`) is **retired** from the productive fleet: small-tier text runs on the
Jetson Orin Nano Super (CUDA) and fast low-power text runs on the ThinkPad
T14s (Hexagon NPU). Keeping the Pi free of CPU LLMs leaves ~12 GiB RAM
headroom and keeps ASR/TTS/NPU latency predictable.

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

## 2. NPU vision: `npu-vision` on :8082 (Axera AXCL)

The Pi profile installs the [vision worker](../../../workers/pi-vision/npu_server.py)
at `/opt/npu-vision/fluxibri_server.py`. Provision the vendor executables
`axcl_sample_yolov5s` and `axcl_sample_classification` and the model files
`yolov5s.axmodel` and `mobilenetv2.axmodel` in
`/opt/npu-vision/axcl_tests/cv_demo/`. The `fluxibri` service user needs
access to these files and the AX650 device. Use a systemd drop-in to set
`NPU_BASE` if the kit lives elsewhere. The unit skips startup if its
required artifacts are inaccessible.

Install or upgrade with `make install-pi RESTART=1`. The previous host-owned
`/opt/npu-vision/npu_server.py` remains available for rollback with the previous
unit. After the endpoint checks below, send a known image through Powergate and
verify the detection and classification. Each accepted image runs both vendor
commands concurrently. Keep the Powergate `npu` channel at `max_inflight: 1`.
See the [AX8850 measurements](../../../docs/models.md#pi-5-ax8850-vision-2026-12-10).

```bash
curl -s localhost:8082/health
curl -s localhost:8082/v1/models                              # ax-vision
```

## 3. German voice: `pi-tts` on :8085 (tiny-voca-de)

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

The ONNX thread pool sleeps between operations so that Vosk and Vocos can
use the shared CPU cores. The worker keeps the runtime's default thread
count. In a paired Vosk/TTS test, synthesis fell from about 0.61 s to 0.44 s
median. See the [Pi voice benchmark](../../../docs/models.md#pi-5-shared-voice-cpu-2026-12-10).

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
[docs/decisions.md](../../../docs/decisions.md), "the voice chain splits").

## 4. German ASR: `pi-asr` on :8086 (Vosk big model)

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

## 5. Retired CPU LLM slots (`pi-llama`, `pi-inkling`)

Both `llama.service` (`pi-llama`, `:8083`, `bonsai-4b`) and
`pi-inkling.service` (`:8084`, `inkling-iq2`) are disabled and removed from
the active channel table. Their unit templates remain in this directory only
as historical reference.
