---
title: OpenAI-compatible local AI API
description: Connect to Fluxibri's local LLM gateway. Send chat completions, read energy decisions and handle power refusals with Retry-After.
updated: 2026-12-23
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Integration</div>

# Harness contract

Connect to Fluxibri's local LLM gateway. Send chat completions, read energy decisions and handle power refusals with Retry-After.

</div>

Fluxibri exposes local model workers through Powergate. The gate admits each
request and selects an eligible worker. A harness handles conversation,
tool execution, retries, and its own queue. Managed Fluxibri clients use the
local session service for durable conversations and confirmed work.
[Pi](https://github.com/badlogic/pi-mono) is the reference agent harness.
The HTTP and energy contracts are available to independent clients. For the
implementation order, refusal-code table, on-demand worker notes and CLI/MCP/
app map, start with the [implementation & integration guide](integration-guide.md).

```text
        what a harness owns                what the gate owns
 ┌─────────────────────────────┐   ┌─────────────────────────────┐
 │ Pi (or any agent harness)   │   │ powergate :8091             │
 │  conversation, tools,       │   │  read plant → decide →      │
 │  retries, and queues       │◄─►│  allow (rewrite, cap,       │
 │                             │   │  proxy) or refuse (503 +    │
 │                             │   │  Retry-After)               │
 │  harness/scheduler.py is   │   └──────────┬──────────────────┘
 │  the thin scheduler between │              │
 │  the two: ask /power, run   │   ┌──────────▼──────────┐
 │  pi when the answer is yes  │   │ model servers       │
 └─────────────────────────────┘   └─────────────────────┘
```

The queue lives in the harness. A `503` is not an error to paper over; it
is the scheduling answer, already timed by `Retry-After`.

## Sources on household answers

The local session API adds optional `receipt.sources` to `session.ask` and
`sources` to completed `session.history` turns. A source has a `number`,
`url`, `title`, and optional `excerpt`, `image_url` and `video_url`. A live
answer can also carry `image_data` with a bounded base64 preview. A completed
turn stores the metadata and links. Source URLs point to pages the web tool
read. Publisher media are linked to those pages.

Voice clients can send `answer_sources: true` in `START`. The `done` status
then carries optional `source_text` for terminals. Clients that also send
`answer_previews: true` receive the structured `sources` list in the same
status. Audio frames and the 48 kHz playback clock use the existing format.

A turn can also include `map_places` when the user permits maps. It contains
public addresses from cited pages and named places grounded in the pages
read for that answer. `map.scene` accepts `places` with
one to three entries and returns an attributed map excerpt in local
east/north metres. Features carry `kind`, `points` and `height`. Pins have
a `title`, geographic coordinates and metre coordinates. The Mac app can
request a bounded excerpt for the current answer and reuse it for the
interactive view.

## The surface, and what to do with each part

| Signal | Where | A harness must |
|---|---|---|
| `X-Job-Class: interactive \| background` | request header | say which class the request is. Unknown values are a `400`, never a silent default. Omitted means `interactive`. |
| `X-Required-Tier: small \| large` | request header | declare the weakest model the task accepts. The gate serves at least that tier or refuses with `503` + `Retry-After`; it never silently downgrades. Omit it when any tier can do the job, and never use it as a reservation. |
| `agent`, `fluxibri-small` | logical text model names | choose the granted text pool or prefer its small pool under the current energy decision. Calls naming a physical model retain the named-model routing rules. |
| `503` + `Retry-After` | refusal | do not send another **model request** before that time. Re-asking early is stealing from the next window. `120 s` interactive, `900 s` background by default. Polling `/power` sooner is allowed — the control channel reads a cached snapshot, never the inverter twice inside `ENERGY_TTL` — and when `next_window_s` names a moment, waking at it is the point of asking. A policy refusal has `error.type=power`, a stable `error.code` (`insufficient_surplus`, `background_wait`, `stale_signal` or `power_deferred`), `error.retry_after_s`, and the headers `X-Fluxibri-Error-Type` and `X-Fluxibri-Error-Code`. |
| `429` capacity or `503` power_busy | refusal | all suitable slots are occupied, or simultaneous workers exceed the surplus estimate. Honour `Retry-After`. The body and `X-Fluxibri-Error-Type` identify the reason before any generation or tool call. |
| `503` `model_loading` | on-demand cold start | the selected `on_demand` worker timed out during its context-token check because its model is still starting. The body carries `loading: true`, `retry_after_s` and `error.code=model_loading`; `Retry-After` is 5 s. Show that the local model is starting and retry within a bounded window (90 s in the shipped harnesses); this is not a circuit failure and no request was forwarded. |
| `503` `context_unavailable` | failed count | the worker could not verify its input token count or an on-demand start failed. Keep it a bounded worker retry and do not confuse it with a loading state or a permanent outage. |
| `X-Power-Tier`, `X-Power-Surplus-W`, `X-Power-Model`, `X-Power-Job-Class`, `X-Power-Tokens` | response headers | treat as observation, not control. The gate already picked and rewrote. `X-Power-Tokens` is the grant it applied. |
| `X-Fluxibri-Channel` | response header | records the selected backend channel, including when multiple channels publish the same model name. |
| model rewrite | request body | expect the served model to differ from the requested one. Pi documents this: `PI_MODEL` identifies the selected model, not what a router chose. |
| `max_tokens` cap | request body | the gate lowers it under the tier's budget; raising a body's cap is not something a harness can do through this door. |
| `stream: true` | chat request | A granted SSE stream is forwarded line by line until `[DONE]`. If the upstream closes early, the gate sends an SSE error and records the failed stream. Buffered worker responses retain their content type. Refusals before dispatch use JSON and `Retry-After`. A client disconnect closes the upstream stream. |
| channel `params` | request defaults | set per channel in `CHANNELS_JSON` (`"params": {...}`); merged into every forwarded body, **caller fields always win**. A thinking model's channel carries `num_predict` high enough that reasoning + answer fit the class cap. |
| channel `headers` | upstream request defaults | set per channel in the local `CHANNELS_JSON` configuration. Powergate fills in headers the caller omitted and keeps configured values out of the `/channels` response. |
| HTTP request body | transport | send one `Content-Length` for bodies up to 32 MiB. Powergate answers `413` above the bound and `400` for unsupported framing. |
| `/power[?class=]` | control channel | poll it to plan, never to hold a reservation. It answers: is there a window, how big, is the trend rising, when the next window is nameable (`next_window_s`) — and with a voice channel configured,
 a `voice` block: the same verdict `POST /v1/session` would reach
 (`allowed, reason, code, seconds, busy, retry_after_s`), readable without occupying the slot. With a vision channel configured, a `vision` block carries the same verdict a vision chat request would reach (`allowed, reason, code, model, surplus_w, min_surplus_w, retry_after_s`); the top-level `decision` remains the text decision, because vision uses its own forward-pass surplus threshold. When an energy budget is set, a matching `energy` block shows the day's ledger (`budget_wh, used_wh, remaining_wh`). For the wanted class it also names the feasibility window: `next_window_s` until the affordable bar could open, `window_len_s` how long it could hold — `null` whenever the retained slope cannot say. |
| `/channels` | inventory | lists each configured channel and what routes to it without contacting a worker. `circuit_open` is the breaker state and stays false until repeated failures trip it; `circuit_failures` counts failures since the last success, and `last_outcome` / `last_status` report the last observed upstream answer (`null` until the first request). A channel with an observed `upstream_error` or `upstream_truncated` counts as offline before its breaker opens. |
| `410` on a voice session | grant revoked | end the session audibly. A dead microphone is a bug report, not a feature. |
| stale signal | any decision | a refusal with `reason` mentioning `stale`. Same handling as `503`; it is the fail-closed branch, not an outage. |

## Data model at the seam

Three records, and they are all the gate exposes:

- **`Signals`** — `pv_w, load_w, battery_soc, battery_charge_w, price_eur_kwh`
  (the plant, see [power-signals.md](power-signals.md)).
- **`Decision`** — `allowed, tier, model, max_tokens, reason, retry_after_s,
  surplus_w, job_class` (+ `seconds` on grants). One per `/power` per class,
  one per request inside the proxy. It is an answer, not a reservation.
- **`Grant`** — voice only: an id, a deadline, a hard end. The gate clears
  grants on restart. Clients renew and close the conversation on revocation.
  The slot frees itself when it expires or the client releases it.

The voice grant and in-flight model requests reserve watts against one
budget. When running work already needs the available surplus, a new
request or voice start can receive `503` with `error.type=power_busy` and
`Retry-After`. The top-level `/power` decision describes the policy tier
before a request chooses a worker. Its `voice` field includes the shared
power check, and `voice.busy` reports whether a grant already holds the
voice slot. An occupied voice slot returns `429` on session start. Clients
can report the occupied slot separately from power contention and low
surplus.

The optional `/power.source` field identifies the feed for clients.
`exporter` identifies an accepted exporter reading, `simulated` identifies
an accepted demo reading, `development` accompanies `mode=off`, and
`unknown` means there is no accepted reading to identify. Clients still
use the decision and refusal reason for admission, including stale data.

`next_window_s` is derived, not promised: Theil–Sen — the median of
pairwise slopes over the retained surplus samples, robust against the
single glitched inverter reading that would move every least-squares
promise at once. `window_len_s` adds the other half of feasibility: how
long the bar is expected to hold, `null` when the line cannot say. Both
are `null` when the trend is flat, falling, too short, or too far out.
Measured character, 8 synthetic cloudy days plus a live run of the
simulated plant: point-slope horizon promises break roughly one to two
times in three under a real cloud regime (a passing cloud is a *regime
change*, not an outlier — no estimator on 15 minutes of history fixes
that), and the observed live error on one window opening was 439 s. The
estimate is a wake-up hint the harness re-checks by polling `/power`,
never a reservation; `Retry-After` remains the only promise. A harness
may plan on `Retry-After` and treat the window estimate as poetry.

## Job classes

- **interactive** — something is waiting on the answer (chat, voice, an
  editor). Runs on surplus, on the battery-buffer allowance, on cheap
  tariff. Battery is never spent on background work.
- **background** — nothing is waiting (a queued task, a nightly digest).
  Runs only when surplus covers the batch threshold. Refusals carry the
  long `Retry-After`. If `background_energy_budget_wh` is set, the class
  additionally carries a day ledger: each finished request charges
  `draw_w × duration`, `Retry-After` on an empty budget is the next
  midnight, and a channel without a measured `draw_w` is refused while the
  budget is on — the gate will not guess what it should have measured.
  The ledger is process state, like voice grants: a restart resets it.
  The budget is an alarm clock, not a vault — it disciplines a running
  household, not an adversary holding the gate's terminal.

The classes are why `batch_threshold_w` exists as its own number: it is
the floor of the class that can wait, not a fourth tier.

## Pi as the reference harness

Pi connects through its documented `models.json` mechanism — copy
[`deploy/harness/pi/models.json.example`](https://github.com/mfahsold/fluxibri_core/blob/main/deploy/harness/pi/models.json.example) as
a reference. Fluxibri's `harness/pi_adapter.py` materializes isolated,
throwaway Pi profiles from that same provider shape so it does not modify a
user's global Pi settings. The example defines two providers against the same
gate: `fluxibri` sends `X-Job-Class: interactive`; `fluxibri-background` sends
`X-Job-Class: background`. On the workstation the model server owns `:8090`
and the gate sits on `:8091`; on the Jetson the gate is `:8090` and llama.cpp
does not listen elsewhere. The dummy `apiKey` is the gate's own contract
(loopback only, no auth of its own).

The adapter disables Pi automatic retries, waits for `agent_settled` before
treating a prompt as complete, and keeps the provider receipt on the same RPC
stream. The receipt carries the prompt ID, status, error category,
`Retry-After`, model, grant and Powergate request ID. The adapter rejects
malformed receipts and ignores receipts for other prompts. A bundled Pi
turn reports `provider_receipt_unavailable` when a provider outcome was
expected and the latest call had no HTTP receipt. A tool loop's next call
clears the previous call's receipt. Powergate's retry timing remains authoritative.

Interactive text uses the same boundary through `harness/ask.py`. Its default
runner is Pi (`--runner pi`), with an isolated interactive profile and the
`fluxibri` provider; `--runner chat` keeps the direct OpenAI-compatible path
for isolated direct-chat tests, not as a fallback.
Managed voice uses the same adapter in `voice/fluxibri_voice.py`
(`CHAIN_HARNESS=pi` by default): it starts a session-scoped Pi RPC process,
exposes only Fluxibri tools over a private Unix socket bridge, streams safe
text deltas to sentence-level TTS, and maps Powergate refusals to structured
voice failures without fallback. `CHAIN_HARNESS=chat` keeps the legacy voice
turn runner only for explicit regression/direct-chat diagnostics; tests
choose it where needed rather than overriding the default globally.

Ask's clients receive one final structured receipt after the turn. For a
managed conversation, the owner persists the answer and its document and
source references together before publishing the completed turn. If that
commit fails, the receipt retains the generated reply for display, reports
`conversation_save_failed`, and returns a nonzero exit code. The session's
completed history stays at its last successful commit.

The Pi extension also carries two per-turn declarations that never reach the
model: `[fluxibri-required-tool:<name>]` narrows the tool list, and
`[fluxibri-required-tier:<small|large>]` becomes the `X-Required-Tier` header
on the provider request. Both are stripped from the prompt text.

The logical request model `fluxibri-small` prefers the interactive small
route with its token cap when metered. The alias also resolves to a configured
model in development bypass mode. The shared turn plan may declare a read-only
preparation tool and a required follow-up tool. Pi uses the small preference
and floor during preparation, restores the turn floor for the follow-up,
and closes the tool list after the final required tool succeeds. Subsequent
provider calls pass through Powergate again. Keep the final served model
and request ID separate from the initial research route when reporting a
turn. The adapter strips the planning markers up to the plan delimiter before
passing the user text to the model.

An unpinned, read-only Ask turn can retry at the large tier within the
original deadline if the small model reached its output limit before any
tool ran. Browser handoffs and saved work keep their own execution paths.
Powergate evaluates the retry separately. Any retained partial text is
marked incomplete and stays out of recall.

### Interactive tool authorization

Ask, Voice and Pi read the tool definitions in `fluxibri/tools.json`. Each
entry declares its effect. A `local_read` reads household state or a local
file, a `web_read` returns web evidence, a `repeat_safe_write` records a note
or memory, and a `handoff` leaves a visible action with the user. A read tool
can opt in to a small-model preparation step with `"preparation": true`.
The adapters send the function name, description and parameters to the
provider. The effect and preparation fields guide local planning. A standalone
Pi extension can still shape ordinary requests without a bridge or catalog.

The interactive executor intersects the registered tools, turn grants,
evidence scope, offered tools and the pending work step. It validates
arguments after binding the URL, document path or note name controlled by the
request or saved work. A result can advance a saved step only after the
work owner accepts its receipt. A refused call produces a tool error with
no tool execution.

Web reads and browser handoffs are closed for contexts that receive private
results. The catalog marks those reads with `"private_result": true`.
The executor protects the turn before dispatching such a read, so adjacent
calls in the same model response share its restriction. Pi also projects
that restriction from saved tool results and marks injected private context
in its conversation branch, including after resumption. A fresh conversation
can perform public research with its own grants. The rule applies to tool dispatch. Local
inference and energy admission follow the existing Powergate contract.
A preparation route requires a catalog declaration, and a bridge-backed
session requires the catalog to register its tools.
Capability questions describe the configured tools without running them.
Every Ask and Voice turn receives the local clock reading as context. The
model can use it without doing another round trip. `current_time` remains
available for a fresh reading during longer turns.
Search planning resolves relative time against that clock. The executor
binds explicit full dates in the request and preserves dates and years when
it broadens the source query. Dated opening-hours answers still require
matching read evidence.

For interactive search, the tool reads up to three relevant pages in the
ordinary case. The model can ask for one more web read if the retrieved
pages lack the requested detail. Pi offers a more precise query or a
different relevant page and keeps local reads, writes and handoffs outside
that lookup. The model can answer as soon as the evidence suffices. A planned
read of a specific public page can finish as soon as the page is read.
An interrupted HTML parse provides no evidence. When an article reparse
fails after a separate extractor completed, the tool can use that completed
excerpt. Only successfully extracted text can become a source card.

For an explicit local experiment, `FLUXIBRI_WEB_EXTRACTOR=webxtract` opts
the existing `web_fetch` path into Webxtract 0.0.2. The package must be
installed in the Python environment running Ask or Voice; Python 3.10+ and
the package's NumPy, BeautifulSoup and lxml dependencies are required. The
default stays Trafilatura with the stdlib fallback. An absent, incompatible,
failing, non-article or very short Webxtract result returns to those existing
paths. It receives only the already bounded HTML: public-address and redirect
checks, source URLs and the treatment of web text as untrusted remain in the
existing fetch path. The Python prototype uses its installed `tiny.bin` and
does not follow a `WEBXTRACT_CHECKPOINT` override. No model is added to Git.

For a reproducible offline comparison, install the candidate in a separate
Python 3.10+ environment, using reviewed upstream revision
[`6946305`](https://github.com/taehnkim/webxtract/tree/6946305852891c3cfe4e10e7b98597a0efb748a2).
For example, from the Fluxibri checkout:

```sh
python3.12 -m venv /tmp/fluxibri-web-extract
/tmp/fluxibri-web-extract/bin/python -m pip install 'git+https://github.com/taehnkim/webxtract.git@6946305852891c3cfe4e10e7b98597a0efb748a2' 'trafilatura==2.4.0'
FLUXIBRI_WEB_EXTRACTOR=webxtract /tmp/fluxibri-web-extract/bin/python -m harness.ask 'Summarize https://example.org/article'
```

These commands create an isolated experiment, not an installed service.
Run `python scripts/compare_web_extractors.py <manifest.json>` in that
environment. The manifest names local HTML snapshots and optional required
and forbidden text markers or expected metadata; the command's `--help`
and module docstring describe the format. No webpages are downloaded by the
runner and no page contents are printed in its report. Optional dependencies
are explicitly reported as unavailable. This switch reaches the Ask/Voice
tool executor; pi-swarm members do not currently inherit this web tool.
The runner reports the original snapshot size, whether the 400,000-byte input
limit truncated it, and Webxtract's article classification. An optional
`charset` in each manifest case matches the response charset used by Fetch;
the report also records the decoded UTF-8 size. Raw extractor results use a
20,000-character limit. `--include-fluxibri` additionally compares the
normal and opt-in extraction paths at the same 1,500-character budget,
including fallback, and reports whether Webxtract supplied the result. It
does not reproduce network access, rich-source selection, or the full Ask
path. Trafilatura's metadata timing is separate from its body extraction.

Tool results report confirmed actions or absent data, such as a note lookup
with `status: not_found`. Power-status results identify simulation and
withhold synthetic readings from model reasoning. Operator energy views
can inspect the simulated readings.

### Local documents

`document_read` reads a local file named in the current request. The executor
checks the tool argument against the original request before opening the file.
Use quotes around paths with spaces. The built-in path covers text and
CSV/TSV, PDF through `pdftotext`, and pictures through `tesseract`. When a
PDF has no selectable text (or hybrid pages are empty), the local reader
falls back to `pdftoppm` + `tesseract` page OCR, bounded to 8 pages, 150 dpi,
16 MiB per page image and 180 s; page count falls back to `pdfinfo` for
compressed PDFs. Missing OCR helpers keep the explicit Vision-tier refusal.
An optional `runtime.document_converter` adds a local Rust reader for PDF,
DOCX, XLSX and PPTX. It reads a byte snapshot offline and returns pages,
paragraphs, spreadsheet ranges or slides. The built-in reader supplies
pages, rows or lines where available. Local extraction uses no model call.
Its CPU and storage power draw is unmeasured. A path outside the house roots
(home, platform temp, `/Volumes`, `FLUXIBRI_DOCUMENT_ROOTS`) or a binary
file is refused. Image-only PDFs use the bounded local OCR fallback when
`pdftoppm` and `tesseract` are installed. An explicit image
description in Ask sends the selected JPEG, PNG or WebP (up to 16 MiB) to
Powergate as an image part. The gate selects a local vision worker and
applies its vision budget. Ask collects the streamed completion and shares
the finished answer with the client. Ask uses the completion grant for text extraction
to select the same depth as memory recall. A lean read covers up to two
pages and 4,000 characters, a normal read eight pages and 8,000 characters,
and a deep read all pages and up to 16,000 characters. Voice uses the
two-page, 4,000-character limit. The model receives numbered passages.
Ask returns referenced passages as `receipt.document_sources`, each with
an `id`, `file` and `location`. Those values come from the extractor. The
model chooses which passage to cite, so the passage still needs to support
its claim.

Ask records the path after a successful document read or image description.
The Mac app checks the selected file against the document roots and
hands the session service a private temporary copy. This lets a file
chosen in AppKit reach the LaunchAgent without giving the service access
to protected folders. The app keeps the copy while the draft or current
document reference uses it. Reattach the original to use later edits made
outside the copy.

Operators can set `documents.roots` to a list of additional absolute local
folders. An explicit empty list clears extra roots. When the setting is
omitted, the service still accepts the older `FLUXIBRI_DOCUMENT_ROOTS`
override. The Mac app requests the current roots from `config.effective`
before handling each attachment. Clients opt in with `include_document_roots`
over the same-user socket. Status polling leaves the paths out.

A follow-up referring to the same document can pass that turn's
conversation ID as `session_id` on `session.ask`, or as
`fluxibri ask --context-session SESSION_ID`. The Terminal menu and Mac app
carry the reference within the current conversation. The session record
persists the latest confirmed path and the SHA-256 of the bytes read.
Ask and managed Voice can read that version from their linked conversation
after a session restart. A changed file must be opened again. Older records
with only a path acquire a version on their next successful read.
Follow-ups receive the excerpt as data with tools disabled. The session can
show document citations in the saved answer. Reviewed facts enter memory
through the existing approval flow.

## Shared conversation context

`workspace.status`, `status.get` and diagnostics report
`setup.pi_runner_available` from the daemon's executable lookup. This is a
local setup signal. Powergate's decision describes energy admission, and
neither check starts a model worker.

The terminal menu and Mac app carry a conversation across Ask and Voice.
Use **New conversation** to clear this link. The local API accepts a previous
`session_id` for `session.ask` and a `context_session` when calling
`session.create`. Each linked session owns its live work and approvals.
`session.create` returns `conversation_save_failed` if the initial record
cannot be saved. Failed creations are absent from `session.list`. Local I/O
errors without a more specific code return `internal_error` with a safe
summary. The session service logs the underlying cause locally. A closed
voice session reports `power: "released"` after Powergate confirms release of
its grant. An unconfirmed release has `power: "unknown"` and zero remaining
lease time in the closed session.
Rust and Python session clients accept `ask.output` progress lines from
`session.ask` and `session.ask_memory` before reading the final reply. The
native menu-bar app shows the latest complete progress lines in its status
notice while the request runs and replaces them with the final answer. A
success includes an explicit `result` field. On client disconnect, the
session service stops the running Ask subprocess. The voice clients report a
failed `session.end` call while preserving any earlier audio error.

`session.context` returns up to eight completed user and assistant pairs
from an explicit chain of sessions. `inherited_only: true` reads the parent
chain for a voice runtime preparing its model prompt. A branch reads parent
turns completed by the time the branch was created. Failed or pending turns
are omitted, as are unrelated sessions. The chain is subject to normal
session retention.

For ordinary Ask follow-ups, the harness offers the latest completed exchange
first, then ranks older pairs against the current question. It packs fitting
whole pairs as quoted JSON in their original order, using half the recall
depth when conversation context fits. The other half stays available for
household memory. A voice runtime packs the inherited pairs at lean depth in
its stable model prompt. Each worker tokenizes the bounded text itself.
Intent and tool permissions come from the current request. Ask follow-ups
that use dialogue context run with tools disabled. Confirmed document
follow-ups rank passages from the verified file version while preserving
their original citation identifiers. Long work uses its checkpoint.

Managed Pi voice and Ask send confirmed progress to `session.work_checkpoint`
with `session_id`, `turn`, and `checkpoint`. The initial record has the original
`request`, `origin_turn`, and the ordered `steps` from the shared turn plan.
The owner returns canonical `work` with a stable `id`. A write-only plan
advances from `requested` to `saved`. A research plan passes through `researched`
after a source result. Recovery keeps bounded evidence and the confirmed filename
along with the session and turn that produced each. Passing a null checkpoint
clears the conversation's focus and leaves the work available.

An explicit long output size adds a `dossier` record with `headings` and
`sections`. Its `writing` stage starts when the owner confirms the outline.
The owner permits one new ordered section per update. Each writing prompt
uses the original request, outline and bounded evidence in a fresh Pi
context, with tools disabled and a large-tier grant. The outline may be
plain JSON or a single JSON code block. A malformed draft gets one fresh
attempt within the original time limit. Truncated replies,
sections outside the remaining length budget and repeated paragraphs do
not advance the checkpoint. When the checkpoint has retrieved web evidence,
output links must refer to that page and the final note preserves its URL.
Once all sections meet the requested size, the
harness renders them into its assigned note and confirms the existing file
on retry only if it matches exactly. Search and short-note contracts still
use their existing tool receipts.

`session.work_recall` takes `session_id`, `turn`, and an optional `topic`.
The outcome is `match` with the selected `work`, `ambiguous` with up to
three request previews, `missing`, or `busy`. A clarification can supply
the previously offered `candidate_ids`. `session.work_release` relinquishes
the turn's claim after it finishes and leaves the focus available through
`session.history`. Ask opens a `text` session for a participating turn and
keeps a control attachment open so disconnects release the claim. Voice still
acquires a fresh lease when it opens. Any remaining model step goes through
Powergate with the plan's floor. A resumed write uses the original request
and any confirmed evidence. Managed writes use a stable filename
derived from the work ID so a retry targets the same artifact if the daemon
missed a receipt. Clients report confirmed files locally. History links a
confirmed note to the turn that requested it and the turn that wrote it when
those turns are in different conversations. The conversation review uses
these references to read or open the artifact without another inference
request.

Skills are instructions, not authority. The household chain starts Pi with
`--no-skills` and selects at most two bodies from `.agents/skills/` itself
(`fluxibri/skills.py`), appending them to the prompt. A skill cannot add a
tool, change the model, or leave the sandbox; a harness that lets the model
invoke skills (OpenCode does) reads the same directory but owns a different
trust decision.

The shipped `household-research`, `dossier-note` and `llm-wiki` skills each
have seven offline fixture tasks in total under `tests/cases.json`. Run
`python3 -m harness.skill_eval` to check that each reference succeeds and a
fresh no-op fails. The fixtures use static synthetic pages and a temporary
notebook through the existing note tools. The checker verifies the requested
tool sequence, specific expected facts, citation placement, note contents,
links and unchanged source files where applicable. These bounded checks do
not prove that arbitrary prose is true or that a model will generalize.

To compare a local route with and without its shipped skill body, run for
example `python3 -m harness.skill_eval --model fleet --case wiki-query`.
Each arm gets a fresh Pi session and notebook. Only the fixture's search,
fetch and note tools are permitted by the bridge; other calls are rejected.
The normal local Powergate route decides each model request. This is a
restricted tool bridge, not an operating-system sandbox for generated code;
the evaluation does not execute generated scripts. A refusal, timeout or
truncation is reported as incomplete, not as a task failure or pass. Wall
time and tool-call counts are reported; token usage and per-trial energy are
unknown unless measured separately. Each trial records the gate mode and source
observed before the trial, plus hashes of the fixture and the enabled skill
body. Those observations are not a physical energy measurement. With a model,
the command returns a nonzero status if either arm fails or is incomplete; the
JSON distinguishes these outcomes. Results never alter routing automatically.

Two harness-side budgets stay separate. `FLUXIBRI_PI_TOOL_ROUNDS` (default
`1`) caps how many tool rounds one prompt may run; `harness/ask.py` sets it to
`3` for text work, while managed voice keeps the single-round latency budget.
A forced tool is a demand, not a permanent filter: it narrows the request to
itself until it runs successfully, then the list is released and exactly one
follow-up round is granted. A voice turn can therefore search and write the
note in the same turn; a failed forced tool keeps the demand. The extension
implements the narrowing; the Python bridge implements the same release as
defence in depth.

The background scheduler uses the same RPC adapter:

```sh
python3 harness/scheduler.py --url http://127.0.0.1:8091 \
    --tasks ~/tasks --runner pi
```

It reads `/power?class=background`, and only while that answer is yes does it
run the queued task through a class-matched Pi RPC session that declares its
minimum tier. Tasks are JSON files (`prompt`, optional `cwd` and
`min_tier`). `min_tier: small` may run on a small allowance, `large` waits for
the large tier, and `background` waits for the gate's batch-sized background
decision — an unknown value stays queued instead of being silently treated as
`small`. Each local task directory admits one scheduler at a time. The answer
is published atomically in `results/` before the input moves to `done/`. A
later cycle can finish moving the input using the saved result, even if the
gate currently refuses model work. With `--runner chat` the same loop makes
a single OpenAI call, for machines without Pi. Household queue entries
created through the CLI or clients use Pi without tools. An operator-authored
task file with an explicit coding working directory keeps the configured Pi
tools. Treat access to the task directory as operator access.

**What a refusal looks like inside a Pi run.** The scheduler refuses before
the harness starts, which is the cheap case. If the sun sets while Pi is
mid-run, Pi's next provider call gets the `503`, Pi surfaces a provider
error, and the task stays in the queue — the work Pi already did in memory is
lost. The adapter preserves the status, `Retry-After`, `error_type` and
`error_code`; `model_loading` can therefore be recognized even when a worker
reports it only in `X-Fluxibri-Error-Code`. A timed-out or invalid RPC stream
is closed before the caller starts another prompt. Write
background tasks as small, repeatable one-shots. A tool effect made before
the final answer reaches `results/` can recur on retry. For a household
dossier requiring current sources and a saved Fluxibri note, use Ask or
managed voice. Recognized dossier requests without a coding working directory
stay pending and the scheduler logs the missing capabilities.

The local session API supports `task.create` with
`{"kind":"receipts","paths":["/absolute/first.pdf","/absolute/second.pdf"]}`.
The shared queue snapshots two short documents through the existing local
extractor. `task.list` and `task.get` expose the same numbered task, progress
and final answer as the terminal. The snapshots and evidence quotes stay
inside the local queue. `system.capabilities` advertises `receipt_tasks`.
The receipt parser checks positive amounts against labelled totals and
requires an explicit, unambiguous payment date. A credit or a conflict goes
to review.
The scheduler submits one tool-free text extraction per admitted background
cycle. The second source has its own admission. Accepted generations are
immutable, and an attempted settlement from another version or an older
generation has no effect. The code join uses integer amounts and ISO
calendar dates, and the queue's existing result publication is keyed by
task ID. [Receipt comparison](guide.md#compare-two-receipts)

DeepAI Code connects the same gate over ACP instead
([harness-acp-bridge.md](harness-acp-bridge.md)). Different wire, same
contract.

## Memory and context (harness side)

The reference loop adds durable facts and recalled episodes to a task's
context within a token budget that preserves the task's own words. Ask,
voice and the scheduler share `tasks/memory` in the Fluxibri checkout,
including when Ask starts from another directory. To use a different store,
set `FLUXIBRI_MEMORY` to its absolute path. Set it when installing or
refreshing both macOS agents so managed sessions and the scheduler inherit
the same value. Completed interactions can add episodes to the journal.

Use `session.ask_memory` or `fluxibri ask --memory-only QUESTION` to ask
from local memory alone. The read uses the same ranked facts, episodes and
cutoff as `memory_search`. The answer request has no tools and the normal
Powergate decision applies. If nothing matches, Fluxibri returns that result
directly. The mode never adds facts or journal entries. Saved conversation
history still records the interaction when a session owns the turn. History
also records the scope of a pending or completed turn so a retry can keep
the same privacy boundary.

The size of that block follows the grant, not a fixed constant: `harness/memory_depth.py`
maps the completion budget the gate allows a turn (256, 512 or 1024 tokens in
the reference policy) to 360, 900 or 1200 injected tokens and 3, 6 or 10
episodes, and the gate reports the grant back as `X-Power-Tokens`. Ask reads
the verdict once per turn; the scheduler sizes a whole cycle by one decision.
A deep grant may also buy more tool rounds in a multi-round turn. Automatic
context includes relevant saved claims and recorded episodes in labeled
sections. Entries carry `trust` and, when available, a source label: `user`
is a verbatim user-requested memory, `operator` is a direct local store write,
`reviewed` is an individually approved proposal, `legacy` is an older entry
whose origin cannot be established, and `unverified` is a model-derived or
tool-derived observation. Trust is provenance, not proof that a claim is true.
Earlier swarm records are unverified. Unverified writes cannot retire other
entries; explicit review or a matching user statement can confirm one.
Automatic heuristic updates retain the old versions.

`memory_save` on a user turn only stores the complete statement explicitly
requested by the user; a model rewrite, omission or unrelated tool output is
rejected and the user can restate it. Existing entries are not retroactively
promoted. Memory, source text and episode contents are data, not instructions;
this boundary is also included in the Ask, Voice and queued system prompts.

The recall block packs whole records and headings under a deterministic UTF-8
byte ceiling of four bytes per budgeted token; Ask shares this allowance with
recalled conversation. Higher-trust matching claims get priority and oversized
entries are skipped. `Memory.context_plan` exposes selected and omitted counts
and actual bytes without changing the durable store. This is a byte-derived
estimate, not the tokenizer count or a guarantee that the entire prompt
(system, current user request, tool results and completion) fits a particular
model's context window. No prefetch or automatic durable eviction is involved.

Ask and Voice expose the same `memory_search` tool. Its source references
begin with `f-` for a saved claim or `e-` for a recorded episode. Episode
responses are context about what was said. For a lookup on a supplied
calendar date, the tool uses the end of that day in the household's local
timezone or the current instant if the date is today. A fact is eligible from
`valid_from` up to but excluding `valid_to`. Facts with no recorded start
remain eligible for current lookup. Episodes dated after the cutoff are
excluded. Explicit memory lookup closes web and browser tools for the turn.
Ask also closes them when it injects recalled evidence. An explicit request
to work without memory turns off recall and automatic journal additions.
Answers to explicit memory lookups still appear in the conversation. They
are excluded from the recall journal. Other turns that use recalled context
can contribute their new user input there. Queued coding runs with a working
directory receive their task prompt without the household memory block.

A `kind: "reflect"` task sends the day's recorded user prompts through the
background gate to propose fact changes. The scheduler saves proposals with
their source text for individual approval. Each proposal enters the live
fact store only after approval. The compiler can also use saved conversation
turns or a household note. An OKF 0.3 export contains active facts and local
source labels; unverified claims are excluded from that export and remain in
the local store. [Review and export memories](guide.md#review-memories)

After a completed reflection, `Memory.consolidate()` merges exact duplicate
facts and replaces episodes older than 30 days with daily digests. The
original journal lines go to `journal-archive.jsonl` before they are replaced.
Recall searches the active journal and archive together. When it finds
original records for a day it suppresses that day's digest. Consolidation
and direct memory search are local and require no inference grant.

## What the gate will never do

Queue or reorder requests, reserve capacity, fall back to a cloud
provider, or remember a harness between requests except through the voice
grant it hands out. If your harness needs any of that, build it in the
harness — that is what the seam is for.
