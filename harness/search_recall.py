"""Shared retrieval helpers for harness evidence: topic extraction, BM25 and hop expansion.

These functions are pure and deterministic. They build on
``fluxibri.search_core`` so the scoring stays consistent with web search,
while evidence-specific stop words and expansion logic live here.
"""

from __future__ import annotations

from collections import Counter

from fluxibri import search_core


# Evidence retrieval shares the web noise list plus words that name the
# retrieval task itself ("Erinnerung", "Frage", "Notiz") rather than its topic.
_EVIDENCE_NOISE = search_core.SEARCH_NOISE_WORDS | frozenset({
    "frage", "antwort", "erinnerung", "notiz", "memory", "recall", "search",
    "thema", "topic", "haus", "household", "fluxibri",
})


def evidence_terms(text: str) -> frozenset:
    """Topic tokens for an evidence item: folded, length >= 4, not digits,
    not common request/task words. Used for topic index and expansion.
    """
    return frozenset(
        token for token in search_core._TOKEN.findall(search_core.fold_text(text))
        if token not in _EVIDENCE_NOISE
    )


def bm25_rank(query: str, documents: list) -> list:
    """BM25 scores aligned with ``documents``. Returns floats >= 0."""
    return list(search_core.bm25_scores(query, documents))


def build_topic_index(items) -> dict:
    """Map each evidence term to the references that contain it.

    ``items`` is an iterable of objects with ``reference`` and ``text``.
    The value is a list of references, one per item that uses the term.
    """
    index = {}
    for item in items:
        terms = evidence_terms(item.text)
        for term in terms:
            index.setdefault(term, []).append(item.reference)
    return index


def expand_query(query: str, topic_index: dict, *, hops: int = 1) -> set:
    """Return the query terms plus their topic neighbors (1-hop).

    With ``hops=1``, a term in the query pulls in every other term that
    appears with it in at least one evidence item. The result never contains
    the query terms themselves unless they also appear as neighbors.
    """
    if hops <= 0:
        return set()
    terms = set(search_core._TOKEN.findall(search_core.fold_text(query)))
    terms -= _EVIDENCE_NOISE
    neighbors = set()
    for term in terms:
        for ref in topic_index.get(term, []):
            # Each reference's full term set is the one-hop neighborhood.
            # We cannot reconstruct it from the index alone, so we return
            # the terms that co-occur with `term` across the index.
            neighbors.update(
                other for other in topic_index
                if other != term and ref in topic_index.get(other, [])
            )
    return neighbors - terms


def freshness_weight(now: float, timestamp: float, half_life_s: float) -> float:
    """Exponential decay weight for an evidence timestamp.

    ``timestamp`` in the future or ``None``-like values get weight 1.
    """
    if timestamp is None:
        return 1.0
    age = max(0.0, now - float(timestamp))
    return 0.5 ** (age / half_life_s)


def score_evidence(query: str, items, *, now: float, half_life_s: float) -> list:
    """Rank evidence items by BM25 * freshness decay.

    ``items`` must expose ``reference``, ``text`` and ``ts`` (or None).
    Returns a list of (score, item) sorted descending; ties keep input order.
    """
    documents = [item.text for item in items]
    scores = bm25_rank(query, documents)
    ranked = []
    for index, (item, score) in enumerate(zip(items, scores)):
        decay = freshness_weight(now, getattr(item, "ts", None), half_life_s)
        ranked.append((score * decay, index, item))
    ranked.sort(key=lambda row: (-row[0], row[1]))
    return [(score, item) for score, _, item in ranked]