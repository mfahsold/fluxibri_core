---
title: Install Fluxibri on Apple Silicon and add Linux workers
description: Set up Fluxibri's local AI assistant on an Apple Silicon Mac. Add optional NVIDIA Jetson, Raspberry Pi 5 and ThinkPad T14s workers.
updated: 2026-12-15
---

<a id="install"></a>

# Install Fluxibri on Apple Silicon

Start with the workstation and add workers for the capabilities you need.
The reference workstation runs Powergate, the solar scheduler, and a native
MLX worker. Jetson, ThinkPad T14s, and Raspberry Pi 5 profiles add CUDA,
Hexagon NPU, CPU, vision, or audio workers. Operators declare the channels
in Powergate's configuration and run the workers under each host's service
manager. The installer asks before downloading weights.

| | Workstation | Jetson | T14s (Snapdragon) | Pi 5 (vision and audio) |
|---|---|---|---|---|
| Model server | Unified MLX (`mlx_vlm`, Gemma 4 12B), `:8090` | llama.cpp CUDA (`gemma4-e2b`), `:8080` | Hexagon NPU `:8087` (`lfm3-1.7b`); on-demand CPU `:8089` (`qwen4-35b-a3b`) | NPU vision `:8082`, voice workers: TTS `:8085`, ASR `:8086` |
| Supervision | launchd: `vision` (`:8090`), `powergate`, `plant-sim`, `sessiond` | systemd (`llama`) | systemd user (`fluxibri-lfm3`; `fluxibri-qwen4` on demand) | systemd (`npu-vision`, `pi-tts`, `pi-asr`) |
| Gate | `com.fluxibri.powergate` on `:8091` (installed by `install.sh` or `--install-gate`; `make up` is the without-installation test variant) | none — it is a channel | none — it is a channel | none — it is a channel |
| Installed by | `bash install.sh` | `make install-jetson` | `make install-t14s` | `make install-pi` |

## Workstation (macOS, Apple Silicon)

For a published build, use the [0.0.2 release](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.2). The steps below cover the released workstation path. See the [status and roadmap](prd.md) for newer development work.

You need Python 3.9 or newer, about 8 GB of disk for the unified Gemma 4 12B
4-bit MLX pack, and the Xcode command line tools. Install the
[Pi CLI](https://docs.pi.dev/latest/quickstart) for the shared Ask, Voice,
and scheduler workflows. Then:

```bash
git clone --branch v0.0.2 --single-branch https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh    # default gate, session service, app, and voice client
make doctor
```

After installation the user does not need the checkout path: `fluxibri`
opens the terminal menu, `fluxibri voice` starts a managed voice session,
`fluxibri "…"` asks through the existing text harness, and `fluxibri status`
shows the energy verdict. `--install-gate` installs the per-user
`com.fluxibri.sessiond` LaunchAgent and creates `~/.fluxibri/config.json` only
when missing; `--uninstall-gate` removes the agent but preserves user settings.
The menu-bar app (`~/Applications/Fluxibri.app`) appears as **Fluxibri**.
Choose **Start voice** and allow microphone access to talk to the configured
persona. Choose **Stop voice** to end the session. Text questions, voice and
diagnostics use the session service. The service keeps the conversation and
asks Powergate for admission. Select **Diagnostics** in the app to check
the connection or run `fluxibri doctor` for the worker and tool checks.
Use **Conversations** to read saved turns and confirmed notes or to resume
unfinished work. Use **Tasks** to queue work and open finished results.
The result pane has a **Copy** button. Press **⌘C** for selected text or
**⌘⇧C** for the entire displayed result.

`fluxibri --version` prints the release version, which also appears in the
app's Diagnostics view. Use `fluxibri scheduler start` to install and start
the per-user queue service. `fluxibri scheduler stop` suspends background
processing across logins. Queued work stays on disk.

The full installer offers to prepare the unified model worker before
activating it. Preparing it requires `uv`. Startup can download the selected
model pack, so only approve this step once you have disk space and are ready
for the download. If you skip approval, the installer configures the worker
to use its local cache. You can install the gate and clients first and return to
that step later. Repeat `bash install.sh` to refresh an existing installation.
For a staged install, `python3 scripts/setup.py --install-gate --no-start`
writes the app, launcher, configuration, and LaunchAgents without loading
them. `python3 scripts/setup.py --uninstall-gate` removes the app, CLI link,
and those agents while keeping the config, model files, and session records.

The unified workstation MLX worker runs via `workers/apple-vision/start.sh`
and `deploy/hosts/workstation/com.fluxibri.vision.plist.template` on
`127.0.0.1:8090` (`com.fluxibri.vision`, serving both text and vision through
`mlx-community/gemma-4-12B-it-4bit`). The legacy `workers/apple-text/` worker
(`com.fluxibri.bonsai-serve`) remains available for ternary Bonsai packs when
needed, but steps aside while the unified server owns `:8090`: two agents
cannot share one port, so `make setup` removes the stale legacy agent instead
of loading it. `make setup` (`scripts/setup.py --install`) is idempotent,
backs up older plists as `.plist.bak`, and asks interactively before any
download; the packs and their sizes are in [models.md](models.md#catalog).

```bash
make status                                     # check the legacy worker
python3 scripts/setup.py --dry-run --install     # preview its installation
```

The plist contains absolute paths. If you move or rename the repository, run
`bash install.sh` again to refresh the LaunchAgents and CLI link. Logs go
to `~/Library/Logs/vision.log` (unified MLX server) and
`~/Library/Logs/powergate.log`.

`make setup-voice` creates `voice/.venv` and installs the optional local
Parakeet ASR dependencies; the chain itself uses the standard library. Pi ASR
needs no MLX installation. `fluxibri voice` talks to the local session daemon,
which starts the voice server; the terminal client keeps Core Audio in the
foreground. Build it with `make voice-client`. `voice/talk.sh` remains a
standalone development/compatibility path. Haru and its archived model
packages are neither installed nor started. The former `~/Projects/haru-4b`
checkout is not part of an installation.

The first install uses `deploy/hosts/workstation/powergate.local.env.example`,
a loopback-only profile. It contains no network-specific worker addresses.
Existing households keep their sacred `~/.fluxibri/powergate.env` untouched;
additional channels are an explicit operator action. Validate the gate
configuration before restarting:

```bash
make config ENV_FILE=~/.fluxibri/powergate.env
```

The ACP bridge is not installed by launchd. It is spawned by the editor; its
own configuration check is:

```bash
python3 bridges/acp/bridge.py --check
```

The exit code is 0 for a usable configuration and 2 for an invalid one.
Registration as a provider is in
[harness-acp-bridge.md](harness-acp-bridge.md).

## Remote hosts in one command (Jetson, Pi, T14s)

`scripts/install_remote.sh` ships the committed tree over ssh, unpacks it to
the device profile's path, installs the units, creates any profile env file
**only when missing** (existing household config is never overwritten),
enables the units and probes the host. When the preceding release stamp
names a commit in the local Git history, the installer removes retired paths
whose contents still match that commit. It keeps local modifications and
operator files. `--dry-run` prints the planned steps;
a dirty tree refuses to pass as HEAD.

Keep the SSH target once per device in `~/.fluxibri/hosts.json` (operator
data, never committed) and `HOST=` can be omitted:

```json
{"jetson": "user@jetson-host", "pi": "user@pi-host", "pi-worker": "user@second-pi-host", "t14s": "user@t14s-host"}
```

```bash
make install-jetson DRY=1                # preview
make install-jetson                     # jetson: /opt/fluxibri/src (llama.service)
make install-pi                        # pi: ~/fluxibri_core (npu-vision)
make install-pi-worker                 # second Pi: join profile, checkout only
make install-t14s                      # t14s: ~/fluxibri_core (fluxibri-lfm3.service)
```

An explicit `HOST=user@host` still wins over the file. On an existing
installation, use `RESTART=1` to reload a managed service from the new
checkout, for example `make install-t14s RESTART=1`. Run one host at a time
and check that its worker answers before moving to the next.

The per-device truth - install root, units, scope, sudo, probe - lives in
`deploy/hosts/*/install.json` next to the units. Adding a machine means adding
a profile. The second Pi's join profile updates its checkout without
requiring sudo or installing units. The same manifest drives
`make release-audit`, which reads the stamps and fails when a configured
target differs from HEAD or its stamp cannot be read. The installer writes
the stamp after the configured unit commands succeed. Check worker health
separately with `fluxibri fleet`. On the
active plant, the Jetson runs only the CUDA `llama.service` worker (`:8080`)
behind the workstation gate (`:8091`); keep the retired Jetson
`powergate.service` (`:8090`) and Pi 5 CPU text units (`pi-llama.service`,
`pi-inkling.service`) disabled. The T14s profile is documented in
[T14s host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/t14s).

## Jetson (Linux)

The Jetson runs a CUDA `llama-server` worker on `:8080` behind the workstation
Powergate on `:8091`. Prepare the worker user and model pack using the host
profile, then deploy the unit from the workstation. [Jetson host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/jetson)

```bash
make install-jetson RESTART=1
fluxibri fleet
```

`llama.service` checks that the weight file (`/opt/fluxibri/models/gemma4-e2b.gguf`)
exists and that CUDA is visible (`--list-devices`) in `ExecStartPre` before
binding `:8080`. A missing weight or GPU init failure therefore fails cleanly
instead of falling back silently to CPU.

On an upgrade, set the workstation Jetson channel's `draw_w` to `20.0` and
`max_inflight` to `2` alongside the two-slot service from
`make install-jetson RESTART=1`. See the
[Jetson benchmark](models.md#jetson-native-concurrency-2026-12-10) for the
16,384-token per-slot limit and measured module power.

The [workstation worker profile](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/workstation/powergate.env.example)
also shows `MODEL_POOLS_JSON`. Each tier lists optional peers by configured
model name. The primary is implied by `MODEL_SMALL` or `MODEL_LARGE`. A peer
must have an explicit concurrency limit and a positive `draw_w` within the
primary's draw. List the exact forced tools a specialist is qualified for.
Omitting `tools` makes the peer eligible for any text request in that tier.

<a id="the-three-third-parties"></a>

## Check external integrations

Verify the exporter, model endpoint or editor bridge independently before
testing the whole chain.

| Component | What we expect | Configured as | Verify with |
|---|---|---|---|
| Plant exporter (Shelly, Home Assistant, Modbus bridge, …) | `GET` returns one JSON object with at least a PV power field | `ENERGY_ENDPOINT` | `make check-exporter URL=http://host:9100/energy` |
| Model server (llama.cpp or MLX) | OpenAI-compatible `/v1`, model alias | `CHANNELS_JSON` or `UPSTREAM_BASE` | `curl -fsS "$UPSTREAM_BASE/models"` for a single-upstream setup, `fluxibri fleet` for configured channels |
| Editor / ACP client | spawns the bridge over stdio, no HTTP port | provider `commandPath` + `customModels` | `bridge.py --check`, then `bridge.py --self-test` |

### Exporter

The contract is one JSON object; field names may be any of the aliases in
[power-signals.md](power-signals.md#contract). Numbers, not strings, are
preferred. `make check-exporter` prints what the gate would read and decide,
and exits 1 when the gate would skip or misread a field.

The smallest exporter that satisfies the contract caches the device read and
answers from a thread, so a slow inverter never blocks the gate:

```python
import json
from http.server import BaseHTTPRequestHandler, HTTPServer

def snapshot():
    return {"pv_w": read_inverter_power(), "load_w": 120, "battery_soc": 55}

class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = json.dumps(snapshot()).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

HTTPServer(("127.0.0.1", 9100), Handler).serve_forever()
```

`read_inverter_power` is the only hardware-specific line. Home Assistant's
REST API returns states as strings inside an object, so it needs a template
endpoint or an automation that writes the flattened object; a Shelly can be
polled with `/rpc/Shelly.GetStatus`. Both end in the same JSON.

The exporter must answer within `ENERGY_TIMEOUT` (default 3 s). The gate
caches for `ENERGY_TTL` (default 10 s) and fails closed once a signal is older
than `ENERGY_STALE_MAX` (default 30 s). Invalid readings close admission
immediately. [Power signal freshness](power-signals.md#when-the-signal-is-missing)

### Model server

llama.cpp and the MLX server both answer `/v1/models` and
`/v1/chat/completions`. The gate sends the model alias it decided on
(`MODEL_SMALL`, `MODEL_LARGE`, `MODEL_VISION`), so a mismatch shows up as a 404
from the upstream rather than a silent fallback.

The MLX server's first load can take a minute while loading weights and
compiling Metal kernels; `/health` reports `"model_ready": true` once ready.
`make doctor` treats a warming worker as a warning, not a failure.

### Editor

The ACP bridge is a normal stdio program, so the editor configuration is a
path plus optional environment. It needs the model server (or the gate) to be
reachable when a prompt starts, not before the editor starts. The bridge
retries a refused connection three times, two seconds apart, then prints the
start command.

<a id="pi-5-linux-sbc-sensorik-io"></a>

## Pi 5 (Linux, vision and audio)

The Pi 5 runs the Axera AXCL vision server on `:8082` and the `pi-tts` and
`pi-asr` workers on `:8085` and `:8086`. CPU text units (`pi-llama.service` on `:8083`
and `pi-inkling.service` on `:8084`) are retired so the Pi keeps memory and CPU
headroom for audio and NPU work. The Pi runs no gate; the workstation's gate
carries it as a channel, and the Pi itself is the reference harness
([Pi 5 host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/pi5)). Install with
`make install-pi HOST=user@host RESTART=1`. The Pi profile copies the vision
wrapper into `/opt/npu-vision/` and restarts the vision unit. Provision the
vendor tools and weights described in the host profile before installation.

## Upgrades

```bash
git pull && bash install.sh                                    # workstation
git -C /opt/fluxibri/src pull && sudo systemctl restart llama   # Jetson worker
```

The workstation gate is stateless. A new model is a new file plus a restart of
the model server; the plist and the units do not need to change.

## What an install does not do

- No credentials, no TLS, no reverse proxy. Workstation services bind to
  loopback by default.
- No exporter for your inverter. That is one JSON endpoint per household.
- No search engine stack. A self-hosted SearXNG is operator-managed
  ([T14s profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/t14s)). Without a configured URL
  the built-in public search fallback stays.
- No calibration of the thresholds. The defaults are guesses until a week of
  real signals exists; `POLICY_JSON` is the knob.
- No silent weight download. It asks first; a declined or non-interactive
  install only prints the command.
