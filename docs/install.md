# Install

Three hosts, one repository. The workstation runs the MLX packages, the gate
and the solar scheduler; the Jetson and the Pi 5 run llama.cpp (and on the Pi an
NPU vision server) in systemd. The Fluxibri Voice runtime and client are included in
the same checkout under `voice/`. No path downloads weights behind your
back.

| | Workstation | Jetson | Pi 5 |
|---|---|---|---|
| Model server | MLX (`mlx_lm`), `:8090` | llama.cpp CUDA, `:8080` | llama.cpp CPU `:8083`, NPU vision `:8082`, voice workers: TTS `:8085`, ASR `:8086` |
| Supervision | launchd: `bonsai-serve`, `powergate`, `plant-sim`, `vision`, `sessiond` (+ optional `omarchy-lease`) | systemd (`llama`, `powergate`) | systemd (`pi-llama`, `npu-vision`) |
| Gate | `com.fluxibri.powergate` on `:8091` (installed by `install.sh` or `--install-gate`; `make up` is the without-installation test variant) | systemd, `:8090` | none — it is a channel |
| Installed by | `make setup` (server) / `bash install.sh` (everything, German) | `make install-jetson` | `make install-pi` |

## Workstation (macOS, Apple Silicon)

You need Python 3.9 or newer, about 12 GB of disk for the packs, and the Xcode
command line tools. Then:

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make status        # one table: what is missing, and the command that fixes it
make setup         # venv, pinned dependencies, LaunchAgent, start
make setup-voice     # optional local ASR environment; downloads no model
make voice-client    # native microphone client
make doctor
```

After installation the user does not need the checkout path: `fluxibri`
opens the terminal menu, `fluxibri voice` starts a managed voice session,
`fluxibri "…"` asks through the existing text harness, and `fluxibri status`
shows the energy verdict. `--install-gate` installs the per-user
`com.fluxibri.sessiond` LaunchAgent and creates `~/.fluxibri/config.json` only
when missing; `--uninstall-gate` removes the agent but preserves user settings.
The menu-bar app (`~/Applications/Fluxibri.app`) still uses its existing HTTP
path and has not migrated to the session API.

`make setup` is `scripts/setup.py --install` and does four things, each one
idempotent. The full `bash install.sh` flow also installs the Powergate and
session service through `--install-gate`:

1. Creates `workers/apple-text/.venv` if it is missing.
2. Installs `workers/apple-text/requirements.txt` (pinned). If the
   dependencies already import, it skips pip; `--force` reinstalls.
3. Renders `deploy/hosts/workstation/com.fluxibri.bonsai-serve.plist.template` into
   `~/Library/LaunchAgents/`, backing up an older file as `.plist.bak`.
4. Bootstraps the agent and waits up to 90 seconds for `/healthz`.

If a pack is missing it offers to download it interactively (plain-language
prompt, `J`/`n`; printed unchanged on a pipe or `--dry-run`), so a download
only ever starts when somebody said yes. The packs and their sizes are in
[models.md](models.md#catalog).

```bash
make start | make stop | make status | make uninstall
python3 scripts/setup.py --dry-run --install    # print every command first
```

The plist contains absolute paths. If you move or rename the repository, run
`make setup` again; the LaunchAgent is the one part that does not tolerate a
move. Logs go to `~/Library/Logs/bonsai-serve.log`.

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
Existing households keep their
sacred `~/.fluxibri/powergate.env` untouched; additional channels are an
explicit operator action.

The ACP bridge is not installed by launchd. It is spawned by the editor; its
own configuration check is:

```bash
python3 bridges/acp/bridge.py --check
```

The exit code is 0 for a usable configuration and 2 for an invalid one.
Registration as a provider is in
[harness-acp-bridge.md](harness-acp-bridge.md).

## Remote hosts in one command (Jetson, Pi)

`scripts/install_remote.sh` ships the committed tree over ssh, unpacks it to
the device profile's path, installs the units, creates the env file **only
when missing** (existing household config is never overwritten), enables the
units and probes one port. `--dry-run` prints every command first; a dirty
tree refuses to pass as HEAD.

```bash
make install-jetson DRY=1      # preview
make install-jetson            # jetson: /opt/fluxibri/src, llama + powergate
make install-pi                # pi: ~/fluxibri_core, pi-llama + npu-vision
make install-jetson restart=1  # also restart the units after the update
```

## Optional: the Omarchy machine, occupied on demand

Not part of any default install — it only makes sense where an Omarchy host
exists, and it holds no configuration of its own:

```bash
make omarchy-lease      # launchd: polls the gate, occupies CPU/GPU only
                        # while /power allows a background run
make omarchy-lease-off  # remove it again (models and VM stay as they are)
```

Semantics, proofs and the engine's 4.6 standard verbs are in
[deploy/hosts/omarchy/README.md](../deploy/hosts/omarchy/README.md); the day-to-day rows
are in [operations.md](operations.md).

## Jetson (Linux)

The full sequence, including the `fluxibri` user and the model file, is in
[deploy/hosts/jetson/README.md](../deploy/hosts/jetson/README.md). The short version:

```bash
sudo install -d -o fluxibri -g fluxibri /opt/fluxibri/src
sudo -u fluxibri git clone <this repo> /opt/fluxibri/src
sudo cp /opt/fluxibri/src/deploy/hosts/jetson/*.service /etc/systemd/system/
sudo cp /opt/fluxibri/src/deploy/hosts/jetson/powergate.env.example /opt/fluxibri/powergate.env
sudo systemctl daemon-reload
sudo systemctl enable --now llama powergate
python3 /opt/fluxibri/src/scripts/doctor.py --url http://127.0.0.1:8090
```

Both units check their input before they bind a port:
`powergate.service` runs `server.py --check` as `ExecStartPre`, and
`llama.service` refuses to start when the weight file is missing. A typo
becomes one failed start with a message, not a restart loop.

`powergate.env` is the only configuration file. It is read by systemd, not by
the gate itself; the gate only needs the resulting environment, and the same
file works locally:

```bash
make config ENV_FILE=powergate.env
```

## The three third parties

Fluxibri has exactly three integration points, and each one can be checked
without starting the whole chain.

| Component | What we expect | Configured as | Verify with |
|---|---|---|---|
| Plant exporter (Shelly, Home Assistant, Modbus bridge, …) | `GET` returns one JSON object with at least a PV power field | `ENERGY_ENDPOINT` | `make check-exporter URL=http://host:9100/energy` |
| Model server (llama.cpp or MLX) | OpenAI-compatible `/v1`, model alias | `UPSTREAM_BASE`, or `--base-url` for the bridge | `curl -s $UPSTREAM_BASE/models`, `make doctor` |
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
than `ENERGY_STALE_MAX` (default 300 s). Those three numbers are the whole
freshness policy; they are in [power-signals.md](power-signals.md#when-the-signal-is-missing).

### Model server

llama.cpp and the MLX server both answer `/v1/models` and
`/v1/chat/completions`. The gate sends the model alias it decided on
(`MODEL_SMALL`, `MODEL_LARGE`), so a mismatch shows up as a 404 from the
upstream rather than a silent fallback.

The MLX server's first request loads the pack and can take a minute; `/healthz`
reports `ready: false` until then. `make doctor` treats that as a warning, not
a failure.

### Editor

The ACP bridge is a normal stdio program, so the editor configuration is a
path plus optional environment. It needs the model server (or the gate) to be
reachable when a prompt starts, not before the editor starts. The bridge
retries a refused connection three times, two seconds apart, then prints the
start command.

## Pi 5 (Linux, SBC)

Two units: `deploy/hosts/pi5/llama.service` (CPU-only llama.cpp — the Pi is the
cheap tier and says so) and `deploy/hosts/pi5/npu-vision.service` (Axera AX650
vision server). The Pi runs no gate; the workstation's gate carries it as a
channel, and the Pi itself is the reference harness
([../deploy/hosts/pi5/README.md](../deploy/hosts/pi5/README.md)). Install with
`make install-pi`.

## Upgrades

```bash
git -C /opt/fluxibri/src pull && sudo systemctl restart powergate   # Jetson
git pull && make setup                                              # workstation
```

The gate is stateless. A new model is a new file plus a restart of the model
server; the plist and the units do not need to change.

## What an install does not do

- No credentials, no TLS, no reverse proxy. Both services bind to loopback.
- No exporter for your inverter. That is one JSON endpoint per household.
- No calibration of the thresholds. The defaults are guesses until a week of
  real signals exists; `POLICY_JSON` is the knob.
- No silent weight download. It asks first; a declined or non-interactive
  install only prints the command.
