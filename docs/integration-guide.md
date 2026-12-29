---
title: Implementation & integration guide
description: One place for client implementations, the Powergate refusal contract, on-demand workers, CLI, MCP and GUI surfaces, code ownership, and verification.
updated: 2026-12-29
search:
  boost: 1.5
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Integration</div>

# Implementation & integration guide

One place for client implementations, the Powergate refusal contract, on-demand workers, CLI, MCP and GUI surfaces, code ownership, and verification.

</div>

This is the entry point for implementing a client, worker, harness, or UI
against Fluxibri. Detailed wire specs live in their reference pages; this page
connects them and gives the implementation order, refusal handling, and code
ownership map.

## Guide map

| You are working on | Start here |
|---|---|
| Using Fluxibri at home | [Household guide](guide.md) · [Everyday scenarios](user-journey.md) |
| Architecture, routing, and energy signals | [Architecture & routing](architecture.md) · [Energy signals & policy](power-signals.md) |
| Implementing a client or harness | [API & harness contract](harness-contract.md) · [Powergate contract](#powergate-contract-for-clients) |
| Editor (ACP) or MCP integration | [Editor (ACP) & MCP bridges](harness-acp-bridge.md) |
| Images, pixel-art, or 3D workers | [Media & 3D contracts](pixelart-pipeline.md) · [PxlTshirt print brief](pxltshirt-integration.md) |
| Installing or operating devices | [Install](install.md) · [Operations & runbook](operations.md) · [Fine-tuning](unsloth-workflow.md) |
| Benchmarks, hardware, and proofs | [Benchmarks](benchmarks.md) · [Models & hardware](models.md) · [Formal proofs](invariants.md) |
| Changing Fluxibri itself | [Where to change what](#where-to-change-what) · [Status (PRD)](prd.md) · [Decisions (ADR)](decisions.md) |

## Architecture boundaries

| Layer | Owns | Must not |
|---|---|---|
| `rust-gate/`, `powergate/` | Production Rust energy admission & stdlib Python reference/rollback, fail-closed routing, channel health, voice grants | Grow a queue, add cloud/model SDKs, or let a client override a verdict |
| `harness/` | Ask loop, memory, scheduler, durable tasks, multi-agent swarm, tool execution | Bypass Powergate or start workers directly |
| `fluxibri/` | Session service, turn planning, shared presentation, CLI/TUI backend, media pipeline client | Hold a second routing table or duplicate gate policy |
| `workers/` | Replaceable model, speech, image, pixel-art, and 3D processes | Expose themselves as the public routing door |
| `clients/control/`, `app/`, `bridges/` | Shared local socket transport, macOS app, MCP, ACP, and optional desktop/browser bridges | Read private state that the session service does not expose |
| `deploy/` | Host profiles, units, and environment examples | Contain application logic |

## Powergate contract for clients

Send model, image, and 3D work to Powergate (`http://127.0.0.1:8091`), never
directly to a worker port. The gate is the single admission authority.

### Planning with `GET /power`

- `decision` is the **text** verdict for the requested `class` (`interactive`
  or `background`), carrying `allowed`, `tier`, `reason`, `retry_after_s`, and
  `surplus_w`.
- `vision` (when configured) carries the multimodal chat verdict (`allowed`,
  `reason`, `code`, `model`, `surplus_w`, `min_surplus_w`, `retry_after_s`).
  Vision requires live surplus at `vision_min_surplus_w`; battery buffer and
  tariff paths do not fund it.
- `voice` (when configured) reports voice session eligibility (`allowed`,
  `reason`, `code`, `seconds`, `busy`, `image_busy`, `retry_after_s`).
- `burst` reports multi-model solar-burst eligibility (`allowed`,
  `min_surplus_w`, driven by `Policy.burst_min_surplus_w`, default `500.0 W`;
  `true` in `mode=off`, fail-closed on stale or refused signals).
- `mode`/`source` distinguish development bypass (`off`) from simulated or
  exported readings (`mode=on` with a simulated plant still enforces policy).
- `/power` is for planning and UI only. Every `POST` is admitted or refused on
  its own; never treat `decision.allowed` as a reservation.

### Inspecting channels with `GET /channels`

`/channels` is a passive inventory read. It may query an on-demand worker's
`/healthz` without waking the backend to report `backend_running`. `GET /v1/models`
uses the same passive `WarmProbe`: when the default `text` channel is a cold
standby `on_demand` worker, Powergate answers directly from configured
`fluxibri-pool` aliases and `fluxibri-channel` entries (including optional
`family`, `accelerator`, and `size_class`) without waking the backend, and
prepends live upstream models only when the channel is warm or direct.

| Field | Meaning |
|---|---|
| `on_demand` | Worker sleeps idle behind `fluxibri-on-demand` / `workers/on_demand.py`; `/healthz` stays passive, the first admitted request wakes the backend, and an idle window stops it (900 s models, 1800 s audio) |
| `backend_running` | Passive warm state from `/healthz` (`true` = warm; otherwise treated as cold) |
| `circuit_open`, `circuit_failures` | Breaker state (trips after repeated observed failures; **not** a liveness flag) and failure count since last success |
| `last_outcome`, `last_status`, `wanted` | Last observed upstream result (`null` before first call) and requests rejected while the breaker was open |
| `inflight`, `max_inflight`, `energy` | Active slot usage and served watt-hours |
| `family`, `accelerator`, `size_class` | Optional declarative `CHANNELS_JSON` metadata (`gpu\|npu\|cpu\|apple`, `small\|medium\|large`), echoed only when set so callers never guess hardware from names or watts |

Sleeping between requests is normal for on-demand workers. Size client timeouts
for cold starts (e.g. 600 s for heavy image renders) and use `fluxibri fleet`
or `fluxibri doctor` for active diagnostics on resident channels.

### Refusal contract

Match `error.code` (or `X-Fluxibri-Error-Code`) first, then `error.type`
(`X-Fluxibri-Error-Type`), then HTTP status — never parse the human `message`.

| Status | `error.type` | `error.code` | Client action |
|---|---|---|---|
| `503` | `power` | `insufficient_surplus` | Defer; retry after `Retry-After` / `error.retry_after_s` |
| `503` | `power` | `background_wait` | Keep in background queue until batch surplus arrives |
| `503` | `power` | `stale_signal` | Fail closed; retry later, never fall back to cloud |
| `503` | `power` | `power_deferred` | Generic deferred power verdict; honor wait |
| `503` | `power_busy` | — | Active work or voice lease holds surplus; honor `Retry-After` |
| `503` | `power_budget` | — | Daily background Wh budget spent; wait for next window |
| `429` | `capacity` | — | All eligible worker slots busy; retry after `Retry-After` |
| `503` | `model_loading` | `model_loading` | On-demand model still starting (`loading: true`, `retry_after_s`); retry within a bounded window |
| `503` | `context_unavailable` | `context_unavailable` | Worker could not verify input tokens; bounded worker retry |
| `503` | `upstream` | — | Worker/connection error; bounded backoff while breaker recovers |
| `503` | `image_unavailable` | — | No image channel configured or image health is false |
| `400` | `bad_request` / `unsupported_capability` | — | Fix request payload (e.g. valid JSON object with non-empty `messages` objects on `/v1/chat/completions`, or `width`/`height`/`target` on image endpoints); rejected pre-proxy with zero worker wakes |
| `404` | `unsupported_endpoint` | `unsupported_endpoint` | Unsupported `/v1/*` path (e.g. `/v1/messages`, `/v1/responses`); rejected pre-proxy with zero worker wakes |
| `410` | `session` | — | Voice grant revoked or expired; end session cleanly |

Accepted responses carry `X-Fluxibri-Channel`, `X-Fluxibri-Request`,
`X-Power-Model`, and where granted `X-Power-Tier`, `X-Power-Surplus-W`,
`X-Power-Job-Class`, and `X-Power-Tokens`. Log `X-Fluxibri-Request` to correlate
client errors with gate logs.

### Client implementation order

1. **Plan, then request.** Poll `/power` for UI and scheduling; treat the
   actual `POST` verdict as authoritative.
2. **Route by capability.** Text/vision use `/v1/chat/completions`; images use
   `/v1/images/*` with `model: image:<name>`; voice uses `POST /v1/session`.
3. **Treat `503` and `429` as scheduling answers.** Queue work until
   `Retry-After`, never retry hot or add cloud fallback. Treat `503 model_loading`
   as a bounded cold-start wait, not a dead worker.
4. **Classify by code, expect cold starts.** Use `error.code` / `error.type`,
   set realistic timeouts, and never probe or start worker ports from a client.
5. **Parse headers and media layers defensively.** Honor the served model and
   channel; read `data[0].b64_json` and optional `data[0].layers.cutout`.
6. **Respect voice lifecycle.** Renew grants at turn boundaries; on `410` close
   the session audibly rather than leaving a dead microphone.

### Media and print consumers

Generic image, pixel-art cutout, and 3D render worker contracts live in
[Media & 3D contracts](pixelart-pipeline.md). For the end-to-end two-stage
DTF print workflow, `preset: "pxltshirt-print"` quality checks, and physical
transfer checklist, see the [PxlTshirt integration brief](pxltshirt-integration.md).

## External coding harnesses & agent SDKs

External coding assistants and agent SDKs plug directly into Powergate over
`http://127.0.0.1:8091/v1` while Powergate stays the single admission and
routing authority. Any MCP-capable harness can also attach `fluxibri mcp`
([ACP and MCP bridges](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client))
to inspect live power verdicts and queue state alongside inference.

### Zero-bridge OpenAI `/v1/chat/completions` clients

| Client | Connection | Context & prompt notes |
|---|---|---|
| **OpenCode** | `@ai-sdk/openai-compatible` → `http://127.0.0.1:8091/v1` | ~5–7.6K base prompt; target a `>=16K` lane (`code` / `fleet`), set `limit.context`, and set unused tools to `"deny"` (not `"ask"`) so their schemas drop from the prompt |
| **Aider** | `OPENAI_API_BASE=http://127.0.0.1:8091/v1` (`openai/fleet`) | Lean ~1.5–3K prompt (`--map-tokens 1024`); diff edits fit `large_max_tokens=2048` and 8K–16K lanes cleanly |
| **Zed** | `fluxibri acp` (stdio) **or** direct `openai_compatible` provider | ACP fits 8K slots and renders `503 Retry-After` as a readable turn ([ACP setup](harness-acp-bridge.md)); direct `openai_compatible` adds native streaming and full Agent Panel tools on 16K+ lanes |
| **Pi Coding Agent** | `api: "openai-completions"` → `http://127.0.0.1:8091/v1` | Fluxibri's reference harness (~0.5–2K prompt, fits 8K–16K; set `maxTokensField: "max_tokens"` and `supportsStore: false`, mirroring `deploy/harness/pi/models.json.example`) |
| **Continue** | `provider: openai`, `apiBase: http://127.0.0.1:8091/v1` | Fits 8K–16K in chat/edit; use a `>=16K` lane with explicit `contextLength` for agent mode (`capabilities: [tool_use]`) |
| **Cline / Roo Code** | `OpenAI Compatible` → `http://127.0.0.1:8091/v1` | Enable **Settings → Features → Use Compact Prompt** (shrinks the ~10–15K default prompt to ~1–3K) and target a 16K–32K lane |

#### Minimal OpenCode snippet (`~/.config/opencode/opencode.json`)

```json
{
  "$schema": "https://opencode.ai/config.json",
  "model": "fluxibri/code",
  "permission": {
    "webfetch": "deny",
    "websearch": "deny"
  },
  "provider": {
    "fluxibri": {
      "name": "Fluxibri Powergate (Solar)",
      "npm": "@ai-sdk/openai-compatible",
      "options": {
        "baseURL": "http://127.0.0.1:8091/v1",
        "apiKey": "fluxibri",
        "headers": {
          "X-Job-Class": "interactive"
        }
      },
      "models": {
        "code": {
          "name": "Fluxibri Code Pool (>=16K)",
          "limit": { "context": 16384, "output": 2048 }
        },
        "fleet": {
          "name": "Fluxibri Fleet (auto)",
          "limit": { "context": 16384, "output": 2048 }
        }
      }
    }
  }
}
```

Add `"X-Required-Tier": "large"` under `headers` if you want Powergate to
refuse `503` instead of serving a `small` tier during low surplus.

#### Minimal Aider and Zed snippets

```bash
export OPENAI_API_BASE="http://127.0.0.1:8091/v1"
export OPENAI_API_KEY="fluxibri"
aider --model openai/fleet --map-tokens 1024
```

In Zed (`~/.config/zed/settings.json`), either wire `fluxibri acp` under
`agent_servers` or register a direct `language_models.openai_compatible`
provider pointing `api_url` at `http://127.0.0.1:8091/v1` with `model: "code"`
(or `"fleet"`). For **Google Antigravity (`agy` CLI & Python SDK)**, see
[ACP and MCP bridges](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client).

### Operator tuning: `code` alias and `large_max_tokens`

- **Define `MODEL_POOLS_JSON.aliases.code` (`>=16K` tool-capable lanes):**
  Built-in Powergate aliases are `agent`, `fluxibri-small`, and `swarm`; logical
  aliases such as `fleet` and `code` are configured in `MODEL_POOLS_JSON.aliases`.
  Because Powergate's input-token pre-check skips requests carrying non-empty
  `tools`, tool-bearing coding harnesses do not trigger automatic `413`
  wider-peer failover. Restrict `aliases.code` to `>=16K` tool-capable lanes
  (excluding 4K–8K slots) so heavy coding prompts never land on an 8K worker.
- **Raise `large_max_tokens` for whole-file edits:** Powergate caps output
  tokens at `min(caller, decision.max_tokens)` (default `small=512`,
  `large=2048`, `batch=8192`). If whole-file tool edits hit
  `finish_reason: "length"`, set `"large_max_tokens": 4096` in `POLICY_JSON`
  or configure your harness to prefer diff-based edits.

### Unsupported `/v1/*` protocols fail closed pre-proxy

Powergate serves `/v1/chat/completions`, `/v1/models`, `/v1/images/*`, and
`/v1/session*`. Unsupported `/v1/*` endpoints — including Anthropic
`/v1/messages` (Claude Code) and OpenAI `/v1/responses` (Codex CLI `>=0.95`) —
fail closed pre-proxy with HTTP `404` (`error.type` / `error.code`:
`unsupported_endpoint`) without sampling power or waking any cold `on_demand`
worker. Clients that require `/v1/messages` or `/v1/responses` should run a
separate external loopback translator forwarding to
`http://127.0.0.1:8091/v1/chat/completions` on a 16K–32K+ lane (preserving
`503` and `Retry-After`) rather than adding stateful protocol adapters to
Powergate.

## Desktop control bridge (DeskDive)

DeskDive (`MIT OR Apache-2.0`) is an optional external Rust desktop-control
executable wired through `fluxibri/desktop.py`. Fluxibri owns only the bridge
config (`~/.fluxibri/deskdive.toml`, mode `0600`) and routes DeskDive's brain
through Powergate (`http://127.0.0.1:8091/v1`, alias `fleet`,
`X-Job-Class: interactive`, `speech = "disabled"`, `decide = "local"`), adding
no cloud keys and preserving DeskDive's local Confirm gate.

- **Install & configure:** Verify the pinned DeskDive release (`v0.4.2`)
  against `SHA256SUMS`, place `deskdive` on `PATH` (or `DESKDIVE_BIN`), then
  run `fluxibri desktop setup`, `status`, and `doctor` (macOS requires Screen
  Recording and Accessibility permissions; Linux X11 has full control while
  Wayland stays capture-only). Override with `FLUXIBRI_URL`,
  `FLUXIBRI_DESKDIVE_CONFIG`, or `FLUXIBRI_DESKDIVE_MODEL`.
- **Run & MCP:** Use `fluxibri desktop run --text-only`, `ui`, `daemon ...`,
  or `session ...`. For active agent desktop tools over stdio, register
  `fluxibri desktop mcp` (`--print-config`; headless by default, separate from
  the read-only `fluxibri mcp` status server, which reports bridge readiness
  via `fluxibri_desktop_status`).
- **Optional VM:** Run DeskDive directly on the visible desktop host; if an
  isolated Linux X11 VM is needed for headless browser checks, manage it as an
  ordinary host without adding a cluster controller.

## Where to change what

| Change | Code and tests |
|---|---|
| Energy threshold or policy field | `rust-gate/src/`, `powergate/policy.py`, `powergate/test_policy.py`, `verification/Powergate.lean` |
| HTTP refusal or routing shape | `rust-gate/src/`, `powergate/server.py`, `powergate/routing.py`, parity & routing tests, `docs/decisions.md` |
| Shared client status fields | `fluxibri/power.py`, `fluxibri/presentation.py`, `tests/session/test_shared_core.py` |
| Session service or turn plan | `fluxibri/service.py`, `fluxibri/api.py`, `fluxibri/task_profile.py`, `tests/session/test_session.py` |
| Ask, memory, scheduler, swarm | `harness/`, matching `harness/test_*.py` |
| Desktop bridge (DeskDive) | `fluxibri/desktop.py`, `bin/fluxibri.py`, `tests/session/test_desktop.py`, `clients/control/src/mcp.rs` |
| Worker or media operation | `workers/<name>/`, `fluxibri/image_runtime.py`, `fluxibri/matting.py`, `fluxibri/pipeline.py`, `tests/session/test_*` |
| On-demand worker lifecycle | `workers/on_demand.py`, `fluxibri-on-demand`, `scripts/setup.py`, `deploy/hosts/`, `tests/session/test_on_demand.py` |
| CLI, MCP, or macOS app | `bin/fluxibri.py`, `fluxibri/ui_strings.py`, `clients/control/src/mcp.rs`, `app/src/`, `scripts/test_launcher.py` |
| Documentation and navigation | `docs/`, `mkdocs.yml`, `README.md`; run `make links` and `make ports` |

## CLI, MCP and Mac app surfaces

All three surfaces share `fluxibri-sessiond` and the same Powergate contract:

- **CLI (`fluxibri`):** `fluxibri --help` lists grouped commands (`"question"`,
  `voice`, `status --json`, `fleet`, `hosts`, `service`, `3d`, `photo`, `map`,
  `desktop`, `acp`, `mcp`). See [Household guide](guide.md).
- **MCP (`fluxibri mcp`):** Read-only stdio tools `fluxibri_status`,
  `fluxibri_queue`, `fluxibri_desktop_status`, and `fluxibri_3d_status`
  (`fluxibri://3d/...` resources for explicitly shared tasks).
  [ACP and MCP setup](harness-acp-bridge.md#read-fluxibri-status-from-an-mcp-client).
- **Mac app (`app/`):** Menu-bar UI (**Ask**, **Conversations**, **Tasks**,
  **More → Settings / Diagnostics**) backed by the same socket API.

## Verification and rollout

```bash
make verify-local                 # gate, Rust parity, harness, session, ACP, strings, links, ports
make verify                       # verify-local + voice tests + native audio client
make doctor-dev                   # isolated runtime, simulated plant, fixture worker
make doctor                       # live installation and configured worker health
python3 scripts/release_audit.py  # compare deployed node stamps with HEAD
```

Before pushing: run `make verify` and `make doctor-dev`. Refresh the
workstation gate with `python3 scripts/setup.py --install-gate`, update remote
devices one at a time via `make install-<device> RESTART=1`, confirm readiness,
then run `make release-audit`, `fluxibri fleet`, and `make doctor`. Record port,
contract, or runtime changes in [Decisions](decisions.md).
