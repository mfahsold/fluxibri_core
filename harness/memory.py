#!/usr/bin/env python3
"""The harness memory facade: two tiers, one journal, no server.

SOTA practice for agent memory (MemGPT/Letta's tiers, Zep's bi-temporal
facts, generative-agents' recency decay) reduced to what a stdlib-only
house holds:

  tiers   global context (house facts, durable)   <- facts.jsonl
          local context (task this moment)        <- the prompt
          episodic memory (what happened)         <- journal.jsonl

  reads   recall(): TF-IDF over the journal with recency decay, plus the
          live facts, inside a token budget the caller sets.

  writes  append(): every finished task is one journal entry, now.
          scheduled reflection drafts proposals from recorded prompts.
          Approval writes each fact alongside its evidence. Replacements
          supersede the reviewed version under the fact store lock.

The parts live next to this file: memory_base (lock, atomic write, words),
memory_facts (bi-temporal store), memory_journal (episodes and archive),
memory_recall (ranking) and memory_dream (consolidation).  This module is
the facade every front door imports, so the seams can move without moving
the callers.

Nothing here touches the gate's decisions: the gate meters watts, this
module holds words. The split is the decision record in docs/.
"""
from __future__ import annotations

import os
import sys
import time

# memory.py is imported three ways: as `memory` with harness/ on
# sys.path, as `harness.memory` from the repo root, and by file path from
# the voice runtime (which does not put this directory on sys.path).
# Making the directory explicit once covers all three; the modules are
# prefixed memory_* so they cannot shadow anything else.
_HERE = os.path.dirname(os.path.abspath(__file__))
if _HERE not in sys.path:
    sys.path.insert(0, _HERE)

from memory_base import (  # noqa: F401 - re-exported for callers
    CHARS_PER_TOKEN,
    est_tokens,
    words,
)
from memory_dream import (  # noqa: F401 - re-exported for callers
    DIGEST_MAX_CHARS,
    JOURNAL_KEEP_DAYS,
    consolidate as dream_consolidate,
)
from memory_facts import Facts
from memory_journal import Journal
from memory_recall import (  # noqa: F401 - re-exported for callers
    RECENCY_HALF_LIFE_S,
    recall_lines,
    tfidf_rank,
)

# The old private name, kept because tests and external front doors use it.
_tfidf_rank = tfidf_rank


def default_dir():
    """The one directory the house remembers in. Every front door resolves
    this the same way (scheduler, ask.py, the make targets), so an episode
    written through one is recalled through the next: $FLUXIBRI_MEMORY when
    the operator names it, otherwise tasks/memory - inside the repo, where it
    is gitignored and travels with a backup of the tree."""
    return os.environ.get("FLUXIBRI_MEMORY") or "tasks/memory"


class Memory:
    """File-backed. Journal grows; facts revise. Both are JSONL, so a bad
    line skips loudly instead of poisoning the store."""

    def __init__(self, root):
        self.root = root
        self.facts_store = Facts(root)
        self.journal_store = Journal(root)
        # The paths stay attributes: the rest of the house reads and reports them.
        self.facts_path = self.facts_store.path
        self.journal_path = self.journal_store.path
        self.archive_path = self.journal_store.archive_path

    # ---------------------------------------------------------------- write

    def append(self, entry):
        return self.journal_store.append(entry)

    def _load_facts(self):
        return self.facts_store.load()

    def facts(self):
        return self.facts_store.live()

    _fact_key = staticmethod(Facts.key)

    def add_fact(self, text, source=None, now=None):
        return self.facts_store.add(text, source=source, now=now)

    def consolidate(self, now=None, keep_days=JOURNAL_KEEP_DAYS):
        """The dream pass; see memory_dream for the invariants."""
        return dream_consolidate(self.facts_store, self.journal_store,
                                 now or time.time(), keep_days=keep_days)

    # ----------------------------------------------------------------- read

    def _load_journal(self):
        return self.journal_store.load()

    def recall(self, query, k=4, max_tokens=512, now=None):
        return recall_lines(self.journal_store.load(), query, k=k,
                            max_tokens=max_tokens, now=now)

    def search(self, query, k=4, max_tokens=512):
        """Find matching live facts, then fill the remaining budget with episodes."""
        facts = [fact["text"] for fact in self.facts()]
        scores = tfidf_rank(query, [words(text) for text in facts])
        hits = []
        for score, text in sorted(zip(scores, facts), key=lambda hit: -hit[0]):
            if score <= 0 or len(hits) >= k:
                break
            cost = est_tokens(text)
            if cost <= max_tokens:
                hits.append(text)
                max_tokens -= cost
        if len(hits) < k and max_tokens > 0:
            hits.extend(self.recall(query, k=k - len(hits), max_tokens=max_tokens))
        return hits

    def context_block(self, query, budget_tokens=900, fact_share=0.4, k=6,
                      now=None):
        """The injectable global-context block: live facts first (they are
        cheap and durable), then recall. Budget split so facts never get
        squeezed out by a chatty journal."""
        now = now or time.time()
        facts = self.facts()
        parts = []
        fact_budget = int(budget_tokens * fact_share)
        used = 0
        lines = ["[global context]"]
        for fact in facts:
            line = "- %s" % fact["text"]
            cost = est_tokens(line)
            if used + cost > fact_budget:
                break
            lines.append(line)
            used += cost
        if len(lines) > 1:
            parts.append("\n".join(lines))
        remaining = self.recall(query, k=k, max_tokens=budget_tokens - used,
                                now=now)
        if remaining:
            parts.append("[recalled episodes]\n" + "\n".join(remaining))
        return "\n\n".join(parts) if parts else ""
