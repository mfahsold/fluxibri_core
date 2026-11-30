# Operations

One Jetson, two systemd units, no UI. The workstation uses the same layout
minus systemd: the model server is a LaunchAgent, the gate runs in a terminal
or as a second agent. Installation is in [install.md](install.md); this page is
the day-to-day runbook.

## Daily commands

| | Workstation | Jetson |
|---|---|---|
| Status | `make status` | `systemctl status llama powergate` |
| Start | `make start` | `sudo systemctl start llama powergate` |
| Stop | `make stop` | `sudo systemctl stop powergate llama` |
| Logs | `tail -f ~/Library/Logs/bonsai-serve.log` | `journalctl -u powergate -f` |
| Gate config | `make config` | `make config ENV_FILE=/opt/fluxibri/powergate.env` |
| Whole chain | `make doctor` | `python3 scripts/doctor.py --url http://127.0.0.1:8090` |

`make status` and `make config` are read-only. Neither starts a service, and
both exit non-zero when something is wrong, so a cron or a CI step can use
them.

## Layout on the host

```text
/opt/fluxibri/
  models/bonsai-27b.gguf      # outside Git, never in the repository
  llama-server                # ternary-capable aarch64 build
  powergate.env               # root-owned, 0600
  src/                        # git checkout of this repository
    powergate/server.py       # what the unit runs
    deploy/jetson/*.service
```

On the workstation the checkout is wherever you cloned it, and the generated
plist lives in `~/Library/LaunchAgents/`. The plist has absolute paths; after
moving the repository run `make setup`.

## Units

`deploy/jetson/llama.service` and `deploy/jetson/powergate.service` are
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

## Logs

The gate logs one line per request to stderr and nothing else; systemd keeps
it in the journal, launchd in `~/Library/Logs/bonsai-serve.log`. A restart is
cheap: the gate is stateless, and the model server reloads lazily on the next
request.

## Security

Both services bind to loopback. Expose them through a reverse proxy that owns
TLS and authentication; the gate deliberately has no user model.
`BYPASS_TOKEN` exists for operators and must be a long random value, not a
shared default. It is never printed by `make config` or `--check`, only its
length.

## Upgrades

The gate is stateless: `git -C /opt/fluxibri/src pull`, then
`sudo systemctl restart powergate`. On the workstation `git pull && make setup`
re-renders the plist. Model changes mean a new file and a llama restart; there
is no cache to invalidate.

## What is not automated

Model download, exporter deployment, and TLS termination. Each is one step,
they differ per household, and automating them would add credentials and
failure modes this layer does not need. [install.md](install.md) lists what
the installer deliberately leaves out.
