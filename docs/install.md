---
title: Install on Apple Silicon and add Linux workers
description: Set up Fluxibri's local AI assistant on an Apple Silicon Mac. Add optional NVIDIA Jetson, Raspberry Pi 5, ThinkPad T14s workers, and optional EdgeEver notebooks.
updated: 2026-12-25
search:
  boost: 1.4
---

<a id="install"></a>

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Install</div>

# Install Fluxibri on Apple Silicon

Set up Fluxibri's local AI assistant on an Apple Silicon Mac. Add optional NVIDIA Jetson, Raspberry Pi 5, ThinkPad T14s workers, and optional EdgeEver notebooks.

</div>

Start with one Apple Silicon Mac. The installer sets up Fluxibri in your user
account and starts with simulated solar readings. You can connect a meter and
add other computers later. To see the power decisions first, run the
[solar demo without model downloads](index.md#try-the-energy-policy-without-models).

## Workstation (macOS, Apple Silicon)

Use the source for [Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3).
The Mac installation needs Python 3.9 or newer, the Rust toolchain (Cargo) for
the production Rust Powergate and optional native app, and Apple's
command-line tools (`xcode-select --install`). The default text and vision model pack
takes about 8 GB on disk. Install the [Pi CLI](https://docs.pi.dev/latest/quickstart)
for Ask, Voice and scheduled tasks. The optional Rust/AppKit app needs macOS 13
or later and the Rust toolchain. The installer also sets up the terminal client.

```bash
git clone --branch v0.0.3 --single-branch https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
bash install.sh
```

On a development checkout that supports staged setup, the following commands
are available. `--check` reports missing tools and validates both the
Powergate environment file and the client configuration. `--core` sets up
the local gate, session service and clients. The optional model and speech
workers can be set up separately. Ask and Voice need their workers and Pi
before they can answer.

```bash
bash install.sh --check
bash install.sh --dry-run
bash install.sh --no-start
bash install.sh --core
```

After installation the user does not need the checkout path: `fluxibri`
opens the terminal menu, `fluxibri voice` starts a managed voice session,
`fluxibri "…"` asks through the existing text harness, and `fluxibri status`
shows the energy verdict. `--install-gate` builds and installs the Rust Powergate LaunchAgent plus the
per-user `com.fluxibri.sessiond` LaunchAgent and creates
`~/.fluxibri/config.json` only when missing; `--uninstall-gate` removes the agent but preserves user settings.
The optional menu-bar app (`~/Applications/Fluxibri.app`) appears as **Fluxibri**
when the installer can build it. Building from source needs Cargo (Rust 1.88 or later)
and the macOS command-line tools. Use `make app` to build and install it
after adding those tools or to retry a build that failed during setup.
`fluxibri` remains available in Terminal in either case. The installed app runs directly in macOS.
The installer signs and verifies a temporary bundle before replacing the
installed copy. It removes an identical legacy `build/Fluxibri.app` and
leaves differing builds for manual review. For development, run
`python3 scripts/build_app.py --launch` to build and open **Fluxibri Dev**
(`org.fluxibri.ask.dev`) under `build/menu.noindex`. Cargo defaults to
`build/cargo.noindex` when run from the checkout. After Spotlight updates,
check the signature, Spotlight and Launch Services with
`FLUXIBRI_CHECK_INSTALLED=1 python3 -m unittest discover -s scripts -p test_menu_install.py`.

Choose **Start voice** and allow microphone access to talk to the configured
persona. Choose **Stop voice** to end the session. Text questions, voice and
diagnostics use the session service. The service keeps the conversation and
asks Powergate for admission. Choose **More → Diagnostics** in the app to check
the connection or run `fluxibri doctor` for the worker and tool checks.
Use **Conversations** to read saved turns and confirmed notes or to resume
unfinished work. Use **Tasks** to queue work and open finished results.
Press **⌘C** for selected text or **⌘⇧C** for the latest answer or selected
saved result. Every speech bubble also has its own Copy and Share buttons for
that message. The footer **Copy** button copies the complete text.

`fluxibri --version` prints the checkout's version, which also appears in
the app's Diagnostics view. Check the [release status](prd.md#published-and-development-versions)
to see which features are published. Use `fluxibri scheduler start` to
install and start the per-user queue service. `fluxibri scheduler stop`
suspends background processing across logins. Queued text and 3D tasks stay
on disk.

The demo meter on a new development installation starts at noon with a
charged battery (85%). Powergate evaluates its readings with the ordinary
policy, including when it advises waiting. Set `FLUXIBRI_PLANT_START_HOUR` or
`FLUXIBRI_PLANT_START_SOC` on the installer command to change the starting
conditions. Set `FLUXIBRI_PLANT_BIND=127.0.0.1` to keep the simulated meter
on the workstation. The installer preserves saved demo settings on repeat setup.

```bash
FLUXIBRI_PLANT_START_HOUR=18 bash install.sh --core
```

The full installer offers to prepare the unified model worker before
activating it. Preparing it requires `uv`. Startup can download the selected
model pack, so only approve this step once you have disk space and are ready
for the download. If you skip approval, the installer configures the worker
to use its local cache. You can install the gate and clients first and return to
that step later. Repeat `bash install.sh` to refresh an existing installation.
For a staged core install, `bash install.sh --no-start` writes the app,
launcher, configuration, and core LaunchAgents. Run `bash install.sh --core`
when you are ready to start them. `python3 scripts/setup.py --uninstall-gate` removes the app, CLI link,
and those agents while keeping the config, model files, and session records.
To share a configuration outside the default location, set `FLUXIBRI_CONFIG`
to its absolute path on the installer command. Set `FLUXIBRI_SESSION_SOCKET`
to an absolute socket path if you need to move the local connection too.
The LaunchAgent records both paths. Terminal clients in the installed
checkout use them in new shells, and setup carries them forward on a
repeat installation or after moving the checkout. The installer configures
the menu-bar app to use the same socket when it builds the app. An explicit
environment override still applies to an individual terminal command.

```bash
FLUXIBRI_CONFIG="$HOME/.fluxibri/custom.json" \
FLUXIBRI_SESSION_SOCKET="$HOME/.fluxibri/custom.sock" bash install.sh --core
```

Set `POWERGATE_PORT` in `~/.fluxibri/powergate.env` to change the listener
port. The installer uses the configured listener for its startup check and
uses the local URL when creating the client configuration. For an existing
client configuration, edit `runtime.gate_url` to match the port. Remove
`runtime.chat_url` to derive it from the gate URL, or update it to match.
If `ENERGY_ENDPOINT` points to your own meter, setup starts Powergate and
leaves any existing demo meter installation as it is.

The unified workstation MLX worker runs via
`workers/unsloth-text/start.sh` / `scripts/setup.py` and
`deploy/hosts/workstation/com.fluxibri.vision.plist.template` on
`127.0.0.1:8090` (`com.fluxibri.vision`, serving both text and vision through
`mlx-community/gemma-4-12B-it-4bit` with bare-metal Unsloth Core MLX).
`workers/apple-vision/start.sh` remains a compatibility wrapper around that
worker; `workers/apple-text/` and its `com.fluxibri.bonsai-serve` template
remain in the repository only for operators who still serve ternary Bonsai
packs manually. The active Bonsai installer and `make setup`/`make serve`
targets were retired so no second agent competes for `:8090`. The packs and
their sizes are in [models.md](models.md#catalog).

The plist contains absolute paths. If you move or rename the repository, run
`bash install.sh` again to refresh the LaunchAgents and CLI link. Logs go
to `~/Library/Logs/vision.log` (unified MLX server) and
`~/Library/Logs/powergate.log`.

`make setup-voice` creates `voice/.venv` and installs the optional local
Parakeet recognition dependencies. The Pi's Vosk worker can handle
recognition without MLX. Both the menu-bar app and `fluxibri voice` use the
local session service, which starts the voice runtime. `make voice-client`
builds the Swift terminal audio client; both native clients share the wire
protocol in `voice/client/Shared/`.

Voice also needs a reachable speech synthesis worker at the top-level
`runtime.tts_url` in `~/.fluxibri/config.json`. Set up the desired worker
separately. The Pi can serve sanoTTS, Phonon or tiny-voca-de.
[sanoTTS installation and validation](operations.md#run-the-sanotts-speech-worker)

Photo Booth needs the Mac app bundle and macOS 14 or later, including for
`fluxibri photo` in the terminal. Camera and cutout are local macOS features.
Rendering and 3D design require their own optional worker setups.
[Image worker](operations.md#run-the-optional-mac-image-worker) ·
[Unsloth Core MLX text pilot](operations.md#run-the-unsloth-core-mlx-workers-unified-gemma-text-pilot) ·
[3D worker](operations.md#run-the-optional-3d-worker)

### Optional Office document reader

In the development checkout, the Rust `oa-convert` utility adds local
DOCX, XLSX and PPTX extraction and an alternative PDF reader. The pinned
revision below was checked on Apple Silicon and requires Rust 1.89 or
newer. The build downloads source dependencies. The installed converter
processes files locally.

```bash
cargo install --locked --git https://github.com/gogoymh/ontology-anything.git \
  --rev 8c6b53772350075b54be49101c837b31eb4194ca --root "$HOME/.local" oa-convert
export FLUXIBRI_DOCUMENT_CONVERTER="$HOME/.local/bin/oa-convert"
```

The export applies to direct commands from that Terminal window. To enable
the converter for the installed clients, add `document_converter` with the
full executable path under `runtime` in the existing Fluxibri `config.json`.
Restart the session service to load the configuration. The ordinary PDF,
image and table readers are available with the standard installation and
their existing local dependencies. [Converter documentation](https://github.com/gogoymh/ontology-anything#use-the-converter-on-its-own)

### Gate configuration

The first install uses `deploy/hosts/workstation/powergate.local.env.example`,
a loopback-only profile. It contains no network-specific worker addresses.
The installer preserves existing `~/.fluxibri/powergate.env` files.
Add channels in that operator configuration and validate the gate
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

## Connect over Tailscale

On the workstation, open **More → Settings → Network**. You can move and
close Network Settings independently of the Fluxibri workspace. Connection
checks and save results appear under **Connection status**. In the terminal
menu choose **w · Network**. The settings editor also opens with
`fluxibri tui --network` when the local session service is unavailable.
Enter the host already used in a worker URL and that device's Tailscale IP.
On the workstation, choose **Save and apply** to reload Powergate between
requests. In the CLI the equivalent workflow is:

```bash
fluxibri network map jetson.local 100.100.10.20
fluxibri network mode tailscale
fluxibri network apply
fluxibri network check
```

Replace both example addresses with those of your installation. Run
`fluxibri network mode lan` followed by `fluxibri network apply` to return
to the LAN addresses. Mappings stay available for the next trip. Settings
are saved in `~/.fluxibri/network.json`. Powergate normally reads the file
next to its `--env-file`. Set `FLUXIBRI_NETWORK_CONFIG` in both the
Powergate and client service environments for a custom path. On Linux,
save the profile and restart Powergate using its normal service manager.

Each mapped service must accept traffic on its configured port over the
tailnet. Keep Powergate and the Unix session API local. Use tailnet access
rules to limit which devices can reach worker ports. Services behind
existing loopback SSH forwards keep those forwards, including the forward's
own target. Systems with a Tailscale subnet route can keep LAN mode.

**Check saved settings** reports the local Tailscale state, the known
status of mapped peers and unavailable resident ports. It leaves sleeping
workers asleep. Use the Tailscale app to connect or sign in.
[Tailscale CLI](https://tailscale.com/docs/reference/tailscale-cli)

## Remote hosts in one command (Jetson, Pi, T14s)

Add these workers after the workstation is ready.

| Device | Worker | Service manager | Install |
|---|---|---|---|
| Apple Silicon Mac | MLX text and vision on `:8090`; Powergate on `:8091` | launchd | `bash install.sh` |
| NVIDIA Jetson | llama.cpp CUDA on `:8080` | systemd | `make install-jetson` |
| Snapdragon ThinkPad T14s | Hexagon NPU on `:8087` (Qwen 3.5 4B 3-HTP) and `:8098` (on-demand Qwen 3.5 9B 4-HTP); on-demand 35B MoE CPU on `:8089` | user systemd | `make install-t14s` |
| Raspberry Pi 5 | NPU vision on `:8082`, speech recognition on `:8086` and speech synthesis on `:8186` | systemd | `make install-pi` for vision |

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

For a dedicated key, configure its `IdentityFile` and `IdentitiesOnly yes`
for the host and account in the local OpenSSH configuration. The installer
and release audit both use that configuration in batch mode. Check each
target with `ssh -o BatchMode=yes user@host true` before an unattended rollout.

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
the stamp after the configured unit commands and readiness probe succeed.
The installer allows up to 90 seconds for readiness and exits with an error
if the check fails. The previous stamp then refers to the last successful
rollout. Enroll and verify a new host's SSH key before using the installer.
Use `fluxibri fleet` to check the worker through Powergate as well. On the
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

`llama.service` checks that the weight file (`/opt/fluxibri/models/qwen3.5-4b.gguf`)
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
must have an explicit concurrency limit and a positive `draw_w`; it no
longer has to fit inside the primary's draw. Power is checked against the
live surplus when the request is admitted. List the exact forced tools a specialist is qualified for.
Omitting `tools` makes the peer eligible for any text request in that tier.

The `aliases` object in the same variable gives a client one name for a
group of workers of different strength. The members are listed strongest
first: the first one that is free answers, the next ones are the fallback.
Energy is decided against the live surplus during admission. Use it when a caller should not
have to know which machine is up — for example `fleet` for a team that
should work on the best worker the sun currently pays for.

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

Provision the vendor tools and weights for the Axera AXCL vision server.
`make install-pi HOST=user@host RESTART=1` copies the vision wrapper to
`/opt/npu-vision/` and restarts the vision unit on `:8082`. The workstation's
Powergate reaches it as a vision channel. The Pi keeps its CPU and memory
available for recognition and synthesis alongside NPU vision.
[Pi 5 host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/pi5)

Provision Vosk on `:8086` and the chosen synthesis worker separately. The
vision installer probes the existing tiny-voca-de and Vosk endpoints on
`:8085` and `:8086`. The sanoTTS service uses `:8186`. Select it for new
sessions through `runtime.tts_url` after testing.
[sanoTTS setup and rollback](operations.md#run-the-sanotts-speech-worker)

## Upgrades

```bash
git pull && bash install.sh            # workstation
make install-jetson RESTART=1          # Jetson worker, from the committed checkout
```

After replacing a model pack, restart its worker and verify that it serves the
alias declared in the gate configuration.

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

## Guided node onboarding (`fluxibri nodes`)

Non-technical operators do not need to memorize `install_remote.sh` flags or
hand-edit `~/.fluxibri/hosts.json`:

```bash
fluxibri nodes                                   # interactive menu
fluxibri nodes list --probe                      # inspect all profiles + SSH/service/Docker status
fluxibri nodes register --device pi --host user@host
fluxibri nodes check --device fluxibri-server
fluxibri nodes deploy --device fluxibri-server --dry-run
fluxibri nodes deploy --device fluxibri-server --restart
```

## Optional collaborative workspace (EdgeEver)

EdgeEver (`AGPL-3.0`) runs strictly as an optional external Docker container
outside MIT-licensed `fluxibri_core`, connected only over HTTP/MCP
(`/mcp`) with a least-privilege notebook-scoped token:

```bash
fluxibri workspace install                       # guided setup: container, notebook, MCP token & login
fluxibri workspace login --copy                  # copy saved password from Keychain (or click "Login" in Fluxibri.app)
make install-edgeever DEVICE=fluxibri-server DRY=1
make install-edgeever DEVICE=fluxibri-server INSTALL_DOCKER=1
```

Defaults verified on `ghcr.io/tianma-if/edgeever:v2.43.0` (`self-hosted-bun` + SQLite):

- **Clean start (`EDGE_EVER_LOCAL_DEMO_SEED=false`):** `deploy/optional/edgeever/compose.yaml` disables bundled demo notes so new workspaces start cleanly with `Fluxibri Workspace`.
- **v2.43+ MCP contract:** Fluxibri uses `contentMarkdown` (not `content`), tracks revisions with `expected_revision`, and scans the notebook on **Kommentare** clicks even when EdgeEver's SPA keeps the URL at `/`.
- **Desktop ergonomics:** **More → Workspace (EdgeEver)…** docks side by side beside `Fluxibri` (`⇄ Fluxibri`), syncs macOS Light/Dark contrast, and logs redacted metadata (`export`, `resolve`, `search`, `read`, `health`) to `~/.fluxibri/state/edgeever-events.jsonl` (`0600`) for `scripts/stats.py`.
- **RAM footprint:** Measured idle RAM on a native Linux node (`fluxibri-server`, `x86_64`) is **~62 MiB** under `mem_limit: 512m` — with **0 MiB Docker RAM** on the Mac. Docker Desktop on macOS spins up a persistent Linux VM that typically consumes **2–4+ GiB RAM** even when EdgeEver is idle. See
  [`deploy/optional/edgeever/README.md`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/optional/edgeever/README.md).

## Clean uninstall and full reinstall

Use `scripts/uninstall_fluxibri.py` to remove every Fluxibri LaunchAgent
(including custom SSH tunnel, map, and power-sampling agents outside
`setup.py --uninstall-gate`), `~/Applications/Fluxibri.app`, remote systemd
units, and deployed source trees — **after creating a `0700` timestamped
backup** in `~/.fluxibri-backup-<timestamp>/`. Model weights, virtual
environments, compiled runtime binaries, notes, chats, memories, SSH keys, and
core configuration (`hosts.json`, `powergate.env`, `config.json`) are always
preserved.

```bash
# 1. Preview first
python3 scripts/uninstall_fluxibri.py --dry-run

# 2. Backup & clean workstation + all configured nodes (+ remove stale .bak*/.before* files)
python3 scripts/uninstall_fluxibri.py --purge-clutter

# 3. Reinstall workstation FROM THE CANONICAL CHECKOUT (never a temporary git worktree!)
cd /path/to/fluxibri_core
python3 scripts/setup.py --install-gate

# 4. Rebuild static ARM64 binaries & deploy every remote node cleanly
bash scripts/build_linux_arm64.sh
for dev in fluxibri-server jetson pi pi-worker t14s; do
  bash scripts/install_remote.sh --device "$dev" --restart
done

# 5. Restore optional workstation extras if used (scheduler, map server, SSH tunnels)
python3 scripts/setup.py --start-scheduler
# Re-check any custom SSH tunnel plists and ensure StandardOutPath/StandardErrorPath are set.

# 6. Verify every node, channel, and speech worker
make release-audit
fluxibri fleet
fluxibri doctor
```
