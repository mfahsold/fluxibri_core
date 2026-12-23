---
title: Implementation & integration guide
description: One place for client implementations, the Powergate refusal contract, on-demand workers, CLI, MCP and GUI surfaces, code ownership, and verification.
updated: 2026-12-22
search:
  boost: 1.5
---

# Implementation & integration guide

This is the entry point for implementing a client, worker, harness or UI
against Fluxibri. Detailed contracts stay in their reference pages; this page
connects them and gives the implementation order and ownership map.

## Guide map

| You are working on | Start here |
|---|---|
| Using Fluxibri at home | [Household guide](guide.md) · [Everyday examples](user-journey.md) |
| Installing or operating devices | [Install](install.md) · [Operations and upgrades](operations.md) |
| Implementing a client or harness | [Harness and API contract](harness-contract.md) · [This guide](#powergate-contract-for-clients) |
| Energy policy or a meter | [Energy signals and policy](power-signals.md) · [Architecture](architecture.md) |
| Images, pixel-art or 3D | [Media pipelines](pixelart-pipeline.md) |
| Editor or MCP integration | [ACP and MCP clients](harness-acp-bridge.md) |
| Changing Fluxibri itself | [Where to change what](#where-to-change-what) · [Invariants](invariants.md) · [Decisions](decisions.md) |

## Architecture boundaries

| Layer | Owns | Must not |
|---|---|---|
| `powergate/` | Energy admission, fail-closed decisions, capability routing, channel health, voice grants | Import third-party packages, grow a queue, or let a client override a verdict |
| `harness/` | Ask loop, memory, scheduler, durable tasks, multi-agent swarm, tool execution | Bypass Powergate or start workers directly |
| `fluxibri/` | Session service, turn planning, shared presentation, CLI/TUI backend, media pipeline client | Hold a second routing table or duplicate gate policy |
| `workers/` | Replaceable model, speech, image, pixel-art and 3D processes | Expose themselves as the public routing door |
| `clients/control/`, `app/`, `bridges/` | Shared local socket transport, macOS app, MCP and ACP adapters | Read private state that the session service does not expose |
| `deploy/` | Host profiles, units and environment examples | Contain application logic |

## Powergate contract for clients

Send model, image and 3D work to Powergate (`http://127.0.0.1:8091`), never
directly to a worker port. The gate is the single admission authority.

### Planning with `GET /power`

- `decision` is the **text** verdict for the requested `class` (`interactive`
  or `background`), with `allowed`, `tier`, `reason`, `retry_after_s` and
  `surplus_w`.
- `vision` is present when a vision channel is configured. It is the verdict a
  multimodal chat request would receive (`allowed`, `reason`, `code`, `model`,
  `surplus_w`, `min_surplus_w`, `retry_after_s`). Vision requires live surplus
  at `vision_min_surplus_w`; the text battery-buffer and tariff paths do not
  fund it.
- `voice` is present when a voice channel is configured (`allowed`, `reason`,
  `code`, `seconds`, `busy`, `image_busy`, `retry_after_s`).
- `mode`/`source` distinguish development mode (`off`) from simulated or
  exported readings. `mode=on` with a simulated plant still enforces admission.
- `/power` is for planning and UI. A request is admitted or refused by the
  `POST` it makes; do not treat `decision.allowed` as a reservation for a
  different capability.

### Inspecting channels with `GET /channels`

`/channels` is an inventory read; it never contacts a worker.

| Field | Meaning |
|---|---|
| `on_demand` | Worker sleeps when idle and starts on request through `workers/on_demand.py`; `/health`/`/healthz` answer without waking it, the first admitted request starts the backend, and an idle window stops it. Send work through the gate and allow the first-request latency instead of treating an idle backend as an outage |
| `circuit_open` | Breaker state: stays `false` until repeated observed failures trip it; it is **not** a liveness flag |
| `circuit_failures` | Observed failures since the last success |
| `last_outcome`, `last_status` | Last observed upstream result (`null` before the first request), for example `upstream_error` / `502` |
| `wanted` | Requests that wanted this channel while its breaker was open |
| `inflight`, `max_inflight`, `energy` | Current slots and served watt-hours |

Use `fluxibri fleet` or `fluxibri doctor` for active probes of resident workers.
For an on-demand worker, sleeping between requests is normal and the first
request pays the model-start latency. Model channels keep a small on-demand
proxy on the public port (`/health` and `/healthz` do not load the model); the
first admitted request starts the backend on loopback and an idle window stops
it again (900 s for models, 1800 s for audio workers). Size client timeouts
for that cold start (a 600 s timeout is appropriate for image renders) and let
the gate reach the worker instead of reporting an idle backend as a permanent
outage.

### Refusal contract

Every refusal identifies a class, a stable code and a wait where applicable.

| Status | `error.type` | `error.code` | Client action |
|---|---|---|---|
| `503` | `power` | `insufficient_surplus` | Queue/defer; show "waiting for power"; retry after `Retry-After` / `error.retry_after_s` |
| `503` | `power` | `background_wait` | Keep in the background queue until batch surplus arrives |
| `503` | `power` | `stale_signal` | Fail closed; show power unavailable and retry later, never fall back to a cloud model |
| `503` | `power` | `power_deferred` | Generic deferred power verdict; honour the wait |
| `503` | `power_busy` | — | Active work or a voice session holds the surplus; queue and honour `Retry-After` |
| `503` | `power_budget` | — | Background daily Wh budget spent; wait for the next budget window |
| `429` | `capacity` | — | All eligible worker slots are busy; retry after `Retry-After` |
| `503` | `model_loading` | `model_loading` | On-demand model is still starting; body has `loading: true`, `retry_after_s`; retry within a bounded window while showing loading progress |
| `503` | `context_unavailable` | `context_unavailable` | The worker could not verify its input token count; treat as a bounded worker retry, not a permanent outage |
| `503` | `upstream` | — | Worker/connection failure; use bounded backoff and let the breaker recover |
| `503` | `image_unavailable` | — | No image worker configured or gate image health is false |
| `400` | `bad_request` / `unsupported_capability` | — | Fix the request (for example use `width`/`height` or `target`, not a `size` string) |
| `410` | `session` | — | Voice grant revoked or expired; end the session cleanly |

Power refusals carry `error.type=power`, `error.code`, `error.retry_after_s`,
`Retry-After`, and the headers `X-Fluxibri-Error-Type` and
`X-Fluxibri-Error-Code`. Match code or header, not the human-readable
`message`. Accepted responses carry `X-Fluxibri-Channel`,
`X-Fluxibri-Request`, `X-Power-Model` and, where granted, `X-Power-Tier`,
`X-Power-Surplus-W`, `X-Power-Job-Class` and `X-Power-Tokens`. Preserve
`X-Fluxibri-Request` in client logs so a failure can be traced to the gate log.

### Client implementation order

1. **Plan, then request.** Read `/power` for the right capability verdict and
   display state; send the actual `POST` and treat its answer as authoritative.
2. **Route by capability.** Text and vision use `/v1/chat/completions`
   (an image content part selects vision). Images use `/v1/images/*` and name
   the model, for example `image:pixelart`. Voice uses `POST /v1/session`, not
   chat completions.
3. **Treat `503` and `429` as scheduling answers.** Put the work in a queue with
   the earliest retry from `Retry-After`; never retry hot or fall back to a
   hosted provider. A `503 model_loading` response from an on-demand worker
   means the backend is starting, not broken: show that state and retry
   within a bounded window rather than reporting an unreachable worker.
4. **Classify errors by code.** Use `error.code` first, then `error.type`, then
   HTTP status. Do not label a gate policy refusal as `upstream_error`.
5. **Expect cold starts.** On-demand workers may be asleep. Use the documented
   request timeout (for example 600 s for image renders) and bounded transport
   retries; do not pre-probe or start worker ports from the client.
6. **Parse agreement headers and payloads defensively.** Use the model and
   channel the gate reports; for images use `data[0].b64_json` and, when
   requested, `data[0].cutout_b64_json` / `data[0].layers.cutout`.
7. **Respect voice lifecycle.** Renew grants at turn boundaries; on `410` end
   the conversation with a spoken goodbye, not a dead microphone.

### PxlTshirt-style image client checklist

- For a prompt-directed subject, first call the gate's
  `POST /v1/images/edits` with `model: "image:flux2-klein-4b"`, the base64
  reference `image`, `prompt`, and `width` and `height`. Use
  `/v1/images/generations` without `image` for a new subject. This is a
  separate render, not a guarantee that the subject is isolated correctly.
- For pixel conversion, send the first response's `data[0].b64_json` to a
  second `POST /v1/images/edits` with `model: "image:pixelart"`, `image`,
  `prompt`, `width`, `height`, and `cutout: true`. The current XPixel edit
  path requires but does not use the prompt; without an external renderer it
  converts the supplied image rather than following new composition instructions.
  The second reference must be JPEG or PNG, at most 4096 pixels per side and
  16 MiB; resize or re-encode a larger first result. Both calls go through the
  gate and each can be refused or deferred. The first MFLUX render is also
  limited to 4096 pixels per side; for large prints, render a modest
  composition (for example 1024–1536 px; 2048 px only when the operator
  accepts its memory/swap cost) and let the pixel-art stage produce the final
  print canvas.
- `width` and `height` are both required, multiples of 16 from 256 to 4096.
  Pixel conversion also accepts `target` (`WxH`, multiples of 16 from 256 to
  5120; 4000×4000 is valid), `native_size` (12–2048) and optional `palette`,
  `outline`, `pixel_perfect`, and `variation`. Do not send `size`. A 4000 px
  canvas is not automatically 4000 px of detail: the real detail is
  `effective_native_size`/`native_grid`. For detailed prints use a base render
  at least as large as the requested grid:
  - 1536 px base → `native_size: 1000`, `target: "4000x4000"` (4×) or
    `native_size: 1024`, `target: "4096x4096"` (4×);
  - 2048 px base → `native_size: 2000`, `target: "4000x4000"` (2×) or
    `native_size: 2048`, `target: "4096x4096"` (2×).
  Smaller grids such as 128 or 512 remain valid for chunkier pixel-art styles
  and fast draft renders, but are not substitutes for a detailed base. Check
  `render_settings.source_grid` and `render_settings.source_limited`; nearest
  scaling cannot add detail the base image did not have. For large prints set
  `include_legacy_cutout_alias: false`, use a bounded palette (for example
  `palette: 32`) and `binary_alpha: true` when hard 0/255 DTF alpha is wanted.
  For a transparent decal use `data[0].layers.cutout` when present, not the
  opaque primary canvas. Verify that the cutout contains the intended subject;
  neither model guarantees this. Requesting a cutout without an available
  cutout source can yield no cutout layer.
- Sprite sheets use `POST /v1/images/sprite-sheet` with `frames`, `cols`,
  `rows`, `padding` as supported by the worker.
- Vision analysis uses a chat request with an image content part and should
  read the `vision` block from `/power` for UI planning. Image rendering is
  admitted per request; handle its `503` code as a queue/defer state.
- Map `insufficient_surplus`, `background_wait` and `power_busy` to a waiting
  queue; `capacity` to a busy worker; `power_budget` to the daily budget;
  `stale_signal` to power unavailable; `upstream` to a retryable transport
  problem. This is what keeps "Nächster Anlauf" from replacing "Warteschlange"
  on a solar refusal.
- Sleeping on-demand workers are normal. Send the request to the gate, allow
  the cold-start latency, and do not manually start the worker or abandon the
  gate because an idle port refused a probe.

## Desktop control bridge (DeskDive)

DeskDive is an optional, separate Rust desktop-control executable
(`MIT OR Apache-2.0`) integrated through `fluxibri/desktop.py`. It gives an
agent HUD-free screen observation, pointer/keyboard actions, overlays and a
local Confirm gate. Fluxibri owns only the bridge configuration and keeps
DeskDive's model roles on Powergate; no hosted model keys are added.

### Setup

1. Install the pinned DeskDive release (`v0.4.2`) from its GitHub Releases
   page, verify the archive against `SHA256SUMS`, and place `deskdive` on
   `PATH` or set `DESKDIVE_BIN`. The bridge never downloads or patches the
   binary.
2. Write the Fluxibri-managed configuration (default
   `~/.fluxibri/deskdive.toml`, private `0600`):
   ```bash
   fluxibri desktop setup
   fluxibri desktop status
   fluxibri desktop doctor
   ```
   `setup --force` replaces an existing file. `config` prints the effective
   TOML. Set `FLUXIBRI_DESKDIVE_CONFIG` to use another config path;
   `FLUXIBRI_URL` selects the gate.
3. On macOS grant **Screen Recording** and **Accessibility** to the terminal
   or coding-agent host that launches DeskDive, then reopen that host. Linux
   X11 has full capture/input/HUD support; native Wayland is capture-only and
   keeps confirmation fail-closed.

The generated configuration routes `brain` to Powergate's
`http://127.0.0.1:8091/v1` endpoint with the `fleet` alias (the gate picks the
worker from live energy and capability), sets `speech = "disabled"`,
`decide = "local"`, `motor = "direct"` and `verify = "os"`, and sends
`X-Job-Class: interactive` on model HTTP requests. DeskDive therefore adds no
cloud fallback and keeps its local **Confirm** gate for risky actions; an
external MCP caller cannot approve a confirmation. Override the gate with
`FLUXIBRI_URL` (or the Fluxibri config `runtime.gate_url`) and the model alias
with `FLUXIBRI_DESKDIVE_MODEL`.

### Running and MCP

- Standalone session through the gate: `fluxibri desktop run --text-only`
  (add `--prompt` for a one-shot command; omit `--text-only` to use the
  configured voice path, which is disabled by the Fluxibri template).
- Interactive console: `fluxibri desktop ui`.
- Resident daemon and session control: `fluxibri desktop daemon ...` and
  `fluxibri desktop session ...` (for example `fluxibri desktop daemon
  status`, `fluxibri desktop session pause`).
- Desktop tools for a coding agent over MCP stdio:
  ```bash
  fluxibri desktop mcp --print-config   # JSON snippet for the host
  fluxibri desktop mcp --headless       # serve desktop_observe/desktop_act/...
  ```
  The snippet registers `fluxibri desktop mcp`, which runs DeskDive with the
  Fluxibri config and `--headless` by default; pass `--with-hud` to keep the
  floating HUD pill. This is an **active desktop-control** MCP server separate
  from the read-only `fluxibri mcp` status server.
- The read-only MCP tool `fluxibri_desktop_status` reports whether DeskDive is
  installed, its version, config path, doctor result and daemon/session
  readiness. `fluxibri status` does not spawn DeskDive.

### Small VMs

The default integration belongs on the machine with the visible desktop, so
it needs no extra VM. A small Linux X11 VM is useful only when you want an
isolated headless browser/layout target; run DeskDive there as a normal host
with its own `fluxibri desktop` config and do not add a cluster controller to
Fluxibri (repository rule 7: no cluster or control plane). Keep such a VM
optional and operator-managed.

## Where to change what

| Change | Code and tests |
|---|---|
| Energy threshold or policy field | `powergate/policy.py`, `powergate/test_policy.py`, `verification/Powergate.lean`; policy thresholds live in `Policy` |
| HTTP refusal/route shape | `powergate/server.py`, `powergate/routing.py`, `powergate/test_server.py`, `powergate/test_routing.py`, `docs/decisions.md` |
| Shared client status fields | `fluxibri/power.py`, `fluxibri/presentation.py`, `tests/session/test_shared_core.py` |
| Session service or turn plan | `fluxibri/service.py`, `fluxibri/api.py`, `fluxibri/task_profile.py`, `tests/session/test_session.py` |
| Ask, memory, scheduler, swarm | `harness/`, matching `harness/test_*.py` |
| Desktop bridge (DeskDive) | `fluxibri/desktop.py`, `bin/fluxibri.py` (`fluxibri desktop`), `tests/session/test_desktop.py`, `clients/control/src/mcp.rs` |
| Worker or media operation | `workers/<name>/`, `fluxibri/image_runtime.py`, `fluxibri/pipeline.py`, `tests/session/test_*` |
| On-demand worker lifecycle | `workers/on_demand.py`, `scripts/setup.py` (workstation LaunchAgents), `deploy/hosts/*/*.service`, `tests/session/test_on_demand.py` |
| CLI subcommand | `bin/fluxibri.py`, `fluxibri/ui_strings.py` (display copy), `scripts/test_launcher.py` |
| MCP tool | `clients/control/src/mcp.rs`, `fluxibri/api.py`, `scripts/test_launcher.py` / Rust tests |
| macOS app | `app/src/`, `make app`, `make verify-native` |
| Documentation and navigation | `docs/`, `mkdocs.yml`, `README.md`; run `make links` |

## CLI, MCP and Mac app surfaces

The three surfaces share the local session service and the same Powergate
contract; they do not implement separate admission rules.

- **CLI (`fluxibri`):** run `fluxibri --help` for grouped commands. Common
  entry points are `fluxibri "question"`, `fluxibri status --json`,
  `fluxibri fleet`, `fluxibri hosts`, `fluxibri service status`,
  `fluxibri 3d`, `fluxibri photo`, `fluxibri map`, `fluxibri desktop ...`,
  `fluxibri acp` and `fluxibri mcp`. See [Household guide](guide.md) for
  everyday flows.
- **MCP (`fluxibri mcp`):** read-only stdio tools `fluxibri_status`
  (power including text, vision and voice availability), `fluxibri_queue`
  (scheduler state and task counts), `fluxibri_desktop_status` (optional
  DeskDive bridge readiness) and `fluxibri_3d_status` (one explicitly shared
  3D task and artifact links via `fluxibri://3d/...` resources).
  [ACP and MCP setup](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client).
- **Mac app (`app/`):** menu-bar window with **Ask**, **Conversations** and
  **Tasks** tabs. **More** contains **Settings** (Saved memories only,
  Dossiers & Swarm…, Network…), **Getting started**, **Diagnostics** and
  **Quit Fluxibri**. Diagnostics shows the same power summary, vision state,
  desktop-bridge state and document folders returned by the session service.
  The terminal menu (`fluxibri` with no arguments) offers the household
  shortcuts and quick guide.

## Verification and rollout

```bash
make verify-local     # gate, harness, session, ACP, strings, links, ports
make verify           # verify-local + voice tests + native audio client
make doctor-dev       # isolated runtime, simulated plant, fixture worker
make doctor           # live installation and configured worker health
python3 scripts/release_audit.py  # compare deployed node stamps with HEAD
```

For a source release: run `make verify` and `make doctor-dev` before pushing,
refresh the workstation gate with `python3 scripts/setup.py --install-gate`
from the installed checkout, then update one remote device at a time with
`make install-<device> RESTART=1`. After each update confirm the readiness
probe, then run `make release-audit`, `fluxibri fleet` and `make doctor`. A
change to a port, contract or runtime also needs a record in
[Decisions](decisions.md).
