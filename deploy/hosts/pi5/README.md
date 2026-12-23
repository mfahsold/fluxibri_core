# Pi 5 deployment for vision and audio

The Raspberry Pi 5 uses its Axera NPU for vision and its CPU for speech
recognition and synthesis.

| Service | Port | Role |
|---|---|---|
| `npu-vision.service` | `:8082` | Axera AXCL NPU vision (`ax-vision`) |
| `pi-tts.service` | `:8085` | German synthesis with tiny-voca-de and Vocos big |
| `pi-asr.service` | `:8086` | German recognition with Vosk `de-0.21` |
| `fluxibri-phonon.service` | `:8185` | Optional German Phonon 40M Q8 synthesis |
| `fluxibri-sanotts.service` | `:8186` | German sanoTTS `de-nano` synthesis |
| `fluxibri-tarkh.service` | `127.0.0.1:8191` | Optional native CPU text worker for qualification |

Configure speech separately from the vision installation.
[Pi worker measurements](../../../docs/models.md)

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
different service account, set `User=`/`Group=` in manually installed units.
The tiny-voca-de installer uses `TINY_VOCA_USER` and that account's primary group.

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

## 3. German speech synthesis

### sanoTTS on :8186

The [sanoTTS unit](fluxibri-sanotts.service) serves the local `de-nano`
voice from `/opt/voice/sanotts`. It returns 24 kHz mono PCM WAV and reports
the loaded voice at `/health`. Point the workstation's `runtime.tts_url`
there to use it for new sessions in the menu-bar app, CLI and terminal menu.
Keep the earlier endpoints available for sessions saved with their URLs.
[sanoTTS setup and cutover](../../../docs/operations.md#run-the-sanotts-speech-worker)

### Phonon on :8185

The optional [Phonon unit](fluxibri-phonon.service) serves local German
Phonon 40M Q8 weights. The operator provisions the approved checkpoint,
pinned `ptts` environment and local voice files under `/opt/voice/phonon`.
Start the unit and verify that `/health` reports `phonon-40m-de` and
`language: de`. After a German speech check, select `:8185/tts` in the
workstation's `runtime.tts_url`, reload the configuration and start a fresh
Voice session.
[Phonon setup and cutover](../../../docs/operations.md#run-the-optional-phonon-speech-worker)

Keep `pi-tts.service` reachable for saved sessions with the original worker
address. To switch new sessions back to tiny-voca-de, restore the previous
`:8085/tts` URL and reload the workstation configuration.

### tiny-voca-de on :8085

`pi-tts.service` serves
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
bash scripts/install_pi_tts.sh --dry-run   # show the unit and health endpoint
sudo bash scripts/install_pi_tts.sh       # download, verify SHA-256, restart
bash scripts/install_pi_tts.sh --check     # verify the running code/model pair
```

Set `TINY_VOCA_HOME`, `TINY_VOCA_USER` or `TINY_VOCA_PORT` on the install
command to override the directory, account or port. Repeat installation and
`--check` read the existing unit settings when no override is given. If you
move the port, update the workstation's TTS URL for that worker. The installer
shares `/opt/npu-vision/on_demand.py` with the vision, Phonon and sanoTTS
units and removes the old per-service `fluxibri-on-demand.py` copy.

The installer verifies the upstream asset digests before replacing the model files,
keeps the previous ONNX once, and installs both Vocos sizes so switching does
not need another download. It uses system site packages when available and
otherwise installs CPU PyTorch for the post-filter; the plain ONNX path can
still run with `TINY_VOCA_VOCOS=off` and does not import torch. The v0.1.2
filters are upstream-experimental and have no ONNX export; their performance
must be measured on each target device.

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

On a Pi where the Vosk service is already configured, deploy these files
from the qualified checkout. The unit keeps using the installed Vosk
environment and model. Wait for the worker after restarting it.

```bash
sudo install -m 0644 deploy/hosts/pi5/pi-asr.py /opt/voice/pi-asr.py
sudo install -m 0644 deploy/hosts/pi5/pi-asr.service /etc/systemd/system/pi-asr.service
sudo systemctl daemon-reload
sudo systemctl restart pi-asr.service
curl -fsS --retry 30 --retry-connrefused --retry-delay 4 http://127.0.0.1:8086/health
```

The worker accepts mono 16-bit WAV uploads through `POST /asr` with a
4 MiB limit and an idle socket timeout. It rejects malformed or incomplete
audio before decoding it. Keep the port reachable by the configured voice
runtime on the trusted network.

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

## 6. Qualify the optional Tarkh text worker

Use a spare 64-bit Pi 5. Start with Nanbeige on a 4 GiB board with at least
3 GiB available before the run. Use MiniCPM5-S on an 8 GiB or larger board
with at least 6 GiB available. Use Qwen4-M on a dedicated 16 GiB board with
at least 13 GiB available. The Qwen source, weights and companion files
need about 14 GiB of staging storage. Allow space for both the staging and
installed copies if they share a disk.

Build the native C++20 worker on the Pi from the pinned source. The upstream
Pi installer provisions a bridge to a phone. The native worker below runs
all inference on the Pi and serves HTTP on loopback. The engine is
dual-licensed under AGPL-3.0-or-later or a commercial license. The pinned
model cards license their weights under Apache-2.0.
[Tarkh v2.1.4](https://github.com/RubenTorney/tarkh/releases/tag/v2.1.4) ·
[Engine license](https://github.com/RubenTorney/tarkh/blob/v2.1.4/README.md#license)

From the Fluxibri checkout on that Pi, run the staging commands in Bash.
This needs a C++20-capable `g++`, `curl`, `tar` and `sha256sum`.

```bash
set -euo pipefail
TARKH_PACK=nanbeige              # nanbeige, minicpm-s, or qwen-m
TARKH_STAGE=$(mktemp -d)
mkdir "$TARKH_STAGE/source" "$TARKH_STAGE/models"

fetch_tarkh() {
  local url=$1 checksum=$2 target=$3
  curl --proto '=https' -fL --retry 3 -o "$target.part" "$url"
  printf '%s  %s\n' "$checksum" "$target.part" | sha256sum --check
  mv "$target.part" "$target"
}

fetch_tarkh \
  https://codeload.github.com/RubenTorney/tarkh/tar.gz/33b46e84b54df5ecfd022b0c023d3fa97dbac5cd \
  f4b62282d7022c8b4f36b0783fa6978e6e6058d4e7d55cfda0f5819f21184d6f \
  "$TARKH_STAGE/source.tar.gz"
tar -xzf "$TARKH_STAGE/source.tar.gz" -C "$TARKH_STAGE/source" --strip-components=1
nice -n 10 bash "$TARKH_STAGE/source/bin/build-linux-arm64.sh" "$TARKH_STAGE/quanta_core"

case "$TARKH_PACK" in
  nanbeige)
    BASE=https://huggingface.co/RTorney/Nanbeige4.3-3B-Tarkh-v2/resolve/ed456612f96b53ddac4354051764ad718ec215da
    FILE=Nanbeige4.3-3B-Tarkh-v2.tarkh
    SHA=48b77df364a4b51d96610a90f710fe0046c1fc4342dcbfd6c7db5ab44e60ee51
    ALIAS=nanbeige-3b-tarkh
    ;;
  minicpm-s)
    BASE=https://huggingface.co/RTorney/MiniCPM5-15B-A2.5B-Tarkh-v2/resolve/b7420201594d317dd7ef3ea122a85e88409fe85c
    FILE=MiniCPM5-15B-A2.5B-Tarkh-v2-S.tarkh
    SHA=a2a3f3e4fa1778dab5bec727c3d95667969ca9d13dcde4504417b5998ed9d5bc
    ALIAS=minicpm5-15b-s-tarkh
    ;;
  qwen-m)
    BASE=https://huggingface.co/RTorney/Qwen4-35B-A3B-Tarkh-v2/resolve/d7699cd5daac4abd898c9ce9550af52d5d04d8ce
    FILE=Qwen4-35B-A3B-Tarkh-v2-M.tarkh
    SHA=40df844620a50790f3983e105ff438803292861cb5e63d3a58d6c293631d3993
    ALIAS=qwen4-35b-a3b-tarkh
    fetch_tarkh "$BASE/qwen4_ple.tarkh" \
      5dccc2778d45451fe3a7ec5ee056842afcf6d999b380b71a5b4f96f6f7234b23 \
      "$TARKH_STAGE/models/qwen4_ple.tarkh"
    ;;
  *) printf 'Unknown Tarkh pack: %s\n' "$TARKH_PACK" >&2; exit 2 ;;
esac
fetch_tarkh "$BASE/$FILE" "$SHA" "$TARKH_STAGE/models/$FILE"

sudo install -d /opt/fluxibri/tarkh/models /etc/fluxibri
sudo install -m 0755 "$TARKH_STAGE/quanta_core" /opt/fluxibri/tarkh/quanta_core
sudo install -m 0644 "$TARKH_STAGE/models/"* /opt/fluxibri/tarkh/models/
sudo install -m 0644 deploy/hosts/pi5/fluxibri-tarkh.service /etc/systemd/system/
printf 'TARKH_MODEL=/opt/fluxibri/tarkh/models/%s\nTARKH_ALIAS=%s\n' "$FILE" "$ALIAS" \
  | sudo tee /etc/fluxibri/tarkh.env >/dev/null
sudo systemctl daemon-reload
```

The [manual unit](fluxibri-tarkh.service) defaults to two threads, a two-core
CPU quota, and 3 GiB of memory with zero swap. Use `sudo systemctl edit
fluxibri-tarkh.service` to set the corresponding initial resource limits
for larger packs. These are pilot containment limits. The unit uses
`--no-spec` for the first qualification. On the reference Pi, automatic
speculation cut one response short and failed exact-output checks.
[Measured comparison](../../../docs/models.md#raspberry-pi-5-tarkh-pilot-2026-12-15)

| Pack | `MemoryHigh` | `MemoryMax` | CPU |
|---|---:|---:|---|
| MiniCPM5-S | 5G | 6G | default |
| Dedicated Qwen4-M | 11G | 12G | default for the first check. For a separate four-core comparison, set `CPUQuota=400%` in the drop-in and `TARKH_THREADS=4` in the environment file. |

Start and test on the Pi. Confirm the configured alias, a correct German
answer and a complete SSE response ending with `[DONE]`.

```bash
sudo systemctl start fluxibri-tarkh.service
curl -fsS http://127.0.0.1:8191/v1/models
curl -fsS -N --max-time 120 http://127.0.0.1:8191/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d "{\"model\":\"$ALIAS\",\"stream\":true,\"temperature\":0,\"max_tokens\":64,\"messages\":[{\"role\":\"user\",\"content\":\"Rechne 17 mal 3. Antworte nur mit der Zahl.\"}]}"
```

Compare first-token latency, decode throughput, peak memory, swap, thermal
throttling and board draw. If the board runs audio or NPU vision, compare
their latency and correctness before and during the test. The pilot worker
is a manual unit and can be stopped with `sudo systemctl stop
fluxibri-tarkh.service`.

After qualification, forward the worker's loopback port to the workstation
and add it as an explicit Powergate text channel. Assign one workstation
port per forwarded Pi. Declare one slot, the physical host group and a
draw budget supported by board measurements. Use enforce mode to verify
that an admitted request names the expected channel and that lack of power
refuses the route. Set `text_only: true` on the channel for a plain text
worker. The restriction applies to pool selection and explicitly named
models, including during development bypass. Chat with tools or other
media is refused before a connection to the worker. Forced tool selection
and streaming tool calls need to pass the actual harness contract before
the worker is eligible for those requests.

### Unload Tarkh when idle

The optional socket on `127.0.0.1:8191` starts the worker on an incoming
connection. The proxy waits for the engine on `127.0.0.1:8192` to pass
its readiness check. After 60 seconds with no open proxied connections,
the proxy exits and systemd stops the unused engine, releasing its process
memory. A connected client keeps the engine available through its response.
A later connection starts it again. The first request needs a timeout that
covers model startup and generation.
[systemd-socket-proxyd](https://www.freedesktop.org/software/systemd/man/latest/systemd-socket-proxyd.html)

Select on-demand mode after measuring a manual run. These commands require
systemd 246 or newer and a system-wide service installation.

```bash
sudo systemctl stop fluxibri-tarkh.service
sudo install -d /etc/systemd/system/fluxibri-tarkh.service.d
sudo install -m 0644 deploy/hosts/pi5/fluxibri-tarkh-on-demand.conf \
  /etc/systemd/system/fluxibri-tarkh.service.d/90-on-demand.conf
sudo install -m 0644 deploy/hosts/pi5/fluxibri-tarkh-activate.socket \
  deploy/hosts/pi5/fluxibri-tarkh-activate.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl start fluxibri-tarkh-activate.socket
systemctl is-active fluxibri-tarkh-activate.socket  # active
systemctl is-active fluxibri-tarkh.service         # inactive before traffic
```

Send a completion through port 8191, check that the engine is active, then
leave the socket alone for the idle period. Verify that only the listener
remains active and repeat the completion to exercise a second cold start.
Set `on_demand: true` on the Powergate channel and use systemd status for
passive monitoring. HTTP health checks reach the socket like any other
client and would reload the model.
