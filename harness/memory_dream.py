"""The dream pass: merge duplicate facts, compact old episodes - no model.

It needs no grant and spends no watts, so it can run whenever the scheduler
finishes a reflect task.  The invariants are the design, and each has a test:

I1 conservation - the multiset of fact texts is unchanged, and archive +
   journal still contains every original journal line;
I2 history - a retired fact keeps its row with valid_to set;
I3 idempotence - with the same ``now`` a second run writes nothing;
I4 reachability - each compacted day leaves one digest in the hot journal,
   so recall still sees the first digest_max_chars of it, and the whole text
   stays in the archive;
I5 crash safety - the archive is appended before the journal is replaced, so
   an interrupted run can duplicate, never lose.
"""

from __future__ import annotations

JOURNAL_KEEP_DAYS = 30
DIGEST_MAX_CHARS = 600


def consolidate(facts, journal, now, keep_days=JOURNAL_KEEP_DAYS,
                digest_max_chars=DIGEST_MAX_CHARS):
    merged = facts.merge_duplicates(now)
    compacted = journal.compact(now, keep_days, digest_max_chars)
    return {"facts_merged": merged,
            "episodes_archived": compacted["episodes"],
            "digests": compacted["digests"]}
