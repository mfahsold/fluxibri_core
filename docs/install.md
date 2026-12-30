---
title: Install on Apple Silicon and add Linux workers
description: Set up Fluxibri's local AI assistant on an Apple Silicon Mac. Add optional NVIDIA Jetson, Raspberry Pi 5, ThinkPad T14s workers, renewable grid exporters, and optional EdgeEver notebooks.
updated: 2026-12-30
search:
  boost: 1.4
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Install</div>

# Install Fluxibri on Apple Silicon

Set up Fluxibri on an Apple Silicon Mac in five steps. Add optional Linux workers, Tailscale access, and extensions when you need them.

</div>

Start with one Apple Silicon Mac. The installer sets up Fluxibri in your user
account and starts with simulated solar readings so you can test daylight,
cloud, and evening decisions right away. Connect a live solar meter, run a
renewable grid exporter, or add Linux workers whenever you are ready.

<span class="fx-part-badge">Step 1 · 60-second demo</span>

## Try the energy policy without model downloads

Before installing background services or downloading model weights, run the
isolated loopback demo against a simulated solar plant and fixture worker:

```bash
git clone --branch v0.0.3 --single-branch https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
make up          # starts simulated plant, loopback Powergate, and fixture worker
make down        # stops cleanly (do not run alongside installed services)
```

[Walk through the zero-download demo](index.md#try-the-energy-policy-without-models)

---

<span class="fx-part-badge">Step 2 · Workstation setup</span>

## Workstation (macOS, Apple Silicon)

Install [Fluxibri 0.0.3](https://github.com/mfahsold/fluxibri_core/releases/tag/v0.0.3)
(or a development checkout) on an Apple Silicon Mac. Clean-VM release
qualification for `0.0.3` and live real-meter `POWERGATE_MODE=on` calibration
remain open ([release status](prd.md#published-and-development-versions)).
Prerequisites:

- Python 3.9 or newer and Apple's command-line tools (`xcode-select --install`)
- Cargo / Rust 1.88 or newer (for the production Rust Powergate, optional bare-metal grid exporter, and optional native app)
- [Pi CLI](https://docs.pi.dev/latest/quickstart) for Ask, Voice, and scheduled tasks
- macOS 13+ for the optional Rust/AppKit menu-bar app (`~/Applications/Fluxibri.app`), and macOS 14+ for Photo Booth

Run the installer from the checkout:

```bash
bash install.sh
```

The installer sets up per-user `launchd` agents (`fluxibri-gate` and
`com.fluxibri.sessiond`), links `fluxibri` into your shell, and creates
`~/.fluxibri/config.json` only when missing. It asks before preparing a local
model worker or downloading weights, then runs a health check. After setup,
`fluxibri`, `fluxibri voice`, `fluxibri "…"`, and `fluxibri status` work from
any directory without referencing the checkout path.

### Staged install flags and workstation options

On a development checkout, stage or inspect setup before starting services:

```bash
bash install.sh --check       # report missing tools and validate powergate.env + config.json
bash install.sh --dry-run     # print planned steps without modifying anything
bash install.sh --no-start    # write app, CLI link, config, and LaunchAgents without starting
bash install.sh --core        # install and start core gate, session service, and clients only
```

- Menu-bar app & build checks: `fluxibri` stays usable in Terminal even without the app. Run `make app` to build or rebuild `~/Applications/Fluxibri.app`. The build signs and verifies the bundle before replacing it, and Cargo writes to `build/cargo.noindex` by default. For development builds, run `python3 scripts/build_app.py --launch` to start **Fluxibri Dev** (`org.fluxibri.ask.dev` under `build/menu.noindex`). Verify Spotlight and Launch Services with:
  ```bash
  FLUXIBRI_CHECK_INSTALLED=1 python3 -m unittest discover -s scripts -p test_menu_install.py
  ```
- Local model worker & packs: Preparing the unified workstation MLX worker (`workers/unsloth-text/start.sh` via `com.fluxibri.vision` on `127.0.0.1:8090`) requires `uv`. Declining the download prompt configures cache-only startup so you can install the gate first and pull weights later. See [models.md](models.md#catalog) for concrete model packs, disk sizes, and measured memory budgets.
- Simulated plant overrides: The demo meter starts at noon with an 85% battery under the ordinary energy policy. You can override initial conditions or keep the simulator on loopback. Repeat installs preserve saved demo settings, and pointing `ENERGY_ENDPOINT` at a live meter leaves any demo meter untouched:
  ```bash
  FLUXIBRI_PLANT_START_HOUR=18 FLUXIBRI_PLANT_BIND=127.0.0.1 bash install.sh --core
  ```
- Custom config, socket, or port: Pass absolute paths via `FLUXIBRI_CONFIG` and `FLUXIBRI_SESSION_SOCKET` so LaunchAgents and the built menu-bar app carry them forward across updates:
  ```bash
  FLUXIBRI_CONFIG="$HOME/.fluxibri/custom.json" \
  FLUXIBRI_SESSION_SOCKET="$HOME/.fluxibri/custom.sock" bash install.sh --core
  ```
  To change the gate listener port, set `POWERGATE_PORT` in `~/.fluxibri/powergate.env` and align `runtime.gate_url` (and `runtime.chat_url`, or remove it to derive from `gate_url`) in `~/.fluxibri/config.json`.
- Moved checkout & logs: LaunchAgents record absolute paths. Re-run `bash install.sh` if you move or rename the repository. Service logs live under `~/Library/Logs/` (`powergate.log`, `vision.log`, `fluxibri-sessiond.log`).
- Diagnostics & background scheduler: Run `fluxibri doctor` (or **More → Diagnostics** in the app) and `fluxibri --version` ([release status](prd.md#published-and-development-versions)). Enable background solar queueing with `fluxibri scheduler start` (`fluxibri scheduler stop` pauses background runs while keeping queued tasks on disk).

### Gate configuration

First install seeds `~/.fluxibri/powergate.env` from the loopback-only profile
(`deploy/hosts/workstation/powergate.local.env.example`) and never overwrites
an existing operator file. Add remote worker channels, `MODEL_POOLS_JSON` peers
(declaring explicit concurrency and positive `draw_w`), and logical `aliases`
such as `fleet` ordered strongest-first. See
[`deploy/hosts/workstation/powergate.env.example`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/workstation/powergate.env.example),
then validate before restarting:

```bash
make config ENV_FILE=~/.fluxibri/powergate.env
```

The editor ACP bridge runs over stdio (not launchd) and validates separately:

```bash
python3 bridges/acp/bridge.py --check    # exit 0 usable, exit 2 invalid
```

Provider registration lives in [harness-acp-bridge.md](harness-acp-bridge.md).

### Optional Office document reader

Local reading for DOCX (`.docx`), XLSX (`.xlsx`), and ODT (`.odt`) files works
out of the box using Python's standard library. It needs zero extra installs
and enforces zip-bomb and XML/XXE limits. Spreadsheet exports neutralize
formula injection, and PDF exports include a pure-stdlib PDF 1.4 fallback when
LibreOffice (`soffice`) or Pandoc+Typst are absent.

Install the pinned Rust `oa-convert` binary only if you need local PPTX
(`.pptx`) extraction or prefer it over the built-in readers. It requires Rust
1.89+ on Apple Silicon, builds from source, and runs offline once installed:

```bash
cargo install --locked --git https://github.com/gogoymh/ontology-anything.git \
  --rev 8c6b53772350075b54be49101c837b31eb4194ca --root "$HOME/.local" oa-convert
export FLUXIBRI_DOCUMENT_CONVERTER="$HOME/.local/bin/oa-convert"
```

The export applies to that shell. To enable it permanently for installed
clients, set `runtime.document_converter` to that executable path in
`~/.fluxibri/config.json` and run `fluxibri service reload`.
[Converter documentation](https://github.com/gogoymh/ontology-anything#use-the-converter-on-its-own)

---

<span class="fx-part-badge">Step 3 · Remote workers &amp; Tailscale</span>

## Remote hosts in one command (Jetson, Pi, T14s)

Add optional Linux workers after the workstation Powergate is running. Every
remote machine keeps its runtime and model packs behind open worker endpoints.
See [models.md](models.md#catalog) for concrete packs, quantization, context
limits, and measured power draw.

| Device role | Worker surface | Service manager | One-command deploy |
|---|---|---|---|
| Apple Silicon Mac | Unified MLX text & vision (`:8090`) and Powergate (`:8091`) | launchd | `bash install.sh` |
| NVIDIA Jetson | CUDA `llama.cpp` text worker (`:8080`) | systemd | `make install-jetson` |
| Snapdragon ThinkPad T14s | Hexagon NPU lanes (`:8087`, `:8098`) + on-demand CPU (`:8089`) | user systemd | `make install-t14s` |
| Raspberry Pi 5 | NPU vision (`:8082`), ASR (`:8086`), TTS (`:8186` / `:8185` / `:8085`) | systemd | `make install-pi` |

### Guided node onboarding (`fluxibri nodes`)

Operators do not need to memorize `install_remote.sh` flags or hand-edit
`~/.fluxibri/hosts.json`:

```bash
fluxibri nodes                                   # interactive onboarding menu
fluxibri nodes list --probe                      # inspect profiles + SSH / service / Docker status
fluxibri nodes register --device pi --host user@host
fluxibri nodes check --device fluxibri-server
fluxibri nodes deploy --device fluxibri-server --dry-run
fluxibri nodes deploy --device fluxibri-server --restart
```

### Deploy via Make targets

Store SSH targets once in `~/.fluxibri/hosts.json` (operator data, never
committed). Configure dedicated SSH keys in `~/.ssh/config` (`IdentityFile` and
`IdentitiesOnly yes`), and confirm `ssh -o BatchMode=yes user@host true` first:

```json
{"jetson": "user@jetson-host", "pi": "user@pi-host", "pi-worker": "user@second-pi-host", "t14s": "user@t14s-host"}
```

`scripts/install_remote.sh` refuses a dirty checkout, unpacks `HEAD` to the
profile's path (`deploy/hosts/*/install.json`), and installs its service units.
It creates missing env files without overwriting household config, removes
retired unmodified files, waits up to 90 s for readiness, and writes a release
stamp checked by `make release-audit`:

```bash
make install-jetson DRY=1          # preview planned steps
make install-jetson RESTART=1      # Jetson CUDA worker (/opt/fluxibri/src, llama.service)
make install-pi RESTART=1          # Pi 5 NPU vision (/opt/npu-vision)
make install-pi-worker             # second Pi join profile (checkout only, no sudo)
make install-t14s RESTART=1        # T14s user systemd workers (~/fluxibri_core)
fluxibri fleet                     # verify worker admission through Powergate
```

Deploy one host at a time and confirm readiness before moving to the next. An
explicit `HOST=user@host` overrides `hosts.json`. Keep only one Powergate active
on the workstation (`:8091`) and leave retired remote gate or Pi CPU text units
disabled.

- Jetson: `llama.service` verifies the configured weight file and CUDA visibility (`--list-devices`) in `ExecStartPre`. Missing weights or GPU errors fail closed instead of falling back silently to CPU. See [Jetson host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/jetson) and [Jetson concurrency measurements](models.md#jetson-native-concurrency-2026-12-10).
- Pi 5 (vision & audio): `make install-pi` deploys the NPU vision wrapper on `:8082`. That keeps CPU and RAM free for ASR (`:8086`) and TTS (`:8186` sanoTTS / `:8185` Phonon / `:8085` baseline). Provision speech workers separately per [sanoTTS setup](operations.md#run-the-sanotts-speech-worker) and [Pi 5 host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/pi5).
- ThinkPad T14s: Multi-lane user systemd profile for NPU and on-demand CPU lanes. See the [T14s host profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/t14s).

### Check external integrations independently

Verify the solar or grid exporter, model server, or editor bridge before
testing the whole chain:

| Component | Expected contract | Configured as | Verify with |
|---|---|---|---|
| Solar or grid exporter (Shelly, Home Assistant, Modbus, built-in `/energy` v2 exporter) | `GET` returns one JSON object with numeric PV power (and optional `/energy` v2 grid fields) | `ENERGY_ENDPOINT` | `make check-exporter URL=http://host:9100/energy` |
| Model server (MLX, llama.cpp, NPU) | OpenAI-compatible `/v1/models` & `/v1/chat/completions` | `CHANNELS_JSON` / `UPSTREAM_BASE` | `curl -fsS "$UPSTREAM_BASE/models"` or `fluxibri fleet` |
| Editor / ACP client | Spawns bridge over stdio (no HTTP port) | `commandPath` + `customModels` | `bridge.py --check`, then `bridge.py --self-test` |

#### Built-in `/energy` v2 renewable grid exporters (M2)

Without a local inverter, run one of Fluxibri's two contract-identical loopback
exporters (default `127.0.0.1:9102`) for Fraunhofer Energy-Charts, SMARD,
aWATTar, and optional local `evcc`:

- Bare-metal Rust exporter (`bridges/energy-exporter-rust/`): Build offline
  with `make energy-exporter` to produce
  `build/cargo.noindex/release/fluxibri-energy-exporter` (~1.2 MiB stripped
  binary on Apple Silicon, built-in `rustls`, zero OpenSSL).
- Stdlib Python reference (`scripts/grid_energy_exporter.py`): Zero-dependency
  reference with identical CLI flags and cross-language parity tests.

Pair either exporter with `ENERGY_STALE_MAX=900` and `allow_green_grid: true`
in Powergate policy ([Renewable grid exporter](power-signals.md#renewable-grid-exporter)):

```bash
make energy-exporter
build/cargo.noindex/release/fluxibri-energy-exporter \
  --energy-charts-country de --awattar-region de

# Or run the stdlib Python reference:
python3 scripts/grid_energy_exporter.py \
  --energy-charts-country de --awattar-region de
```

#### Minimal caching solar exporter

For a local inverter or smart meter, serve one JSON object over HTTP GET.
Accepted field aliases live in [power-signals.md](power-signals.md#contract).
Home Assistant states need a flattened template endpoint, and Shelly devices
poll `/rpc/Shelly.GetStatus`:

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

- Exporter freshness: Defaults are `ENERGY_TIMEOUT=3 s`, `ENERGY_TTL=10 s`, and `ENERGY_STALE_MAX=30 s` (set `ENERGY_STALE_MAX=900` for quarter-hour grid feeds). Invalid or stale readings fail closed immediately ([signal freshness](power-signals.md#when-the-signal-is-missing)).
- Model server: Alias mismatches surface as upstream `404` rather than silent fallbacks. A cold MLX worker can take up to a minute to load weights and compile Metal kernels. `/health` reports `"model_ready": true` once warm, and `make doctor` treats warming as a warning.
- Editor bridge: Retries a refused local connection three times, two seconds apart, before printing the start command.

## Connect over Tailscale

Use your home workers while away without exposing Powergate or the local Unix
session socket. Open **More → Settings → Network…** in the Mac app, or choose
**w · Network** in Terminal (`fluxibri tui --network` works even when sessiond
does not run). You can also configure it from the CLI:

```bash
fluxibri network map jetson.local 100.100.10.20
fluxibri network mode tailscale
fluxibri network apply
fluxibri network check
```

Replace both example addresses with those of your installation. Return to LAN
mode anytime with `fluxibri network mode lan && fluxibri network apply`.
Fluxibri stores mappings in `~/.fluxibri/network.json` (override with
`FLUXIBRI_NETWORK_CONFIG` in both gate and client environments, and restart
Powergate through its service manager on Linux after saving). Keep Powergate
and the session socket loopback-only, and restrict worker ports via tailnet
ACLs. `fluxibri network check` checks peer reachability while leaving sleeping
workers asleep. [Tailscale CLI](https://tailscale.com/docs/reference/tailscale-cli)

---

<span class="fx-part-badge">Step 4 · Optional extensions</span>

## Optional collaborative workspace (EdgeEver)

Step 4 covers frozen optional integrations outside Fluxibri's core gateway.
EdgeEver (`AGPL-3.0`) runs strictly as an optional external Docker container
outside MIT-licensed `fluxibri_core`, connected only over HTTP/MCP (`/mcp`)
with a least-privilege notebook-scoped write token:

```bash
fluxibri workspace install                       # guided container, notebook, MCP token & login setup
fluxibri workspace login --copy                  # copy saved password from Keychain (or click "Login" in app)
make install-edgeever DEVICE=fluxibri-server DRY=1
make install-edgeever DEVICE=fluxibri-server INSTALL_DOCKER=1
```

Defaults verified on `ghcr.io/tianma-if/edgeever:v2.43.0` (`self-hosted-bun` + SQLite):

- Recommended placement & RAM: Run on a native Linux LAN node (~62 MiB measured idle RAM under `mem_limit: 512m`, adding 0 MiB Docker RAM on the Mac). Docker Desktop on macOS typically reserves 2–4+ GiB idle.
- Hardened remote bind: `scripts/install_edgeever.py` defaults to the Linux node's private IP from the SSH target (or `127.0.0.1` for hostnames) instead of `0.0.0.0`. That avoids Docker's iptables rules bypassing UFW.
- Clean defaults & UX: `deploy/optional/edgeever/compose.yaml` disables bundled demo notes (`EDGE_EVER_LOCAL_DEMO_SEED=false`) and uses the v2.43+ MCP contract (`contentMarkdown`, revision-checked writes). The unified English Studio Glossy EdgeEver panel docks beside `Fluxibri.app` (`⇄ Fluxibri`) via `fluxibri-sessiond` RPCs with live `System / Light / Dark` theme sync, and writes redacted metadata to `~/.fluxibri/state/edgeever-events.jsonl` (`0600`). See [`deploy/optional/edgeever/README.md`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/optional/edgeever/README.md).

### Other optional local extensions

- Voice & speech workers: Run `make setup-voice` to create `voice/.venv` (with optional local recognition) and `make voice-client` to build the Swift terminal client. Point `runtime.tts_url` in `~/.fluxibri/config.json` at your speech worker ([sanoTTS setup](operations.md#run-the-sanotts-speech-worker)). Optional neural turn detection (`smart_turn_v3`, `atd_nano`) stays off behind `"dsp"` until German benchmark qualification.
- Photo Booth, image & 3D workers: Photo Booth camera and cutout are local macOS 14+ features. Generative rendering and CAD builds use optional workers ([image worker](operations.md#run-the-optional-mac-image-worker) · [3D worker](operations.md#run-the-optional-3d-worker)).
- Local fine-tuning & promotion: Export opt-in household datasets, train adapters, and promote hash-verified artifacts with rollback ([fine-tuning workflow](unsloth-workflow.md) · [MLX worker pilot](operations.md#run-the-unsloth-core-mlx-workers-unified-gemma-text-pilot)).
- Desktop automation (DeskDive): Route optional local desktop control through Powergate ([integration guide](integration-guide.md)).

---

<span class="fx-part-badge">Step 5 · Upgrades &amp; clean uninstall</span>

## Upgrades and boundaries

```bash
git pull && bash install.sh            # refresh workstation services, CLI link, and app
make install-jetson RESTART=1          # update a remote worker from the committed checkout
```

After replacing a model pack, restart its worker and confirm it serves the alias
declared in Powergate. Running the Lean 4 proof checker (`make verify-lean`)
requires a local Lean 4 (`lean` / `lake`) installation.

### What an install does not do

- No credentials, TLS, or reverse proxy: Workstation services bind strictly to loopback.
- No inverter-specific exporter: Supply one small JSON endpoint per household, or run the built-in `/energy` v2 grid exporter for public renewable grid feeds.
- No bundled search engine stack: Self-hosted SearXNG is operator-managed ([T14s profile](https://github.com/mfahsold/fluxibri_core/tree/main/deploy/hosts/t14s)). Otherwise the public search path stays active.
- No threshold calibration: Defaults are starting points until you collect a week of real signals (`POLICY_JSON`).
- No silent weight downloads: Setup asks first. Declined or non-interactive runs print the command instead.

### Clean uninstall and full reinstall

To remove only the workstation app, CLI link, and core LaunchAgents while
keeping configs, models, and sessions intact, run
`python3 scripts/setup.py --uninstall-gate`.

For a complete fleet reset, use `scripts/uninstall_fluxibri.py`. It removes
every Fluxibri LaunchAgent (including custom tunnels, maps, and power
samplers), `~/Applications/Fluxibri.app`, remote systemd units, and deployed
source trees. First, it creates a `0700` timestamped backup in
`~/.fluxibri-backup-<timestamp>/`. It preserves model weights, virtualenvs,
compiled runtimes, notes, chats, memories, SSH keys, and core config
(`hosts.json`, `powergate.env`, `config.json`).

```bash
# 1. Preview first
python3 scripts/uninstall_fluxibri.py --dry-run

# 2. Backup and clean workstation + all configured nodes (optional --purge-clutter removes stale .bak*)
python3 scripts/uninstall_fluxibri.py --purge-clutter

# 3. Reinstall workstation FROM THE CANONICAL CHECKOUT (never a temporary git worktree)
cd /path/to/fluxibri_core
python3 scripts/setup.py --install-gate

# 4. Rebuild static ARM64 helpers and redeploy every remote node cleanly
bash scripts/build_linux_arm64.sh
for dev in fluxibri-server jetson pi pi-worker t14s; do
  bash scripts/install_remote.sh --device "$dev" --restart
done

# 5. Restore optional workstation services and verify every node, channel, and speech worker
python3 scripts/setup.py --start-scheduler
make release-audit && fluxibri fleet && fluxibri doctor
```
