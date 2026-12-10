---
title: "Harness contract"
description: "Integrate with Fluxibri's OpenAI-compatible endpoints, power decisions, tools, and shared text and voice work state."
updated: 2026-12-10
---

# Harness contract

Fluxibri is the undercarriage: it turns a household's watts into yes/no
answers. Everything above that answer — the conversation, the tools, the
queue — belongs to a harness. This document is the seam. The reference
harness is [Pi](https://github.com/badlogic/pi-mono), wired below; nothing
here is Pi-specific.

```text
        what a harness owns                what the gate owns
 ┌─────────────────────────────┐   ┌─────────────────────────────┐
 │ Pi (or any agent harness)   │   │ powergate :8091             │
 │  conversation, tools,       │   │  read plant → decide →      │
 │  retries, the queue, the    │◄─►│  allow (rewrite, cap,       │
 │  session state              │   │  proxy) or refuse (503 +    │
 │                             │   │  Retry-After)               │
 │  harness/scheduler.py is   │   └──────────┬──────────────────┘
 │  the thin scheduler between │              │
 │  the two: ask /power, run   │   ┌──────────▼──────────┐
 │  pi when the answer is yes  │   │ model servers       │
 └─────────────────────────────┘   └─────────────────────┘
```

The queue lives in the harness. A `503` is not an error to paper over; it
is the scheduling answer, already timed by `Retry-After`.

## The surface, and what to do with each part

| Signal | Where | A harness must |
|---|---|---|
| `X-Job-Class: interactive \| background` | request header | say which class the request is. Unknown values are a `400`, never a silent default. Omitted means `interactive`. |
| `X-Required-Tier: small \| large` | request header | declare the weakest model the task accepts. The gate serves at least that tier or refuses with `503` + `Retry-After`; it never silently downgrades. Omit it when any tier can do the job, and never use it as a reservation. |
| `503` + `Retry-After` | refusal | do not send another **model request** before that time. Re-asking early is stealing from the next window. `120 s` interactive, `900 s` background by default. Polling `/power` sooner is allowed — the control channel reads a cached snapshot, never the inverter twice inside `ENERGY_TTL` — and when `next_window_s` names a moment, waking at it is the point of asking. |
| `X-Power-Tier`, `X-Power-Surplus-W`, `X-Power-Model`, `X-Power-Job-Class` | response headers | treat as observation, not control. The gate already picked and rewrote. |
| model rewrite | request body | expect the served model to differ from the requested one. Pi documents this: `PI_MODEL` identifies the selected model, not what a router chose. |
| `max_tokens` cap | request body | the gate lowers it under the tier's budget; raising a body's cap is not something a harness can do through this door. |
| `stream: true` | chat request | SSE pass-through (decision 2026-12-01): a granted chat stream is forwarded line-by-line as `text/event-stream`, the tier headers travel, and a refusal is still a JSON 503 with `Retry-After` **before any byte** — streaming changes latency, never authority. A client that disconnects closes the upstream too. |
| channel `params` | request defaults | set per channel in `CHANNELS_JSON` (`"params": {...}`); merged into every forwarded body, **caller fields always win**. A thinking model's channel carries `num_predict` high enough that reasoning + answer fit the class cap. |
| `/power[?class=]` | control channel | poll it to plan, never to hold a reservation. It answers: is there a window, how big, is the trend rising, when the next window is nameable (`next_window_s`) — and with a voice channel configured,
 a `voice` block: the same verdict `POST /v1/session` would reach
 (`allowed, reason, seconds, busy`), readable without occupying the slot. When an energy budget is set, a matching `energy` block shows the day's ledger (`budget_wh, used_wh, remaining_wh`). For the wanted class it also names the feasibility window: `next_window_s` until the affordable bar could open, `window_len_s` how long it could hold — `null` whenever the retained slope cannot say. |
| `410` on a voice session | grant revoked | end the session audibly. A dead microphone is a bug report, not a feature. |
| stale signal | any decision | a refusal with `reason` mentioning `stale`. Same handling as `503`; it is the fail-closed branch, not an outage. |

## Data model at the seam

Three records, and they are all the gate exposes:

- **`Signals`** — `pv_w, load_w, battery_soc, battery_charge_w, price_eur_kwh`
  (the plant, see [power-signals.md](power-signals.md)).
- **`Decision`** — `allowed, tier, model, max_tokens, reason, retry_after_s,
  surplus_w, job_class` (+ `seconds` on grants). One per `/power` per class,
  one per request inside the proxy. It is an answer, not a reservation.
- **`Grant`** — voice only: an id, a deadline, a hard end. The first state
  the gate keeps; losing it on restart loses conversations, which is why
  clients renew every ~60 s and say farewell on revoke. A client killed
  mid-session leaves its grant until the deadline (at most
  `voice_max_minutes`): the slot frees itself on read, one household can
  afford to wait ten minutes, and no second conversation ever slips in.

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
treating a prompt as complete, and preserves provider status/`Retry-After`
when a gate refusal or upstream error reaches Pi. That keeps Powergate's retry
timing authoritative.

Interactive text uses the same boundary through `harness/ask.py`. Its default
runner is Pi (`--runner pi`), with an isolated interactive profile and the
`fluxibri` provider; `--runner chat` keeps the direct OpenAI-compatible path.
Managed voice uses the same adapter in `voice/fluxibri_voice.py`
(`CHAIN_HARNESS=pi` by default): it starts a session-scoped Pi RPC process,
exposes only Fluxibri tools over a private Unix socket bridge, streams safe
text deltas to sentence-level TTS, and maps Powergate refusals to structured
voice failures without fallback. `CHAIN_HARNESS=chat` keeps the legacy voice
turn runner.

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

Managed Pi voice and Ask send confirmed progress to `session.work_checkpoint`
with `session_id`, `turn`, and `checkpoint`. The initial record has the original
`request`, `origin_turn`, and the ordered `steps` from the shared turn plan.
The owner returns canonical `work` with a stable `id`. A write-only plan
advances from `requested` to `saved`. A research plan passes through `researched`
after a source result. Recovery keeps bounded evidence and the confirmed filename
along with the session and turn that produced each. Passing a null checkpoint
clears the conversation's focus and leaves the work available.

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
missed a receipt. Clients report a saved file locally.

Skills are instructions, not authority. The household chain starts Pi with
`--no-skills` and selects at most two bodies from `.agents/skills/` itself
(`fluxibri/skills.py`), appending them to the prompt. A skill cannot add a
tool, change the model, or leave the sandbox; a harness that lets the model
invoke skills (OpenCode does) reads the same directory but owns a different
trust decision.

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
run the queued task through a class-matched Pi RPC session with the model name
the gate just gave. Tasks are JSON files (`prompt`, optional `cwd` and
`min_tier`). `min_tier: small` may run on a small allowance, `large` waits for
the large tier, and `background` waits for the gate's batch-sized background
decision — an unknown value stays queued instead of being silently treated as
`small`. Finished inputs move to `done/`; answers land in `results/`. With
`--runner chat` the same loop makes a single OpenAI call instead, for machines
without Pi.

**What a refusal looks like inside a Pi run.** The scheduler refuses before
the harness starts, which is the cheap case. If the sun sets while Pi is
mid-run, Pi's next provider call gets the `503`, Pi surfaces a provider
error, and the task stays in the queue — the work Pi already did in memory is
lost. The adapter preserves the refusal status and `Retry-After` so callers do
not retry blindly. Background tasks are therefore written as small one-shots,
not long sessions; that is a harness-side rule, because the gate will not
queue.

DeepAI Code connects the same gate over ACP instead
([harness-acp-bridge.md](harness-acp-bridge.md)). Different wire, same
contract.

## Memory and context (harness side)

The reference loop runs two-tier context: durable facts and recalled episodes
(`harness/memory.py`) are injected above the task within a token budget;
the task's own words always survive it. Every finished run appends to the
episodic journal; a `kind: "reflect"` task folds the day's episodes into
proposed facts through the gate's background class. `harness/ask.py` shares
the same store: it injects the same block above a question and appends one
episode per answered question, resolved through one function
(`memory.default_dir()`: `$FLUXIBRI_MEMORY` or `tasks/memory`) — front doors
are many, memory is one. After each reflect, `Memory.consolidate()` merges
exact-duplicate facts and replaces episodes older than 30 days with one daily
digest per day; the original journal lines move to `journal-archive.jsonl`
first, so the compression can be undone by hand. It runs no model and needs no
grant. None of this crosses the gate as state: the gate meters, the harness
remembers.

## What the gate will never do

Queue or reorder requests, reserve capacity, fall back to a cloud
provider, or remember a harness between requests except through the voice
grant it hands out. If your harness needs any of that, build it in the
harness — that is what the seam is for.
