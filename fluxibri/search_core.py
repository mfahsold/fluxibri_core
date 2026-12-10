"""Pure retrieval decisions: normalize, split, score, select.

Every function here is total over ``str`` inputs, deterministic, and free of
network, clock, filesystem or model access.  The effectful adapters
(SearXNG, Bing, Wikipedia, page fetch, config) stay in
:mod:`fluxibri.tools`; this module is the part an exhaustive test - or a
proof - can quantify over.

The German noise list is policy data, not algorithm: the scoring and
selection below are language-neutral bag-of-words operations.
"""

from __future__ import annotations

from dataclasses import dataclass
import math
import re
from typing import Iterable, List, Sequence, Tuple
import unicodedata
from urllib.parse import urlsplit, urlunsplit

SEARCH_NOISE_WORDS = frozenset(
    "heute heutige heutigen morgen morgige morgigen übermorgen uebermorgen "
    "gestern aktuell aktuelle aktuellen kommende kommenden nächste nächsten "
    "naechste naechsten offen offene offenen offener geöffnet geöffnete "
    "geöffneten geoeffnet geoeffnete gerade jetzt bitte mal noch denn schon "
    "welche welcher welches wann gibt haben sind findet statt "
    # spoken request words: they name the task, not the topic (measured
    # 2026-12-09 on "schaue dir journalistische und wissenschaftliche
    # Quellen an und stelle mir deine Ergebnisse strukturiert vor")
    "schaue stelle mach schlau diskutiere strukturiert ergebnisse "
    "journalistische wissenschaftliche "
    # ranking adjectives: they say which answer is wanted, not what it is
    # about. Measured 2026-12-10: they made one fusion query flip between
    # 0.40 and 0.60 anchor coverage on identical door results.
    "wichtigste wichtigsten neueste neuesten neusten".split())

_TOKEN = re.compile(r"[a-z0-9äöüß]{3,}")


def normalize_query(query: str) -> str:
    """NFC and collapsed whitespace; never rewrites the user's semantics."""
    return " ".join(unicodedata.normalize("NFC", str(query or "")).split())


def fold_text(text: str) -> str:
    """Casefold plus German umlaut folding, for matching only."""
    folded = unicodedata.normalize("NFC", str(text or "")).casefold()
    for source, target in (("ä", "ae"), ("ö", "oe"), ("ü", "ue"), ("ß", "ss")):
        folded = folded.replace(source, target)
    return folded


@dataclass(frozen=True, order=True)
class SearchHit:
    """One web result, independent of the provider that produced it."""

    url: str
    title: str = ""
    snippet: str = ""
    engine: str = ""


def canonical_url(url: str) -> str:
    """A stable identity for de-duplication (scheme/host case, port, slash)."""
    raw = str(url or "").strip()
    try:
        parsed = urlsplit(raw)
    except ValueError:
        return raw
    scheme = parsed.scheme.lower()
    host = (parsed.hostname or "").lower()
    try:
        port = parsed.port
    except ValueError:
        port = None
    netloc = host
    # The default port belongs to the scheme: 80 is only "no port" for http.
    if port and port != {"http": 80, "https": 443}.get(scheme):
        netloc += ":%d" % port
    path = parsed.path.rstrip("/")
    # The query is part of a page's identity (Wikipedia's old ?title= URLs,
    # CMS parameters); only the fragment is client-side noise.
    return urlunsplit((scheme, netloc, path, parsed.query, ""))


def dedupe_hits(hits: Iterable[SearchHit]) -> Tuple[SearchHit, ...]:
    """Keep the first hit per canonical URL, preserving the provider's order."""
    seen = set()
    kept: List[SearchHit] = []
    for hit in hits:
        key = canonical_url(hit.url)
        if key in seen:
            continue
        seen.add(key)
        kept.append(hit)
    return tuple(kept)


def split_passages(text: str) -> Tuple[str, ...]:
    """Paragraphs if the page has them, else three-sentence blocks."""
    text = str(text or "")
    parts = [part.strip() for part in re.split(r"\n\s*\n", text) if part.strip()]
    if len(parts) <= 1:
        # Trafilatura puts one paragraph per line, without blank lines.
        lines = [line.strip() for line in text.splitlines() if line.strip()]
        if len(lines) > 1:
            parts = lines
    if len(parts) > 1:
        return tuple(parts)
    sentences = [s.strip() for s in re.split(r"(?<=[.!?])\s+", text.strip())
                 if s.strip()]
    return tuple(" ".join(sentences[i:i + 3])
                 for i in range(0, len(sentences), 3)) or (text,)


def bm25_scores(query: str, documents: Sequence[str]) -> Tuple[float, ...]:
    """Language-neutral bag-of-words relevance; no German stemmer needed."""
    documents = tuple(documents)
    terms = [term for term in _TOKEN.findall(fold_text(query))
             if term not in SEARCH_NOISE_WORDS]
    if not terms or not documents:
        return (0.0,) * len(documents)
    tokenized = [_TOKEN.findall(fold_text(doc)) for doc in documents]
    count = len(tokenized)
    average = sum(len(doc) for doc in tokenized) / max(1, count) or 1.0
    document_frequency = {
        term: sum(1 for doc in tokenized if term in doc) for term in set(terms)}
    scores = []
    for doc in tokenized:
        length = len(doc) or 1
        score = 0.0
        for term in terms:
            frequency = doc.count(term)
            if not frequency:
                continue
            inverse = math.log(
                1 + (count - document_frequency[term] + 0.5)
                / (document_frequency[term] + 0.5))
            score += inverse * frequency * 2.5 / (
                frequency + 1.5 * (0.25 + 0.75 * length / average))
        scores.append(score)
    return tuple(scores)


def select_passages(text: str, query: str, max_chars: int = 3500) -> str:
    """Return the passages that answer the query, not the page's first bytes.

    Invariants: the result is at most ``max_chars`` long, every returned
    piece is a substring of ``text``, and the same inputs always produce the
    same output (ties break on the original index).
    """
    try:
        budget = max(0, int(max_chars))
    except (TypeError, ValueError):
        budget = 0
    text = str(text or "").strip()
    if len(text) <= budget:
        return text
    passages = split_passages(text)
    if len(passages) <= 1:
        return text[:budget]
    scores = bm25_scores(query, passages)
    order = sorted(range(len(passages)),
                   key=lambda index: (-scores[index], index))
    if scores[order[0]] > 0 and len(passages[order[0]]) >= budget:
        return passages[order[0]][:budget]
    chosen: List[int] = []
    used = 0
    for index in order:
        if chosen and scores[index] <= 0:
            break
        room = budget - used - (1 if chosen else 0)
        if room <= 0:
            break
        piece = passages[index][:room]
        if not piece:
            continue
        chosen.append(index)
        used += len(piece) + (1 if len(chosen) > 1 else 0)
    if not chosen:
        return text[:budget]
    return "\n\n".join(passages[index] for index in sorted(chosen))[:budget]
