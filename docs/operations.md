---
description: Operate Fluxibri locally, verify Powergate and model channels, and diagnose or resume interrupted voice and text work.
updated: 2026-12-14
---

# Operations

An installation has one Powergate and any configured local worker channels.
The workstation uses LaunchAgents rendered by `scripts/setup.py`. Workers
on other machines in the LAN use their host's native runtime and service
manager. The workstation profiles and Linux units are in [Install](install.md).
Keep Powergate on loopback unless an explicitly reviewed authenticated proxy
is in front of it. The demo plant
defaults to binding a reachable interface (`FLUXIBRI_PLANT_BIND=0.0.0.0`); set
`FLUXIBRI_PLANT_BIND=127.0.0.1` when it must remain local.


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
development mode is active survive `dev-off`. Do not use it to claim a real
solar measurement or acceptance of the power-limited path. Return to normal
operation with `make dev-off`; the real or demo sun decides again.

## Daily commands

| | Workstation | Jetson (CUDA worker) |
|---|---|---|
| Status | `fluxibri status` for power, `fluxibri service status` for sessions | `systemctl status llama` |
| Start or stop the session service | `fluxibri service start` / `fluxibri service stop` | `sudo systemctl start llama` / `sudo systemctl stop llama` controls the worker |
| Logs | `tail -f ~/Library/Logs/<name>.log` — `vision` (`:8090` unified MLX), `powergate`, `plant-sim`, `fluxibri-sessiond` | `journalctl -u llama -f` |
| Gate config | `make config ENV_FILE=~/.fluxibri/powergate.env` | — (workstation gate owns policy) |
| Health | `fluxibri doctor` for the configured Powergate | `curl -fsS http://localhost:8080/health` for the worker |
| Live fleet audit | `fluxibri fleet` (`--json` for scripts) / `make fleet` | Probed from the workstation using the configured channels |
| Remote rollout | `make install-jetson` · `make install-pi` · `make install-t14s` · `make install-pi-worker` (`HOST=user@host` or `~/.fluxibri/hosts.json`) | Stamps `.fluxibri-release` (`commit`, `deployed_at`, `device`) after installation |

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
  models/gemma4-e2b.gguf      # outside Git, never in the repository
  llama-server                # CUDA sm_87 aarch64 build
  src/                        # git checkout of this repository
    deploy/hosts/jetson/llama.service
```

On the workstation the checkout is wherever you cloned it, and the generated
plists live in `~/Library/LaunchAgents/`. The plists have absolute paths.
Run `bash install.sh` after moving the repository.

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

`llama.service` runs `ExecStartPre` checks for `/opt/fluxibri/models/gemma4-e2b.gguf`
and a visible CUDA device (`--list-devices`) before binding `:8080`. A missing
weight or GPU init failure therefore produces one clear failure instead of
falling back silently to CPU. If `/usr/local/cuda-12.6` lacks `libcublas.so.12`
after a JetPack update while Ollama's CUDA JetPack 6 runtime is present, add
`/usr/local/lib/ollama/cuda_jetpack6` to `/etc/ld.so.conf.d/fluxibri-llama.conf`
and run `sudo ldconfig`.

On the Pi 5, `npu-vision.service` (`:8082`), `pi-tts.service` (`:8085`), and
`pi-asr.service` (`:8086`) are the reference vision and audio units. CPU text units
(`pi-llama.service` on `:8083`, `pi-inkling.service` on `:8084`) are retired
and disabled.

After updating the Pi vision worker, run `make install-pi RESTART=1` to
activate the installed wrapper. Check `/health` and `/v1/models` on `:8082`,
then send a known image to Powergate using `ax-vision` and check its detection
and scene classification. Keep `npu` at one Powergate slot. The worker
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
| `POWERGATE_MODE` | `on` | `off` bypasses the budget, for debugging |
| `POLICY_JSON` | built-in defaults | overrides any `Policy` field |
| `BYPASS_TOKEN` | empty | enables `X-Power-Bypass`; 12+ characters |
| `MODEL_SMALL` / `MODEL_LARGE` | `gemma4-e2b` / `mlx-community/gemma-4-12B-it-4bit` | tier aliases sent upstream; a deployment overrides them and the gate warns when they are unset |

The bridge has its own variables, all documented in
[harness-acp-bridge.md](harness-acp-bridge.md): `BONSAI_BASE_URL`,
`BONSAI_MODEL`, `BONSAI_MAX_TOKENS`, `BONSAI_MAX_STEPS`, `BONSAI_TIMEOUT`,
`BONSAI_CONNECT_ATTEMPTS`.

`POLICY_JSON` is validated at startup: unknown keys, unordered thresholds,
token caps outside 1–4096, or a `battery_floor` above `battery_buffer` all
stop the gate with the exact field named. Threshold semantics are in
[power-signals.md](power-signals.md#tiers).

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
too little surplus for more simultaneous work. Both carry `Retry-After`.
`make stats SINCE=24h` counts admitted pool peers, automatic and named
requests, and exporter and test-mode decisions. The transport report lists
incomplete streams separately from HTTP status and includes p50/p95 time to
first stream data when available. That time may include a role or reasoning
message. Use matched prompts and workloads for a worker comparison.

Powergate writes one `gate.request` line per gated request, one
`gate.forward` line when the upstream answered, and `gate.session` lines for
voice grants. All lines of one request share an `id`; the same value is
returned as `X-Fluxibri-Request` (and a client's own `X-Request-ID` is reused
when it is a safe token):

```text
gate.request id=r_1a2b3c4d capability=text job_class=interactive requested=lfm3-1.7b model=lfm3-1.7b channel=t14s-lfm3 tier=large allowed=true surplus_w=9900.0 reason="surplus covers a batch run" max_tokens=512 messages=3 tools=9 stream=false
gate.forward id=r_1a2b3c4d channel=t14s-lfm3 status=200 stream=false duration_ms=1432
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
on-demand T14s CPU lane is leased from that: `python3 scripts/channel_lease.py
--once` starts the whitelisted `fluxibri-qwen4.service` only when demand went
unserved and `/power` allows the work, and stops it after an idle window. The
unit table in the script is the whitelist; no command-line argument can name
another unit or grant power.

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
samples. An exporter can serve the plant simulator, so verify its source
before interpreting the samples as household measurements. `make stats`
shows the share of observed samples that allowed interactive, background,
or voice work. Times when the workstation is asleep have no samples.

`make routing-report` is the calibration loop for the model choice: it joins
the voice routing records with the explicit `fluxibri feedback gut|schlecht`
labels and prints, per feature bucket, how many labelled turns ran on each tier
and the Wilson upper bound of their error rate. `make stats` shows the same
evidence compactly (turns, switches, limited turns, served models and
good/bad per bucket); the shared parser is `fluxibri/routing_evidence.py`. `make routing-report WRITE=1`
stores the table; only buckets with at least 20 labels and a bound below
`alpha` (default 0.1) override the deterministic prior. Deleting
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
real seconds, on the same exporter contract a real one must meet. The gate
scenario tests in `powergate/test_scenarios.py` run against it — a morning
crossing, a voice grant that survives lunch until a front rolls in at 13:00,
the revoke at the next renew, and the re-grant after. To drive the live
gate yourself:

```bash
make plant-day
ENERGY_ENDPOINT=http://127.0.0.1:9123/energy POWERGATE_PORT=8091 python3 powergate/server.py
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
| `502 upstream` | model server not up, wrong port, model still loading | `make status`, `systemctl status llama`, `journalctl -u llama -n 50` |
| `404` from upstream | `UPSTREAM_BASE` points at a different API root than the client uses | `make doctor` prints the path the gate asked for |
| `cannot bind 127.0.0.1:8091` | another process owns the configured gate port | `lsof -nP -iTCP:8091 -sTCP:LISTEN`, then check the gate configuration |
| `configuration is not valid` | env file typo | the message names every field; `make config` repeats it |
| launchd: `Could not find service` | plist not bootstrapped, or removed after a move | `make status`, then `bash install.sh` |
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
The writer accepts a minimum size of up to 4,480 words or 24,000 characters
and keeps at most 32 sections per dossier.

Existing labelled short drafts remain readable. Submit a new tracked request
to write a full dossier on the same topic. Standalone voice and
`--no-memory` Ask continue to use a labelled short draft for long requests
because they have no session-owned work state.

## Logs

The gate logs one line per request to stderr and nothing else; launchd writes
to `~/Library/Logs/powergate.log` (and `~/Library/Logs/vision.log` for the
unified MLX server), while Linux worker units log to the systemd journal. A
restart is cheap: the gate is stateless, and the model server reloads cleanly
on startup.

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

On December 11, 2026, GitHub Dependabot reported zero open alerts and nine
fixed alerts after the Vite and esbuild updates for the archived Haru web
client. This result covers the repository's tracked dependency alerts.
[Dependency update](https://github.com/mfahsold/fluxibri_core/commit/7263980f8fa87bd9618d2b2493b1fe7ba5ed9ab6)

## Upgrades

1. On the workstation, run `make verify` and `make doctor`. Check
   `make dev-status` to see whether energy decisions use the development
   override. Schedule restarts between voice sessions.
2. Deploy the tested commit one host at a time. For a profile with a managed
   service, pass `RESTART=1` to its Make target. Give a model time to load
   and confirm the worker answers before proceeding. The second Pi's join
   profile updates its checkout and has no managed service to restart.
   [Remote installation](install.md#remote-hosts-in-one-command-jetson-pi-t14s)
3. Use `python3 scripts/setup.py --install-gate` to refresh the workstation
   gate and session service. The installer preserves the household configuration.
   Compare new example settings with the installed channels. For the reference
   T14s workers, `forced_tool_params` in the workstation example contains the
   qualified defaults for single, explicitly requested time and power calls.
   Match the model and channel before applying either entry.
4. Run `make release-audit` to compare each installed commit with the checkout.
   Use `fluxibri fleet` and `make doctor` to check the processes. A completed
   request through the gate checks generation. Record which energy source and
   mode were in effect when interpreting the result.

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

On December 14, 2026, Pi 1.9.0 ran two independent trials per case through
an isolated Powergate with simulated surplus. Gemma 4 E2B QAT on Jetson
Orin Nano Super (`gemma4-e2b`, catalog pack UD-Q4_K_XL) passed 2/2 on the
invoice date, 0/2 on the surplus calculation and 0/2 on raw JSON. In a separate
diagnostic trial it returned 170 W, the figure before the 100 W reserve, and
wrapped otherwise correct JSON in a Markdown fence. On the ThinkPad T14s,
Qwen4-35B-A3B UD-IQ2_XS passed 2/2, 2/2 and 1/2 respectively. The raw JSON
case requires text a client can parse directly. These runs measure the three
specified tasks with synthetic inputs. [Model catalog](models.md#catalog)

For two Pi workers, put the same model and serving settings behind Powergate.
Compare one worker with both workers receiving independent requests. Keep the
job arrivals, concurrency, and deadlines fixed. Count successful jobs per
hour and meter both worker supplies for Wh per successful job.

For an overlay comparison, run the base model and overlay on the same backend
with the same settings. Train only on approved examples and keep these
evaluation prompts out of the training data. Meter the energy for producing
examples and training separately from the inference runs.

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
make build-hexagon HOST=user@host -- --hex-only --hex-arch v79
```

- The toolchain image is ~7 GB, pulled once and then reused.
- A first build takes one to two hours under Rosetta emulation; incremental
  rebuilds resume from the build tree.
- The push cleans the target directory (`~/llama.cpp`) before copying: move a
  checkout on the target aside first if it should survive.

### What runs today (2026-12-08)

The Hexagon NPU is an active channel: `fluxibri-lfm3.service` serves
`LFM3-1.7B-QAD-Q4_0` on HTP v73 (`:8087`, alias `lfm3-1.7b`). The last blocker
was the CDSP Queue Monitor contract between the DSP shell and `libcdsprpc`;
a patched `libcdsprpc` (Queue Monitor pump, `create_queue2`) closed it. The
full evidence chain lives in Git history; the dated decisions are in
[decisions.md](decisions.md).

Stability settings (verified with `llama-bench` and restart loops):

- `GGML_HEXAGON_BACKEND=1`, `GGML_HEXAGON_HTP_ARCH=v73`,
  `GGML_HEXAGON_OPPOLL=1`, `GGML_HEXAGON_OPBATCH=512`,
  `GGML_HEXAGON_POWER_MODE=sustained_high_performance`,
  `GGML_HEXAGON_FA_SELECT=3`, `GGML_HEXAGON_MBUF="256M,256M"`.
- Keep `-ub 512 -c 16384 -fa on -fit off --parallel 1 --reasoning-budget 96`.
  `-ub 1024` at `-c 16384` triggers `ggml-hex: fastrpc_mmap failed` during
  warmup.
- `TimeoutStopSec=5` gives a clean DSP teardown on restarts without wedging
  remoteproc.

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

`fluxibri-qwen4.service` (`:8089`, alias `qwen4-35b-a3b`) is an optional
user unit for `Qwen4-35B-A3B UD-IQ2_XS` on the Oryon CPU. Its boot policy
belongs to the operator. To start a provisioned CPU lane on demand, use:

```bash
systemctl --user start fluxibri-qwen4      # stop / status likewise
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
`render` group sees no Vulkan device; OpenCL is absent on this host. Fix once
with `sudo usermod -aG render <service-user>` and a fresh login. `vulkaninfo`
then reports the Adreno X1-85 via turnip (Mesa). GPU compute uses Vulkan only.

### Known limits

The Hexagon SMMU has a 32-bit per-session IOVA window. Larger models fail to
map: `Qwen3.6-35B-A3B UD-Q4_K_M` (22.1 GB) aborts at load with `ggml-hex:
fastrpc_mmap failed` (`iommu_dma_map_sg` → `-ENOMEM`), and
`Qwen2.5-Omni-7B-Q4_K_M` loads but fails in the compute graph with the same
signature. Both wedge the DSP; restart the remoteproc before the next run.
The 0.5B Qwen2.5 remains the clean verification path (~103 tok/s decode).
