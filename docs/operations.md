# Operations

Fluxibri supports local workstation and optional remote-worker deployments.
The workstation uses LaunchAgents rendered by `scripts/setup.py`; Linux host
profiles use systemd units. Installation is in [install.md](install.md); this
page is the day-to-day runbook. The Powergate should remain on loopback unless
an explicitly reviewed authenticated proxy is in front of it. The demo plant
can be bound to a reachable interface for remote gates; set
`FLUXIBRI_PLANT_BIND=127.0.0.1` when it must remain local.


## Development mode: the phantom sun (2026-12-01)

`POWERGATE_MODE=off` in ~/.fluxibri/powergate.env makes the gate invent
10 kW of PV and 0 kW of load. The plant is never read and everything is
allowed. This is maximum power for development, **not** a switch that disables
the logic: all contracts (session grants, tiers, retries) stay sharp and only
the signal is constant. Doctor and `/power` show the mode as a warning. A test
for "the sun is missing" in development mode tests against a phantom.
For day-to-day development, switch that mode without editing the household
file by hand:

```bash
make dev-on       # phantom 10 kW, 120-minute voice grant, no background Wh cap
make dev-status
make dev-off      # restore the prior POWERGATE_MODE and POLICY_JSON
```

`dev-on` stores the previous values in `~/.fluxibri/development-mode.json`
and a full private backup in `~/.fluxibri/powergate.env.before-development`.
It changes only `POWERGATE_MODE` and `POLICY_JSON`; settings added while
development mode is active survive `dev-off`. Do not use it to claim a real
solar measurement or acceptance of the power-limited path. Return to normal
operation with `make dev-off`; the real or demo sun decides again.

## Daily commands

| | Workstation | Jetson |
|---|---|---|
| Status | `make status` | `systemctl status llama powergate` |
| Start | `make start` | `sudo systemctl start llama powergate` |
| Stop | `make stop` | `sudo systemctl stop powergate llama` |
| Logs | `tail -f ~/Library/Logs/<name>.log` — `bonsai-serve`, `powergate`, `plant-sim`, `vision`, `omarchy-lease` | `journalctl -u powergate -f` |
| Gate config | `make config` | `make config ENV_FILE=/opt/fluxibri/powergate.env` |
| Whole chain | `make doctor` | `python3 scripts/doctor.py --url http://127.0.0.1:8090` |

`make status` and `make config` are read-only. Neither starts a service, and
both exit non-zero when something is wrong, so a cron or a CI step can use
them.
The session service owns voice lifecycle and the Powergate grant handle. Use
`fluxibri service status`, `fluxibri service start`, `fluxibri service stop`,
and `fluxibri service restart` to inspect or control its per-user LaunchAgent.
Starting it creates `~/.fluxibri/config.json` only if missing and preserves
existing settings. Its log is `~/Library/Logs/fluxibri-sessiond.log`. Stop the
full gate install with `python3 scripts/setup.py --uninstall-gate`; this also
unloads sessiond while preserving `~/.fluxibri/config.json`.

## Layout on the host

```text
/opt/fluxibri/
  models/bonsai-27b.gguf      # outside Git, never in the repository
  llama-server                # ternary-capable aarch64 build
  powergate.env               # root-owned, 0600
  src/                        # git checkout of this repository
    powergate/server.py       # what the unit runs
    deploy/hosts/jetson/*.service
```

On the workstation the checkout is wherever you cloned it, and the generated
plist lives in `~/Library/LaunchAgents/`. The plist has absolute paths; after
moving the repository run `make setup`.

## Units

`deploy/hosts/jetson/llama.service` and `deploy/hosts/jetson/powergate.service` are
templates. Install them, then:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now llama powergate
curl -s localhost:8090/healthz
curl -s localhost:8090/power | python3 -m json.tool
```

`powergate.service` runs `server.py --check` before it binds the port, and
`llama.service` checks that the weight file exists. A broken env file
therefore produces one clear failure instead of a restart loop.

## Configuration

The gate reads only environment variables; `powergate.env` and an optional
`--env-file` are just ways to provide them. The real environment wins over the
file, so a one-off override stays a one-off.

| Variable | Default | Meaning |
|---|---|---|
| `ENERGY_ENDPOINT` | — | exporter URL; required while gating is on |
| `ENERGY_TIMEOUT` | 3 s | one signal fetch |
| `ENERGY_TTL` | 10 s | how long a snapshot is reused |
| `ENERGY_STALE_MAX` | 300 s | older than this and every request is refused |
| `UPSTREAM_BASE` | `http://127.0.0.1:8080/v1` | model server |
| `POWERGATE_BIND` | `127.0.0.1` | never expose the gate without a proxy |
| `POWERGATE_PORT` | 8090 | on the workstation 8091 when MLX owns 8090 |
| `POWERGATE_MODE` | `on` | `off` bypasses the budget, for debugging |
| `POLICY_JSON` | built-in defaults | overrides any `Policy` field |
| `BYPASS_TOKEN` | empty | enables `X-Power-Bypass`; 12+ characters |
| `MODEL_SMALL` / `MODEL_LARGE` | `bonsai-9b` / `bonsai-27b` | aliases sent upstream |

The bridge has its own variables, all documented in
[harness-acp-bridge.md](harness-acp-bridge.md): `BONSAI_BASE_URL`,
`BONSAI_MODEL`, `BONSAI_MAX_TOKENS`, `BONSAI_MAX_STEPS`, `BONSAI_TIMEOUT`,
`BONSAI_CONNECT_ATTEMPTS`.

`POLICY_JSON` is validated at startup: unknown keys, unordered thresholds,
token caps outside 1–4096, or a `battery_floor` above `battery_buffer` all
stop the gate with the exact field named. Threshold semantics are in
[power-signals.md](power-signals.md#tiers).

## Is it up?

`make doctor` walks the chain from the outside: which service answers on
the probed port (`:8090` on the Jetson, `:8091` for a workstation gate in
front of the model server), what the gate decides right now, how old the
signal is, and which models the endpoint lists. `make doctor DOCTOR_ARGS=--acp` also sends a real
prompt through the bridge.

A refusal is reported as `warn`, not `fail`. At night the gate is supposed to
say no; a doctor that calls that a fault teaches the operator to ignore it.

```bash
make doctor                                      # workstation model server
make doctor DOCTOR_ARGS='--url http://127.0.0.1:8091'   # the workstation gate
make doctor DOCTOR_ARGS='--url http://127.0.0.1:8090'   # the Jetson gate
make doctor DOCTOR_ARGS='--url ... --acp'         # gate + bridge + prompt
```

## Testing a whole day without waiting for one

`make plant-day` serves `scripts/plant_sim.py` on `:9123`: a deterministic
household-day (clouds, kettle, a battery that stops at its target) in 48
real seconds, on the same exporter contract a real one must meet. The gate
scenario tests in `powergate/test_scenarios.py` run against it — a morning
crossing, a voice grant that survives lunch until a front rolls in at 13:00,
the revoke at the next renew, and the re-grant after. To drive the live
gate yourself:

```bash
make plant-day
ENERGY_ENDPOINT=http://127.0.0.1:9123/energy python3 powergate/server.py
watch -n1 curl -s localhost:8090/power
```

## Optional: the Omarchy lease

`make omarchy-lease` installs `com.fluxibri.omarchy-lease` (a poll of the
gate's `class=background` answer every 30 s); `make omarchy-lease-off`
removes it. It is deliberately outside the default install and holds no
configuration: the gate is its whole input, `powergate.env` is never
touched. Commands and semantics are in
[deploy/hosts/omarchy/README.md](../deploy/hosts/omarchy/README.md); the log is
`~/Library/Logs/omarchy-lease.log`. Useful rows:

```bash
python3 scripts/omarchy_lease.py --once              # one poll, printed state
python3 scripts/omarchy_lease.py --force-close --once  # release now
python3 scripts/omarchy_lease.py --dry-run           # print what it would do
python3 scripts/omarchy_lease.py --once --share      # acquire + list on the tailnet
scripts/omarchy_pair.py                              # paste-ready gate channel (key in headers)
```

## Failure modes

| Symptom | Likely cause | Check |
|---|---|---|
| every request `503 not enough surplus` | it is dark, or thresholds are too high | `/power` shows signals and the decision |
| `503 stale power signal` | exporter down, slow, or returning 500 | `make check-exporter URL=...`, then fetch it by hand |
| `502 upstream` | model server not up, wrong port, model still loading | `make status`, `systemctl status llama`, `journalctl -u llama -n 50` |
| `404` from upstream | `UPSTREAM_BASE` points at a different API root than the client uses | `make doctor` prints the path the gate asked for |
| `cannot bind 127.0.0.1:8090` | something else owns the port, often the model server | `lsof -nP -iTCP:8090 -sTCP:LISTEN`, then set `POWERGATE_PORT` |
| `configuration is not valid` | env file typo | the message names every field; `make config` repeats it |
| launchd: `Could not find service` | plist not bootstrapped, or removed after a move | `make status`, then `make setup` |
| coherent request, garbage answer | the 27B was loaded by a build without ternary support | restart with the PrismML build |
| `503` although the sun shines | `battery_charge_w` eats the surplus | `/power` shows the subtraction |
| lease log: `only N MiB reclaimable — not booting the guest` | the host (coding/editor sessions) is the memory consumer | expected behaviour: the session keeps the RAM; close something or wait |
| lease log: `use failed … needs 8 GiB for the desktop` | the engine's RAM floor: a 13 GiB guest is the minimum (`OMARCHY_VM_MEM`) | `OMARCHY_VM_MEM=13G deploy/hosts/omarchy/omarchy-vm.sh`, or read the engine PR question |
| doctor: `channels down` → `omarchy/text` | the guest is leased off (its tailscaled is down too) or the share was never published | open the lease (`--once --share`) or run `scripts/omarchy_pair.py` and paste the channel it prints |

## Logs

The gate logs one line per request to stderr and nothing else; systemd keeps
it in the journal, launchd in `~/Library/Logs/bonsai-serve.log`. A restart is
cheap: the gate is stateless, and the model server reloads lazily on the next
request.

### Voice: three views of one failure

`fluxibri voice` keeps three correlated local files in `voice/`:

| File | Reader | Contents |
|---|---|---|
| `voice-server.log` | human | readable lifecycle, stage and error lines |
| `voice-server.jsonl` | tools | the same events with `session_id`, `turn_id`, `duration_ms`, error `code` and typed fields |
| `voice-client.jsonl` | tools | capture, playback, socket and server-error events from the Swift client |

`fluxibri voice --debug` sets `FLUXIBRI_LOG_LEVEL=DEBUG` and includes the
microphone trigger decision, captured utterance length and protocol details.
Use it when a turn does not open. Without it, normal operation stays quiet.
At startup the server probes the configured brain, ASR, TTS and gate sockets
without delaying the listener; `dependency.reachable` / `dependency.unreachable`
make a dead worker visible before the first sentence is lost.

Stable error codes include `asr_unreachable`, `asr_no_speech`,
`brain_unreachable`, `tts_unreachable`, `power_busy`,
`power_insufficient`, `protocol_expected_start`, `socket_write_failed` and
`server_handshake_timeout`. The client prints a safe German sentence and the
technical log retains the detail; a failure is never only a changed status
line. `talk.sh` now propagates a non-zero client status instead of appending
`|| true`, and prints the paths above when it exits with an error.

## Security

Powergate binds to loopback by default and has no user authentication. Do not
expose it directly to an untrusted network; use a reviewed proxy that owns TLS
and authentication if remote clients need access. Remote model/ASR/TTS workers
may need LAN listeners for cross-host routing; those listeners do not inherit
Powergate's decision and may not implement authentication. Restrict them to a
trusted network with host firewalls, and do not treat a LAN binding as an
energy-control boundary. `BYPASS_TOKEN` is an operator escape hatch: use a long
random value, never a shared default. `make config` and `--check` show only its
length.

## Upgrades

The gate is stateless: `git -C /opt/fluxibri/src pull`, then
`sudo systemctl restart powergate`. On the workstation `git pull && make setup`
re-renders the plist. Model changes mean a new file and a llama restart; there
is no cache to invalidate.

## Acceptance evidence

Acceptance evidence has several distinct levels; do not collapse them into a
single green/red status:

| Evidence | What it establishes | What it does not establish |
|---|---|---|
| Automated tests and static checks | The exercised code paths pass in the test environment | Live worker availability, successful generation, or hardware safety |
| Health checks | A process or endpoint answered at check time | Powergate permission, useful output, quality, latency, or energy cost |
| Powergate refusal | Fail-closed policy and refusal handling on that path | Successful inference or full voice acceptance |
| Gated generation | A model request passed through the configured gate and returned | Complete microphone/ASR/TTS acceptance unless those stages were exercised |
| End-to-end voice session | The specific tested capture-to-playback path completed | General hardware reliability or acceptance on other hosts |

Live host inventories, household measurements, service identities, private
network topology, and per-session observations belong in local operator records,
not this public runbook. When publishing a benchmark, include only the
reproducible host/model/runtime tuple and measurements needed to interpret it;
remove usernames, private addresses, host paths, energy-system readings, and
unrelated service or availability details. Date any evidence that can go stale.

No inference should be run directly against a worker when that would bypass
Powergate. If a gate refuses, treat that as the scheduling result; do not switch
to development mode or another endpoint to claim acceptance.

## What is not automated

Model download, exporter deployment, and TLS termination. Each is one step,
they differ per household, and automating them would add credentials and
failure modes this layer does not need. [install.md](install.md) lists what
the installer deliberately leaves out.

## Snapdragon/HTP cross build

The `ggml-hexagon` backend and the HTP skeleton libraries build only where the
Hexagon tools run, and the Qualcomm toolchain is an x86_64 binary: the build
host needs an amd64 environment while the target binary is aarch64 Linux. The
upstream toolchain container carries the Hexagon SDK; on Apple Silicon the
x86_64 colima profile with Rosetta translation serves as the build host.

`scripts/build_hexagon.sh` wires the path: it starts or reuses the colima
x86_64 profile, clones or reuses `~/Projects/llama.cpp`, and calls the upstream
`scripts/snapdragon/build.py`. Run `make build-hexagon HOST=user@host` for a
build plus SSH push, or `make build-hexagon PUSH=0` to build without
deploying. Raw `build.py` arguments pass through after a `--`:
`make build-hexagon HOST=user@host -- --hex-only --hex-arch v79`.

Operational notes:

- The toolchain image is ~7 GB; it is pulled once and then reused.
- A first build takes one to two hours under Rosetta emulation; searches for
  a finished `-j` phase dominate the log, and `cmake --install` plus the SCP
  push are the last steps. Incremental rebuilds resume from the build tree.
- The push cleans the target directory (`~/llama.cpp`) before copying. Move a
  git checkout on the target aside first if it should survive.
- The SVM/HTP smoke test on the target is `bin/llama-server --device HTP0`;
  SoC-model acceptance depends on the Snapdragon build of llama.cpp.
- VM size on a 16 GB workstation: 12 vCPU and at most 8 GiB, so the resident
  model servers keep their memory headroom. Powergate decides the sessions;
  the build and the model chain do not need to overlap.
