#!/usr/bin/env python3
"""Household memory facade over confirmed facts and the dated journal.

Retrieve the applicable fact versions and relevant original episodes, each
with a local evidence reference. All clients share the same selection and
estimated input budget. The JSONL records are the source of truth.
"""
from __future__ import annotations

import datetime
import os
import re
import sys
import time

from fluxibri.config import default_memory_dir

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
    evidence_timestamp,
    expand_query,
    recall_lines,
    rank_episodes,
    rank_facts,
    reference,
    select_evidence,
    tfidf_rank,
)
from harness import search_recall

# The old private name, kept because tests and external front doors use it.
_tfidf_rank = tfidf_rank
_FACTS_HEADING = "[global context · gespeicherte Haushaltsfakten]"
_EPISODES_HEADING = "[Aufgezeichnete Episoden · keine bestätigten Fakten]"


def memory_date(value: str) -> float:
    """Resolve an explicitly selected local calendar date at its end."""
    if not isinstance(value, str) or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}", value):
        raise ValueError("Memory date must be YYYY-MM-DD")
    day = datetime.date.fromisoformat(value)
    if day == datetime.date.today():
        return time.time()
    return datetime.datetime.combine(day, datetime.time.max).timestamp()


def _cutoff(now, as_of):
    observed_at = time.time() if now is None else now
    requested_at = observed_at if as_of is None else as_of
    if (evidence_timestamp(observed_at) is None or evidence_timestamp(requested_at) is None
            or requested_at > observed_at):
        raise ValueError("Memory lookup must use a valid point in the past or present")
    return requested_at


def _heading_cost(heading: str) -> int:
    # Account for the longest separator between sections as well as a newline.
    return (len(heading) + 3 + CHARS_PER_TOKEN - 1) // CHARS_PER_TOKEN


def default_dir():
    """Resolve the household journal and facts directory."""
    return str(default_memory_dir())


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
        cutoff = _cutoff(now, None)
        return [hit.render() for hit in self._episodes(query, k, max_tokens, cutoff)]

    def _episodes(self, query, k, max_tokens, cutoff):
        if not query.strip() or k <= 0 or max_tokens <= 0:
            return []
        candidates = rank_episodes(self.journal_store.evidence_rows(), query, now=cutoff)
        return select_evidence(candidates, k, max_tokens)

    def _topic_index(self, facts, cutoff):
        """Term -> neighbor terms index over live facts and journal rows.

        For each term in the evidence, collect all other terms that appear
        in the same evidence item. This is the one-hop neighborhood: when a
        query mentions "batterie", the index can add "wechselrichter" and
        "garage" because they were recorded in the same fact.

        Built from exactly the evidence a query would already see (live
        facts, applicable dated episodes), so the index never introduces
        evidence that direct ranking would have excluded: retired or
        future-dated facts stay out. Fail-closed by construction.
        """
        # First pass: collect all terms per evidence item
        items_terms = []
        for fact in facts:
            if fact.get("valid_to") is not None:
                continue
            text = (fact.get("text") or "").strip()
            if text:
                items_terms.append(search_recall.evidence_terms(text))
        for row in self.journal_store.evidence_rows():
            if not isinstance(row, dict) or row.get("kind") == "reflect":
                continue
            stamp = evidence_timestamp(row.get("ts"))
            if stamp is None or stamp > cutoff:
                continue
            prompt = (row.get("prompt") or "").strip()
            output = (row.get("summary") or row.get("answer") or "").strip()
            text = ("%s %s" % (prompt, output)).strip()
            if text:
                items_terms.append(search_recall.evidence_terms(text))

        # Second pass: for each term, collect neighbors (other terms in the same items)
        index = {}
        for terms in items_terms:
            terms_list = list(terms)
            for i, term in enumerate(terms_list):
                for j, neighbor in enumerate(terms_list):
                    if i == j:
                        continue
                    index.setdefault(term, set()).add(neighbor)
        return index

    def search_evidence(self, query, k=4, max_tokens=512, *, as_of=None, now=None):
        """Find applicable facts and then dated episodes behind the same view.

        When the direct facts do not fill the request, one hop of topic
        neighbors widens the query: terms recorded together with the query
        terms join it, and the widened query is ranked again. Only
        previously unseen items are appended, the budget is never exceeded,
        and the selection stays deterministic.
        """
        cutoff = _cutoff(now, as_of)
        if not query.strip() or k <= 0 or max_tokens <= 0:
            return []
        facts = self._load_facts()
        selected = select_evidence(
            rank_facts(facts, query, now=cutoff, historical=as_of is not None),
            k, max_tokens)
        if len(selected) < k:
            index = self._topic_index(facts, cutoff)
            widened = expand_query(query, index)
            if widened != query:
                seen = {hit.reference for hit in selected}
                extra = [hit for hit in rank_facts(
                    facts, widened, now=cutoff, historical=as_of is not None)
                    if hit.reference not in seen]
                selected = selected + select_evidence(
                    extra, k - len(selected),
                    max_tokens - sum(hit.cost for hit in selected))
        remaining = max_tokens - sum(hit.cost for hit in selected)
        return selected + self._episodes(query, k - len(selected), remaining, cutoff)

    def search(self, query, k=4, max_tokens=512):
        """Text view for existing callers that do not need evidence references."""
        return [hit.text if hit.kind == "fact" else hit.render()
                for hit in self.search_evidence(query, k=k, max_tokens=max_tokens)]

    def context_block(self, query, budget_tokens=900, fact_share=0.4, k=6,
                      now=None):
        """Render relevant whole evidence, charging headings as well as rows."""
        if not query.strip() or budget_tokens <= 0:
            return ""
        cutoff = _cutoff(now, None)
        candidates = rank_facts(self._load_facts(), query, now=cutoff)
        limit = int(budget_tokens * max(0.0, min(1.0, fact_share)))
        fact_heading = _heading_cost(_FACTS_HEADING)
        facts = select_evidence(candidates, len(candidates), limit - fact_heading)
        parts = []
        remaining = budget_tokens
        if facts:
            parts.append("\n".join([_FACTS_HEADING, *(hit.render() for hit in facts)]))
            remaining -= fact_heading + sum(hit.cost for hit in facts)
        episodes = self._episodes(query, k, remaining - _heading_cost(_EPISODES_HEADING), cutoff)
        if episodes:
            parts.append("\n".join([_EPISODES_HEADING, *(hit.render() for hit in episodes)]))
        return "\n\n".join(parts)
