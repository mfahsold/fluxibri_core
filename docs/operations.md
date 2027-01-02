---
description: Operate Fluxibri locally, verify Powergate and model channels, and diagnose or resume interrupted voice and text work.
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Operations</div>

# Operations

Operate Fluxibri locally, verify Powergate and model channels, and diagnose or resume interrupted voice and text work.

</div>

An installation has one Powergate and any configured local worker channels.
The workstation uses LaunchAgents rendered by `scripts/setup.py`. Workers
on other machines in the LAN use their host's native runtime and service
manager. The workstation profiles and Linux units are in [Install](install.md).
Keep Powergate on loopback unless an explicitly reviewed authenticated proxy
is in front of it. New demo-plant installations bind to loopback. A reinstall
keeps the existing bind address. Set `FLUXIBRI_PLANT_BIND=0.0.0.0` explicitly
only when another machine on the trusted LAN needs the simulated plant.
On the LAN, the Axera worker checks the same 32 MiB request limit as
Powergate and times out idle client sockets. Keep direct worker ports within
the trusted network.

## Operating principles and change flow

- **One authority, explicit ownership.** Powergate decides admission,
  routing and capacity. The session service owns conversations and voice
  leases; workers own their runtimes. Clients and scripts never bypass or
  duplicate the gate's decision. Details are in
  [Architecture](architecture.md) and the
  [invariants](invariants.md).
- **Fail closed and stay local.** Missing, stale or invalid signals, unknown
  draw and full slots produce a refusal or bounded `Retry-After`, never a
  cloud fallback or silent model downgrade. Optional experiments
  (`FLUXIBRI_WEB_EXTRACTOR=webxtract`, Pokka TTS) stay opt-in with documented
  fallbacks.
- **Change flow.** Work on a clean branch, run `make verify-local` and the
  applicable `make verify`/`make doctor-dev` checks, update docs, changelog
  and `docs/decisions.md` together, then commit and push. Roll out the exact
  revision with the host profile, confirm each target's readiness probe and
  `.fluxibri-release` stamp, and run `make release-audit`, `make doctor` and
  a live smoke request. Roll back by deploying the last known-good revision;
  never hand-edit a deployed unit. Report unreachable targets and untouched
  operator changes.
- **Temporary overrides are bounded.** Use `make dev-on` only for a named
  test or benchmark; check `make dev-status`, then `make dev-off` and verify
  `POWERGATE_MODE=on` and `source != development` (or the expected simulator
  source) before handing the environment back. Do not leave a marker or
  private backup behind.
- **Operator data stays local.** Secrets, env files, host lists, benchmark
  captures and model inventories belong outside Git. Keep the repository's
  tracked examples generic; see the security section and
  [AGENTS.md](https://github.com/mfahsold/fluxibri_core/blob/main/AGENTS.md).

## Development mode: the phantom sun (2026-12-01)

`POWERGATE_MODE=off` in `~/.fluxibri/powergate.env` supplies 10 kW of
simulated PV and 0 W of load and bypasses normal metered admission. It tests
the application against the configured workers. Worker outages, bad requests,
and session errors can still surface. Doctor and `/power` identify the mode.
For day-to-day development, switch that mode without editing the household
file by hand:

```bash
fluxibri dev on       # (or make dev-on) phantom 10 kW, 120-minute voice grant, no Wh cap
fluxibri dev status   # (or make dev-status)
fluxibri dev off      # (or make dev-off) restore the prior POWERGATE_MODE and POLICY_JSON
```

When `POWERGATE_MODE=off` is active, `/power` reports `"mode": "off"` and the
TUI, `fluxibri status`, and `fluxibri fleet` display a `🧪` test-mode reminder
to make the override visible. The model's power-status tool reports the
simulation without giving it simulated wattage or battery figures.

`dev-on` stores the previous values in `~/.fluxibri/development-mode.json`
and a full private backup in `~/.fluxibri/powergate.env.before-development`.
It changes only `POWERGATE_MODE` and `POLICY_JSON`; settings added while
development mode is active survive `dev-off`. Verify that no stale marker
exists with `make dev-status`; `make dev-off` removes it and restores the
previous policy and mode. Do not use development mode to claim a real solar
measurement or acceptance of the power-limited path.

## Benchmark and capacity-test protocol

Measurement separates **warm** steady-state timings from **cold-start**
behavior, and simulated/development energy from a real or configured
exporter. Record the host, model/pack/quantization, power source and mode,
request payload, concurrency, and whether the backend was already resident.
Do not compare results from different modes or memory states as one series.

- **Gate baseline.** `python3 scripts/measure_gate.py --url
  http://127.0.0.1:8091 --requests 30` measures sequential endpoint latency
  and process RSS without waking a worker.
- **Correctness panel.** `python3 scripts/benchmark_placement.py` runs a
  bounded lookup task and a forced-tool task through Powergate. A model that
  is `text_only` correctly rejects tool calls with HTTP 400; that is not a
  transport failure. Include the default and `thinking-off` modes separately.
- **Vision and media.** Use the synthetic color tiles (`--vision`), a
  valid image size (width/height are multiples of 16 up to 4096; pixel-art
  `target` reaches 5120 and `native_size` reaches 2048, so 4000×4000 with
  `native_size: 1000` or `2000` is valid; use `target`/`native_size` for
  high-detail grids and reject a `source_limited: true` result when print
  detail matters; PxlTshirt production uses the `pxltshirt-print` preset with
  a mask and target 4000×4000), and a real PNG inspection instead of counting
  a 200 response alone. Verify the model/channel headers
  and payload bytes. For large pixel-art prints, set
  `include_legacy_cutout_alias: false` and `binary_alpha: true` (the defaults
  for alpha are binary; the legacy alias defaults true for compatibility).
- **Voice lifecycle.** Exercise `POST /v1/session`, status, renew and end
  against the configured voice channel. A grant confirms admission, not
  microphone/speaker quality; physical audio needs a separate check.
- **Power state.** On a 16 GiB workstation, large resident workers do not
  coexist safely: Gemma 12B MLX and a 9B GGUF together push the host into
  swap and can turn a sub-second prefill into minutes. Stop/unload one
  on-demand backend before measuring the other, wait for memory to recover,
  and never run a benchmark while an unrelated heavy pack is still warm.
- **On-demand cold starts.** Some backends take longer than the gate's
  default 5-second context-token check on their first request (11.8 s Mac,
  36.3 s Jetson in the 2026-12-23 campaign). An `on_demand` channel timeout
  now returns `503 model_loading` (`loading: true`, `Retry-After: 5`,
  `error.code: model_loading`, headers `X-Fluxibri-Error-Type` and
  `X-Fluxibri-Error-Code`). Ask, the Pi harness, dossier and 3D clients
  retry within a bounded 90-second loading window while showing progress.
  Measure and report the cold start separately from warm figures; a real
  failed count on a resident channel remains `context_unavailable`, and a
  failed on-demand start after the loading window is still a visible error.
- **Restore.** Finish with `make dev-off` when development energy was used,
  leave only the intended services running, and remove disposable temp
  captures after recording the evidence. A dated report belongs with the
  measured host/pack conditions; do not copy local paths or hostnames into
  tracked docs.

### Run the 28-task fleet benchmark campaign

`scripts/bench_campaign.py` discovers active text routes live from Powergate
`GET /channels` (no hardcoded model or host names), grades 28 deterministic
EN/DE tasks (`logic`, `math`, `coding` in isolated `python3 -I` 5 s sandboxes,
`business` with JSON/tool/OpenUI checks — zero LLM-as-judge), and separates
cold-start wake time from warm `TTFT p50`, `Lat p50/p95`, and `Decode tok/s`:

```bash
# Full sequential fleet sweep (unloads local Mac peers between routes)
python3 scripts/bench_campaign.py --routes all --unload-local-between \
  --output /tmp/fleet-campaign.json --markdown /tmp/fleet-campaign.md

# Print ready-to-run community harness commands (lm_eval, evalplus, bfcl) against :8091/v1
python3 scripts/bench_campaign.py --community-cmd --routes all
```

Always pass `--unload-local-between` on a 16 GiB Mac so two large resident
workers never coexist. If you enabled `make dev-on` for a benchmark, restore
production mode with `make dev-off` and confirm `make dev-status` afterward.

### Memory evaluation gate and dream snapshots

Run the 40-case bilingual (20 DE / 20 EN) offline memory gate (`0 W`, `<2 s`)
before changing memory storage, capture, or capsule code:

```bash
python3 scripts/eval_memory.py --gate          # exit 0 on pass, exit 1 on regression
python3 scripts/eval_memory.py --gate --json   # machine-readable per-category metrics
```

To compare legacy mutated-system prompts against invariant Carrier/Residual
prompts on a live worker through Powergate, run:

```bash
python3 scripts/eval_memory.py --bench-prefix-cache --model fleet --turns 10 --json
```

Record host, served model, channel, and power mode alongside `--bench-prefix-cache`
outputs; hardware TTFT and `prefix_cache_hit_ratio` numbers stay **OPEN** until
measured on the target device.

Stage-2 consolidation (`memory.dream.run` over `~/.fluxibri/session.sock` or
`harness.memory_dream.consolidate_store`) writes an atomic SHA-256 SQLite
backup into `~/.fluxibri/state/memory-snapshots/snap_<ts>_<sha12>.db` (mode
`0600`, bounded 10-snapshot ring) before merging duplicates, archiving episodes
older than 30 days, and optimizing FTS5. If the post-pass eval gate reports any
regression, `consolidate_store` rolls back automatically to the snapshot and
restores exact `pre_capsule_rev`. To revert a committed dream pass manually,
invoke `memory.dream.rollback` (or `memory.undo` on the `dream_commit` event
ID); tampered snapshot files fail closed with `corrupt_snapshot`.

## Daily commands

| | Workstation | Jetson (CUDA worker) |
|---|---|---|
| Status | `fluxibri status` for power, `fluxibri service status` for sessions | `systemctl status llama` |
| Start or stop the session service | `fluxibri service start` / `fluxibri service stop` | `sudo systemctl start llama` / `sudo systemctl stop llama` controls the worker |
| Logs | `tail -f ~/Library/Logs/<name>.log` — `vision` (`:8090` unified MLX), `powergate`, `plant-sim`, `fluxibri-sessiond` | `journalctl -u llama -f` |
| Gate config | `make config ENV_FILE=~/.fluxibri/powergate.env` | — (workstation gate owns policy) |
| Health | `fluxibri doctor` for the configured Powergate | `curl -fsS http://localhost:8080/health` for the worker |
| Live fleet audit | `fluxibri fleet` (`--json` for scripts) / `make fleet` | Probed from the workstation using the configured channels |
| Remote rollout | `make install-jetson` · `make install-pi` · `make install-t14s` · `make install-pi-worker` (`HOST=user@host` or `~/.fluxibri/hosts.json`) | Writes `.fluxibri-release` (`commit`, `deployed_at`, `device`) after the profile's readiness probe succeeds |

`make config` validates settings and `make doctor` reports live health.
Neither starts a service, and both exit non-zero when something is wrong, so
a cron or a CI step can use them.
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
  models/Uni-Merge-Qwen3.5-2B-DomainMix-16in1-Q8_0.gguf  # outside Git, never in the repository
  llama-server                # CUDA sm_87 aarch64 build
  src/                        # git checkout of this repository
    deploy/hosts/jetson/llama.service
```

On the workstation the checkout is wherever you cloned it, and the generated
plists live in `~/Library/LaunchAgents/`. The plists have absolute paths.
Run `bash install.sh` after moving the repository.

## Model directory and cache hygiene

The tracked [models/README.md](https://github.com/mfahsold/fluxibri_core/blob/main/models/README.md) is a generic catalog, not a
live inventory. Actual packs under a checkout's `models/` directory and the
Hugging Face cache (`~/.cache/huggingface/hub`) are operator data outside Git.
Keep an ignored local inventory (for example `models/INVENTORY.local.md`)
listing active, legacy rollback, experimental and incomplete packs with sizes
and consumers before deleting anything. Do not delete weights merely because
they are not currently configured; mark them retained/experimental instead.

Routine cleanup may remove disposable download logs, stale Hugging Face lock
directories for absent models and empty cache metadata after checking that no
download is active. Confirm the active channels, launcher paths and running
services still resolve before and after. A repository checkout and its main
working copy may have different untracked model directories, so inspect the
path a worker actually uses.

## Units

`deploy/hosts/jetson/llama.service` is the active Jetson worker unit (the
legacy Jetson `powergate.service` on `:8090` is retired and disabled; the
workstation gate on `:8091` is the sole decision authority). Install it, then:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now llama
curl -s localhost:8080/health
curl -s localhost:8080/v1/models | python3 -m json.tool
```

`llama.service` runs `ExecStartPre` checks for `/opt/fluxibri/models/Uni-Merge-Qwen3.5-2B-DomainMix-16in1-Q8_0.gguf`
and a visible CUDA device (`--list-devices`) before binding `:8080`. A missing
weight or GPU init failure therefore produces one clear failure instead of
falling back silently to CPU. If `/usr/local/cuda-12.6` lacks `libcublas.so.12`
after a JetPack update while Ollama's CUDA JetPack 6 runtime is present, add
`/usr/local/lib/ollama/cuda_jetpack6` to `/etc/ld.so.conf.d/fluxibri-llama.conf`
and run `sudo ldconfig`.

On the Pi 5, `npu-vision.service` (`:8082`), `fluxibri-sanotts.service`
(`:8186`), and `pi-asr.service` (`:8086`) serve vision and audio. Keep
`pi-asr.service` resident (not behind the on-demand proxy): Vosk `de-0.21`
takes ~76 s to load from SD on first start, while the voice server's ASR
fallback deadline is 20 s. Keep `fluxibri-phonon.service` (`:8185`) and
`pi-tts.service` (`:8085`) available for earlier voice sessions and rollback. CPU text units
(`pi-llama.service` on `:8083`, `pi-inkling.service` on `:8084`) are retired
and disabled.

After updating the Pi vision worker, run `make install-pi RESTART=1` to
activate the installed wrapper. Check `/health` and `/v1/models` on `:8082`,
then send a known image to Powergate using `ax-vision` and check its detection
and scene classification. Keep `pi-vision` at one Powergate slot. The worker
overlaps the vendor commands within that reservation.

## Configuration

The gate reads only environment variables; `powergate.env` and an optional
`--env-file` are just ways to provide them. The real environment wins over the
file, so a one-off override stays a one-off.

| Variable | Default | Meaning |
|---|---|---|
| `ENERGY_ENDPOINT` | — | exporter URL; required while gating is on |
| `ENERGY_TIMEOUT` | 3 s | one signal fetch |
| `ENERGY_TTL` | 10 s | how long a snapshot is reused |
| `ENERGY_STALE_MAX` | 30 s | maximum age of the last valid measurement |
| `UPSTREAM_BASE` | `http://127.0.0.1:8080/v1` | model server |
| `POWERGATE_BIND` | `127.0.0.1` | never expose the gate without a proxy |
| `POWERGATE_PORT` | 8091 | the one gate port; the unified MLX server owns 8090 |
| `POWERGATE_LISTEN_BACKLOG` | 32 | pending TCP connections before Powergate accepts them, subject to the operating system limit |
| `POWERGATE_CONTEXT_COUNT_TIMEOUT_S` | 5 s | how long Powergate waits for a worker's `input_tokens` check; an on-demand timeout is reported as `model_loading`, not a failed worker |
| `POWERGATE_MODE` | `on` | `off` bypasses the budget, for debugging |
| `POLICY_JSON` | built-in defaults | overrides any `Policy` field |
| `BYPASS_TOKEN` | empty | enables `X-Power-Bypass`; 12+ characters |
| `MODEL_SMALL` / `MODEL_LARGE` | `gemma4-e2b` / `mlx-community/gemma-4-12B-it-4bit` | tier aliases sent upstream; a deployment overrides them and the gate warns when they are unset |

The bridge has its own variables, all documented in
[harness-acp-bridge.md](harness-acp-bridge.md): `FLUXIBRI_ACP_BASE_URL`,
`FLUXIBRI_ACP_MODEL`, `FLUXIBRI_ACP_MAX_TOKENS`, `FLUXIBRI_ACP_MAX_STEPS`,
`FLUXIBRI_ACP_TIMEOUT`, `FLUXIBRI_ACP_CONNECT_ATTEMPTS` (legacy `BONSAI_*`
names remain accepted as a silent fallback).

`POLICY_JSON` is validated at startup: unknown keys, unordered thresholds,
token caps outside 1–4096, or a `battery_floor` above `battery_buffer` all
stop the gate with the exact field named. Threshold semantics are in
[power-signals.md](power-signals.md#tiers).

### Production Rust Powergate and rollback

The workstation `:8091` Powergate is the single Rust gate (`rust-gate/`).
`python3 scripts/setup.py --install-gate` builds the release binary with
`cargo build --locked --release --manifest-path rust-gate/Cargo.toml`, renders
the per-user LaunchAgent to run `build/cargo.noindex/release/fluxibri-gate
--production --env ~/.fluxibri/powergate.env`, and restarts it. The gate is
loopback-only and fail-closed: real exporter freshness, policy (including
`/energy` v2 green-grid CO₂ veto and `burst`), channels/pools, voice grants,
gated inference proxy, model-slot reservations, `chat`/`responses` context
counting with peer fitting, SSE streaming, circuits, ledgers, and bounded
prompt-free `gate.request`/`gate.forward`/`gate.session` logs suitable for
`scripts/stats.py` (grants are hashed and prompts/credentials are never
logged). It serves `/healthz`, `/power`, `/channels`, `/network`, `/v1/models`,
`/v1/session*`, and inference paths; `/power` reports `production_ready: true`
in production mode.

`--experimental` remains available for isolated pre-cutover drills: it requires
a loopback bind and a non-8091 port (default `18091`). Do not run both modes
against the same operator env or port. Legacy Python `powergate/` is retired
(2026-12-30 ADR in [decisions.md](decisions.md)); rollback deploys the last
known-good Git revision or pinned release binary:

```bash
# Isolated drill only (never binds :8091)
cargo build --locked --release --manifest-path rust-gate/Cargo.toml
build/cargo.noindex/release/fluxibri-gate --experimental --bind 127.0.0.1 \
  --port 18091 --env "$HOME/.fluxibri/powergate.env"
python3 scripts/doctor.py --url http://127.0.0.1:18091
```

#### Upgrade and rollback procedure

Production upgrades and rollbacks are explicit operator actions:

1. Run `make verify-local`, `make doctor-dev`, and `launchctl print
   gui/$(id -u)/com.fluxibri.powergate` to record the active revision. Keep a
   private backup of the installed LaunchAgent and env file outside Git.
2. Run `python3 scripts/setup.py --install-gate --core`. The installer builds
   the Rust binary, renders `~/Library/LaunchAgents/com.fluxibri.powergate.plist`
   with `--production`, and restarts the job.
3. Confirm `launchctl print` shows the `fluxibri-gate --production` arguments,
   then run `make doctor`, check `/healthz`, `/power`, `/channels`, `/network`,
   and one bounded refusal with `X-Fluxibri-Request`; inspect
   `~/Library/Logs/powergate.log` for structured `gate.request`/`gate.forward`
   lines and no secrets. `make stats` must parse the new log lines.
4. If readiness or checks fail, roll back: check out the last known-good Git
   revision (or restore the pinned `fluxibri-gate` release binary) and re-run
   `python3 scripts/setup.py --install-gate --core`, then confirm `make doctor`,
   `/power` mode `on`, development energy off, and a clean `launchctl print`.

*Historical cutover note (2026-12-24):* The initial cutover drill compared the
Rust gate against the now-retired Python reference on loopback (`/healthz`,
`/network`, `/power`, refusals, `Retry-After`, and 13 channels / 3 aliases
matched identically) before retiring Python `powergate/` on 2026-12-30.

<a id="versions-checked-2026-12-10"></a>

## Identify the installed version

Use `fluxibri --version` for the CLI and `fluxibri service status` for the
running session service. The Mac app shows its version under **Diagnostics**.
`make release-audit` compares deployed worker commits with the checkout.
The model catalog records hardware, runtimes and packs with their measurements.
[Model catalog](models.md#catalog)

## Is it up?

Both Doctor entry points use the configured Powergate URL. An explicit
`--url` takes precedence over `FLUXIBRI_URL` and `runtime.gate_url`. Doctor
reports the endpoint's health, energy decision, signal age and model list.
It probes configured channel sockets in parallel. Use `fluxibri fleet` to
check worker endpoints and the session service. An expected power refusal
is reported as a warning with the available reason and retry guidance.

```bash
fluxibri doctor                                             # configured Powergate
fluxibri doctor --acp                                       # gate and a real ACP prompt
make doctor                                                 # same diagnostic
make doctor DOCTOR_ARGS='--url http://127.0.0.1:8090'         # workstation model server
```

### Reading a gate decision

Use `/channels` to see current `inflight` and configured `max_inflight` by
backend URL. Read the selected channel from `X-Fluxibri-Channel` and the model
from `X-Power-Model`. When the primary is busy, a suitable peer may take the
request. HTTP `429` reports full slots. HTTP `503` with `power_busy` reports
too little surplus for more simultaneous work. A policy refusal (`503` with
`error.type=power`) carries a stable `error.code` and `error.retry_after_s`.
All carry `Retry-After`.
The listener backlog lets bursts reach these HTTP responses. Worker slots
and energy grants control which requests can start inference.
`make stats SINCE=24h` counts admitted pool peers, automatic and named
requests, and exporter and test-mode decisions. The transport report lists
incomplete streams separately from HTTP status and includes p50/p95 time to
first stream data when available. That time may include a role or reasoning
message. Use matched prompts and workloads for a worker comparison.

For an optional text worker whose tool support is still being qualified,
set `text_only: true` on its channel. The gate checks this capability even
when a caller names the model. Add the worker to an appropriate model pool
after measuring its board draw. The pool can route separate requests to
separate Pi or laptop workers. Record cold and warm time to first answer token, completion rate,
and active and idle draw. Include concurrent speech on a shared board.
Mark the channel `on_demand: true` so Fleet and Doctor report standby
passively as well. Model channels use the resident `workers/on_demand.py`
proxy on their public port (which hands off in-place via `os.execv` to the
compiled `build/cargo.noindex/release/fluxibri-on-demand` Rust binary built by
`make on-demand-rust` or `scripts/setup.py --install-gate`; set
`FLUXIBRI_ON_DEMAND_PYTHON=1` to force the stdlib Python fallback): `/health`
and `/healthz` answer without loading a
model, the first admitted request starts the backend on loopback, and an idle
window stops it again (default 900 s; audio workers 1800 s; Pi ASR stays
resident because its model load exceeds the voice fallback deadline). Clients send work
through the gate and allow the first-request cold-start latency rather than
treating a sleeping worker as an outage. `/channels` lists it and, for on-demand channels, reads its `/healthz`
endpoint without waking the backend; the result is cached for a short TTL.
`circuit_open: false` is breaker state, not a liveness promise.
[Pi worker setup](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/pi5/README.md#6-qualify-the-optional-tarkh-text-worker)

Powergate reuses the Theil–Sen slope while the sampled readings stay the
same. Each query projects its own time and threshold. On the reference Mac,
50 paired calls to the estimator with 128 readings gave the same result
with a cold and warm cache. Median estimator time was 1.43 ms cold and
4.0 µs warm. HTTP and worker latency were outside this microbenchmark.
The daily Wh admission check uses the unrounded ledger. Admission still
estimates draw and accounts for a request after it completes.

Powergate writes one `gate.request` line per gated request, one
`gate.forward` line when the upstream answered, and `gate.session` lines for
voice grants. All lines of one request share an `id`; the same value is
returned as `X-Fluxibri-Request` (and a client's own `X-Request-ID` is reused
when it is a safe token).

Powergate forwards the validated ID to the selected worker in both
`X-Request-ID` and `X-Fluxibri-Request`. An on-demand proxy records the
same ID with its method and status, but not the request path or query. This
correlates routing and worker-start failures without logging prompt content.
For example:

```text
gate.request id=r_1a2b3c4d capability=text job_class=interactive requested=qwen3.5-4b model=qwen3.5-4b channel=t14s-npu tier=large allowed=true surplus_w=9900.0 reason="surplus covers a batch run" max_tokens=512 messages=3 tools=9 stream=false
gate.forward id=r_1a2b3c4d channel=t14s-npu status=200 stream=false duration_ms=1432
```

`capability` is `text`, `vision` or `voice`; `requested` is what the client
asked for and `model` what the upstream actually saw; `named` says why a named
model was kept or rejected (cheaper than the verdict is kept, dearer is not);
`required` is the caller's declared floor (`X-Required-Tier`), if any, and a
floor above the verdict is refused rather than downgraded; a refusal has
`allowed=false`, the reason and `retry_after_s`. Prompt content
is never logged - counts (`messages`, `tools`, `image_parts`) stand in for it.

`/channels` also reports each channel's served watt-hours (the ledger) and its
`wanted` count - requests refused while the channel was cooling down. The
legacy `scripts/channel_lease.py --unit fluxibri-worker@cpu.service --once`
sidecar remains for operator units that are not wrapped by an on-demand proxy;
wrapped services start and stop their own backend child process, so
`fluxibri-worker@cpu.service` must stay running as the proxy and must not be
stopped by an idle lease. The unit whitelist is derived from tracked
`deploy/hosts/*/workers/*.json` profiles (`t14s-npu`, `t14s-cpu`, `t14s-3d`
auto-derived from `npu.json`, `cpu.json`, `3d.json`); no command-line argument
can name an unlisted unit or grant power.

`circuit_open` is breaker state, not a liveness probe: it stays `false` until
repeated upstream failures open it. `/channels` may read an on-demand
worker's `/healthz` (read-only, never waking it) to report `backend_running`.
Read `last_outcome` and `last_status` for the last observed answer (`null`
before any request), `circuit_failures` for failures since the last success,
or run `fluxibri fleet` / `make doctor` for active resident-channel probes.
For a local test where simulated readings should not block work, use
`fluxibri dev on` (`POWERGATE_MODE=off`) instead of lowering a policy threshold;
`mode=on` with a simulated plant still enforces admission, and vision requires
live surplus in `vision_min_surplus_w` independent of the battery buffer.

`make stats` aggregates the installed system's own logs - gate decisions,
per-channel latency, voice turns, tool calls, refusals and durable
conversations. The aggregation stays local and omits prompt content.
`make stats SINCE=24h` limits the window,
`JSON=1` is machine-readable, and `scripts/stats.py --url <gate>` adds the
gate's live in-memory ledger (which a restart forgets) and estimates Wh per
channel from the logged serving time times the gate's own `draw_w` table.
The energy line is labelled as an estimate because most draw values are.

For a power-availability baseline, run `python3 scripts/stats.py --sample-power`
once a minute from a local scheduler. It polls the loopback gate without
starting a model or acquiring a lease. Daily samples in
`~/.fluxibri/state/power-samples/` retain 30 UTC days. They include exporter
signals, sample age, interactive and background decisions, voice availability,
and energy-budget counters when present. Gate-off, exporter-error, malformed
and unreachable responses are counted separately from exporter-reported
samples. Simulated readings are recorded separately and stay out of exporter
availability totals. Older Powergate versions omit the source field. `make stats`
shows the share of observed samples that allowed interactive, background,
or voice work. Times when the workstation is asleep have no samples.

`make routing-report` is the calibration loop for the model choice: it joins
the voice routing records with the explicit `fluxibri feedback gut|schlecht`
labels and prints, per feature bucket, how many labelled turns ran on each tier
and the Wilson upper bound of their error rate. `make stats` shows the same
evidence compactly (turns, switches, limited turns, served models and
good/bad per bucket); the shared parser is `fluxibri/routing_evidence.py`. `make routing-report WRITE=1`
stores the proposed table. At runtime a promotion requires at least 20
attributed outcomes per tier and an automatic request without a required
tool. The recomputed Wilson interval must put the small tier above the
error limit and the large tier at or below it. The limit is `alpha`
(at most 0.1). A proposal
cannot lower the task's minimum tier. Deleting
`~/.fluxibri/state/routing-calibration.json` returns to the prior.

`scripts/loadtest.py` is the bounded load probe behind the fleet pass: a
fixed number of requests at a fixed concurrency, reported as p50/p95/max,
throughput and status kinds (it found the session socket's backlog).

For a memory question, `make memory-report PID=<pid>` separates available
memory, RSS, pinned (`mlock`), cgroup charge and page cache instead of printing
one "available" number; on macOS it says `n/a` for what the platform does not
expose. For a KV-cache or quantization change, `make kv-gate MODEL=… PANEL=…
BASELINE=… [RECORD=1]` is the exactness check described in
[models.md](models.md#kv-cache-quantization-needs-an-exactness-gate).

## Testing a whole day without waiting for one

`make plant-day` serves `scripts/plant_sim.py` on `:9123`: a deterministic
household-day (clouds, kettle, a battery that stops at its target) in 48
real seconds, on the same exporter contract a real one must meet. The Rust gate
scenario tests (`rust-gate/tests/`) exercise a morning crossing, a voice grant
that survives lunch until a front rolls in at 13:00, revocation at the next
renew, and re-grant after. To drive the live gate yourself:

```bash
make plant-day
make rust-gate
ENERGY_ENDPOINT=http://127.0.0.1:9123/energy POWERGATE_PORT=8091 \
  build/cargo.noindex/release/fluxibri-gate --production
watch -n1 curl -s localhost:8091/power
```

## Upgrade from the retired Omarchy VM integration

If you installed the optional lease, run `make omarchy-lease-off` in the
previous checkout before upgrading. If you already upgraded, unload the service
with `launchctl bootout "gui/$(id -u)/com.fluxibri.omarchy-lease"` if it is loaded,
then move its plist out of `~/Library/LaunchAgents/`. Shut down any unused guest
through its operating system. Guest data and credentials remain operator data.
In `~/.fluxibri/powergate.env`, remove a stale channel from `CHANNELS_JSON` and
update model aliases that name it, or point the channel at an independently
managed OpenAI-compatible server.

## Failure modes

| Symptom | Likely cause | Check |
|---|---|---|
| every request `503 not enough surplus` | it is dark, or thresholds are too high | `/power` shows signals and the decision |
| `503 stale power signal` | exporter down, slow, or returning 500 | `make check-exporter URL=...`, then fetch it by hand |
| `502 upstream` | model server not up, wrong port, model still loading | `fluxibri doctor` / `make doctor`, `systemctl status llama`, `journalctl -u llama -n 50` |
| `404` from upstream | `UPSTREAM_BASE` points at a different API root than the client uses | `make doctor` prints the path the gate asked for |
| `cannot bind 127.0.0.1:8091` | another process owns the configured gate port | `lsof -nP -iTCP:8091 -sTCP:LISTEN`, then check the gate configuration |
| `configuration is not valid` | env file typo | the message names every field; `make config` repeats it |
| launchd: `Could not find service` | plist not bootstrapped, or removed after a move | `fluxibri doctor`, then `bash install.sh` |
| inline `<audio\|>` token in Gemma 4 MLX output | `logit_bias` missing or MTP speculative draft enabled on `mlx-vlm 0.8.1` | verify `params.logit_bias` (`258882`/`258883: -100`) on Mac channels and leave `MLX_DRAFT_MODEL` unset |
| `libcublas.so.12: cannot open shared object file` on Jetson | JetPack CUDA library dir missing from `ldconfig` cache | add `/usr/local/lib/ollama/cuda_jetpack6` to `/etc/ld.so.conf.d/fluxibri-llama.conf` and run `sudo ldconfig` |
| coherent request, garbage answer | a ternary GGUF was loaded by a build without ternary support | restart with the PrismML build |
| `503` although the sun shines | `battery_charge_w` eats the surplus | `/power` shows the subtraction |
| search answers with Wikipedia only | SearXNG is down, misconfigured, or every upstream engine rate-limited | `curl 'http://<t14s-host>:8092/search?q=test&format=json'`, `docker compose logs -f searxng`, and the JSON's `unresponsive_engines` |
| search still uses the old fallback | `runtime.searxng_url` is empty in `~/.fluxibri/config.json` | `fluxibri service config` shows the effective runtime; `FLUXIBRI_SEARXNG_URL` overrides it for one run |

## Resume research and writing in text or voice

Say or type “Fahre gerne fort” to continue the focused work. To name an
earlier task, say “Setze den Bericht zur Dachbegrünung fort.” You can switch
between speaking and asking by text within a profile. When more than one
task matches, Fluxibri asks for a choice. Voice accepts a number. For text,
add the topic or use the ID with `python3 harness/ask.py --resume ID`.

A current dossier starts with web search. In spoken requests, a request to
compile a named topic can be followed by a separate sentence giving the
dossier's length. A named report that needs no fresh research can go
straight to writing. Fluxibri checks tool results before
advancing. When the checkpoint holds a retrieved page and its address,
it continues with the write step. A search with previews alone leaves the
read step pending. Ask “Wie weit bist du schon?” in voice for the
confirmed state of the focused work. The status reply makes no model call.
An explicit instruction such as “Schreib das Dossier fertig” resumes
the recorded steps.

An explicitly long, tracked dossier keeps its outline and completed sections
with the session service. Each section uses a separately admitted Pi request.
A timeout, refusal or rejected section leaves the last confirmed section in
place. Ask “Wie weit bist du schon?” to hear the saved section count. Resume
with “Schreibe weiter” or `fluxibri ask --resume`. Fluxibri publishes the note
after it reaches the requested size and links it in the original conversation.
The word count measures body text. The character count includes spaces in
the body. A single size target allows up to ten percent more body text.
By default, the writer accepts up to 50,000 words (~140 pages) or 300,000
characters across up to 64 auto-scaled sections and can dispatch waves in
parallel across the Fleet swarm (`mode: auto | swarm | sequential`,
`parallel_workers: 1..8`, `max_words` up to 200,000, `max_sections` up to
256). Configure these limits in the macOS menu-bar app under **More →
Settings → Dossiers & Swarm…**, in `~/.fluxibri/config.json` (`dossier`),
or directly in chat (for example, *“Erhöhe das Dossier-Limit auf 100.000
Wörter und nutze 4 Worker im Schwarm”*).

Existing labelled short drafts remain readable. Submit a new tracked request
to write a full dossier on the same topic. Standalone voice and
`--no-memory` Ask continue to use a labelled short draft for long requests
because they have no session-owned work state.

## Logs

The gate writes HTTP access, admission and completion events to stderr.
Launchd writes them to `~/Library/Logs/powergate.log`. The unified MLX
server writes to `~/Library/Logs/vision.log`, and Linux worker units use the
systemd journal. A gate restart clears its in-memory grants, forecast
samples and energy counters. Saved conversations and work checkpoints
remain with the session service.

The self-hosted search door (SearXNG on the T14s) is operator-managed Docker:
its log is `docker compose logs -f searxng` in `deploy/hosts/t14s/searxng/`.
Its JSON also names `unresponsive_engines`; a query that suddenly returns
nothing is usually an upstream engine, not the door.

### Voice: three views of one failure

The terminal client records received progress stages as `turn.status`.
Correlate those with `brain.route` and tool execution in the server log.
The terminal keeps completed answers in scrollback and places a turn error
after its transcript. A single turn can show transcription, thinking,
tool activity and spoken output.
Memory lookup searches matching live facts and journal entries, including
episodes saved from earlier voice or text sessions. How much a turn injects
follows the grant the gate gave it: a small grant recalls fewer episodes than
a deep one, and a deep grant may keep a tool turn going for another round.
`X-Power-Tokens` in a gate response shows the grant a turn got.

The terminal text view uses `harness/ask.py --progress` to show search and
save stages, the model that answered, and the path and word count of notes
written during that turn. A current dossier can use the small model for
the required search call and the large model after the sources arrive.
Check the separate gate request lines to see both routes. A short spoken
dossier request gives the model a compact note target so the tool
arguments fit the completion budget. The voice runtime confirms the saved
file when the note tool returns its checked receipt.

`fluxibri voice` keeps three correlated local files in `voice/`:

| File | Reader | Contents |
|---|---|---|
| `voice-server.log` | human | readable lifecycle, stage and error lines |
| `voice-server.jsonl` | tools | the same events with `session_id`, `turn_id`, `duration_ms`, error `code` and typed fields |
| `voice-client.jsonl` | tools | capture, playback, socket and server-error events from the Swift client |

The macOS clients listen across the selected input device's channels and
keep the active channel for each utterance. This lets a single microphone
on the second channel of a USB interface trigger a turn. In the compact
menu-bar panel, the input name and meter distinguish a live input from
silence. The microphone picker applies an audio-input override only to
that app's Voice sessions. A manual turn uses **Record** and **Send turn**
and reaches the same recognizer as an automatic turn. Its macOS unified-log
category is `microphone` under `org.fluxibri.ask`. It records capture status,
sample counts and peak input RMS without recording microphone audio.
Automatic endpointing uses voice-shaped input for both onset and silence
detection. A half-duplex automatic turn reaches its limit after 20 seconds
even with sustained noise. Manual recording uses **Send turn**.

`fluxibri voice --debug` sets `FLUXIBRI_LOG_LEVEL=DEBUG` and includes the
microphone trigger decision, captured utterance length and protocol details.
Use it when a turn does not open. Without it, normal operation stays quiet.
The client end event records the exit reason, whether a half-duplex reply
was pending, and how many audio frames were received and started playback.
Its separate latency sample count can be zero in a half-duplex session
even when playback was audible. During research the client waits for the
turn to finish and for the speaker output to drain before opening the
microphone again.
At startup the server probes the configured brain, ASR, TTS and gate sockets
without delaying the listener; `dependency.reachable` / `dependency.unreachable`
make a dead worker visible before the first sentence is lost.
`task.requirement` names the classified model floor of a turn, its features,
the gate's granted tier and any model switch; `brain.pi_done` carries the
gate's served model and request id in the same record. A banal answer can
therefore be traced to the material or to the model - and joined with the
gate log - instead of being guessed about.

Stable error codes include `asr_unreachable`, `asr_no_speech`,
`brain_unreachable`, `tts_unreachable`, `power_busy`,
`power_insufficient`, `protocol_expected_start`, `socket_write_failed` and
`server_handshake_timeout`. The client prints a safe German sentence and the
technical log retains the detail; a failure is never only a changed status
line. The native client exits non-zero on failure and prints the socket path
with structured hints, without hiding a failed exit status.

## Run the optional Phonon speech worker

Phonon replaces speech synthesis. The December 15 models speak English.
For German, use `gradium/phonon-40m-de` Q8 (74.6 MB, CC BY-NC 4.0).
Accept the model's conditions in the browser with the Hugging Face account
used by the download credential. If the Hub returns `403 GatedRepo` and says
the account is outside the authorized list, confirm access on the model page
with that same account. Keep the checkpoint outside the Fluxibri checkout.
[New Phonon models](https://huggingface.co/blog/phonon-small) ·
[German model card and access](https://huggingface.co/gradium/phonon-40m-de)

Set `PHONON_MODEL_DIR` and `PHONON_ENV` to absolute local paths and
`PHONON_TEST_PORT` to an unused loopback port. With an authenticated
Hugging Face CLI, fetch the files for the pinned checkpoint, then run the
worker from the Fluxibri checkout:

```bash
hf download gradium/phonon-40m-de \
  config.json tokenizer.json model.q8.gguf default-voice.safetensors \
  --revision f373084f66f8921049f28700559cf54039e6ef31 \
  --local-dir "$PHONON_MODEL_DIR"
python3 -m venv "$PHONON_ENV"
"$PHONON_ENV/bin/python" -m pip install 'ptts==0.9.0'
"$PHONON_ENV/bin/python" workers/phonon-tts/server.py \
  --model-dir "$PHONON_MODEL_DIR" --port "$PHONON_TEST_PORT" --language de
```

The worker loads local weights and binds to loopback by default. It accepts
the existing `DE-F` and `DE-M` voice names. Use `--female-voice` and
`--male-voice` with local voice files to give the names separate voices.
The request speed defaults to `1.0`.

From a second terminal, check the candidate before changing the voice
configuration:

```bash
base="http://127.0.0.1:$PHONON_TEST_PORT"
curl --fail "$base/health"
curl --fail "$base/tts" -H 'Content-Type: application/json' \
  --data '{"text":"Der Termin ist um 15 Uhr.","voice":"DE-M"}' \
  --output phonon-check.wav
```

Check that the German model produces intelligible 24 kHz mono WAV, then
compare full-turn latency and pronunciation with the existing worker on
the intended host. The public English Phonon 31M and `--language en`
are suitable for an isolated adapter test. Keep that test endpoint out
of the German profile.
[Public English checkpoint](https://huggingface.co/gradium/phonon-31m-en)

On the Pi 5, the unit in `deploy/hosts/pi5/fluxibri-phonon.service` starts
the qualified worker on `:8185` as `fluxibri`. Install the server, pinned
Python environment and checkpoint under `/opt/voice/phonon`, with the two
local voice files in its `voices` directory as `de-f.safetensors` and
`de-m.safetensors`. The service user needs read access to these files.
When copying the current `server.py` out of the checkout, place
`workers/tts_worker.py` beside it.
The tested aliases use Nele and Henrik from the Gradium voice catalog,
respectively, from revision `48cc4f312168a83651a71485b58640f09ad4bc36`.
The unit binds to the trusted LAN so the workstation can reach it. Keep
`pi-tts.service` on `:8085` reachable for saved sessions and rollback.
[German voice catalog](https://huggingface.co/gradium/phonon-voices#-german)

After local qualification, set the workstation's top-level
`runtime.tts_url` to the Pi's `:8185/tts` URL, run
`fluxibri service reload` and start a fresh Voice session. Use the worker's
`/health` model field to verify the synthesizer. The `DE-F` and `DE-M` names
select a voice within that worker. The GUI creates a fresh Voice session
each time. The CLI's `fluxibri voice --resume` uses the saved session's
endpoint. To roll back for new sessions, restore the previous `:8085/tts`
URL and reload the configuration.

## Run the sanoTTS speech worker

Provision the German `de-nano` checkpoint on the Pi 5. Set `SANOTTS_STAGE`
to a writable staging directory outside the checkout. The `hf` command
downloads the pinned voice once. The service loads from the installed
directory on subsequent starts. [Model and voice metadata](https://huggingface.co/ampixa/sanoTTS/tree/31d020e2232c142360cfd30ee3cf52b1e045ec81/de-thorsten-nano)

```bash
hf download ampixa/sanoTTS --revision 31d020e2232c142360cfd30ee3cf52b1e045ec81 \
  --include 'de-thorsten-nano/*' --local-dir "$SANOTTS_STAGE"
sudo install -d /opt/voice/sanotts/voices/de-thorsten-nano
sudo install -m 0644 "$SANOTTS_STAGE"/de-thorsten-nano/* \
  /opt/voice/sanotts/voices/de-thorsten-nano/
sudo python3 -m venv /opt/voice/sanotts/.venv
sudo /opt/voice/sanotts/.venv/bin/python -m pip install 'sanotts[piper]==0.7.0'
sudo install -m 0644 workers/sano-tts/server.py workers/tts_worker.py /opt/voice/sanotts/
sudo install -m 0644 deploy/hosts/pi5/fluxibri-sanotts.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now fluxibri-sanotts.service
curl --fail http://127.0.0.1:8186/health
```

Verify `engine: sanotts`, `model: de-thorsten-nano` and `sample_rate: 24000`,
then request a short German WAV through `/tts`. Both `DE-F` and `DE-M`
select Thorsten for this checkpoint. The reference Voice runtime reads a
complete WAV for each utterance segment and sends 48 kHz audio to the client.

Change the workstation's `runtime.tts_url` to the Pi's `:8186/tts` URL and
run `fluxibri service reload`. Start a fresh session in the Mac app, CLI or
terminal menu. To roll back, restore the previous URL and reload the
configuration. Saved sessions use the URL stored in their profile.

## Configure two speech tiers

Start and check both local synthesis workers. Add `tts_profiles` inside
the workstation configuration's `runtime` object. Replace the example
addresses with the trusted local worker endpoints or loopback forwards.
Leave `tts_url` available for the single-worker configuration.

```json
{
  "tts_profiles": {
    "economy": {"url": "http://127.0.0.1:8186/tts", "model": "sanoTTS"},
    "quality": {"url": "http://127.0.0.1:8185/tts", "model": "Phonon-40M"}
  }
}
```

In Powergate's `POLICY_JSON`, set `voice_quality_draw_w` to a total
Voice reservation greater than `voice_draw_w`. A quality draw of zero
disables the higher tier. Set `voice_quality_min_surplus_w` to the required
headroom after other active reservations. The reference rollout uses an
initial estimate of 25 W total and asks for 450 W of headroom after the
plant reserve. These settings are provisional. Worker timings do not
measure power. The base Voice surplus floor applies to both tiers.
Reload Powergate with the revised policy and run `fluxibri service reload`
before starting a new conversation.

The managed client asks for `adaptive_tts` on lease acquisition. Acquire and
renew return `tts_tier`. The runtime sends an optional `tts_voice` object with
`tier` and `model` in the speaking status once the selected worker produced
audio. During a failure before any speech, the quality tier can use the
economy worker and keep it for the rest of the turn. Status then reports the
economy worker. The audio stream remains 48 kHz regardless of tier.

To check the switch, use an isolated or simulated energy feed in enforced
mode. Keep the same session and submit turns with headroom below and above
the quality floor. Confirm both status labels and listen through the entire
reply. With stale measurements or insufficient surplus for the base tier,
verify that the gate refuses or revokes the grant. In development mode
`off`, the gate bypasses energy admission and picks the highest configured
tier. This mode does not exercise the switch.

## Opt-in neural turn detection

Fluxibri Voice defaults to half-duplex DSP endpointing (`"dsp"`). Two optional
local CPU adapters (`smart_turn_v3` for pause-triggered German end-of-turn and
`atd_nano` for continuous 320 ms streaming barge-in) can run inside an isolated
workstation sidecar (`voice/turn_worker_process.py`) behind the existing local
voice audio socket. **Zero new network ports** are added, and Powergate
(`:8091`) plus Pi 5 ASR/TTS (`:8085`, `:8086`, `:8185`, `:8186`) stay
unchanged. Both adapters remain opt-in experiments until they pass the offline
German qualification gate below.

### Idempotent setup and offline weight verification

Install the pinned CPU ONNX runtime into `voice/.venv` without downloading any
model files (`HF_HUB_OFFLINE=1` at runtime):

```bash
python3 scripts/setup_voice.py --with-turn-detector
```

Stage the operator-downloaded ONNX model files outside Git under
`~/.fluxibri/models/turn/smart_turn_v3/` or `~/.fluxibri/models/turn/atd_nano/`
together with an optional `sha256.json` or `SHA256SUMS` manifest, then verify
the staged files offline:

```bash
python3 scripts/setup_voice.py --verify-turn-models
```

Missing, truncated, or SHA-256-mismatched files fail closed and fall back
automatically to `"dsp"`.

### Configuration and diagnostics

Enable an adapter under the active profile in `~/.fluxibri/config.json` (keys
are optional; existing configurations stay unchanged on `"dsp"` and
`aec: false`):

```json
{
  "profiles": {
    "household": {
      "voice": {
        "turn_detector": "smart_turn_v3",
        "turn_model_dir": ""
      },
      "audio": {
        "aec": false
      }
    }
  }
}
```

- `profile.voice.turn_detector`: `"dsp"` (default) | `"smart_turn_v3"` |
  `"atd_nano"`. Unknown values are rejected fail-closed.
- `profile.voice.turn_model_dir`: optional override directory; when empty,
  resolves to `~/.fluxibri/models/turn/<backend>/`.
- `profile.audio.aec`: `false` (default, retains `HALOutput` for multi-channel
  USB microphones) | `true` (opt-in macOS `VoiceProcessingIO` acoustic echo
  cancellation). `smart_turn_v3` requires no AEC. `atd_nano` requires
  `aec: true` for live playback barge-in; when `aec` is `false` or
  `VoiceProcessingIO` fails to initialize on the active device, playback falls
  back safely to muted half-duplex / `HALOutput` to prevent self-interruption.
- Per-run overrides: `FLUXIBRI_TURN_DETECTOR`, `FLUXIBRI_TURN_MODEL_DIR`,
  `FLUXIBRI_AUDIO_AEC` (CLI flags `--turn-detector`, `--aec`).

Check bounded, prompt-free `turn.*` events in `voice/voice-server.jsonl` for
backend selection, per-step `latency_ms` (`<200 ms` deadline), actions
(`commit_turn`, `stop_playback`), and fallback reasons. Audio samples and
transcripts are never written to `turn.*` diagnostics. Barge-in cancellation
(`INTERRUPT 0x05`) flushes TTS playback (`Player.clear()`) or aborts active
brain generation (`PiRpcSession.abort()`), never mid-write during durable tool
execution (`note_write`, `work_checkpoint`).

### German qualification gate and 1-step rollback

Before promoting any turn detector beyond opt-in experiment status, run the
offline German benchmark against synthetic and recorded household clips
(complete German questions, mid-sentence verb-final pauses, German
backchannels, and room side-talk/ambient noise):

```bash
python3 scripts/bench_turn_detection.py \
  --backend smart_turn_v3 \
  --model-dir ~/.fluxibri/models/turn/smart_turn_v3
```

The harness writes a content-free `0600` JSON report and checks the promotion
gates: `false_stop_side_talk < 10%`, `false_stop_backchannel < 15%`,
`premature_eot < 5%`, and `step_p95_ms < 200 ms`. All local Apple M2 Pro
latency, RSS, CPU %, watt draw, and German household accuracy numbers remain
OPEN until recorded by this benchmark.

**1-step rollback:** set `"turn_detector": "dsp"` and `"aec": false` in
`~/.fluxibri/config.json` (or remove both keys) and run
`fluxibri service reload`.

## Security

Powergate binds to loopback by default and has no user authentication. Do not
expose it directly to an untrusted network; use a reviewed proxy that owns TLS
and authentication if remote clients need access. Remote model/ASR/TTS workers
may need LAN listeners for cross-host routing; those listeners do not inherit
Powergate's decision and may not implement authentication. Restrict them to a
trusted network with host firewalls, and do not treat a LAN binding as an
energy-control boundary. `BYPASS_TOKEN` is an operator escape hatch: use a long
random value. `make config` and `--check` show only its length. Powergate
consumes the bypass header locally and logs a fingerprint of a voice grant
for correlation. The HTTP listener caps each request body at 32 MiB and
uses a 30-second client socket inactivity timeout.

### Credentials and incident handling

Never put a password, token or private key in a command line, tracked file,
log line or chat message. Prefer an OS/app privacy prompt or stdin pipe for
local administration and ensure prompts do not echo the value. Before and
after any privileged operation inspect the command output for accidental
secret disclosure; if a credential appears in output, logs or shell history,
stop, remove the leaked copy where possible and rotate the credential
immediately. Store operator env files with mode `0600`, keep backups private,
and do not include secrets in benchmark captures, tickets or screenshots.
`request_secret`-style app storage or an OS keychain is preferable to shell
substitution; never rely on `ps`-visible arguments for passwords.

For a dedicated deployment account, verify a fresh key-authenticated SSH
connection before requiring public-key login for that account. Validate the
effective match with `sshd -T -C` and the syntax with `sshd -t`. Keep the
original connection open during reload and verify a second connection
before closing it. Deployments use enrolled SSH host keys.

On December 11, 2026, GitHub Dependabot reported zero open alerts and nine
fixed alerts after the Vite and esbuild updates for the archived Haru web
client. This result covers the repository's tracked dependency alerts.
[Dependency update](https://github.com/mfahsold/fluxibri_core/commit/7263980f8fa87bd9618d2b2493b1fe7ba5ed9ab6)

On December 24, 2026, the two open dependency alerts were addressed:
`workers/apple-text/requirements.txt` pins `transformers==5.25.0` with
`huggingface-hub==2.8.0`, and `rust-gate/` builds Actix Web without unused
default cookie/compression features so `cookie` 0.16.2 is no longer in its
lockfile. See the dependency refresh entry in `docs/decisions.md`.

## Upgrades

1. Before pushing source, run `make verify` and `make doctor-dev`. Before
   updating an installation, run live `make doctor` and check
   `make dev-status` to see whether energy decisions use the development
   override. Schedule restarts between voice sessions.
2. Deploy the tested commit one host at a time. For a profile with a managed
   service, pass `RESTART=1` to its Make target. Give a model time to load
   and confirm the worker answers before proceeding. The second Pi's join
   profile updates its checkout and has no managed service to restart.
   [Remote installation](install.md#remote-hosts-in-one-command-jetson-pi-t14s)
3. Use `python3 scripts/setup.py --install-gate` to refresh the workstation
   gate and session service. The installer preserves the household configuration.
   Compare new example settings with the installed channels. The reference
   T14s CPU and NPU channels use `params.chat_template_kwargs.enable_thinking`
   for their concise default. Requests can opt in to reasoning by passing
   their own template arguments. Match the model and channel before applying
   a profile.
4. Run `make release-audit` to compare each installed commit with the checkout.
   Use `fluxibri fleet` and `make doctor` to check the processes. A completed
   request through the gate checks generation. Record which energy source and
   mode were in effect when interpreting the result.

Keep OS package updates and firmware changes separate from source deploys.
Refresh the vendor repositories, simulate the package transaction, and check
for removals and kernel or bootloader changes. Verify SSH and every configured
worker after a reboot before taking the next device offline. A successful
source deployment records the checkout revision. For optional workers with
their own installer, use their service health check as well.
[Pi speech services](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/pi5/README.md#4-german-asr-pi-asr-on-8086-vosk-big-model)

The Mac MLX worker can advertise its model while loading. The workstation
installer waits for `model_ready: true` from `/health`. Fleet reports an explicit
loading state even if the model list answers. To measure responsiveness,
time the first generation and repeated warm generations separately.

### Isolated session checks

Run `make doctor-dev` for a repeatable development check. It uses the
household journey fixture to run the real Powergate, session service and
Doctor with a simulated plant, a local response fixture and temporary
state. The check confirms a power refusal with zero upstream inference
calls, then admits one request and reads the saved answer back from disk.
Repeat against a new temporary directory for each run. Keep live
`make doctor` for the installed gate and workers.

Give a foreground test daemon its own `FLUXIBRI_STATE_DIR`,
`FLUXIBRI_TASKS_DIR`, `FLUXIBRI_MEMORY` and `NOTES_DIR`. Start
`python3 -m fluxibri.daemon` with an explicit `--socket` and `--config`
for the test. The daemon takes an exclusive state-directory lock before
recovering saved conversations. A socket address by itself selects a
client endpoint. The fixture state directory also holds that daemon's
voice sockets.

## Acceptance evidence

Acceptance evidence has several distinct levels; do not collapse them into a
single green/red status:

| Evidence | What it establishes | What it does not establish |
|---|---|---|
| Automated tests and static checks | The exercised code paths pass in the test environment | Live worker availability, successful generation, or hardware safety |
| Health checks | A process or endpoint answered at check time | Powergate permission, useful output, quality, latency, or energy cost |
| Powergate refusal | Fail-closed policy and refusal handling on that path | Successful inference or full voice acceptance |
| Generation under simulated power | The configured gate, harness and local model produced a result with known test signals | Real plant admission or energy cost |
| Generation with real signals | The model request was admitted under a measured plant state and returned | The worker's individual energy cost without a worker-side measurement |
| Voice session with injected audio | The specific session, ASR, model, and TTS returned audio frames | Physical capture or speaker playback |
| End-to-end voice session | The specific physical microphone-to-speaker path completed | General hardware reliability or acceptance on other hosts |

For interacting clients, exercise successful answers, refusal and retry,
ambiguous or missing inputs, and work interrupted before and after a confirmed
tool step. Check saved artifacts on disk and verify that cited sources support
the requested place and date. Capture the route, tool outcome, and power mode
with the result.

For changes at persistence, provider and extraction boundaries, compare
static findings before and after the edit, review the affected control flow,
and run the failure cases in `make verify-local`. Review recurring findings
again after merge. The regression cases inject an answer commit failure and
check the session record, propagate a typed Powergate refusal through Pi
without a file, and interrupt HTML parsing after it has collected text.
They check the result visible to the client or evidence collector as well
as the error diagnostic.
[Research](https://arxiv.org/html/2603.28592v3#S6)

### Fleet rollout acceptance (2026-12-16)

The reference Mac and four Linux targets were updated. The Ask panel ran
the same 12 cases twice before and after the rollout on the Jetson
Gemma 4 E2B worker. Strict success was 16/24 in both runs. The median
request time moved from 2.16 s to 1.97 s. The file-evidence case preserved
the specific source location in both post-update runs. Arithmetic,
decimal and date formatting, and unwrapped JSON remain regression cases.
[Worker comparison](models.md#fleet-rollout-check-2026-12-16)

The Linux verification ran on each target architecture. The dedicated Pi
uses an archive-only deployment without Git. The install-readiness case
requires a Git checkout to produce its archive and is skipped on that Pi.

In an isolated session store and with the policy enabled against a synthetic
exporter, nighttime voice was refused with `power_insufficient`. The real
ASR, model and speech workers answered the injected week and addition
questions under the Quality and Economy grants in 5.97 s and 3.21 s.
Both returned 48 kHz audio and both amounts were correct. The Economy
reply's wording fell outside the strict test pattern. The probe did not
exercise a physical microphone or speaker.

Image rendering and 3D design were submitted together from a private test
store. The image queue returned a valid 384 × 384 PNG in 18.10 s. The
3D queue returned one source file, a 512 × 512 preview, and a 40 × 30 ×
20 mm GLB in 29.21 s. Repeating the submission reused its ID. The artifact
matched byte for byte while shared, and reads were refused before sharing and
after revocation. A real gate call above the Mac slot returned
`context_window` with HTTP 413. The named Pi route refused a tool request
with `unsupported_capability`. The installed MCP client negotiated the
protocol and listed its three tools. ACP returned a live answer, and a
local map lookup passed.

### Check a voice transcript against the spoken reply

On a test voice socket, use known 48 kHz mono float32 input and check the
transcript and answer separately. This example uses a recording that says
“Auf dem Zettel steht die Zahl siebenundvierzig. Welche Zahl steht dort?”

```bash
python3 scripts/voice_probe.py --socket /tmp/voice.sock --turn /tmp/label.f32 \
  --out /tmp/label-reply.wav --transcript-contains siebenundvierzig \
  --answer-matches '(?:Auf dem Zettel steht (?:die Zahl )?)?(?:47|siebenundvierzig)[.!]?'
```

The probe keeps the WAV when a text check fails. The pattern checks the
entire answer, so repeating the expected word inside a clarification fails
this case. Pair this case with a question about a label whose
contents were omitted and check that the reply asks for the missing detail.

On December 14, 2026, Pi Vosk, Jetson Gemma 4 E2B and Pi TTS returned audio
and released the grant for all three injected turns under simulated
surplus. The transcript contained the correct number and object, but the
two replies asked for more information. The week-length control passed.
Prompt and model comparisons still produced wrong or contradictory
answers on the supplied details.

### Simulated policy replay

On December 14, 2026, an isolated Powergate ran with
`POWERGATE_MODE=on`, a synthetic exporter, and a deterministic text worker.
At night, it refused interactive text and voice, and a separate scheduler
invocation left the test job pending. Partial surplus allowed interactive
text and kept background work waiting. Full surplus granted a voice lease
that released cleanly, and the task produced one result across two
scheduler invocations. After the exporter failed and its sample aged out,
both text job classes returned HTTP 503 with their configured
`Retry-After` values of 199 and 1,800 seconds. No refused request reached
the test worker.

The reference operator reports successful day-to-day Voice use. The replay
measured policy decisions and queue behavior using an isolated task directory.

### Long dossier recovery check

On macOS, Pi 1.9.0 read a public IANA page through the normal Ask tool path.
An isolated Powergate used synthetic plant readings and a deterministic
streaming worker. The plant refused inference after the first of 15 sections.
After terminating and restarting the session service, Ask resumed with
section 2 and neither fetched the page again nor repeated a section. It
published a single Markdown note with 2,297 words including headings.
A second resume returned the same note with no generation requests.

On the T14s CPU route, Qwen4-35B-A3B UD-IQ2_XS on llama.cpp
`b13146-ade310008` wrote a separate German dossier through Pi and the
development gate. Four 110-second turns
retained eight of 15 sections. The session state was then loaded by another
isolated session service, and an extended turn completed the same work.
The single note contained 2,338 body words and retained the first eight
sections verbatim. This run exercised generation and recovery under
development-mode admission.

In a separate acceptance replay with Qwen4-35B-A3B on the T14s CPU,
simulated surplus paid for the first two sections of a 500-word dossier.
The next request was refused after a simulated power drop. After the
surplus returned, the same work item published one note with 540 body words
and preserved the first two sections verbatim.

A second Qwen replay requested 2,000 words. The simulated power drop
stopped dispatch after two confirmed sections. A later turn reached 12 of
15 sections before its 310-second deadline. A new isolated session service
loaded that checkpoint and completed the same work ID in one more turn.
It published one note with 2,155 body words and preserved all 12 previously
confirmed sections verbatim.

### Staged macOS installation check

On the reference Mac, an isolated staging tree with separate LaunchAgent
labels and ports exercised two installs and an uninstall. The AppKit bundle
built and launched, and the staged shell profile exposed `fluxibri` from
outside the checkout. The native socket client read status and streamed an
Ask request through the session service, Powergate and a synthetic worker.
The saved conversation survived uninstall, along with the configuration
and unrelated launcher files. A separate native socket check used Pi 1.9.0
for inference through Powergate and a synthetic worker, and recovered the
answer from conversation history.

A second staging run exercised a fresh core installation and an upgrade
from the tagged 0.0.2 bundle to a development checkout reporting 0.0.3.
The older bundle and setup files were staged with its services stopped.
Each used separate LaunchAgent labels, a meter fixture and its own
state directory. The CLI, signed AppKit bundle and session API reported the
same version. Reinstallation kept a saved conversation, the note fixture and
both configuration files. Uninstall removed the staged app and launcher
while retaining those records and unrelated shell text. This run used the
reference Mac and a synthetic exporter.

The 0.0.2 release also passed in two clean Apple Silicon VMs. The checks
covered fresh install, upgrade from 0.0.1, repeat install, version agreement,
a fresh simulated plant reading and uninstall with data preservation. The
physical microphone, speaker and model download remain installation checks.
[Release run](https://github.com/mfahsold/fluxibri_core/actions/runs/49287042278)

### Compare an energy-aware run with a fixed schedule

Use the same workers, models, request set and deadlines in both runs. First
verify that `make check-exporter URL=…` reads the real plant, and that
`fluxibri status` reports normal operation. Take cumulative readings at
the grid meter and at the workers' supply before and after each observation
window. Include idle time, model startup and failed attempts. Record the
solar exposure and battery change so that differences in household conditions
are visible when comparing the runs.

For the reference run, submit the queued jobs at a fixed midday time. In the
other run, check for admission from the time each job arrives and recheck
after the suggested wait until its deadline. Keep Powergate's metered
admission active in both runs. Record accepted and completed jobs, missed
deadlines, time to result, grid import and worker Wh per completed job. A
policy replay with simulated readings can exercise the refusal and recovery
paths. Use meter readings for conclusions about electricity use. Run the
interruption scenario separately on an isolated worker, then check the
confirmed source and that resuming the job yields exactly one note.

The [automated user journeys](user-journey.md#coverage-today) run with
`make test-session` and exercise named product outcomes using simulated power
and scripted responses. For model comparisons, `verification/task_panel.json`
drives the actual Ask/Pi path with isolated notes and no household memory.
It includes a household invoice with competing dates, a battery charging
calculation for a solar operator and a JSON response for a local script.

```bash
python3 scripts/task_panel.py --model worker-a:model-a --model worker-b:model-b --repeat 3
```

The runner takes the served model and answer from Ask's structured receipt.
It reports the trial number, served model, elapsed time and outcome as JSON
lines. Each trial starts with fresh notes. Use `--show-answer` to inspect
answer excerpts when diagnosing a failure. Omit `--model` to exercise
automatic routing. To repeat a single result, pass its identifier, for example
`python3 scripts/task_panel.py --case source-selection`. That case asks
which of two dated excerpts supports a museum closure. A passing response
names the closure and cites the matching year. The check accepts common
wording for the same status and rejects the other year's source.
The draft-only case checks for Friday and the southern entrance in the
answer and verifies that the notes directory still contains only its fixture.

The `findings` field reports content, delivery format and persisted effects
separately. For example, correct fields inside a Markdown code fence pass the
content check and fail the raw JSON format check. Gate refusals and Ask
execution failures have their own fields. A strict pass requires an empty
`findings` object. Use `--prompts-dir PATH` to evaluate a temporary prompt
directory while keeping the usual fallback for files absent from that directory.

`--case invoice-file-evidence` checks a real local CSV with competing dates.
It scores the deadline and the reported row independently. An isolated
sessiond and Powergate run with simulated PV, Pi and the pinned Rust
converter repeated the same PDF reference after a daemon restart. Its
scripted worker used page 2 for both the date and amount. Replacing the
source caused `document_changed` before another inference request.
In a single live trial with an explicit request for only the date and its
location, Jetson Gemma 4 E2B and CPU Qwen4-35B-A3B on ThinkPad T14s both
reported `18.12.2026` and row 4. End-to-end times were 4.51 s and 26.65 s.
An earlier, looser phrasing produced a timeout on Qwen at 45 s. In a retry
with a longer deadline it supplied the correct date with extra dates and
citations. These inference trials used development mode and synthetic files.

A local-clock pilot used three paraphrases asking for the time, one
capability question and one definition. Gemma 4 E2B answered one of the
three time questions with the older rule set and none with automatic tool
choice alone. With the clock reading in turn context it used the right
time in all three and kept it out of the other two answers. A subsequent
normal Ask run confirmed three matching live clock readings.

A forced-versus-automatic search trial used the same authorization in both
arms, disabled the generic `web_search` demand in the candidate, and supplied
a scripted source with a known closing time. The cases covered two phrasings
of the same research question, a capability question, a missing location
and private note recall. On Jetson Gemma 4 E2B, both arms passed four of four
text research attempts across two rounds. Each Voice arm passed three of
four research attempts, with the missed paraphrase occurring in different
rounds. The forced arm searched on the capability question in both Ask
runs. Automatic selection made no such request. The T14s Qwen4-35B-A3B
research trials hit deadlines or worker capacity limits before yielding a
usable answer. The current search demand stays in place. These trials used
the development gate and Voice transcripts fed directly to the answer
stage. The scores cover tool activity and answers against the fixture.

A separate local test ran Pi with a scripted model. After a private note
read, the next request omitted public tools. After a session restart, a
private note result and an injected private document excerpt both kept
public tools closed. Pi refused a proposed search before it reached Python's
tool bridge. `make verify-lean` checks the authorization predicate against
640 Python cases, including closed scopes, unavailable tools and invalid
arguments. The state transition proof covers every subsequent accepted
action once a private result enters the context.

A local Jetson run sent four search queries to a scripted search provider.
It used January 2027 for a request about the next year from December 31,
2026, retained a requested historical year and a full calendar date, and
left a Python query undated. The provider stub recorded the actual tool
inputs. CPU Qwen4-35B-A3B on the ThinkPad T14s also sent January 2027 for
the year-boundary question. Its complete turn under the same test protocol
took 49.28 s. These trials measure query formulation and request binding.

On December 14, 2026, Pi 1.9.0 ran two independent trials per case through
an isolated Powergate with simulated surplus. Gemma 4 E2B QAT on Jetson
Orin Nano Super (`gemma4-e2b`, catalog pack UD-Q4_K_XL) passed 2/2 on the
invoice date, 0/2 on the surplus calculation and 0/2 on raw JSON. In a separate
diagnostic trial it returned 170 W, the figure before the 100 W reserve, and
wrapped otherwise correct JSON in a Markdown fence. On the ThinkPad T14s,
Qwen4-35B-A3B UD-IQ2_XS passed 2/2, 2/2 and 1/2 respectively. The raw JSON
case requires text a client can parse directly. These runs measure the three
specified tasks with synthetic inputs. [Model catalog](models.md#catalog)

On December 16, 2026, a GEPA 0.1.4 pilot optimized only the shared answer
prompt. Local Qwen on the ThinkPad proposed three variants. Jetson Gemma
evaluated them through Ask and Pi on four tuning cases and three validation
cases as the evaluation sets. No proposal improved its sampled comparison,
so the existing prompt stayed in use. The baseline passed none of the three
strict validation cases and none of four separate holdout cases. A second
paired experiment across six tasks with the existing prompt yielded two
strict passes on Jetson Gemma and five on ThinkPad Qwen. Both wrapped
otherwise correct JSON in Markdown. These were one-trial synthetic tests
with the energy bypass enabled. No electrical measurement was taken.
[GEPA version](https://pypi.org/project/gepa/0.1.4/)

For two Pi workers, put the same model and serving settings behind Powergate.
Compare one worker with both workers receiving independent requests. Keep the
job arrivals, concurrency, and deadlines fixed. Count successful jobs per
hour and meter both worker supplies for Wh per successful job.

For an overlay comparison, run the base model and overlay on the same backend
with the same settings. Train only on approved examples and keep these
evaluation prompts out of the training data. Meter the energy for producing
examples and training separately from the inference runs.

### Qualifying models and routing changes

Run the published task panel while developing. Reserve an independent panel
with the same case schema and different tasks for qualification. Compare
one installed baseline and one candidate through the same gate.

```bash
python3 scripts/task_panel.py --paired --model worker-a:model-a --model worker-b:model-b --panel held-out.json --repeat 3
make verify-lean
```

For the bounded capability checks, discover candidates from the gate's
`/channels` inventory by role/capability instead of hardcoding host or model
names. New nodes and replacement models appear automatically; no automatic
promotion happens:

```bash
python3 scripts/benchmark_placement.py --capability text --discover
python3 scripts/benchmark_placement.py --capability text --pairs 2 \
  --record ~/.fluxibri/telemetry/benchmarks.jsonl
python3 scripts/benchmark_placement.py --capability vision \
  --record ~/.fluxibri/telemetry/benchmarks.jsonl
```

The optional `--record` file stays outside Git (mode 0600), carries timestamps,
role, candidate, pass/fail and latency/token observations, and never stores
prompts or answers. Treat new models as candidates: run the same panel against
the incumbent and candidate, require no task regression, and record
host/runtime, memory/draw/energy evidence before an explicit operator
promotion. Gate logs plus `scripts/stats.py` remain the continuous production
telemetry layer.

#### Live benchmark, routing, and safe local Mac swap (`fluxibri models`)

For routine side-by-side benchmarking, Powergate routing updates, and local
Mac worker swaps (also available in `Fluxibri.app` under **More ▾ → Settings →
Models & Benchmarks…**), use the unified `fluxibri models` workflow:

```bash
# Passive inventory (reads /channels and local verified packs; never wakes workers)
fluxibri models list

# Standardized benchmark routed through Powergate (separates cold-start vs warm)
fluxibri models bench --route text:model-a --route edge:model-b --profile quick --compare-thinking

# Rank recorded candidates (~/.fluxibri/telemetry/benchmarks.jsonl) and preview pool aliases
fluxibri models rank --profile swarm
fluxibri models rank --emit-pools

# Validate, back up (~/.fluxibri/powergate.env.bak), and apply tier routing when gate is idle
fluxibri models route --small edge:model-b --large text:model-a --apply

# Unload an idle local Mac worker or swap an already-downloaded local pack (offline only)
fluxibri models unload vision
fluxibri models swap vision org/cached-mlx-pack --max-kv-size 8192 --update-gate --confirm

# Roll back the last powergate.env or local Mac worker LaunchAgent backup
fluxibri models rollback vision --confirm
fluxibri models rollback gate --confirm
```

Operational boundaries:

- **Powergate stays the single authority:** `fluxibri models bench` routes
  every trial through `POST /v1/chat/completions` on Powergate and stops with
  an explicit refusal on `503`/`429` verdicts.
- **16 GB Mac ceiling:** benchmarking multiple local Mac workers or swapping a
  local pack unloads heavy local peers (`:8090`, `:8094`, `:8095`, `:8096`,
  `:8099`) via loopback `POST /_fluxibri/unload` first and aborts on `409 busy`.
- **Offline packs only:** `swap` verifies real weight files (`.gguf` magic or
  `.safetensors`) and rejects metadata-only Hugging Face cache stubs without
  downloading anything.
- **Remote Linux nodes stay behind SSH deployment scripts:** weight updates
  and systemd changes on remote nodes remain explicit operations via
  `fluxibri nodes deploy --device <name> --restart` (`scripts/install_remote.sh`)
  or `scripts/promote_unsloth_artifact.py`.
- **Ledger reset note:** applying `powergate.env` changes restarts Powergate,
  which resets its in-memory daily background Wh ledger.

Each pair uses the same case and trial, and model order alternates. The
summary shows paired regressions and improvements by case, matched latency
for pairs that both passed, and elapsed seconds per successful task including
failed attempts. The regression bound covers cases the baseline passed at
least once, counting repeats of one prompt as one case. The bound assumes
independent, representative case groups, so use
separate groups for variations of the same underlying task. Record admissions
and refusals alongside model outcomes. Measure joules per success with a
meter and report the worker, artifact digest, quantization, runtime version,
settings and concurrency. Keep simulated power separate from metered energy.

SelfForge-35B is a candidate for the coding panel on a local worker with
measured memory headroom. Its model card names Qwen4-35B-A3B as the base.
The verified revision contains a 36.1 GB Q4_K_M GGUF and an 889 MB adapter.
Start with the unmodified base and the pinned overlay or merged artifact,
using the same execution backend and precision. Comparing that GGUF with an
IQ2 base would qualify the packs as a whole. Check
numerical correctness before measuring speedup. Keep overlays that regress
out of the catalog's recommended configurations. Training and its energy
cost are a separate offline experiment. [Pinned model revision](https://huggingface.co/joshuaswarren/SelfForge-35B/tree/7bad7ad6fdcc9b4e78c652d69016644efc3ee17d)

### Compare split and single-model work

Run the swarm panel against an isolated Powergate in enabled mode. Set its
exporter to a simulated plant for controlled admission tests. The workers
can be either deterministic test workers or real models. Use explicit
registered model names and distinct physical host groups for the two
branches. A real model run needs an available slot on each worker.

```bash
python3 scripts/swarm_panel.py --url http://127.0.0.1:18091 \
  --baseline text:primary-model --worker text:primary-model \
  --worker edge:second-model --repeat 3 --same-model-control --code-join
make verify-lean
```

The single request establishes a quality and elapsed-time baseline. The
serial split and parallel split use the same prompts, model assignments
and join. The optional same-model control runs the split on the baseline
alone. A join runs after both branch answers pass the checks. The panel
also runs independent tasks as a throughput control. Its JSON Lines output
contains route receipts and timings. A latency comparison pairs successful
runs of the same case. Inspect quality counts for all runs. The panel
records a failed check even if the worker returned HTTP 200.

For routing comparisons, prepare a private JSON array of labelled cases
that were kept out of prompt tuning. Each entry has an `id`, a `group`,
two `sources`, and an `expected` result. Each source has `text` and an
`expected` object with `issuer`, `receipt_id`, `amount_cents`, `currency`
and `due` in ISO format. The final reference has `total_cents`, `currency`,
`first_due` and the ordered `first_receipts` list. Use the same group for
related cases so repeats and close variations do not count as independent
evidence. The code join uses the production quote and receipt validator.

```bash
python3 scripts/swarm_panel.py --url http://127.0.0.1:18091 \
  --baseline text:primary-model --worker text:primary-model \
  --worker edge:second-model --held-out receipts.local.json --deadline 20
```

In the held-out mode the panel includes the code join and reports both
correctness and correctness by the whole-task deadline. It counts every
attempt in total seconds and checks the group's worst run for the Wilson
upper failure bound. Even with zero failures, the default 10% bound
requires at least 35 independent groups. Results do not alter any route.

For physical energy, add `--supply-meter counter.local.json` with a
local meter writer that atomically publishes
`meter_id`, `boundary`, `sampled_at_unix_s` and cumulative `joules_total`.
Give the boundary a name that describes the complete participating
supply, including the coordinator. Keep unrelated work idle. Use
`--meter-max-age` for the export cadence and `--meter-settle` to include
measured post-request draw. Each arm gets its own fresh meter window.
Missing or reset readings leave the arm's overall energy unavailable.
Joules per on-time success include failed attempts when all their
measurement windows are valid. Keep warm and cold runs labelled separately.

Two newly labelled household cases ran on December 16, 2026 with Jetson
Gemma 4 E2B GGUF and T14s Qwen4-35B-A3B UD-IQ2_XS. The isolated gate was
enabled with 1,500 W simulated PV, 100 W load and 55% battery state. The
deadline was 20 s and each request had a 384-token cap. The Jetson served
the single request, first branch and model join. The T14s served the
second branch. The median covers both attempts in each arm of the rerun
with the stricter receipt validator and resident models.

| Arm | Correct | Correct by 20 s | Median elapsed |
|---|---:|---:|---:|
| Jetson single request | 0/2 | 0/2 | 2.29 s |
| Serial split and model join | 2/2 | 2/2 | 18.94 s |
| Parallel split and model join | 2/2 | 2/2 | 14.28 s |
| Parallel split and code join | 2/2 | 2/2 | 12.22 s |

The [synthetic cases](https://github.com/mfahsold/fluxibri_core/blob/main/verification/receipt_panel.json)
are in `verification/receipt_panel.json`. To reproduce this sample, use
the case file with `--repeat 1 --max-tokens 384 --timeout 25 --deadline 20`.
The Jetson ran build `b1-8d0323c` and the T14s build
`b13146-ade310008`, both with thinking disabled and one slot.
The isolated policy used 100/400/900 W tier floors and 256/512/1024-token
caps. Use separate, unpublished cases for later routing qualification.

The code join used two requests per case and saved 2.06 s at the median
compared with the parallel model join. The initial serial arm ran in
23.99 s at the median, and both of its attempts missed the same deadline.
Two independent cases give a
65.8% Wilson upper failure bound even when both pass. Supply energy was
unmeasured and the routing threshold was unmet.

On December 16, 2026, Jetson Gemma 4 E2B and T14s LFM3 1.7B ran three
matched trials per fixture under an isolated Powergate with simulated PV.
Gemma handled the single request and the join. Splitting the inventory
task passed three of three in both split arms. The single request passed
zero of three. For invoices, all arms passed and the median elapsed times
were 1.46 s for one request, 6.19 s for the serial split and 4.88 s for the
parallel split. The two independent tasks took a median 3.63 s serially and
2.76 s in parallel. These results cover the specified fixture tasks and
installed models.

A second inventory panel added the same-model control. That control passed
three of three on the Jetson in a median 1.89 s. The parallel split passed
three of three in 3.79 s. Multiplying the configured draw by each stage's
elapsed time and summing gave median estimates of 37.9 J and 73.2 J. Those
values describe the request intervals under the configured estimates.
They exclude an independent measurement of idle and input-supply energy.

A dedicated Pi 5 then supplied the second branch using Qwen4-35B-A3B-M,
Tarkh 2.1.4 with speculation disabled, four threads and a 4,096-token
context. Jetson Gemma 4 E2B remained the baseline and model join. In two
trials per fixture under simulated PV, each inventory split passed and
the single request missed both. Median time was 2.05 s for Pi plus Jetson
in parallel and 1.88 s for the split on the Jetson alone. For receipts the
single worker passed twice in a median 1.46 s and the cross-device parallel
split passed twice in 7.35 s. Independent pairs returned both codes in all
trials and took 2.46 s in parallel and 2.34 s serially. Network, worker and
join costs are included in these elapsed times. A separate supply meter is
needed to compare energy consumption.

A follow-up alternated the same Pi and Jetson branches with model and
local-code joins. Both joins passed twice on each fixture. For inventory,
median elapsed time was 3.22 s with a model join and 1.17 s with local
code. For receipts it was 7.32 s and 3.80 s respectively. The code join
made two model requests per task instead of three. It applied an explicit
operation to validated branch fields. These figures cover two trials per
join and fixture, with simulated solar and no supply meter.

The swarm Lean model and the Python simulator use integer cost estimates. A
concurrent reservation must fit the configured slots and cost budget.
Settlement accounts for a failed stage, and the final join needs every
branch to succeed. The parity check exercises simulated transitions.
Live Powergate still makes each request's admission decision. Report
observed response times separately from estimated costs and meter readings.
The receipt proof separately covers preservation of accepted inputs,
dispatch generations and publication prerequisites. The runtime
acceptance also covers a cloud after the first receipt, a process failure,
and recovery of a published result whose task file had yet to move.

For worker qualification, add a supply meter and repeat the same task set
with cold starts, warm bursts and long idle periods. Compare correct tasks
per observation window, total energy per successful task, and time to the
final result. The duration of a split task includes the slowest parallel
branch and the join. Energy accounting includes every participating worker.
[Parallel function calling](https://proceedings.mlr.press/v235/kim24y.html) ·
[Long-document splitting](https://aclanthology.org/2025.acl-long.1341/)

### Qualifying memory retrieval

Run the same synthetic household records through the previous recall path
and the current one. The panel covers archived detail, duplicate digests,
the user's original wording, corrections before and after a date, an
earlier answer based on memory, and an oversized record followed by a
shorter match.

```bash
python3 scripts/memory_panel.py --timing 100
make verify-lean
```

The December 15, 2026 run on the reference Mac yielded 13 of 13 passes for
the current selector and 5 of 13 for the previous selector. All five previous
passes were retained. With 100 warm runs per case and selector, median
retrieval times were about 0.10 ms and 0.04 ms respectively. The panel measures
retrieval on fixed synthetic records. Use a held-out task panel with real
local inference to assess how well answers use the returned evidence.

A local acceptance run against Gemma 4 E2B returned the older fixture value
for a dated Ask query and the corrected value for its current follow-up.
Managed Voice returned a corrected fact from injected German audio. An
isolated scheduler run saved one result with the corrected location. All
three runs used temporary stores and the gate's development bypass.

Lean proves that the packer stays within the count and estimated input
budget, selects only available records, and skips oversized records. It
also proves the cutoff behavior for valid, retired and undated facts. The
Python comparison covers 6,655 ordered packing cases and 288 validity
cases. This run used Lean 4.28.0. Use `LEAN=/path/to/lean` with the make
target when the executable is outside `PATH`. The estimate uses rendered
characters before conversion to a context allocation.

### Compare context budgets against a worker

The opt-in context panel compares the harness's four-character estimate
with the worker's token count for complete text prompts. The fixed cases
cover a short document follow-up, two invoices with dense appendices, and
a dossier section. Both arms try the same evidence in the same order. The
exact arm skips any whole passage that would take the assembled prompt
over the allowance. It preserves the question, system message and room
reserved for the answer. The report lists retained passages, any missing
required reference, measured headroom and median packing time including
worker requests.

```bash
python3 scripts/context_panel.py \
  --port 8090 --model mlx-community/gemma-4-12B-it-4bit \
  --window 8192 --answer-tokens 512 --repeats 21
```

Set `--window` to the context allowance for one slot and `--answer-tokens`
to the completion allowance you want to test. Use the model ID of the
running worker. The script calls `/v1/responses/input_tokens` on loopback.
For a remote worker, run the script on that device or use a loopback SSH
forward. The panel sends synthetic text and exercises only token counting.
It reports an error if the worker lacks that endpoint or returns an invalid
count. It is an experiment outside live Ask, Voice and Powergate routing.
[Measured results](models.md#worker-counted-context-budgets)

To enforce the budget on a deployed text channel, set `context_window` to
the qualified window of **one slot** and `context_counter` to `chat` for
`/v1/chat/completions/input_tokens` or `responses` for
`/v1/responses/input_tokens`. Confirm that the counter and generation use
the same prompt template. A channel can declare `context_margin_tokens`
for tokens added during generation that its counter omits.

The check applies to tool-free text chat. Once Powergate grants and reserves
a worker, it counts the assembled prompt before forwarding it. An overflow
can trigger one fresh placement within the qualified model pool. Each worker
counts the request with its own template. An unresolved overflow returns
HTTP 413 with `context_window`. A failed count returns HTTP 503 with
`context_unavailable`; when an `on_demand` channel only timed out while its
proxy was still loading the model, the gate returns HTTP 503 with
`model_loading`, `loading: true`, `retry_after_s: 5`, `Retry-After: 5` and
the `X-Fluxibri-Error-Type`/`X-Fluxibri-Error-Code` headers instead. That
loading response is neutral for the circuit breaker and never forwards the
request or counts as a worker failure. Clients retry it within a bounded
window (90 s in the shipped harnesses) and display that the local model is
starting. These decisions include the worker's actual completion allowance
and leave any confirmed dossier section saved. Resize the worker
first and verify its slot settings and a prompt above the old window before
raising the channel's declared window.

On the Mac, the LaunchAgent installer reads `MLX_MAX_KV_SIZE` and preserves
the installed value on later runs when that variable is unset. It also
preserves `PREFILL_STEP_SIZE`, which defaults to 512 tokens for the
reference MLX-VLM 0.8.5 worker. Update the
gate's text channel window to match the qualified worker setting.

Begin decision-model evaluation with the deterministic plan, fixed-model
baselines and a compact classifier learning from paired outcomes. Use task
features, the explicit tools, the known context length and measurements of
the deployed packs. Group data by task family and keep model configurations
fixed within a comparison. Score a proposed choice against the paired panel
before it enters live routing. Require the candidate to meet the agreed
quality limit, then compare measured joules per successful task and latency.
Missing or out-of-scope evidence returns control to the existing plan. Any
live recommendation stays within task and plant eligibility. [RouteLLM](https://arxiv.org/abs/2406.18665) · [LLMRouterBench](https://aclanthology.org/2026.findings-acl.1881/)

For context changes, replay explicit model switches on the same conversation
and compare an empty handoff with the bounded text handoff. Score recovery
of exact facts, conflicting dates, file references and confirmed work. Record
prompt tokens from each serving runtime and time to first answer. Test larger
windows on the same worker as a separate variable. Compression is a useful
candidate when measurements show lost information or costly prefill. Require
it to preserve the same receipts before introducing a model to compress them.
Cross-model KV translation is experimental and needs backend and model-pair
validation. [ACON](https://proceedings.mlr.press/v306/kang26b.html) · [Cross-model KV sharing](https://arxiv.org/abs/2608.30963)

Live host inventories, household measurements, service identities, private
network topology, and per-session observations belong in local operator records,
not this public runbook. When publishing a benchmark, include only the
reproducible host/model/runtime tuple and measurements needed to interpret it;
remove usernames, private addresses, host paths, energy-system readings, and
unrelated service or availability details. Date any evidence that can go stale.

No inference should be run directly against a worker when that would bypass
Powergate. If a gate refuses, treat that as the scheduling result; do not switch
to development mode or another endpoint to claim acceptance.

## Verify the workspace clients locally

`fluxibri status --json` prints the compact workspace status. Run
`make verify-native` for the shared Rust socket transport and MCP protocol.
`fluxibri acp --check` validates the ACP configuration without sending an
inference request. [ACP and MCP setup](harness-acp-bridge.md)

On macOS, run the native layout check to exercise AppKit controls and long
messages on the main thread. It checks the composer with an attachment, the
Voice controls, per-bubble Copy and Share actions, the workspace tabs, Photo
Booth, and 3D status.
It also checks scrolling in the 320-point compact workspace. An optional
output directory saves light and dark screenshots with sample text.

```bash
cargo run --locked --manifest-path app/Cargo.toml -- --check-layout
```

The layout check covers compact and full-height windows with light and
dark AppKit appearances. It checks idle and active voice, short and long
questions, saved memory scope and retry, the two-receipt composer, long
notices, inline Photo Booth, sources before map excerpts, 3D task actions
and Network Settings. Pass a local output directory after `--check-layout`
to capture the fixture views.

In a logged-in Mac session, the typing check opens the workspace and sends
a character to its AppKit field editor. It also checks focus, movement and
closing for the independent workspace and settings windows, with the Ask
draft retained on reopening. It uses no clipboard or model request.

```bash
cargo run --locked --manifest-path app/Cargo.toml -- --check-typing
cargo run --locked --manifest-path app/Cargo.toml -- --check-typing photo
```

On an Apple M2 Pro, an isolated session service held 100 synthetic completed
conversations, the normal retention limit. Each had a 253-character question,
a 1,188-character answer and one recorded turn. Power replies came from a fixed fixture. After 20
warm-up rounds, 120 alternating socket calls per variant measured the
newline-delimited reply and local round-trip latency, including JSON parsing.

| Request | Reply bytes | Median | p95 |
|---|---:|---:|---:|
| Original `status.get` | 203,401 | 2.28 ms | 2.54 ms |
| Mac app `workspace.status` | 334 | 0.32 ms | 0.46 ms |
| Terminal dashboard with ten recent rows and queue counts | 2,993 | 0.49 ms | 0.63 ms |

These are local status measurements. Meter I/O, model inference, and native
view rendering were outside the timed interval.

## Run local 3D maps

Install the platform binary for Tachyon v0.2.1 using the release's
`SHA256SUMS`. Provision a regional index and a geometry pack offline before
pointing Fluxibri at them. The lookup and map render then use local data.
[Tachyon release](https://github.com/marselnenaj/tachyon/releases/tag/v0.2.1)

For the Hamburg centre test, the dated Geofabrik OSM extract was
`hamburg-261214.osm.pbf`. The setup examples below assume the binary and PBF
are in the current working directory. Supply the PBF and a local destination
for the geometry builder. Set the bounds to the region you want on screen.
The Python build dependencies are used for that conversion. Fluxibri's
runtime opens the resulting GeoJSON directly.
[Hamburg extract and licence](https://download.geofabrik.de/europe/germany/hamburg.html)

```bash
./tachyon build --pbf hamburg-261214.osm.pbf --cc de --out shards
uv run --script scripts/prepare_map_data.py hamburg-261214.osm.pbf hamburg-centre.geojson \
  --bbox 9.980 53.543 10.014 53.563
./tachyon serve --data shards --listen 127.0.0.1:8789 --workers 2 --io-workers 2
```

Add a `maps` object at the top level of the workstation's `config.json`.
Use the absolute path where you installed the pack.

```json
{
  "maps": {
    "geocoder_url": "http://127.0.0.1:8789",
    "geometry": "/opt/fluxibri/maps/hamburg-centre.geojson"
  }
}
```

Run `fluxibri service reload`, then `fluxibri map --json "Rathausmarkt Hamburg"`
to check the configured data. The Mac app opens the same scene from `/map`
in Ask. The reference pilot pack is 2.83 MB. Geocoding and building the
640-metre-square Rathausmarkt–Jungfernstieg scene took about 125 ms on one
Mac test run, before AppKit drew it. Most heights in that excerpt are
estimated. [OpenStreetMap attribution](https://www.openstreetmap.org/copyright)

## Run the optional Mac image worker

Install the optional Python environment and pin the local 4-bit MLX pack.
The worker loads the saved pack offline and uses one MFLUX process per render.

```bash
uv venv --python 3.12 workers/apple-image/.venv
uv pip install --python workers/apple-image/.venv/bin/python 'mflux==0.24.0'
workers/apple-image/.venv/bin/hf download mflux-community/flux2-klein-4b-mflux-q4 \
  --revision 794cd159538149ad9830848508c31f0ea7088e58 --local-dir models/flux2-klein-4b-q4
bash deploy/hosts/workstation/start-image.sh
```

Merge an `image` entry into the operator's existing `CHANNELS_JSON` and
reload Powergate. The example uses a simulated draw of 50 W. Use the
measured board draw for real admission. The worker's timeout must fit within
the channel timeout. The documented launcher uses a 585-second worker limit
and the 600-second channel below.

```json
{"image":{"base":"http://127.0.0.1:8094/v1","capability":"image","models":["flux2-klein-4b"],"draw_w":50,"max_inflight":1,"timeout_s":600}}
```

Build the Mac client with `make app`, then send `/cheese` in Ask or open
`fluxibri photo` in the terminal. Use `fluxibri photo --preview FILE` to
confirm the media bridge is available without a camera or image worker.
The session service accepts up to eight image requests including the current
render. It holds a waiting request for up to one hour. The four most recent
outcomes remain available for up to ten minutes while the service runs. Save
the finished composition from the client before closing the booth.
If the session service reports `unknown method image.render`, update the
checkout and run `fluxibri service restart` before retrying. For worker
availability, check that Powergate's `/healthz` reports `"image": true`
and the local image worker's `/v1/models` lists `flux2-klein-4b`.

API clients can post JSON with `prompt`, `width` and `height` to
`/v1/images/generations`. `/v1/images/edits` takes the same fields and one
base64 reference in `image`. Both accept an optional `seed`, `steps`,
`guidance`, and `preset: "pxltshirt-print"` (shared print art direction,
`#E0B400` background/dehalo defaults, and prompt-lettering/frame warnings);
`/v1/images/edits` also accepts `background`, `include_soft_matte` and
`isolate_reference`, returning additive `layers.cutout` / `layers.soft_matte`
when keying succeeds. The launcher exposes `FLUXIBRI_IMAGE_STEPS`,
`FLUXIBRI_IMAGE_LOW_RAM`, `FLUXIBRI_IMAGE_RENDER_EDGE`,
`FLUXIBRI_IMAGE_MAX_REFERENCE_EDGE`, and `FLUXIBRI_IMAGE_TIMEOUT`. Results
are PNG bytes in `data[0].b64_json`. The worker image side is limited to
4096 px (launcher default 4096, configurable in `start-image.sh`).
Photo Booth uses a 1536-pixel render and scales the output during local
composition. Run the first tests on synthetic power before qualifying a
metered setup. Pixel-art workers also accept `/_fluxibri/unload` on their
on-demand proxy (POST; 200 when idle, 409 when work is active) so Stage 3 can
evict idle vision/FLUX backends before a large render; see
[pixel-art pipeline](pixelart-pipeline.md#2-pixel-art-worker-and-cutout-layer-contract). [Pinned model pack](https://huggingface.co/mflux-community/flux2-klein-4b-mflux-q4)

For the T-shirt workflow, the service's `system.capabilities` response
includes `photo_print`. The print needs one gated multimodal design request
followed by one queued image edit. Before ordering a print, inspect the
separate light- or dark-garment preview and check the printer's requirements.
The exported sRGB PNG has transparent margins and 300 dpi metadata. The
illustration starts at the configured image worker's resolution.
[Photo Booth controls](guide.md#photo-booth-on-the-mac)

## Fleet runtime map after the Unsloth Core migration

| Node / lane | Serving runtime | Model artifact |
|---|---|---|
| Mac unified text + vision `:8090` | Unsloth Core MLX (`workers/unsloth-text/server.py`) behind `on_demand.py` | `mlx-community/gemma-4-12B-it-4bit` |
| Mac optional text pilot `:8099` | Unsloth Core MLX (same worker, small model) | `mlx-community/Llama-3.2-1B-Instruct-4bit` |
| Mac image / pixel-art / smoltalk | MFLUX / XPixel / llama.cpp specialist workers | existing local packs (Unsloth training can export LoRA/GGUF for text) |
| Jetson Orin Nano `:8080` | CUDA `llama-server` behind `on_demand.py` | Unsloth Dynamic QAT GGUF `gemma-4-E2B-it-qat-GGUF:UD-Q4_K_XL` |
| T14s `:8098` / `:8089` | Hexagon NPU / ARM CPU llama.cpp behind `on_demand.py` | Unsloth GGUFs `qwen3-8b`, `qwen4-35b-a3b` |
| T14s `:8087` | Hexagon NPU llama.cpp | LFM3 specialist pack |
| Pi 5 vision / ASR / TTS | AX8850 NPU / Vosk / sanoTTS / Phonon / tiny-voca-de | hardware-specific packs; Unsloth has no runtime for these engines |

Unsloth Core is the single training/quantization/export toolchain for text
lanes: `scripts/unsloth_dataset.py` exports local Sessiond/feedback data into
a central opt-in training set, and `scripts/unsloth_train.py --export-gguf`
produces the Mac MLX adapter and GGUF artifacts with an `artifact.json`
manifest. Each node still serves with the runtime its hardware supports;
Powergate remains the only admission and routing authority.

## Run the Unsloth Core MLX workers (unified Gemma + text pilot)

The production unified text+vision worker and the optional small text pilot
use only the `unsloth` Core package on Apple MLX (headless, no Studio/Desktop,
no UI/tools/LAN listener). They speak the same OpenAI-compatible worker
contract as before and never download weights while serving.

Production unified Gemma 4 12B on `:8090` behind `workers/on_demand.py`
(backend `:8290`):

```bash
workers/unsloth-text/start.sh prepare   # uv venv --python 3.12 + pinned unsloth
python3 scripts/setup.py --install-gate # renders com.fluxibri.vision + optional pilot
# or during a manual pilot:
workers/apple-vision/start.sh prepare    # compatibility wrapper -> Unsloth prepare
workers/apple-vision/start.sh            # starts Unsloth worker on 127.0.0.1:8090
```

The production worker keeps the existing model id
`mlx-community/gemma-4-12B-it-4bit`, `logit_bias`, Gemma 4 tool parsing,
streaming, data-URL vision input, `/v1/chat/completions/input_tokens` and
`/v1/responses/input_tokens`. Powergate's `text`/`vision` channels stay on
`http://127.0.0.1:8090/v1`; no channel profile changes are required.

Optional small text pilot on `127.0.0.1:8099` (`:8299` backend):

```bash
workers/unsloth-text/start.sh fetch     # explicit network step; not run at serve time
workers/unsloth-text/start.sh proxy     # on-demand proxy :8099 -> :8299
python3 scripts/check_worker_contract.py --base http://127.0.0.1:8099 \
  --model unsloth-mlx --expect-text-only
```

`UNSLOTH_MODEL` selects the cached model id or a local adapter directory
(default `mlx-community/Llama-3.2-1B-Instruct-4bit` for the pilot), and
`UNSLOTH_MODEL_NAME` sets the alias. `scripts/setup.py --install-gate` renders
`com.fluxibri.unsloth` when the checkout has `workers/unsloth-text/.venv`
(set `FLUXIBRI_INSTALL_UNSLOTH=0` to skip). Keep the pilot out of production
channels until its own contract/quality measurements qualify it, and never
load it beside Gemma 12B on a 16 GB Mac. The default household profile is
unchanged.

### Central fine-tuning data and the Unsloth artifact path

See the dedicated [Unsloth MLX, training and artifact workflow](unsloth-workflow.md)
for the condensed path. Unsloth is the model loading/training layer, not a fleet telemetry backend:
it has no central logging service and Fluxibri keeps `HF_HUB_DISABLE_TELEMETRY=1`
and training `report_to="none"`. Routing/energy telemetry stays content-free
in Powergate logs and `scripts/stats.py`; prompts and answers stay in the
workstation's Sessiond records. Remote Jetson/T14s/Pi workers are stateless,
so every conversation and explicit `fluxibri feedback gut|schlecht` label is
already central on the Mac, regardless of which node served it.

Export a local opt-in SFT dataset from that central state:

```bash
# Default: only explicitly good-labelled turns; manifest has counts/hashes only
python3 scripts/unsloth_dataset.py --output ~/.fluxibri/training/household --overwrite
# Broader set: clean unlabeled turns too; bad labels still excluded
python3 scripts/unsloth_dataset.py --output ~/.fluxibri/training/all \
  --labels all --context-turns 1 --overwrite
```

The exporter keeps data outside Git (`~/.fluxibri/training`), mode `0700`/`0600`,
excludes failed/empty/memory-only/bad turns, deduplicates, and creates
deterministic `train.jsonl`/`eval.jsonl` splits. Its manifest contains counts
and hashes only. Then train from the dataset directory and produce artifacts
for both serving paths:

```bash
workers/unsloth-text/.venv/bin/python scripts/unsloth_train.py \
  --model mlx-community/Llama-3.2-1B-Instruct-4bit \
  --dataset ~/.fluxibri/training/household \
  --output models/unsloth-adapters/demo \
  --max-steps 4 --batch-size 1 --max-seq-length 256 \
  --export-gguf --gguf-method q8_0
```

The script is offline by default (`--allow-download` is explicit), picks up
`eval.jsonl` from a dataset directory, supports plain JSONL files and records
an `artifact.json` manifest with file hashes. Pass `--kv-invariant-targets` to
restrict LoRA target modules to `q_proj,o_proj,gate_proj,up_proj,down_proj`
(excluding `k_proj`/`v_proj` so static Carrier KV caches stay invariant across
adapter swaps). Pass the adapter output
directory as `UNSLOTH_MODEL` for the Mac worker; use the exported `gguf/`
artifact on Jetson/T14s llama.cpp nodes after promoting and qualifying it.
`--export-gguf` uses Unsloth's llama.cpp export
(`fast_quantized`/`q8_0`, `quantized`/`q4_k_m`, or another llama.cpp quant
name); the first helper/imatrix setup may need `git`, `cmake` and operator
network access. The worker itself still serves without that export step.
Keep one large model resident on a 16 GB Mac and stop the production Gemma
backend before training. Full setup, limits and license boundaries are in
[the worker README](https://github.com/mfahsold/fluxibri_core/blob/main/workers/unsloth-text/README.md).

### Verified artifact promotion and rollback

Node profiles declare explicit GGUF targets (`artifact_targets` in
`deploy/hosts/*/install.json`; Jetson `gemma4-e2b`, T14s `qwen3-8b`). Promote
only a hash-verified artifact with an explicit confirmation:

```bash
python3 scripts/promote_unsloth_artifact.py --list-targets
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo --target jetson:gemma4-e2b --verify-only
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo --target jetson:gemma4-e2b \
  --confirm --restart --qualify-base http://127.0.0.1:8080 --qualify-model gemma4-e2b
python3 scripts/promote_unsloth_artifact.py \
  --artifact models/unsloth-adapters/demo --target jetson:gemma4-e2b \
  --rollback --confirm --restart
```

The promoter verifies local manifest hashes, uploads to a temporary remote
path, verifies the remote size/hash, backs up an existing model with a
hash-verified sidecar, atomically replaces the model and writes a content-free
local record under `~/.fluxibri/training/promotions/`. A failed qualification
with `--qualify-base`/`--qualify-model` restores the previous model when a
backup exists. Decisions are pure functions in
`fluxibri/artifact_promotion.py`, mirrored and proved in
`verification/ArtifactPromotion.lean` (`make verify-lean`). The content-free
contract probe supports `--runtime llama-cpp`, which treats an unadvertised
token-count endpoint (`404`/`405`/`501`) as such while strict Unsloth MLX
profiles still require `/v1/responses/input_tokens`. No model text or host
address enters the promotion record.

The Unsloth worker keeps Fluxibri's vendor-neutral contract in
`workers/unsloth-text/worker_contract.py` and all third-party Unsloth/MLX/PIL
imports in `workers/unsloth-text/unsloth_mlx.py`; `server.py` and
`scripts/unsloth_train.py` are thin owner wrappers.

## Run the optional 3D worker

Dust research weights are available for noncommercial use. Use an opt-in
loopback llama.cpp endpoint with a pinned text pack and its matching projector.
For this model, the optional channel runs on the T14s and binds port 8096 to
loopback. An operator can forward it to a loopback port on the workstation,
for example 8097, with authenticated SSH port forwarding. Keep the optional
worker outside the normal text and vision pools.

Add a `model3d` capability channel to the local gate configuration. Declare the
exact bare model name, a measured `draw_w` and `max_inflight: 1`. The lab uses a
separate synthetic meter. Its draw figures are fixtures. The model's named
background route serves both text and image, with the dedicated
`POLICY_JSON.model3d_max_tokens` ceiling of 4096 by default. Set the channel's
`timeout_s` to at least the inference stage deadline. For a route forwarded
through SSH, set `host_group` to a label for the remote device such as
`"t14s"`, and use that same label for its other routes. This permits 3D inference
and Mac image generation to overlap when their combined draw fits the surplus.

Example `model3d` section in the workstation's Fluxibri user configuration:

```json
{
  "model3d": {
    "model": "dust:dust-research-v1-9b",
    "max_tokens": 3072,
    "inference_timeout_s": 540,
    "renderer": ["/absolute/path/to/fluxibri_core/workers/sand3d/render.sh"]
  }
}
```

Here the channel is `dust`. Configure either `renderer_url` (recommended: a
private HTTP(S) worker running `workers/sand3d/server.py` on `:8097`, serving
`/healthz`, `/v1/models`, and `POST /v1/renders`) or the legacy `renderer`
command list (local CLI or SSH adapter, where Fluxibri appends the stored
Python source path and an empty private output directory). Do not set both at
once. Set up the isolated renderer as described in the worker README under
`workers/sand3d/`. With neither configured, verified source remains available. The required export filenames are
`model.glb` and `preview.png`. The GLB is limited to 4 MiB and cannot refer to
external resources.

Run `fluxibri scheduler start` to process 3D and regular queued tasks. Use
`fluxibri scheduler start --model3d-only` to leave ordinary jobs pending.
`task.create` returns after copying the reference and committing the record.
The scheduler writes the source once and publishes both export files together.
Cancellation stops the local stage process. The model worker or remote runtime
can need time to release its slot. Restarting the workstation service leaves
queued work and completed artifacts available by the original task ID.

By default, 3D files live under `tasks/.model3d/TASK_ID/` in the configured
queue directory. On Mac the selected image is normalized to `reference.jpg`.
The preview lives at `asset/preview.png`, alongside `asset/model.glb`. Native
and terminal exports write a copy to the location the user selects.
[Model and license](https://huggingface.co/Sandflow/dust-research-v1-9b)

### Cross-client 3D acceptance

With a separate Powergate in normal mode, a native AppKit submission for a
40 × 30 × 20 mm cuboid waited during simulated night. The CLI reopened the
same ID after a session-service restart. With simulated surplus, the T14s
Dust worker generated and saved Sand3D source in about 25 seconds,
including scheduler overhead. After a deliberate renderer failure, retry
used the identical source bytes and produced one GLB and one 512 × 512
PNG. The GLB scene measured 40 × 30 × 20 mm after applying node transforms.
The MCP resource matched the CLI export byte for byte while shared. Private
and revoked artifacts were refused. This run used the configured isolated
renderer and simulated power.

## Optional DeskDive desktop bridge

Fluxibri can centralise **DeskDive** (`v0.4.2`, MIT OR Apache-2.0), a small
native Rust desktop-control agent. The bridge keeps DeskDive as a separate
replaceable binary, writes a Fluxibri-owned config (`~/.fluxibri/deskdive.toml`)
and routes DeskDive's Brain role through Powergate with the `fleet` alias. The
other roles stay local (`speech = disabled`, `decide = local`, `motor =
direct`, `verify = os`) so there is no hosted fallback, and DeskDive's local
**Confirm** click for risky actions remains mandatory.

Install the pinned binary manually from GitHub Releases
(`https://github.com/lymvista/DeskDive/releases/tag/v0.4.2`, verify the archive
against `SHA256SUMS`, place `deskdive` on `PATH` or set `DESKDIVE_BIN`). Then:

```bash
fluxibri desktop setup
fluxibri desktop status
fluxibri desktop doctor
fluxibri desktop config
fluxibri desktop run --text-only --prompt "Describe the active window."
fluxibri desktop mcp --print-config
```

`status` and `doctor` report the binary, config, desktop readiness (capture,
input injection, monitor, recording) and the Powergate endpoint check. On
macOS grant **Screen Recording** and **Accessibility** to the terminal or
coding-agent host that starts `deskdive`, then reopen that host. Linux X11 has
full capture/input/HUD support; native Wayland is capture-only and confirmation
cards fail closed.

`fluxibri desktop mcp --headless` serves DeskDive's six desktop tools
(`desktop_observe`, `desktop_act`, `overlay_annotate`, `session_status`,
`session_resume`, `session_stop`) over MCP stdio with Fluxibri's config. This
is separate from the read-only `fluxibri mcp` server, whose new
`fluxibri_desktop_status` tool reports bridge readiness. `fluxibri desktop daemon
...` and `fluxibri desktop session ...` pass through to DeskDive's own
controls. The AppKit **Diagnostics** panel also shows whether DeskDive is
installed and ready.

The default place for DeskDive is the machine with the visible desktop, so no
extra VM is needed. A small Linux X11 VM is optional only for an isolated
headless browser/layout target; run DeskDive there as an ordinary host with
its own config. Fluxibri intentionally does not add a cluster or VM control
plane for it.

## Optional Obscura browser backend (`bridges/browser/`)

`browser_open` defaults to local Chrome/Chromium (`FLUXIBRI_BROWSER_BACKEND=chrome`).
Operators who stage the Apache-2.0 Rust/V8 **Obscura** binary (`v0.3.0+`) offline
can opt in without changing Powergate or tool schemas:

- `FLUXIBRI_BROWSER_BACKEND=chrome` *(default)*: uses local Chrome/Chromium.
- `FLUXIBRI_BROWSER_BACKEND=obscura`: spawns `obscura serve` on an ephemeral
  `127.0.0.1` loopback port, attaches `bridges/browser/read-tab.mjs` over CDP
  with the identical all-resource-type SSRF `Fetch.enable` guard, and reaps the
  child process on exit or error. Fails closed if the binary is absent.
- `FLUXIBRI_BROWSER_BACKEND=auto`: prefers a verified local `obscura` binary and
  falls back cleanly to Chrome/Chromium when absent.
- `FLUXIBRI_OBSCURA_BIN=/abs/path/to/obscura`: explicit absolute executable path
  (relative paths, `..`, and shell metacharacters are rejected fail-closed).

## What is not automated

Choose the model pack and approve any download during setup. Configure a
real plant exporter and any TLS termination separately. [Installation](install.md)

## Snapdragon/HTP (T14s)

The `ggml-hexagon` backend and the HTP skeleton libraries build only where the
Qualcomm Hexagon tools run, and that toolchain is an x86_64 binary: the build
host needs an amd64 environment while the target binary is aarch64 Linux.
`scripts/build_hexagon.sh` wires the path: it starts or reuses the x86_64
colima profile with Rosetta, clones or reuses `~/Projects/llama.cpp`, and calls
the upstream `scripts/snapdragon/build.py`.

```bash
make build-hexagon HOST=user@host    # build plus SSH push
make build-hexagon PUSH=0            # build only
HOST=user@host bash scripts/build_hexagon.sh -- --hex-only --hex-arch v79
```

- The toolchain image is ~7 GB, pulled once and then reused.
- A first build takes one to two hours under Rosetta emulation; incremental
  rebuilds resume from the build tree.
- The push cleans the target directory (`~/llama.cpp`) before copying: move a
  checkout on the target aside first if it should survive.

### What runs today (2026-12-08, renamed 2026-12-29)

The Hexagon NPU is an active channel: `fluxibri-worker@npu.service` (driven by
the single-source profile `deploy/hosts/t14s/workers/npu.json` and
`deploy/templates/fluxibri-worker@.service`, formerly `lfm3.json`) serves the
3-HTP NPU lane on `:8087` (`t14s-npu`, initially qualified with
`LFM3-1.7B-QAD-Q4_0`, now serving `Qwen3.5-4B-Q4_0`). The last blocker
was the CDSP Queue Monitor contract between the DSP shell and `libcdsprpc`;
a patched `libcdsprpc` (Queue Monitor pump, `create_queue2`) closed it. The
full evidence chain lives in Git history; the dated decisions are in
[decisions.md](decisions.md).

Stability settings (verified with `llama-bench` and restart loops):

- `GGML_HEXAGON_BACKEND=1`, `GGML_HEXAGON_HTP_ARCH=v73`,
  `GGML_HEXAGON_OPPOLL=1`, `GGML_HEXAGON_OPBATCH=512`,
  `GGML_HEXAGON_POWER_MODE=sustained_high_performance`,
  `GGML_HEXAGON_FA_SELECT=3`, `GGML_HEXAGON_MBUF="256M,256M"`.
- Keep `-ub 512 -fa on -fit off --parallel 1 --reasoning-budget 96`.
  The reference service passed a 24,576-token window using the same launch
  settings. The previous `-ub 1024`, `-c 16384` combination triggered
  `ggml-hex: fastrpc_mmap failed` during warmup.
- `TimeoutStopSec=5` gives a clean DSP teardown on restarts without wedging
  remoteproc.

### Second on-demand NPU lane: Qwen3-8B (2026-12-22, retired 2026-12-29)

The earlier second 4-HTP Hexagon lane (`fluxibri-worker@npu-8b.service`,
`:8098`, `Qwen3.5-9B-Q4_K_M`) was retired on 2026-12-29 as Pareto-dominated on
the T14s by `fluxibri-worker@npu.service` (`:8087`, 3-HTP 4B) plus
`fluxibri-worker@cpu.service` (`:8089`, 35B MoE). `scripts/install_remote.sh`
drains and disables any lingering legacy `@lfm3`/`@npu-8b`/`@qwen4`/`@dust`
units before stopping `fluxibri-cdsprpcd.service` and enabling `@npu`, `@cpu`,
and `@3d`. The multi-session IOVA sizing notes below are retained for hardware
reference.

The Hexagon backend supports layer splitting across virtual HTP sessions.
One session has ~3.5 GiB usable 32-bit IOVA space, so 8B packs use three
sessions (`GGML_HEXAGON_DEVICES=3`, `--device HTP0,HTP1,HTP2 -ts 3,3,2
-sm layer`). The verified launch settings are:

```text
GGML_HEXAGON_MBUF=",256M"
GGML_HEXAGON_HOSTBUF=0
GGML_HEXAGON_DEVICES=3
--device HTP0,HTP1,HTP2 -ts 3,3,2 -sm layer
--no-host -ub 128 -ctk q8_0 -ctv q8_0 -fa on -fit off -ngl 99 -t 2 --parallel 1
-c 16384
```

`--no-host` (with `GGML_HEXAGON_HOSTBUF=0`) is required on this build:
`-ot token_embd.weight=CPU` alone still maps CPU-assigned tensors into
FastRPC host buffers and can exhaust a session's IOVA. Measured with
`llama.cpp` build `c0bdc41` on HTP v73: Qwen3-8B Q4_K_M at 7.79 tok/s
`tg32` and 352 tok/s `pp128` (7.1 s cold start, 16k context); Q3_K_M at
8.80 tok/s `tg32` and 390 tok/s `pp128` (5.1 s cold start, 32k context).
A single-session Qwen3-4B Q4_K_M ran at 18.31 tok/s `tg32` and 601 tok/s
`pp128` with 8k context; 16k failed in one session. Tool calling was
verified on the 8B and 4B packs with `--jinja`.

Both NPU launchers share one `cdsprpcd` daemon. Start it only when
`pgrep -x cdsprpcd` is empty and launch it with `setsid`, so an on-demand
proxy stopping its backend process group does not kill the daemon while
the other NPU lane is active. Stopping the 8B backend left LFM3 serving in
the 2026-12-22 check; the two lanes can coexist, though they share the same
physical NPU and contention under load is not yet qualified. Qwen4 CPU and
the 8B lane also loaded together on the 30 GiB host, leaving about 11 GiB
available; keep them as explicit channels instead of forcing concurrent
residency.

The local FastRPC fork also carries the 2026-12-22 root-cause fixes in
[`deploy/hosts/t14s/patches/`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/t14s/patches/) and the
[`t14s README`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/hosts/t14s/README.md): newer CDSP firmware creates
queues directly via `create_queue2` instead of logging the expected
`create_queue` probe error, optional `.farf`/search-path noise and effective
HTP-domain warnings are removed, and shutdown exits quietly. The launchers
start the patched `fastrpc-qm-install/sbin/cdsprpcd` with the matching
`LD_LIBRARY_PATH`. Stop both units before stopping `cdsprpcd`; killing it
while a backend holds sessions can leave CDSP IOVA mappings allocated.

If `ggml-hex: fastrpc_mmap failed` occurs, stop and start the CDSP
remoteproc (`remoteproc1` on the reference T14s) before the next attempt.
A failed map or OOM-killed NPU process can leave DSP/kernel memory
unavailable even after the process exits; reset the DSP and check
`free -h`, rebooting if the memory is still held. Do not rely on reloading
a module or merely restarting `cdsprpcd`.

For [#3368](https://github.com/mfahsold/fluxibri_core/issues/3368), track
the CDSP assertion and recovery separately from the service health and the
Adreno clock warnings. A running service can have recovered from a CDSP
crash earlier in the boot. Keep the kernel and the [Lenovo firmware
pair](https://kernel.googlesource.com/pub/scm/linux/kernel/git/firmware/linux-firmware/+/362566e7dce46cfc178ee12d0891ca0b78ad349a)
fixed when comparing userspace builds.

The [upstream Linux arm64 Snapdragon package
`b13171`](https://github.com/ggml-org/llama.cpp/releases/tag/b13171) includes
the v73 skeleton and dynamically loads `libcdsprpc.so`. Its server's host
dependencies resolve on the reference T14s. Treat the runtime package and
[FastRPC](https://github.com/qualcomm/fastrpc/releases/tag/v1.0.10)
as separate variables. Start a hardware comparison with one HTP worker and
the existing LFM3 pack. Check a short answer, a structured tool call and
retrieval from a long prompt before evaluating larger mappings. Log queue
errors and CDSP recovery as well as output correctness. An HTTP success
or a higher generation rate alone is insufficient to qualify that build.

### The on-demand CPU lane

`fluxibri-worker@cpu.service` (`:8089`, alias `qwen4-35b-a3b`, configured in
`deploy/hosts/t14s/workers/cpu.json`, formerly `qwen4.json`) is an optional
user unit for `Qwen4-35B-A3B` on the Oryon CPU. Its boot policy belongs to the
operator. To start a provisioned CPU lane on demand, use:

```bash
systemctl --user start fluxibri-worker@cpu        # stop / status likewise
```

Its native build enables Vulkan and disables OpenMP (`-DGGML_VULKAN=ON
-DGGML_OPENMP=OFF -DGGML_NATIVE=ON`). The server runs `-ngl 0 -t 8 -tb 10
-c 8192 -fa on -fit off` with `--load-mode mmap --lazy-mode on
-ot per_layer_token_embd=CPU`, so the 11.52 GB engram shard stays paged on
NVMe. Use FP16 KV (Q8 dequant is slower on Oryon); `QWEN4_MTP=1` adds
`--spec-type draft-mtp` (+44% on short tool calls, +3-10% on 200-token
prose/code/JSON; output is not bit-identical to plain decode, so keep it
opt-in and measure the workload).

### Adreno GPU via Vulkan

`/dev/dri/renderD128` is owned by `root:render`. A service account outside the
`render` group sees no Vulkan device. Fix once with
`sudo usermod -aG render <service-user>` and a fresh login. `vulkaninfo`
then reports the Adreno X1-85 via turnip (Mesa). After the 2026-12-22 Mesa
`26.2.4` upgrade, `clinfo -l` also reports the Adreno X1-85 via Rusticl;
`RUSTICL_ENABLE=freedreno` was required on the older 26.0.8 host and a
vector-add OpenCL compute test on 4096 elements returned `compute=ok`.
llama.cpp GPU compute still uses Vulkan.

### Known limits

The Hexagon SMMU has a 32-bit per-session IOVA window (~3.5 GiB usable).
Larger models fail to map in one session: `Qwen3.6-35B-A3B UD-Q4_K_M`
(22.1 GB) aborts at load with `ggml-hex: fastrpc_mmap failed`
(`iommu_dma_map_sg` → `-ENOMEM`), and `Qwen2.5-Omni-7B-Q4_K_M` loads but
fails in the compute graph with the same signature. Both wedge the DSP;
restart the remoteproc before the next run. Multi-session layer split
extends the address space for the 4–8B class (Qwen3-8B Q4_K_M at 16k
context, Q3_K_M at 32k) but does not make 27B+ weights fit or add physical
compute; Qwen3-4B at 16k context and Qwen3-8B Q4_K_M at 32k still fail
mapping. The 0.5B Qwen2.5 remains the clean verification path (~103 tok/s
decode).

## Full reinstall & EdgeEver lessons learned (2026-12-25)

A full clean uninstall, cleanup, and fresh reinstall of the workstation, all
5 remote nodes (`fluxibri-server`, `jetson`, `pi`, `pi-worker`, `t14s`), and
live EdgeEver on `fluxibri-server` exposed six concrete operational pitfalls —
all now fixed or automated:

1. **Always run workstation installs from the canonical checkout.**
   `scripts/setup.py --install-gate` embeds the checkout path in every
   LaunchAgent plist. Running it from a temporary git worktree breaks services
   once the worktree is removed.
2. **Explicit `--target-dir` for cross-builds (`scripts/build_linux_arm64.sh`).**
   Because `.cargo/config.toml` sets a relative `target-dir = "build/cargo.noindex"`,
   running `build_linux_arm64.sh` from another cwd previously built into the
   caller's directory and shipped a stale ARM64 `fluxibri-on-demand` without
   `--release-url`, failing all `fluxibri-worker@*.service` units on `t14s`.
   Fixed in `0f33a78eb` by passing `--target-dir "$repo/build/cargo.noindex"`.
3. **Root-owned `$HOME/fluxibri_core` on `pi`.**
   `deploy/hosts/pi5/install.json` sets `sudo: true` with an empty `owner`, so
   `install_remote.sh` unpacks root-owned files into `$HOME/fluxibri_core`.
   A plain `rm -rf` fails with `Permission denied`; `scripts/uninstall_fluxibri.py`
   removes the tree with `sudo -n rm -rf` when `sudo: true`.
4. **Custom LaunchAgents need explicit log paths.**
   Household SSH tunnel plists (`rocm-tunnel`, `dust-tunnel`,
   `pi-worker-tarkh-tunnel`), `tachyon`, and `power-samples` are outside
   `setup.py --uninstall-gate`. When a tunnel plist omits `StandardErrorPath`,
   `exit 255` fails silently. Always point tunnel logs at
   `~/Library/Logs/fluxibri-<name>-tunnel.log`.
5. **Post-restart Vosk warm-up (`pi-asr.service`).**
   Immediately after `make install-pi RESTART=1`, `fluxibri fleet` may report
   `voice-asr :8086 Connection refused` for ~30–45 s while Vosk loads its
   ~2.9 GiB model into RAM. Re-run `fluxibri fleet` after warm-up before
   treating it as a failure.
6. **EdgeEver env var names & measured Docker RAM (`v2.43.0`).**
   The container reads `EDGE_EVER_AUTH_PASSWORD` and `EDGE_EVER_DATA_DIR` (not
   `AUTH_PASSWORD` / `DATA_DIR`). Fixed in `deploy/optional/edgeever/compose.yaml`.
   Measured live on `fluxibri-server` (`self-hosted-bun` + SQLite, native
   Linux container, `mem_limit: 512m`): **61.94 MiB / 512 MiB (12.10 %)** and
   **0 MiB Docker VM overhead on macOS**.
