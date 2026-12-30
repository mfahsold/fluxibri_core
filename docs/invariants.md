---
title: "Invariants"
description: "The energy, routing, session, and tool guarantees that Fluxibri enforces and how the project tests them."
updated: 2026-12-30
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Guarantees</div>

# Invariants

The energy, routing, session, and tool guarantees that Fluxibri enforces and how the project tests them.

</div>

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
| `policy.decide` | `(Signals, Policy)` input | At fixed battery and tariff eligibility, increasing surplus never lowers the selected text tier. Background text requires batch surplus. | `rust-gate` policy tests, [Lean suites](#lean-formal-verification-suites) | float boundaries, parsing and sample freshness are outside the model |
| `policy.decide_voice` | same | Grant implies `surplus ≥ max(voice_min_surplus_w, voice_draw_w)`; battery buffer and cheap tariff never fund it | `rust-gate` policy tests, Lean model | separate runtime reservation check below |
| `policy.decide_vision` | same | Grant implies `surplus ≥ vision_min_surplus_w` | `rust-gate` policy tests, Lean model | channel eligibility and availability |
| `forecast.estimate` | ordered measurements, threshold, evaluation time | The reported trend and projected window use one slope. Calculation uses at most 128 points, including the oldest and newest when downsampling. | `rust-gate` telemetry tests | forecast accuracy under changing weather |

<a id="lean-admission-check"></a>

### Lean formal verification suites

Run `make verify-lean` with [Lean installed](https://lean-lang.org/install/manual/).
The `verification/` directory pins Lean 4.28.0 and checks **7 formal proof
suites** — verifying Powergate policy and fleet dispatch **directly against
the production Rust binary (`rust-gate`)** via `fluxibri-gate --eval-policy`
and `fluxibri-gate --eval-fleet`, and checking harness/session invariants
against Python modules:

| Suite | Checker | Target | Checked cases | Scope |
|---|---|---|---:|---|
| `verification/Powergate.lean` | `verification/check_powergate.py` | `fluxibri-gate --eval-policy` | 1,130 | Interactive/background text, vision, voice admission, thresholds, battery buffer, green-grid CO₂ veto, tariff opt-in, and context fitting |
| `verification/FleetDispatch.lean` | `verification/check_fleet_dispatch.py` | `fluxibri-gate --eval-fleet` | 528 | Dynamic multi-node slot arbitration, image exclusivity, voice I/O yield, and spillover |
| `verification/Memory.lean` | `verification/check_memory.py` | `harness/memory*.py` | 6,943 | Duplicate merging, journal compaction, archive-first crash safety, and recall byte budgets |
| `verification/Swarm.lean` | `verification/check_swarm.py` | `harness/swarm.py` | 3,456 | Multi-agent swarm state transitions and termination bounds |
| `verification/ReceiptWork.lean` | `verification/check_receipt_work.py` | `fluxibri/receipts.py` | 256 | Receipt extraction checkpoints, immutable generations, and join semantics |
| `verification/ToolAccess.lean` | `verification/check_tool_access.py` | `fluxibri/tool_access.py` | 640 | Tool-grant intersection, private-result isolation, and forced-tool release |
| `verification/ArtifactPromotion.lean` | `verification/check_artifact_promotion.py` | `fluxibri/artifact_promotion.py` | 144 | Manifest hash verification, canonical runtime selection, and sidecar rollback safety |

The Powergate theorems quantify over exact integer quarter-watt surplus and
thresholds with fresh measurements, known battery and tariff eligibility, and
metered requests. Timestamp handling, floating-point normalization, concurrent
HTTP locks, and network adapters are covered separately by the Rust test suites
(`make verify-rust`, `make verify-local`). Lean runs offline at verification
time, never inside the deployed runtime.

## Request routing (`rust-gate/src/routing.rs`)

| Property | Evidence today | Gap |
|---|---|---|
| For a validated job class and channel table, request selection returns a `Route`. Metered selection receives a normalized signal snapshot. | `rust-gate` routing tests | no conformance check over arbitrary payloads |
| Capability is decided by content only: an image part makes it vision | `rust-gate` routing tests | - |
| A named model is kept only if `draw(named) ≤ draw(granted)` and both are measured | `rust-gate` routing &amp; HTTP tests | - |
| The channel always comes from the table (`route_for`), never invented | `rust-gate` routing tests | - |
| Refusal carries a reason and `retry_after_s > 0` | `rust-gate` routing tests | - |
| A declared required tier is served or refused, never silently downgraded | `rust-gate` routing &amp; HTTP tests | the classifier that declares it is a heuristic |
| Model-facing power results identify development mode without exposing simulated watts or state of charge | `test_tools.py`, `test_voice.py` | output quality still depends on the model |
| A model choice never exceeds the granted channel draw | `rust-gate` routing tests | draw values are estimates off the rail |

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
| `Reservations` | At most one live voice grant. Admission and renewal compare combined estimated draw with available surplus under one lock. Expiry is evaluated on read. A restart clears all reservations. | loopback HTTP and board-slot tests in `rust-gate` | longer interleaving traces and plant-load calibration |
| `Circuits` | State ∈ {closed, open, half-open}; `open ⇒ blocked > 0`; at most one probe; a failure can only open, never allow | `rust-gate` circuit tests | no model of the full transition system |
| `ChannelLedger` | `wh = Σ draw_w × seconds / 3600`; a zero-length charge changes nothing | `rust-gate` ledger &amp; HTTP tests | - |
| Proxy | An admitted request uses a selected `Route` and reserves a worker slot before forwarding. A battery or tariff exception can run one small request on its own. | `rust-gate` proxy &amp; HTTP tests | reservation release across transport failures depends on the adapter |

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

## Verification priorities

1. **Routing and reservations.** Model the transition from a normalized
   request and live occupancy to refuse, reserve, or release. Check tier,
   channel membership, capacity, and draw together. The HTTP regression
   rejects concurrent 300 W text and 150 W voice reservations at 400 W
   simulated surplus in either arrival order. Both fit at 450 W. The runtime
   applies the check to the observed surplus. If measured house load already
   includes part of the reserved work, this can leave headroom unused.
2. **Grants, circuits and work receipts.** Use explicit events and supplied
   times to check finite transition traces. Cover expiry and release,
   concurrent health probes, and retries before and after a confirmed write.
   The production adapters still own clocks, locking and persistence.
3. **Pure data transformations.** Check forecast sample bounds and retrieval
   budgets independently of numeric forecast quality or source relevance.
   Check memory conservation and idempotence separately from the file-locking
   and crash-recovery tests. Use Python comparisons to detect drift whenever
   a Lean specification mirrors runtime decisions.
