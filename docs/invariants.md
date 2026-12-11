---
title: "Invariants"
description: "The energy, routing, session, and tool guarantees that Fluxibri enforces and how the project tests them."
updated: 2026-12-11
---

# Invariants

A test is an approximation of a proof. This page is the list a formal check
would start from: for each part, the state it owns, the property that must
hold in **every reachable state**, and the evidence we have today. If a row
has no evidence, that is a gap, not a detail.

The style is deliberate: state the property as a predicate over states and
transitions, not as a description. `∀s: open(s) ⇒ blocked(s) > 0` is the kind
of sentence a model checker (TLA+, Alloy) or a proof assistant (Lean) can take
over from; a paragraph cannot.

## Energy authority

| Part | State | Invariant | Evidence today | Gap |
|---|---|---|---|---|
| `policy.decide` | `(Signals, Policy)` input | Deterministic. Background admission implies batch surplus; interactive text can also be admitted at the small tier by the battery or tariff policy | `test_policy.py` | monotonicity not exercised exhaustively |
| `policy.decide_voice` | same | Grant implies `surplus ≥ max(voice_min_surplus_w, voice_draw_w)`; battery buffer and cheap tariff never fund it | `test_policy.py` | - |
| `policy.decide_vision` | same | Grant implies `surplus ≥ vision_min_surplus_w` | `test_policy.py` | - |

## Request routing (`powergate/routing.py`)

| Property | Evidence today | Gap |
|---|---|---|
| Total: every payload, job class and channel table yields a `Route` | 11 cases in `test_routing.py` | no fuzzing over arbitrary payloads |
| Capability is decided by content only: an image part makes it vision | `test_routing.py` | - |
| A named model is kept only if `draw(named) ≤ draw(granted)` and both are measured | `test_routing.py`, `test_server.py` | - |
| The channel always comes from the table (`route_for`), never invented | `test_routing.py` | - |
| Refusal carries a reason and `retry_after_s > 0` | `test_routing.py` | - |
| A declared required tier is served or refused, never silently downgraded | `test_routing.py`, `test_server.py` | the classifier that declares it is a heuristic |
| Model-facing power results identify development mode without exposing simulated watts or state of charge | `test_tools.py`, `test_voice.py` | output quality still depends on the model |
| A model choice never exceeds the granted channel draw | `test_routing.py` | draw values are estimates off the rail |

## Retrieval core (`fluxibri/search_core.py`)

Pure functions only: no network, clock, filesystem or model. That is what
makes these rows quantifiable over all inputs.

| Part | Invariant | Evidence today | Gap |
|---|---|---|---|
| `normalize_query`, `fold_text` | Total on every `str`; NFC; idempotent | `test_search_core.py` | no property-based fuzzing |
| `canonical_url`, `dedupe_hits` | Stable identity (scheme/host case, per-scheme default port, trailing slash, fragment); the first hit wins; total on malformed URLs | `test_search_core.py` | userinfo is ignored by design |
| `bm25_scores` | Permutation-equivariant; finite and non-negative; one score per document | `test_search_core.py` | says nothing about ranking quality |
| `select_passages` | Output length ≤ budget; every returned piece is a substring of the input; deterministic; total on odd inputs | `test_search_core.py` | no Alloy/Lean model yet |

## Model choice (`fluxibri/task_profile.py`, `fluxibri/calibration.py`)

| Property | Evidence today | Gap |
|---|---|---|
| A bucket overrides the prior only if `n >= min_samples` and its Wilson upper bound `<= alpha` | `test_routing_report.py` | labels are voluntary and possibly biased |
| An unusable calibration table is ignored, never half-applied | `test_routing_report.py` | - |
| An explicit tier or an operator `--model` beats the classifier. Ordered artifact work retains its required tier. | `test_task_profile.py`, `test_ask.py` | - |
| Note and memory tools require affirmative intent or an ordered work step. Explicit tool prohibitions apply at both the provider payload and the executor. A bare continuation of an untracked turn carries read context only. | `test_task_profile.py`, `test_ask.py`, `test_voice.py` | language rules qualify known phrasing. Conversation retention is separate from requests to create notes or memory facts |

## Live state

| Part | Invariant | Evidence today | Gap |
|---|---|---|---|
| `Grants` | At most one voice grant; `seconds_left` never increases without a renew; expiry is evaluated on read; a restart yields the empty set | voice tests in `test_server.py` | - |
| `Circuits` | State ∈ {closed, open, half-open}; `open ⇒ blocked > 0`; at most one probe; a failure can only open, never allow | `CircuitTest` | no model of the full transition system |
| `ChannelLedger` | `wh = Σ draw_w × seconds / 3600`; a zero-length charge changes nothing | `ChannelLedgerTest`, HTTP test | - |
| Proxy | One metered request yields exactly one upstream call or one refusal; the response status is the upstream status; no byte reaches a channel without a `Route` | `test_server.py` | no concurrency invariant (`calls == requests`) |

## Sessions and records (`fluxibri/`)

| Part | Invariant | Evidence today | Gap |
|---|---|---|---|
| `Session`/`Conversation` | Every session references exactly one conversation; at most one live lease per conversation; `id` is stable across resume while `lease_id` changes | `test_session.py` | - |
| Recovery | A restarted service never yields `power = granted` from disk; a non-terminal record becomes `failed` with `session_owner_restarted` | `test_session.py` (crafted record) | - |
| `SessionStore` | Record id matches its file name and cannot escape the directory; a byte-identical payload is not rewritten; the flat legacy format is readable | `test_session.py` | corruption (no checksum/backup) |
| Retention | At most `MAX_SESSION_RECORDS` terminal records; live sessions are never pruned | `test_session.py` | - |
| Control API | A malformed line is answered with `bad_request`; a gone peer is a clean close - never a traceback | `test_session.py` (raw socket), live probe | concurrent writers not modelled |

## Memory (`harness/memory_*.py`)

| Part | Invariant | Evidence today | Gap |
|---|---|---|---|
| `Facts.add` | Supersede-never-overwrite: a retired fact keeps its row with `valid_to` set; adding an identical live fact is a no-op | `test_memory.py` | - |
| `Facts.merge_duplicates` | I1 conservation, I2 history, I3 idempotence | `test_memory.py` | - |
| `Journal.compact` | I1 conservation (archive + journal), I4 reachability, I5 crash safety (archive first) | `test_memory.py` | - |
| `recall` | Whole entries only; score monotone in term overlap and recency | `test_memory.py` | ranking monotonicity not tested as a property |
| Tool replay | Every catalog tool is declared read-only or repeat-safe; repeating `note_write` and fact-mode `memory_save` changes nothing | `test_tools.py` | episode mode is at-least-once by design |

## Host lease (`scripts/channel_lease.py`)

| Property | Evidence today | Gap |
|---|---|---|
| A unit can only be started/stopped if it is in the whitelist table, bound to one channel | `test_channel_lease.py` | - |
| Start requires unserved demand **and** an allowing `/power` | `test_channel_lease.py` | - |
| Stop requires an idle window measured from served requests | `test_channel_lease.py` | - |
| Dry run executes nothing | `test_channel_lease.py` | - |

## Not provable today

- **Voice half-duplex** (microphone muted while the model has the floor, turn
  states mutually exclusive): the logic lives in the Swift audio callbacks
  and has no automated test; only the build and field behavior cover it.
- **The MLX idle stall** (15-45 s first answer after a pause): measured, not
  explained at the source yet; see `docs/models.md` and the open decision.
- **Prompt quality and German answers**: no invariant exists; that is what
  the model measurements and the 2K exactness panel are for.

## How a row becomes a proof

1. Write the predicate (state → bool) and the transition relation.
2. Encode it in Alloy/TLA+ if it is finite and structural (grants, circuits,
   retention); if a counterexample appears, it is a bug or a missing
   assumption.
3. Move arithmetic invariants (ledger, memory I1-I5) to property-based tests
   first - a property test over random inputs is a cheap model check - and to
   Lean only if the arithmetic is the trusted core.
4. Keep the row's "Evidence today" honest: a green test suite is evidence,
   not a proof.
