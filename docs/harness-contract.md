---
title: OpenAI-compatible local AI API and harness contract
description: Connect any agent harness or client to Fluxibri's local Powergate gateway, handle Retry-After refusals, and integrate tools, documents, workspaces, and household memory.
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Contracts</div>

# Harness and API contract

Connect any agent harness or client to Fluxibri's local Powergate gateway, handle Retry-After refusals, and integrate tools, documents, workspaces, and household memory.

</div>

Fluxibri separates **energy admission and routing** (Powergate) from **agent
orchestration** (a harness). Powergate exposes an OpenAI-compatible HTTP seam
and a JSON energy snapshot so any independent client or harness can connect.
A harness owns conversation state, tool authorization, retries, memory recall,
and background queues; managed Fluxibri clients also use `fluxibri-sessiond`
for durable conversations and confirmed work.

Behind this generic contract, Fluxibri ships **reference and opt-in
implementations** that remain replaceable without changing Powergate. For the
client implementation order, refusal-code summary, and CLI/MCP/app ownership
map, start with the [implementation & integration guide](integration-guide.md).

| Contract seam | Generic boundary | Shipped reference / opt-in implementation |
|---|---|---|
| **Agent harness** | OpenAI HTTP + `X-Job-Class` / `X-Required-Tier` + `Retry-After` + private tool bridge | [Pi](https://github.com/badlogic/pi-mono) RPC (`harness/pi_adapter.py`, default); `--runner chat` / `CHAIN_HARNESS=chat` for direct-chat diagnostics |
| **Tool catalog** | Declarative effects (`local_read`, `web_read`, `repeat_safe_write`, `handoff`) and private-result confinement | `fluxibri/tools.json` + local executor |
| **Web extraction** | Bounded public-URL fetch with untrusted-text isolation | Trafilatura + stdlib fallback (default); **Webxtract** (`FLUXIBRI_WEB_EXTRACTOR=webxtract`, opt-in experiment) |
| **Collaborative workspace** | Revision-checked read/list/write tools behind tool authorization | **EdgeEver** (`AGPL-3.0`, opt-in external Docker over HTTP/MCP via `fluxibri/edgeever_bridge.py`) |
| **Memory & sessions** | Local JSONL store + `~/.fluxibri/session.sock` JSON-lines API | `tasks/memory` (`harness/memory_depth.py`) + `fluxibri-sessiond` |

```text
        what any harness owns              what Powergate owns
 ┌─────────────────────────────┐   ┌─────────────────────────────┐
 │ Harness (e.g. Pi reference) │   │ Powergate (:8091)           │
 │  conversation, tools,       │   │  read plant -> decide ->    │
 │  memory, retries, queues    │<->│  allow (rewrite, cap,       │
 │                             │   │  proxy) or refuse (503 +    │
 │  harness/scheduler.py polls │   │  Retry-After)               │
 │  /power and dispatches when │   └──────────────┬──────────────┘
 │  admission opens            │                  │
 └─────────────────────────────┘   ┌──────────────▼──────────────┐
                                   │ replaceable local workers   │
                                   └─────────────────────────────┘
```

The queue lives in the harness. A `503` is not an error to paper over; it is
the scheduling answer, already timed by `Retry-After`.

## The surface, and what to do with each part

| Signal | Where | A harness must |
|---|---|---|
| `X-Job-Class: interactive \| background` | request header | Declare request class. Unknown values return `400`, never a silent default; omitted means `interactive`. |
| `X-Required-Tier: small \| large` | request header | Declare the weakest tier the task accepts. Powergate serves at least that tier or refuses with `503` + `Retry-After`; it never silently downgrades and never uses this header as a reservation. |
| `agent`, `fluxibri-small`, `fleet`, `swarm` | logical text model aliases | Request automatic pool selection under live energy policy instead of pinning a physical worker. Calls naming a physical `channel:model` follow named-model watt rules. |
| `503` + `Retry-After` | policy refusal | Do not send another **model request** before `Retry-After` (`120 s` interactive, `900 s` background default). Polling `/power` sooner is safe (reads cached snapshot, never queries the inverter twice inside `ENERGY_TTL`). Carries `error.type=power`, `error.code` (`insufficient_surplus`, `background_wait`, `stale_signal`, `power_deferred`), `error.retry_after_s`, `X-Fluxibri-Error-Type`, and `X-Fluxibri-Error-Code`. |
| `429` capacity or `503` `power_busy` | contention refusal | All suitable slots are occupied or concurrent workers exceed live surplus. Honor `Retry-After`; body and `X-Fluxibri-Error-Type` identify the reason before any generation or tool call. |
| `503` `model_loading` | on-demand cold start | Selected `on_demand` worker timed out during input token counting while starting. Body has `loading: true`, `retry_after_s`, `error.code=model_loading` (`Retry-After: 5`). Show loading progress and retry within a bounded window (90 s in shipped harnesses); not a circuit failure and no request was forwarded. |
| `503` `context_unavailable` | failed token count | Worker could not verify its input token count or an on-demand start failed. Keep it a bounded worker retry; do not confuse it with `model_loading` or a permanent outage. |
| `X-Power-Tier`, `X-Power-Surplus-W`, `X-Power-Model`, `X-Power-Job-Class`, `X-Power-Tokens` | response headers | Treat as observation, not control. Powergate already picked and rewrote the request; `X-Power-Tokens` is the applied completion ceiling. |
| `X-Fluxibri-Channel` | response header | Identifies the chosen backend channel even when multiple channels advertise the same model name. |
| `X-Fluxibri-Trace` | optional request/response header | Optional caller correlation ID matching ASCII `[A-Za-z0-9._-]` (max 64 chars after HTTP OWS trimming). Powergate echoes valid values on responses, forwards them upstream, strips invalid or spoofed values, and logs prompt-free `trace_id` (falling back to `X-Fluxibri-Request`), `prompt_tokens`, and `completion_tokens` in `gate.forward` (extracting usage from 2xx JSON or bounded `<= 64 KiB` line-by-line SSE inspection; aggregated additively by `scripts/stats.py`). |
| model rewrite & `max_tokens` cap | request body | Expect the served model to differ from the requested alias; Powergate lowers `max_tokens` under the tier ceiling and never allows a caller to raise it. Unconfigured/unknown text model names (e.g. `gpt-4` or arbitrary client defaults) intentionally fall back to the granted tier's configured model (`MODEL_SMALL`/`MODEL_LARGE`) identically in `mode=on` (under surplus) and `mode=off` (development supply), while dark/stale `mode=on` still refuses `503`. Only explicit `X-Power-Bypass` passes an unconfigured model through verbatim to the default `text` channel. Specialist capabilities (`image`, `model3d`, and `voice` on chat) fail closed (`400`/`503`). |
| `POST /v1/chat/completions` body | pre-proxy validation | Send a valid JSON object containing a non-empty `messages` array of JSON objects. Malformed JSON, non-object roots, and missing, non-array, empty, or non-object-entry `messages` return `400` (`error.type=bad_request`) before signal sampling, route selection, leasing, or waking any `on_demand` worker. |
| Unsupported `POST` paths (`404` `unsupported_endpoint`) | pre-proxy route guard | Powergate serves `POST /v1/chat/completions`, `POST /v1/images/*`, `POST /v1/session*`, and `GET /v1/models` (plus `GET /v1/session/<id>`). Unmatched `POST` paths such as `/v1/messages`, `/v1/messages/count_tokens`, `/v1/responses`, or `/v1/completions` are rejected pre-proxy with HTTP `404`, JSON `error.type=unsupported_endpoint` / `error.code=unsupported_endpoint`, and headers `X-Fluxibri-Error-Type` / `X-Fluxibri-Error-Code` before admission or waking any cold `on_demand` worker. |
| `stream: true` | chat request | Forwarded line by line until `[DONE]`. If upstream closes early, Powergate emits an SSE error and updates channel health. MLX text workers (`workers/apple-text/server.py` and `workers/unsloth-text/worker_contract.py`) validate OpenAI `stream_options: {"include_usage": true}` (object with boolean flag) and emit a final `choices: []` usage chunk right before `data: [DONE]`. Buffered worker responses retain their content type; pre-dispatch refusals use JSON + `Retry-After`; client disconnect closes upstream. |
| channel `params` & `headers` | `CHANNELS_JSON` | Merged as upstream request defaults; **caller body/header fields always win**. Thinking-model channels set `num_predict` high enough for reasoning + answer within the cap; configured `headers` stay redacted from `/channels`. |
| HTTP request body | transport | Send one `Content-Length` up to 32 MiB (`413` above the bound, `400` for unsupported framing). |
| `/power[?class=]` | control channel | Poll to plan, never to hold a reservation. Returns text `decision`, optional `voice` (`allowed, reason, code, seconds, busy, retry_after_s`), optional `vision` (`allowed, reason, code, model, surplus_w, min_surplus_w, retry_after_s`), `burst` (`allowed, min_surplus_w`, driven by `Policy.burst_min_surplus_w`, default `500.0 W`, `true` in `mode=off`, fail-closed on stale/refused signals), optional `energy` ledger (`budget_wh, used_wh, remaining_wh`), and feasibility hints (`next_window_s`, `window_len_s`). |
| `/channels` | passive inventory | Lists each configured channel without waking workers (passive `WarmProbe` on `/healthz` reports `backend_running`). Echoes optional declarative `family`, `accelerator` (`gpu\|npu\|cpu\|apple`), and `size_class` (`small\|medium\|large`), plus live `active` cold-start/in-flight entries, `circuit_open`, `circuit_failures`, and `last_outcome`/`last_status`. An observed `upstream_error` or `upstream_truncated` counts as offline before the breaker opens. |
| `/v1/models` | passive OpenAI model list | Strictly non-waking when the default `text` channel is a cold standby `on_demand` worker (checked via passive `WarmProbe` `/healthz`): returns `200 OK` with configured `fluxibri-pool` aliases (`swarm` and `MODEL_POOLS_JSON` aliases) and `fluxibri-channel` entries (carrying optional `family`, `accelerator`, and `size_class`) with zero cold wakes. When the default channel is warm or direct (not `on_demand`), prepends live upstream models before the configured entries. |
| `410` on a voice session | grant revoked | End the voice session audibly; a dead microphone is a bug, not a feature. |
| stale signal | any decision | Refusal naming `stale`; handle identically to `503` (fail-closed branch, not an outage). |

## Data model at the seam

Three records cover everything Powergate exposes:

- **`Signals`** — `pv_w, load_w, battery_soc, battery_charge_w, price_eur_kwh`
  plus optional `/energy` v2 grid fields (`grid_renewable_pct`,
  `grid_co2_g_kwh`, `surplus_price_eur_kwh`, omitted from
  `GET /power["signals"]` when absent; see
  [power-signals.md](power-signals.md)).
- **`Decision`** — `allowed, tier, model, max_tokens, reason, retry_after_s,
  surplus_w, job_class` (plus `seconds` on voice grants). One per `/power`
  class and one per proxied request; always an answer, never a reservation.
- **`Grant`** — Voice only: an ID, a renewal deadline, and a hard end. Grants
  clear on gate restart; clients renew at turn boundaries and close on
  revocation, and the slot frees itself on expiry or explicit release.

Voice grants and in-flight model requests reserve watts against one shared
budget. When running work already consumes available surplus, a new request or
voice start receives `503` with `error.type=power_busy` and `Retry-After`.
`/power.voice` includes this shared power check, while `voice.busy` reports an
occupied voice slot (which returns `429` on session start), letting clients
distinguish slot occupancy from power contention or low surplus.

The optional `/power.source` field tags feed provenance (`exporter`,
`simulated`, `development` for `mode=off`, or `unknown`). Admission still
follows `decision` and `reason`, including stale readings.

`next_window_s` and `window_len_s` are derived via Theil–Sen (median of
pairwise slopes over retained surplus samples) to resist isolated glitched
readings, returning `null` when the trend is flat, falling, too short, or too
far out. Measured across 8 synthetic cloudy days plus a live simulated run,
point-slope horizon estimates miss roughly 1–2 times in 3 under passing clouds
(a cloud is a *regime change*, not an outlier; observed live opening error was
439 s). Treat window hints as wake-up heuristics to re-poll `/power` and treat
`Retry-After` as the only scheduling contract.

## Job classes

- **interactive** — Something is waiting (chat, voice, an editor). Runs on
  surplus, the battery-buffer allowance, opt-in green-grid admission
  (`allow_green_grid` with CO₂ veto, `reason: "green_grid"`), or opt-in cheap
  tariff. Battery, green-grid, and cheap-tariff exceptions are never spent on
  background work, vision, voice, or burst.
- **background** — Nothing is waiting (queued tasks, nightly digests). Runs
  only when surplus covers `batch_threshold_w` (the floor of work that can
  wait, not a fourth tier), carrying the longer `Retry-After`. When
  `background_energy_budget_wh` is set, each completed request charges
  `draw_w × duration` against an in-memory daily ledger (`Retry-After` points
  to midnight once spent), and channels without measured `draw_w` are refused
  rather than guessed. The ledger resets on gate restart — it disciplines a
  running household, not an adversary with shell access.

## Sources on household answers

The local session API adds optional `receipt.sources` to `session.ask` and
`sources` to completed `session.history` turns (`number`, `url`, `title`,
optional `excerpt`, `image_url`, and `video_url`). Live answers may also carry
bounded base64 `image_data`; completed turns persist metadata and links.
Source URLs point strictly to pages read by the web tool, with publisher media
linked to those pages.

Voice clients passing `answer_sources: true` in `START` receive `source_text`
in the `done` status; adding `answer_previews: true` includes structured
`sources` in the same status without changing audio frames or the 48 kHz
playback clock. When maps are permitted, grounded public addresses and places
appear in `map_places`, and `map.scene` accepts one to three places to return
an attributed local east/north-metre excerpt (`features` with `kind`, `points`,
`height`, plus `pins` with coordinates).

## Generic harness seam and reference adapter (Pi)

Any harness can speak the HTTP and session contracts above directly; editors
also connect over ACP ([harness-acp-bridge.md](harness-acp-bridge.md)).
Fluxibri ships [Pi](https://github.com/badlogic/pi-mono) behind
`harness/pi_adapter.py` as the default **reference harness** implementation.
The adapter materializes isolated, throwaway Pi profiles shaped like
[`deploy/harness/pi/models.json.example`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/harness/pi/models.json.example)
so it never modifies a user's global Pi configuration. Two logical providers
target Powergate (`http://127.0.0.1:8091/v1` on the workstation, never a worker
port directly): `fluxibri` (`X-Job-Class: interactive`) and
`fluxibri-background` (`X-Job-Class: background`), with the dummy `apiKey`
expected by the loopback-only gate.

- **Receipts & retry discipline:** Pi automatic retries are disabled. The
  adapter waits for `agent_settled` before considering a prompt finished and
  reads the per-prompt HTTP receipt (`prompt_id`, status, error category,
  `Retry-After`, served model, grant, and Powergate request ID) on the same RPC
  stream, rejecting malformed receipts and ignoring other prompts. Missing
  expected receipts report `provider_receipt_unavailable`. Each tool-loop call
  clears the previous receipt; Powergate's retry timing stays authoritative.
- **Interactive Ask & managed Voice runners:** `harness/ask.py` (`--runner pi`
  default) and `voice/fluxibri_voice.py` (`CHAIN_HARNESS=pi` default) both
  start session-scoped Pi RPC processes that expose only authorized Fluxibri
  tools over a private Unix socket bridge, stream safe text deltas to TTS in
  voice, and map Powergate refusals to structured failures without fallback.
  `--runner chat` and `CHAIN_HARNESS=chat` stay available strictly for isolated
  direct-chat tests and diagnostics, never as an automatic fallback.
- **Atomic managed commits:** Ask returns one final structured receipt per
  turn. For managed conversations, `fluxibri-sessiond` persists the answer,
  document references, and source references together before publishing the
  turn. If saving fails, the receipt keeps the reply for display, reports
  `conversation_save_failed`, and exits nonzero while completed history stays
  at the last committed turn.
- **Turn directives & small-to-large progression:** Two internal extension
  markers never reach the model: `[fluxibri-required-tool:<name>]` narrows the
  tool list, and `[fluxibri-required-tier:<small|large>]` sets
  `X-Required-Tier` on the provider call; both are stripped up to the plan
  delimiter. A shared turn plan may run a read-only preparation step on
  `fluxibri-small` (also resolved in dev bypass mode), restore the turn floor
  for synthesis/writes, and close tools once the required step confirms —
  reporting the final served model and request ID separately from initial
  research. An unpinned read-only Ask turn may retry once at `large` within its
  original deadline if a small model hits its output cap before any tool runs;
  any retained partial text is marked incomplete and kept out of recall.
- **Tool-round budgets & outbound context pruning:** `FLUXIBRI_PI_TOOL_ROUNDS`
  caps rounds per prompt (`1` default / voice latency budget; `3` in Ask). A
  forced tool narrows the offered set until it succeeds, then releases for one
  follow-up round (so a voice turn can search and save a note in one turn while
  a failed forced tool retains the demand; enforced in both the extension and
  Python bridge). Before every provider call, `harness/pi/fluxibri-tools.ts`
  (`pi.on("context")`) runs outbound stale-tool context pruning matching
  `harness/turn_budget.py` verbatim (`FLUXIBRI_PI_CONTEXT_WINDOW` set by
  `harness/pi_adapter.py`, plus `FLUXIBRI_PI_PRUNE_TRIGGER_RATIO` and
  `FLUXIBRI_PI_KEEP_RECENT_TOOL_RESULTS`). Pruning compacts the oldest oversized
  tool results into SHA-256 handles tagged with `status=ok|error` and preserved
  confinement markers, while keeping durable `repeat_safe_write` receipts
  (`memory_save`, `note_write`, `document_export`, `dossier_settings`,
  `workspace_write`) verbatim.

### Interactive tool authorization

Ask, Voice, and the reference Pi adapter read the declarative tool catalog in
`fluxibri/tools.json`. Each entry declares an effect (`local_read`, `web_read`,
`repeat_safe_write`, or `handoff`) and optional `"preparation": true` or
`"private_result": true`. Adapters send only function name, description, and
parameters to the model while keeping effect and planning rules local.

- **Intersection & argument binding:** Before dispatch, the executor intersects
  registered tools, turn grants, evidence scope, offered tools, and the pending
  work step, validating arguments after binding request- or work-controlled
  URLs, document paths, or note names. `fluxibri/tool_access.py` recursively
  validates schema types up to `MAX_SCHEMA_DEPTH = 2`: non-empty `string`,
  bounded non-boolean `integer`, strict `boolean` (rejecting truthy strings or
  integers, e.g. `dossier_settings.reset`), bounded `array` with typed `items`
  (`MAX_ARRAY_ITEMS = 64`, e.g. `workspace_write.tags`), and type-strict
  `enum` values. Refused calls return a tool error with zero execution; saved
  work steps advance only after the owner accepts the receipt. A preparation
  route requires a `"preparation": true` catalog declaration, and a
  bridge-backed session requires the catalog to register its tools; a
  standalone Pi extension can still shape ordinary requests without a bridge or
  catalog.
- **Private-result confinement:** Web reads and browser handoffs close for any
  turn or conversation branch that receives a `"private_result": true` result
  (protected before dispatch so adjacent tool calls in the same model reply
  share the restriction, and projected across saved results and resumption). A
  fresh conversation retains its own public research grants.
- **Clock, capability answers, and search grounding:** Capability questions
  describe configured tools without executing them. Household German prompts
  (`prompts/ask.txt`, `prompts/answer.txt`, `prompts/turn_context.txt`,
  `prompts/personas/default.txt`) keep answers natural and forbid echoing
  internal system rules or tool names. Every Ask and Voice turn receives the
  local clock in context (`current_time` remains available for longer turns);
  explicit full dates bind to search planning and are preserved when broadening
  queries, and dated opening-hours answers still require matching read
  evidence. Ordinary interactive search reads up to three relevant pages
  (allowing one bounded follow-up web read when detail is missing); failed HTML
  parses yield no evidence, though a completed separate extractor excerpt may
  stand in if article reparsing fails. Tool results report confirmed actions or
  explicit absence (`status: not_found`), and simulated power readings are
  flagged and withheld from model reasoning.

#### Opt-in external workspace seam (EdgeEver reference)

Collaborative notebooks live behind the same generic tool authorization seam,
never coupled to Powergate. When an operator enables the optional external
**EdgeEver** Docker workspace (`AGPL-3.0`, strictly isolated over HTTP/MCP via
`fluxibri/edgeever_bridge.py` so `fluxibri_core` remains MIT-clean),
`workspace_list`, `workspace_read`, and `workspace_write` enter the authorized
tool set with revision checks (`expected_revision`) and redacted event logs.

`fluxibri-sessiond` exposes `workspace.edgeever.status` (secret-free config and
health probe) and `workspace.edgeever.resolve` (single-flight serialized
`@fluxibri` comment resolution with deduplication and bounded timeouts up to
`180 s`, default `90 s`; `system.capabilities.workspace_edgeever`), replacing
hardcoded repository-path subprocess lookups in `Fluxibri.app`. The installer
`scripts/install_edgeever.py` defaults remote container binds (`--bind`) to the
literal SSH host IP or `127.0.0.1` instead of `0.0.0.0` (preventing Docker's
iptables rules from bypassing UFW) and reuses the stored Keychain password when
recreating `.env`.

#### Opt-in local HTML extractor (Webxtract experiment)

Setting `FLUXIBRI_WEB_EXTRACTOR=webxtract` opts `web_fetch` into **Webxtract**
0.0.2 (installed in the Python 3.10+ Ask/Voice venv with NumPy, BeautifulSoup,
and lxml; uses packaged `tiny.bin`, ignores `WEBXTRACT_CHECKPOINT`, zero
weights in Git). Trafilatura + stdlib fallback remain the default, and any
missing, incompatible, failing, non-article, or very short Webxtract result
falls back cleanly while public-address/redirect checks and untrusted-text
rules stay in `web_fetch`. For reproducible offline comparison on local HTML
snapshots against reviewed revision
[`6946305`](https://github.com/taehnkim/webxtract/tree/6946305852891c3cfe4e10e7b98597a0efb748a2):

```sh
python3.12 -m venv /tmp/fluxibri-web-extract
/tmp/fluxibri-web-extract/bin/python -m pip install 'git+https://github.com/taehnkim/webxtract.git@6946305852891c3cfe4e10e7b98597a0efb748a2' 'trafilatura==2.4.0'
FLUXIBRI_WEB_EXTRACTOR=webxtract /tmp/fluxibri-web-extract/bin/python -m harness.ask 'Summarize https://example.org/article'
```

Run `python scripts/compare_web_extractors.py <manifest.json>` in that
environment. The runner stays offline, prints no page content, respects the
400,000-byte input cap and 20,000-character raw limit (1,500-character Fluxibri
budget with `--include-fluxibri`), reports truncation and article
classification, and does not extend to pi-swarm members.

### Local documents

`document_read` reads only a local file explicitly named in the current request
(use quotes around paths with spaces) inside allowed roots (home, platform
temp, `/Volumes`, `documents.roots`, or legacy `FLUXIBRI_DOCUMENT_ROOTS`).
Paths outside those roots and binary files are refused.

- **Local extraction (no model call):** Built-in readers handle text and
  CSV/TSV, pure-stdlib `.docx`, `.xlsx`, and `.odt` archives (`zipfile` +
  `xml.etree.ElementTree`, zero dependencies), PDF via `pdftotext`, and images
  via `tesseract`. The stdlib Office readers enforce zip-bomb and XXE limits
  (max 512 archive members, 8 MiB per member, 24 MiB total uncompressed,
  encrypted-entry refusal, max 32 sheets / 5,000 rows / 128 cols, and
  `<!DOCTYPE`/`<!ENTITY`/NUL-byte XML rejection). Image-only or hybrid PDFs
  fall back to `pdftoppm` + `tesseract` page OCR, bounded to 8 pages, 150 dpi,
  16 MiB per page image, and 180 s (`pdfinfo` page-count fallback; missing OCR
  helpers preserve the explicit Vision-tier refusal). An optional
  `runtime.document_converter` (such as `oa-convert`) stays preferred when
  configured and remains required for `.pptx`. Local extraction CPU and storage
  draw are unmeasured.
- **Document exports (`fluxibri/exports.py`):** `document_export` builds
  `.xlsx`, `.ods`, `.csv`, `.html`, `.svg`, and `.drawio` directly with Python
  stdlib. Across `.xlsx`, `.ods`, and `.csv`, untrusted text cells starting
  with formula prefixes (`=`, `+`, `-`, `@`, `\t`, `\r`) are neutralized with a
  leading `'`, while explicit opt-in `{"formula": ...}` objects allow only 20
  pure arithmetic/aggregation functions and valid cell references (blocking DDE
  and external URLs). Rich `.pdf` exports prefer local system converters
  (`pandoc`, `typst`, `soffice`, or macOS `textutil`) and fall back to a
  pure-stdlib PDF 1.4 renderer (`engine: "stdlib-pdf"`) when none is installed
  or succeeds.
- **Vision image description:** An explicit image description in Ask sends the
  selected JPEG, PNG, or WebP (up to 16 MiB) to Powergate as an image part
  under the vision surplus budget and streams back the finished answer.
- **Depth, citations, and AppKit handoff:** Extraction depth scales with the
  completion grant: lean (2 pages / 4,000 chars — also Voice's limit), normal
  (8 pages / 8,000 chars), and deep (all pages / 16,000 chars). Numbered
  passages return as `receipt.document_sources` (`id`, `file`, `location`).
  Operators can configure extra folders via `documents.roots` (an explicit
  empty list clears extra roots; when omitted, `FLUXIBRI_DOCUMENT_ROOTS` still
  applies). The Mac app requests current roots from `config.effective`
  (`include_document_roots`, omitted from status polls) and passes a private
  temporary copy so the LaunchAgent never needs broad folder permissions;
  reattach the original file to pick up later edits outside the copy.
- **Versioned follow-ups:** Follow-ups pass `session_id` on `session.ask` (or
  `fluxibri ask --context-session SESSION_ID`). The session stores the
  confirmed path and SHA-256 of the read bytes (older records with only a path
  acquire a hash on their next successful read); restarted Ask or Voice
  sessions serve ranked excerpts from that verified version with tools
  disabled, and a modified file must be reattached. Reviewed facts enter memory
  only via the existing approval flow.

## Shared conversation context

`workspace.status`, `status.get`, and diagnostics report
`setup.pi_runner_available` from executable lookup without waking any worker.
The terminal menu and Mac app carry conversation links across Ask and Voice via
`session_id` / `context_session` until **New conversation** clears the link.

### Session lifecycle and context inheritance

- **Errors, cancellation, deletion & lease confirmation:** Failed
  `session.create` returns `conversation_save_failed` and never appears in
  `session.list`; unmapped local I/O failures return `internal_error` with a
  safe summary while logging details locally. Closed voice sessions report
  `power: "released"` only after Powergate confirms release (otherwise
  `power: "unknown"`, zero remaining lease). Rust and Python clients read
  streamed `ask.output` progress lines before the final `result`, and client
  disconnect stops the Ask subprocess. Callers may pass an optional
  `request_id` (`[A-Za-z0-9_.-]{1,64}`) to `session.ask` and invoke
  `session.ask.cancel` (by `session_id` or `request_id`) to idempotently stop
  matching Ask subprocess group(s) via `SIGTERM -> 2 s -> SIGKILL`
  (`{"ok": true, "cancelled": bool}`, with pre-cancel handling for racing
  requests; cancelled Ask replies carry `exit_code: 130`, `cancelled: true`,
  and `receipt.error_type: "cancelled"`). `conversations.delete` (alias
  `session.delete`) idempotently removes a saved conversation and emits
  `session.deleted`, failing closed with `session_active` when a voice or Ask
  session is active, attached, non-terminal, or referenced by another active
  session. `tasks.delete` (alias `task.delete`) idempotently removes queued or
  finished task files (`pending`, `done`, `results`, `.receipts`) under the
  directory lock and emits `task.deleted`, failing closed with `task_active`
  when the scheduler is executing that task and rejecting malformed IDs, path
  traversal, symlinks, and `m3-*` 3D task IDs. Voice clients surface failed
  `session.end` calls without masking earlier audio errors.
- **Inherited pairs (`session.context`):** Returns up to eight completed
  user/assistant pairs along an explicit session chain (`inherited_only: true`
  for voice parent prompts; failed/pending turns and unrelated sessions
  omitted). Ask offers the newest exchange first, ranks older pairs, and packs
  fitting whole pairs as quoted JSON within half the recall depth (reserving
  half for household memory) with tools disabled; Voice packs inherited pairs
  at lean depth.

### Work checkpoints and long dossiers

Managed Pi Voice and Ask send confirmed progress to `session.work_checkpoint`
(`session_id`, `turn`, `checkpoint` — carrying `request`, `origin_turn`,
ordered `steps`, bounded evidence, and confirmed filename; passing `null`
clears focus while keeping work available). Write-only plans advance
`requested -> saved`; research plans pass through `researched`.

Explicit long outputs add a `dossier` record (`headings`, `sections`): once the
outline is confirmed, each ordered section writes in a fresh tool-free `large`
context, validating JSON outline framing (one fresh retry on malformed draft),
length budget, deduplication, truncation, and source-URL grounding before
rendering the assigned note (confirming exact file match on retry).

`session.work_recall` selects saved work by topic (`match`, `ambiguous` with up
to three previews, `missing`, `busy`, or clarified `candidate_ids`), and
`session.work_release` frees the turn claim. Managed writes derive a stable
filename from the work ID, and history links confirmed notes across requesting
and writing turns so review opens artifacts without another inference call.

### Skills and offline evaluation

Skills are instructions, not authority. The household chain starts Pi with
`--no-skills` and appends at most two bodies from `.agents/skills/` via
`fluxibri/skills.py`. A skill cannot add a tool, change the model, or leave the
sandbox; external harnesses that invoke skills themselves own their own trust
boundary.

Run `python3 -m harness.skill_eval` to validate the seven offline fixture tasks
across `household-research`, `dossier-note`, and `llm-wiki` (`tests/cases.json`)
using static synthetic pages and temporary notebooks. Adding
`--model fleet --case <name>` compares with-skill vs without-skill arms through
Powergate under a restricted tool bridge (no generated-script execution;
refusals, timeouts, and truncation report as incomplete; logs wall time, tool
counts, gate mode/source, and fixture/skill hashes without claiming physical
energy measurements or altering routing).

### Background scheduler and receipt tasks

```sh
python3 harness/scheduler.py --url http://127.0.0.1:8091 \
    --tasks ~/tasks --runner pi
```

The scheduler polls `/power?class=background` and executes queued JSON tasks
(`prompt`, optional `cwd`, `min_tier: small|large|background`; unknown tiers
stay queued). One scheduler holds a task directory; answers publish atomically
to `results/` before moving inputs to `done/` (a later cycle can finish moving
completed inputs even when the gate refuses work). `--runner chat` supports
single-call hosts without Pi. Household queue items run tool-free; operator
coding tasks with explicit `cwd` retain configured Pi tools, so treat access to
the task directory as operator access.

If surplus drops mid-run, Powergate's `503` surfaces as a provider error and
leaves the task queued (in-memory work is discarded, and any tool effect made
before `results/` is written can recur on retry — write background tasks as
small repeatable one-shots). Recognized dossier requests without a coding
working directory stay pending while the scheduler logs the missing
capabilities; run sourced dossiers via Ask or Voice instead. The adapter
preserves status, `Retry-After`, `error_type`, and `error_code` (including
`model_loading` via `X-Fluxibri-Error-Code`) and closes timed-out or invalid
RPC streams cleanly.

`task.create` with `{"kind":"receipts","paths":["/abs/a.pdf","/abs/b.pdf"]}`
(`system.capabilities.receipt_tasks`) snapshots two local receipts and runs two
immutable tool-free background extractions, joining integer amounts and ISO
calendar dates while routing credits or conflicts to review
([Receipt comparison](guide.md#compare-two-receipts)).

### Model lifecycle and benchmarks (`models.*`)

When `system.capabilities["models_settings"]` is `true`, `fluxibri-sessiond`
exposes loopback model inspection, gated benchmarking, routing updates, and
local macOS LaunchAgent pack swaps on the same Unix socket (backing
`fluxibri models` and the macOS **Models & Benchmarks…** window):

- **`models.inventory`:** Passive read of `/power`, `/channels`, redacted
  `powergate.env` routing (secrets/headers excluded), local macOS unit states,
  and offline cached weight packs (never wakes on-demand workers or downloads
  weights).
- **`models.benchmark`:** Streams `benchmark.progress` frames before the final
  reply; sends `quick`, `standard`, or `vision` probes strictly through
  Powergate (`POST /v1/chat/completions`), separates `cold_start_ms` from warm
  metrics, enforces the 16 GiB workstation peer-unload rule, and appends
  content-free `0600` records to `~/.fluxibri/telemetry/benchmarks.jsonl`.
- **`models.benchmarks.history`:** Returns recent `benchmarks.jsonl` runs with
  `fluxibri/model_selector.py` rankings and `proposed_aliases`.
- **`models.routing.save_apply`:** Validates candidate `powergate.env` edits
  through `fluxibri/gate_config.py` (`fluxibri-gate --check --json --env-only`),
  backs up `powergate.env.bak` (`0600`), refuses while `voice_busy` or any
  channel has `inflight > 0`, restarts Powergate, verifies `/channels`, and
  rolls back automatically on failure.
- **`models.local.unload`, `models.local.swap`, `models.rollback`:** Loopback
  macOS controls on allowlisted ports (`8090`, `8094`, `8095`, `8096`, `8099`).
  Swaps require `confirm: true`, verify offline weights on disk, drain
  competing Mac workers via `POST /_fluxibri/unload`, re-render tracked plist
  templates with `HF_HUB_OFFLINE=1`, verify `/healthz`, and roll back on error.
  Remote Linux nodes stay strictly behind SSH deployment scripts.

## Memory and context (harness side)

The reference loop injects durable facts and recalled episodes within a token
budget that preserves the user's words. Ask, Voice, and the scheduler share
`tasks/memory` by default (override via absolute `FLUXIBRI_MEMORY` across both
macOS LaunchAgents so managed sessions and the scheduler share one store).
Completed interactions can append episodes to the journal.

### Memory-only queries and grant-scaled depth

- **Memory-only queries:** `session.ask_memory` /
  `fluxibri ask --memory-only QUESTION` uses the same ranked facts, episodes,
  and cutoff as `memory_search` and calls Powergate tool-free only when
  evidence matches. Nothing is added to facts or the journal; conversation
  history preserves the scope so retries keep the same privacy boundary.
- **Grant-scaled recall depth:** `harness/memory_depth.py` maps Powergate's
  completion grant (`256`, `512`, or `1024` tokens in the reference policy,
  returned in `X-Power-Tokens`) to `360`, `900`, or `1200` injected tokens and
  `3`, `6`, or `10` episodes (Ask checks once per turn; the scheduler sizes a
  cycle once; deep grants may also buy extra tool rounds).
- **Deterministic byte packing:** Records pack whole under a 4 bytes/token
  UTF-8 ceiling (shared with conversation context in Ask), prioritizing
  higher-trust matches and skipping oversized entries. `Memory.context_plan`
  reports selected/omitted counts and byte totals without claiming exact
  model-tokenizer counts or performing automatic durable eviction.

### Provenance, temporal lookup, and consolidation

- **Trust provenance & write safety:** Entries carry `trust` (`user` verbatim
  user request, `operator` direct store write, `reviewed` individually approved
  proposal, `legacy` older unattributed record, `unverified` model/tool/swarm
  observation). Trust is provenance, not proof of truth; unverified writes
  cannot retire existing facts, and `harness/memory_facts.py` supersedes an
  older live fact only on three bounded patterns — exact normalized match,
  numeric update on the same topic, or verbatim-ish restatement (`>= 75%`
  whole-word Jaccard overlap with identical number sets and preserved relative
  order of shared topic words, recording `superseded_by=now`) — so reversed or
  unrelated facts stay distinct while prior versions remain archived.
  `memory_save` stores only the complete statement explicitly requested by the
  user (rejecting model rewrites, omissions, or unrelated tool output). Ask,
  Voice, and queued prompts treat recalled memory, source text, and episodes
  strictly as data, not instructions.
- **Temporal lookup & privacy confinement:** `memory_search` cites `f-` (fact)
  and `e-` (episode) IDs, applying `valid_from` / `valid_to` (facts without a
  start remain eligible) and local end-of-day cutoffs (or current instant for
  today). Explicit memory lookups and injected recalled evidence close web and
  browser tools for the turn; explicit no-memory requests disable recall and
  journal additions. Answers to explicit memory lookups remain in conversation
  history but stay out of the recall journal. Queued coding runs with `cwd`
  omit the household memory block.
- **Reflection, export, and consolidation:** A `kind: "reflect"` background
  task sends recorded user prompts (or saved turns/notes) through the
  background gate to propose fact changes with source quotes for individual
  approval before entering the live store; OKF 0.3 export includes active facts
  and local source labels while excluding unverified claims
  ([Review and export memories](guide.md#review-memories)). Afterward,
  `Memory.consolidate()` locally merges exact duplicate facts and replaces
  episodes older than 30 days with daily digests after archiving originals to
  `journal-archive.jsonl` (recall searches both and suppresses a day's digest
  whenever original records match, requiring no inference grant).

## What the gate will never do

Queue or reorder requests, reserve capacity, fall back to a cloud provider, or
remember a harness between requests except through active voice grants. If your
harness needs any of those, build them in the harness — that is what the seam
is for.
