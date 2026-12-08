# Operations

Fluxibri supports local workstation and optional remote-worker deployments.
The workstation uses LaunchAgents rendered by `scripts/setup.py`; Linux host
profiles use systemd units. Installation is in [install.md](install.md); this
page is the day-to-day runbook. The Powergate should remain on loopback unless
an explicitly reviewed authenticated proxy is in front of it. The demo plant
defaults to binding a reachable interface (`FLUXIBRI_PLANT_BIND=0.0.0.0`); set
`FLUXIBRI_PLANT_BIND=127.0.0.1` when it must remain local.


## Development mode: the phantom sun (2026-12-01)

`POWERGATE_MODE=off` in `~/.fluxibri/powergate.env` makes the gate invent
10 kW of PV and 0 kW of load. The plant is never read and everything is
allowed. This is maximum power for development, **not** a switch that disables
the logic: all contracts (session grants, tiers, retries) stay sharp and only
the signal is constant. Doctor and `/power` show the mode as a warning. A test
for "the sun is missing" in development mode tests against a phantom.
For day-to-day development, switch that mode without editing the household
file by hand:

```bash
fluxibri dev on       # (or make dev-on) phantom 10 kW, 120-minute voice grant, no Wh cap
fluxibri dev status   # (or make dev-status)
fluxibri dev off      # (or make dev-off) restore the prior POWERGATE_MODE and POLICY_JSON
```

When `POWERGATE_MODE=off` is active, `/power` reports `"mode": "off"` and the
TUI, `fluxibri status`, and `fluxibri fleet` display a `🧪` test-mode reminder
so development overrides are never left active unintentionally.

`dev-on` stores the previous values in `~/.fluxibri/development-mode.json`
and a full private backup in `~/.fluxibri/powergate.env.before-development`.
It changes only `POWERGATE_MODE` and `POLICY_JSON`; settings added while
development mode is active survive `dev-off`. Do not use it to claim a real
solar measurement or acceptance of the power-limited path. Return to normal
operation with `make dev-off`; the real or demo sun decides again.

## Daily commands

| | Workstation | Jetson (CUDA worker) |
|---|---|---|
| Status | `make status` | `systemctl status llama` |
| Start | `make start` | `sudo systemctl start llama` |
| Stop | `make stop` | `sudo systemctl stop llama` |
| Logs | `tail -f ~/Library/Logs/<name>.log` — `vision` (`:8090` unified MLX), `powergate`, `plant-sim`, `fluxibri-sessiond`, `omarchy-lease` | `journalctl -u llama -f` |
| Gate config | `make config ENV_FILE=~/.fluxibri/powergate.env` | — (workstation gate owns policy) |
| Whole chain | `fluxibri doctor` / `make doctor DOCTOR_ARGS='--url http://127.0.0.1:8091'` | `python3 /opt/fluxibri/src/scripts/doctor.py --url http://127.0.0.1:8080` |
| Live fleet audit | `fluxibri fleet` (`--json` for scripts) / `make fleet` | Probed from workstation across all hosts (`:8080`, `:8082`, `:8085`, `:8086`, `:8087`, `:8090`) |
| Remote rollout | `make install-jetson HOST=...` · `make install-pi HOST=...` · `make install-t14s HOST=...` | Stamps `.fluxibri-release` (`commit`, `deployed_at`, `device`) on each target host |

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
plists live in `~/Library/LaunchAgents/`. The plists have absolute paths; after
moving the repository run `make setup`.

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
`pi-asr.service` (`:8086`) are the active Sensorik & I/O units; CPU text units
(`pi-llama.service` on `:8083`, `pi-inkling.service` on `:8084`) are retired
and disabled.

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
| `POWERGATE_PORT` | 8090 | workstation gate uses 8091 (unified MLX owns 8090) |
| `POWERGATE_MODE` | `on` | `off` bypasses the budget, for debugging |
| `POLICY_JSON` | built-in defaults | overrides any `Policy` field |
| `BYPASS_TOKEN` | empty | enables `X-Power-Bypass`; 12+ characters |
| `MODEL_SMALL` / `MODEL_LARGE` | `bonsai-9b` / `bonsai-27b` | aliases sent upstream (consolidated fleet sets `jetson:gemma4-e2b` / `mlx-community/gemma-4-12B-it-4bit`) |

The bridge has its own variables, all documented in
[harness-acp-bridge.md](harness-acp-bridge.md): `BONSAI_BASE_URL`,
`BONSAI_MODEL`, `BONSAI_MAX_TOKENS`, `BONSAI_MAX_STEPS`, `BONSAI_TIMEOUT`,
`BONSAI_CONNECT_ATTEMPTS`.

`POLICY_JSON` is validated at startup: unknown keys, unordered thresholds,
token caps outside 1–4096, or a `battery_floor` above `battery_buffer` all
stop the gate with the exact field named. Threshold semantics are in
[power-signals.md](power-signals.md#tiers).

## Is it up?

`make doctor` (and `fluxibri doctor`) walks the chain from the outside: which
service answers on the probed port (`:8091` for the workstation gate, `:8090`
for the unified local MLX model server, or a worker port such as `:8080` on
Jetson), what the gate decides right now, how old the signal is, and which
models the endpoint lists. Channel TCP probes run in parallel so a single
offline host does not delay the entire report.
`make doctor DOCTOR_ARGS='--url http://127.0.0.1:8091 --acp'` also sends a real
prompt through the bridge.

A refusal is reported as `warn`, not `fail`. At night the gate is supposed to
say no; a doctor that calls that a fault teaches the operator to ignore it.

```bash
fluxibri doctor                                              # workstation gate (:8091)
make doctor                                                  # workstation MLX server (:8090)
make doctor DOCTOR_ARGS='--url http://127.0.0.1:8091'        # workstation gate
make doctor DOCTOR_ARGS='--url http://127.0.0.1:8091 --acp'  # gate + bridge + prompt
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
ENERGY_ENDPOINT=http://127.0.0.1:9123/energy POWERGATE_PORT=8091 python3 powergate/server.py
watch -n1 curl -s localhost:8091/power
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
| inline `<audio\|>` token in Gemma 4 MLX output | `logit_bias` missing or MTP speculative draft enabled on `mlx-vlm 0.8.1` | verify `params.logit_bias` (`258882`/`258883: -100`) on Mac channels and leave `MLX_DRAFT_MODEL` unset |
| `libcublas.so.12: cannot open shared object file` on Jetson | JetPack CUDA library dir missing from `ldconfig` cache | add `/usr/local/lib/ollama/cuda_jetpack6` to `/etc/ld.so.conf.d/fluxibri-llama.conf` and run `sudo ldconfig` |
| coherent request, garbage answer | a ternary GGUF was loaded by a build without ternary support | restart with the PrismML build |
| `503` although the sun shines | `battery_charge_w` eats the surplus | `/power` shows the subtraction |
| lease log: `only N MiB reclaimable — not booting the guest` | the host (coding/editor sessions) is the memory consumer | expected behaviour: the session keeps the RAM; close something or wait |
| lease log: `use failed … needs 8 GiB for the desktop` | the engine's RAM floor: a 13 GiB guest is the minimum (`OMARCHY_VM_MEM`) | `OMARCHY_VM_MEM=13G deploy/hosts/omarchy/omarchy-vm.sh`, or read the engine PR question |
| doctor: `channels down` → `omarchy/text` | the guest is leased off (its tailscaled is down too) or the share was never published | open the lease (`--once --share`) or run `scripts/omarchy_pair.py` and paste the channel it prints |

## Logs

The gate logs one line per request to stderr and nothing else; launchd writes
to `~/Library/Logs/powergate.log` (and `~/Library/Logs/vision.log` for the
unified MLX server), while Linux worker units log to the systemd journal. A
restart is cheap: the gate is stateless, and the model server reloads cleanly
on startup.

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

The workstation gate is stateless: `git pull && make setup` updates the
workstation services (and `python3 scripts/setup.py --install-gate` refreshes
the gate and `sessiond` LaunchAgents when templates change). On the Jetson
worker, pull with `git -C /opt/fluxibri/src pull` and restart `llama` when the
unit or model file changes; there is no cache to invalidate.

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

## Snapdragon/HTP runtime status (2026-12-07)

The deployed build reaches the DSP and creates sessions, but inference does
not start yet. Root cause was isolated on the target (generic Ubuntu
Qualcomm kernel, DSP `cdsp`): what follows is the evidence chain so the next
session does not re-derive it.

Working: DSP `running` (remoteproc), `HD 0 was encoded as TARGET001` item
skipped). The DSP binaries ship in the package and discover
`HTP0`; `FASTRPC_IOCTL_INIT_CREATE` and control `FASTRPC_IOCTL_INVOKE`s
return success; small dma-heap maps (`<= 16 MiB`) succeed; 23 control
invokes answer normally. The DSP never crashes during the failures below.

Two device-side blockers, both reachable without touching llama.cpp:

1. **libadsprpc opens the secure CDSP node first.** `open_device_node()`
   (Qualcomm fastrpc userland, `src/fastrpc_apps_user.c`) tries
   `/dev/fastrpc-cdsp-secure` and only falls back to the non-secure node on
   `ENOENT`/`EACCES`. Both nodes are group-accessible, so the process binds
   to the secure context bank (`compute-cb@1` in the kernel log) and the
   fastrpc driver rejects larger dma-heap maps there:
   `failed to map buffer` / userland `FASTRPC_IOCTL_MEM_MAP` returns
   `ENOMEM`. Reproduction-free workaround for the first blocker: a small
   `LD_PRELOAD` shim (about ten lines of C, kept as
   `lib/nosecure-preload.c` next to the deploy) that answers `ENOENT` for
   paths containing `fastrpc-cdsp-secure` and lets the documented fallback
   branch take over. After the shim, the same maps succeed on the
   non-secure node.
2. **The kernel fastrpc driver lacks DSPQUEUE notifications.**
   `ggml-hexagon` drives every batch completion through `dspqueue_read`
   (`ggml/src/ggml-hexagon/ggml-hexagon.cpp`, `push`/`pop`); on this kernel
   the driver-side counterpart of the dspqueue signal path is absent
   (fastRPC module is the mainline subset: buffer/ctx/ioctl symbols only, no
   dspqueue/notify symbols). Result: every `dspqueue_read` waits on
   `DSPQUEUE_SIGNAL_RESP_PACKET` and expires with error 12 once per second
   (visible in the user journal: `dspqueue/dspqueue_cpu.c:2329`), the
   process never aborts and hangs past `threadpool init`. `GGML_HEXAGON_OPPOLL`
   only changes the timeout style of the same broken wait.

Unblocking directions, in rising effort: get a Qualcomm-vendor fastrpc
kernel module with DSPQUEUE support for the target kernel; or patch
`ggml-hexagon` to complete batches through the legacy
`FASTRPC_IOCTL_INVOKE` path (which demonstrably works) and keep dspqueue as
an option. The build side of this repository needs no change for either.

#### HTP runtime deep-dive, 2026-12-07/08 (status: root cause isolated,
kernel-side fix in progress)

First session result: the INIT-handle `-EPERM` refusal of the stock Ubuntu
module (45 KB mainline subset) was the first blocker. A patched build of
the upstream v7.2 fastrpc driver (INIT-handle guard removed, ~872 KB,
deployed as module name `fastrpc3` next to the blacklisted stock
`fastrpc.ko.zst`) fixed this: queue creation now succeeds on the DSP and
the invoke-only tests pass.

Measurements since then pin the remaining seam precisely:

- A standalone `dspq_probe` against the CPU-side libdspqueue (v1.0.8
  userland) shows the complete dspqueue CPU engine works against the
  patched driver: `dspqueue_create` succeeds (ERP-queue handshake OK,
  the DSP side is version-aware), `dspqueue_export` succeeds,
  `dspqueue_write_noblock` places a packet (stats confirm 1 packet /
  24 bytes in the write queue), `dspqueue_get_stat` works and returns
  `DSPQUEUE_STAT_SIGNALING_PERF = 100` (`reduced signaling`) - the DSP
  reports its mode. Only reads time out (`AEE_EEXPIRED`): no response
  packet is ever delivered to the CPU.
- The CPU-side receive thread of dspqueue sits in a blocking
  `dspqueue_rpc_wait_signal` invoke on the DSP-side
  `libdspqueue_rpc_skel.so` service (strace confirms one unfinished
  `FASTRPC_IOCTL_INVOKE` for that thread). That service is the one that
  would return "a queue has data" - it never returns.
- The userland v1.0.8 never uses kernel driver signaling
  (`ioctl_signal_*` are `AEE_EUNSUPPORTED` stubs and the capability probe
  for `DSPSIGNAL_DRIVER_SUPPORT` (attr 259) short-circuits in
  `ioctl_getdspinfo`), so both sides run in wait-counts mode. The
  CPU-side waits on a condvar that only the receive thread wakes, and
  that thread waits on the DSP.
- The DSP shell answers the `wait_signal` service only through the
  dedicated DSP-signal channel between the fastrpc driver and the DSP
  root PD (Qualcomm series "misc: fastrpc: Add DSP signal support",
  patch 14/16, lore 2024-02, plus the remote-heap patches of the
  2024-05 follow-up). Without those patches the DSP never schedules the
  wait_signal reply, hence the silence. This is the remaining kernel-side
  gap to port into our `fastrpc3` module.
- Inbound-message evidence: our instrumented driver hex-dumps unmatched
  incoming messages. The recurring capture is the 24-byte PD-exit
  notification with sentinel context `0xabcdabcd` (documented upstream as
  `FASTRPC_DSP_PD_NOTIFY_CTX`); it is harmless noise, and a 2026 mainline
  patch exists that simply drops it. It should be ported too, since it
  can complete an unrelated in-flight context when idr slot 188 is
  occupied.
- During one `fastrpc_test` run the CDSP suffered a fatal error
  (`sleep_statsi.c:537`) and recovered via remoteproc - consistent with
  DSP-side services starving on unanswered CPU-side requests.
- Operational lesson: the fastrpc driver's remove path self-deadlocks on
  this kernel (a `modprobe -r` left the module mutex held, and a sysfs
  unbind of the rpmsg device hung the same way). Runtime module swapping
  is not possible on this device; drivers are selected at boot by
  blacklisting stock `fastrpc` and shipping the own module under a
  different module name (currently `fastrpc3.ko`, driver name
  `qcom,fastrpc3`, chardev names unchanged `/dev/fastrpc-*`).

Planned kernel-side fix (next session): port the dspsignal engine and the
rpmsg signal handler of the Qualcomm series into `fastrpc3.c` together
with the sentinel-drop, extend the UAPI header on the host, rebuild and
reboot once, then verify `fastrpc_test` 3/3 PASS and rerun the HTP tests
(0.5B, then Qwen3-4B with `-ngl 99`). Patch sources are cached under
`~/llama.cpp/abmod/patches/` on the device.

### Round 2 refinement (late evening): CPU-side dspqueue chain fully green,
DSP-side skel worker silent

A standalone probe (`abmod/dspq_probe4.c`, compiled against
`~/npu/fastrpc/inc`, `-ladsprpc`, preload shim active) exercises the exact
userland stack the ggml run uses, without ggml:

- `remote_session_control(FASTRPC_GET_URI, ...)` yields the qualified
  skel URI (`...&_dom=cdsp&_session=0`); `dspqueue_rpc_open` succeeds.
- `dspqueue_create(CDSP)` → 0, `dspqueue_export` → qid, `is_imported → 0`
  (expected: no DSP PD imported), `write_noblock` → 0, and an explicit
  `dspqueue_rpc_signal(handle)` → 0: the CPU→DSP nudge RPC is accepted
  cleanly by the DSP with this kernel driver.
- `read(20 s)` expires with error 12 — correct for a queue that nobody
  imports.

So kernel path, root-PD dspq skel, queue handles, export hash, shared
memory CPU→DSP and the signal RPC all work against `fastrpc3`. The signal
LACK in the kernel is not what stalls the v1.0.8 userland path: in the
populated source of truth (`~/npu/fastrpc`, up to v1.0.10) `ioctl_signal_*`
is hardcoded `AEE_EUNSUPPORTED` and `ioctl_getdspinfo` forces
`*capability = 0` for attrs ≥ 256 (`DSPSIGNAL_DRIVER_SUPPORT` = 259) — the
library always runs its software fallback with wait-counts, so the
kernel-side dspsignal port is not load-bearing for the current failure.

The shadow run (fresh `cdsprpcd`, `qwen2.5-0.5b-instruct-q4_0.gguf`,
`-ngl 99`) shows an identical stall pattern (`threadpool init`, then one
`dspqueue_cpu.c:2329 wait_signal_locked` error 12 per second, only the
0xabcdabcd PD-exit sentinel moving in the reverse direction). Spawn, load
and `htp_iface_init` control invokes stay green. The open point is inside
the DSP-side worker of the skel session (import of the CPU queue or its
first wait), which no CPU-side trace can see.

Operational lesson recorded: `cdsprpcd.service` (static unit,
`RestartPreventExitStatus=32`) exits with 32 (`AEE_EITEMBUSY`) when a
second root-PD session shows up — dspq probes and `fastrpc_test` runs kill
it as a side effect. Restart the daemon after any probe or test before the
next model run. It runs unprivileged with `ADSP_LIBRARY_PATH` set:
attachguestos, adsp_default_listener and geteventfd all open green
(spawn 12–13 ms).

Rejected DSP-log route: mini-dm (from the SDK
`tools/debug/mini-dm/Ubuntu`, x86_64) does run under
`qemu-x86_64 <full interpreter> --library-path ...` with a hand-built
rootfs of six host libs, but demands QUTS ( Qualcomm Unified Tracing
Suite”) and reads logs over USB diag rather than glink — dead end on the
T14s. DSP-side FARF stays invisible until the kernel reverse-RPC minimum
(sentinel drop, apps_mem / signal routing) is in place.

Artifacts on the device: `abmod/dspq_probe3.c`/`dspq_probe4.c` (variants),
`abmod/htp_union-runner.sh` (runner that recycles `cdsprpcd` first, uses
the correct `llama-completion` and GGUF paths, then dumps the run, daemon
and journal tails), cleaned patch texts `abmod/patches/s{01,04,11,14}.patch`.



### Queue Monitor root cause, 2026-12-08 (kernel-side patch obsoleted)

The planned kernel-side fix (port `01/04/11/14` of the 2024-02 series into
`fastrpc3.c`) is **not** the blocker. The root cause is in the DSP shell /
libcdsprpc contract:

- The installed shells (`fastrpc_shell_unsigned_3` and `fastrpc_shell_3`) are
  `CDSP.HT.2.9.c1-00078-HAMOA-1`. `strings` on both confirm
  `"Queue Monitor supported. Importing Queue 0x%08llx requires packet_callback"`
  and the symbol `dspqueue_rpc_queue_monitor`. The ported 2024-05/2024-02
  "dspsignal" path does nothing about this.
- Queue Monitor mode creates no DSP-side consumer thread. Packets are
  dequeued only inside a host-issued invoke of `dspqueue_rpc` **method 9**
  (`dspqueue_rpc_queue_monitor`, one 8-byte in, one 4-byte out). Mainline
  libcdsprpc (v1.0.8) never makes that call and never detects the mode, so the
  host writes the request packet, signals the DSP (the signal RPC returns 0 —
  the DSP receives it), and the DSP-side monitor never advances the REQ read
  pointer. That is exactly the observed hang (one `wait_signal_locked` error 12
  per second in `dspqueue_cpu.c:2329`), also seen on the X1E80100 Samsung
  Galaxy Book4 Edge and X2 Elite per qualcomm/fastrpc#377.
- Proven on this T14s (2026-12-08): `create_queue2` (RPC method 10) succeeds on
  this shell and sets the mirror flag; a per-queue `queue_monitor` pump thread
  driven from `dspqueue_write_noblock()` lets the full path complete. With the
  patched lib, the 0.5B run finishes in under a second with coherent output;
  the unpatched system lib hangs at threadpool init (timeout, error 12/s,
  1 reboot-visible PD exit sentinel). `fastrpc_test -d 3 -U 1` on the patched
  lib: 2/3 pass (calculator + multithreading), 1 fail is the known
  `hap_example MEM dmahandle` 0x4e, unrelated to this fix.
- The patch is the `0003-dspqueue-add-Queue-Monitor-support-for-newer-CDSP-fi.patch`
  from the fastrpc#377 thread (n1c0la84, against libcdsprpc a56e9d4): adds
  `dspqueue_rpc_queue_monitor`/`dspqueue_rpc_create_queue2` stubs (method 9 and
  10), a `have_queue_monitor` flag and a per-queue `dspqueue_queue_monitor_thread`
  signaled from `dspqueue_write_noblock()`, and `create_queue2` with method 3
  fallback on older (non-QM) shells. It is conditional on
  `create_queue2` succeeding, so non-QM firmware is untouched.
- Kernel-side effect: the DSPSIGNAL ioctls and the PD-sentinel handling are
  still absent, so the `0xabcdabcd` PD-exit sentinel is still logged as a
  "No context ID matches response" on teardown — harmless, and the same noise
  the upstream unhandled-DSP-exit-notification patch silences (v2 upstream).
- `cdsprpcd` must be restarted after any probe/test (AEE_EITEMBUSY, exit 32)
  before the next model run; this was not a problem for the above runs.

Files on the device (under `abmod/`, not committed):
- `abmod/fastrpc-qm/` — clean checkout worktree of `8f59273` with the
  Queue Monitor patch applied, fully rebuilt (`make distclean` +
  configure + make + install) for a self-contained, reproducible build.
- `abmod/fastrpc-qm-install/` — the built prefix (`lib/`, `bin/`,
  `share/fastrpc_test/`, `include/fastrpc/`). `lib/libcdsprpc.so.1*` is the
  patched library; `bin/fastrpc_test` and `bin/fastrpc-healthcheck` are
  rebuilt test tools.
- `abmod/qm-sysroot/` — libyaml/libbsd/libmd when needed to rebuild
  (configure uses `PKG_CONFIG_SYSROOT_DIR=abmod/qm-sysroot`).
- `abmod/htp-runner.sh` — the production runner (fresh `cdsprpcd`, run with
  the patched lib, daemon log + journal tails). Replaces the previous
  `abmod/htp_union-runner.sh` (which uses the unpatched system lib and hangs).
- `abmod/patches/0003-dspqueue-add-Queue-Monitor-support-newer-CDSP.patch` —
  the Queue Monitor patch, re-usable for rebuilds.

### Adreno GPU via Vulkan (2026-12-08)

`vulkaninfo --summary` on the T14s, before the fix, reports **no devices**
(`rusticl` only, `0 devices`). The render node is
`/dev/dri/renderD128`, owned by `root:render` (gid 991), while the service
account sits in the `video` group — so the namespace cannot open it. The
fix is one command, run once:

```bash
sudo usermod -aG render <service-user>
```

Then a new session (`newgrp render` or fresh SSH/login). After the change,
`vulkaninfo` reports the Adreno X1-85 as the first GPU:

```text
GPU0: deviceName = Adreno X1-85
       driverID   = DRIVER_ID_MESA_TURNIP
       driverName = turnip Mesa driver (Mesa 26.0.8)
```

OpenCL is **not** exposed on this host: the `mesa-opencl-icd` is rusticl
(Intel/AMD) and reports 0 devices. GPU compute goes through Vulkan only
(ROCm is AMD-only). Do not attempt an OpenCL path on this host.

#### Native ARM64 CPU + Vulkan build & `Qwen4-35B-A3B` SSD-engram offload (2026-12-08)

A native `llama.cpp` build on the T14s with Vulkan enabled and OpenMP disabled
avoids OpenMP barrier overhead on the 12-core Oryon CPU while exposing the
Adreno X1-85 GPU (`Vulkan0`):

```bash
cmake -B build-opt -G Ninja -DCMAKE_BUILD_TYPE=Release \
  -DGGML_VULKAN=ON -DGGML_OPENMP=OFF -DGGML_NATIVE=ON \
  -DLLAMA_CURL=OFF -DLLAMA_BUILD_TESTS=OFF
cmake --build build-opt -j "$(nproc)" --target llama-cli llama-server llama-completion llama-bench
```

Operational notes for this build:

- **Always pass `-fit off` on T14s Vulkan runs.** Without it, `common_fit_params`
  crashes in `ggml_backend_sched_split_graph` on some models (observed on LFM3).
- **35B models on 30 GiB RAM:** Dense/full-RAM 22+ GiB weights remain out of
  reach on Hexagon (32-bit SMMU per-session VA limit) and tight in unified RAM,
  but **`Qwen4-35B-A3B UD-IQ2_XS`** runs cleanly on Oryon CPU when its 11.52 GB
  per-layer engram table stays lazy-mmapped on NVMe:
  `--load-mode mmap --lazy-mode on -ot per_layer_token_embd=CPU -ngl 0 -t 8 -tb 10 -c 8192 -fa on -fit off`.
  Use FP16 KV cache (Q8 KV dequant is slower on Oryon) and optionally add
  `--spec-type draft-mtp` for structured tool-calling workloads (+44% measured
  on tool calls).
- **On-demand user unit:** `fluxibri-qwen4.service` (`:8089`, alias
  `qwen4-35b-a3b`) is installed as a disabled user systemd unit so it only
  occupies page cache when explicitly started (`systemctl --user start
  fluxibri-qwen4`).

### T14s active Hexagon NPU service & IOVA stability (2026-12-08)

`fluxibri-lfm3.service` runs `LFM3-1.7B-QAD-Q4_0` on Hexagon HTP v73 (`:8087`,
alias `lfm3-1.7b`) as a persistent user systemd unit with user lingering
enabled (`loginctl enable-linger <service-user>`).

Key stability & tuning settings (verified via `llama-bench` and restart loops):

- `GGML_HEXAGON_BACKEND=1`, `GGML_HEXAGON_HTP_ARCH=v73`,
  `GGML_HEXAGON_OPPOLL=1`, `GGML_HEXAGON_OPBATCH=512`,
  `GGML_HEXAGON_POWER_MODE=sustained_high_performance`,
  `GGML_HEXAGON_FA_SELECT=3`, `GGML_HEXAGON_MBUF="256M,256M"`.
- Keep `-ub 512 -c 16384 -fa on -fit off --parallel 1 --reasoning-budget 96`.
  Raising `-ub 1024` at `-c 16384` triggers `ggml-hex: fastrpc_mmap failed`
  during warmup; keeping `-ub 512` eliminates restart failures.
- `TimeoutStopSec=5` ensures clean DSP teardown on service restarts without
  wedging remoteproc.

### 35B/7B failure signatures (2026-12-08)

Two dated failures pin the "larger model" boundary. Both wedge the DSP;
restart the remoteproc after each before the next run.

- **35B (Qwen3.6-35B-A3B, UD-Q4_K_M):** aborts at load. `ggml-hex:
  fastrpc_mmap failed` / `failed to map buffer, fd = N`. The kernel logs
  `qcom,fastrpc3-cb ... failed to map buffer, fd = N` with no size;
  `iommu_dma_map_sg` returns `-ENOMEM` (host IOMMU ran out of I/O virtual
  addresses). The embedding tensor (`token_embd.weight`, ~540 MB, indivisible)
  needs a ~1 GiB-aligned gap and cannot be split by
  `GGML_HEXAGON_MBUF`. A 10-session attempt fails earlier:
  `FASTRPC_RESERVE_NEW_SESSION` returns `error 0x8a` at virtual 3
  (ggml-side, not the kernel). Without a kernel-side IOMMU change this is
  not reachable.
- **7B Omni (Qwen2.5-Omni-7B-Q4_K_M):** loads but the compute graph fails
  with the same `ggml-hex: fastrpc_mmap failed` signature (kernel logs
  `failed to map buffer, fd = 21`). This is the same IOMMU-VA boundary,
  not a ggml-side bug.

The 0.5B Qwen2.5 Q4 remains the clean verification path. The Queue
Monitor fix (libcdsprpc) is unchanged; the same model still decodes
~103 tok/s eval / ~133 tok/s prompt, exit 0.
