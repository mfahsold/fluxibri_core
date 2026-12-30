"""The dream pass: merge duplicate facts, compact old episodes - no model.

It needs no grant and spends no watts, so it can run whenever the scheduler
finishes a reflect task.  The invariants are the design, and each has a test:

I1 conservation - the multiset of fact texts is unchanged, and archive +
   journal still contains every original journal line;
I2 history - a retired fact keeps its row with valid_to set;
I3 idempotence - with the same ``now`` a second run writes nothing;
I4 reachability - recall can find the original text in the archive, and a
   compacted day leaves a digest for stores missing the archive;
I5 crash safety - the archive is appended before the journal is replaced, so
   an interrupted run can duplicate, never lose.
"""

from __future__ import annotations

import time
from typing import Any, Callable, Dict, Mapping, Optional

JOURNAL_KEEP_DAYS = 30
DIGEST_MAX_CHARS = 600


def consolidate(facts, journal, now, keep_days=JOURNAL_KEEP_DAYS,
                digest_max_chars=DIGEST_MAX_CHARS):
    merged = facts.merge_duplicates(now)
    compacted = journal.compact(now, keep_days, digest_max_chars)
    return {"facts_merged": merged,
            "episodes_archived": compacted["episodes"],
            "digests": compacted["digests"]}


def consolidate_store(
    store,
    *,
    now: Optional[float] = None,
    eval_gate: Optional[Callable[[Any], Any]] = None,
    keep_days: int = JOURNAL_KEEP_DAYS,
    actor: str = "dream",
    label: str = "dream",
) -> Dict[str, Any]:
    """Snapshot-backed Stage-2 consolidation on ``MemoryStore`` with regression auto-rollback.

    1. Captures ``pre_capsule_rev`` and takes an atomic SQLite online snapshot.
    2. Performs 0 W hygiene: duplicate merge, old-episode archival, and FTS5 optimize.
    3. If ``eval_gate`` is supplied and reports regression (False, ``{"ok": False}``,
       or raises), atomically rolls back to the snapshot, restores exact
       ``pre_capsule_rev``, and records a ``dream_rollback`` audit event.
    """
    stamp = time.time() if now is None else float(now)
    pre_rev = store.capsule_rev()
    snapshot = store.create_snapshot(label=label, actor=actor, now=stamp)
    snapshot_id = snapshot["snapshot_id"]

    facts_merged = store.merge_duplicates(now=stamp, actor=actor)
    episodes_archived = store.archive_old_episodes(now=stamp, keep_days=keep_days)
    store.optimize_fts()

    gate_detail: Any = None
    gate_passed = True
    rollback_reason = ""
    if eval_gate is not None:
        try:
            verdict = eval_gate(store)
            gate_detail = verdict
            if isinstance(verdict, Mapping):
                gate_passed = bool(verdict.get("ok", False))
                if not gate_passed:
                    rollback_reason = str(verdict.get("reason") or "eval_gate failed")
            else:
                gate_passed = bool(verdict)
                if not gate_passed:
                    rollback_reason = "eval_gate returned false"
        except Exception as error:
            gate_passed = False
            rollback_reason = f"eval_gate error: {error}"

    if not gate_passed:
        rb = store.rollback_snapshot(snapshot_id, actor=actor, reason=rollback_reason, now=stamp)
        return {
            "committed": False,
            "rolled_back": True,
            "reason": rollback_reason,
            "snapshot_id": snapshot_id,
            "pre_capsule_rev": pre_rev,
            "capsule_rev": rb["capsule_rev"],
            "facts_merged": 0,
            "episodes_archived": 0,
            "event_id": rb["event_id"],
            "gate_result": gate_detail,
        }

    post_rev = store.capsule_rev()
    event_id = store.record_event(
        "dream_commit",
        actor=actor,
        snapshot_id=snapshot_id,
        detail={
            "pre_capsule_rev": pre_rev,
            "post_capsule_rev": post_rev,
            "facts_merged": facts_merged,
            "episodes_archived": episodes_archived,
        },
        now=stamp,
    )
    return {
        "committed": True,
        "rolled_back": False,
        "snapshot_id": snapshot_id,
        "pre_capsule_rev": pre_rev,
        "capsule_rev": post_rev,
        "facts_merged": facts_merged,
        "episodes_archived": episodes_archived,
        "event_id": event_id,
        "gate_result": gate_detail,
    }
