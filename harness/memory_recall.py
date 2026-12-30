"""Rank dated memory evidence and pack complete records within a budget.

Keep the earlier TF-IDF episode selector for reproducible paired comparisons.
"""

from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import hashlib
import json
import math
import re
import time
import unicodedata

from memory_base import CHARS_PER_TOKEN, episode_text, est_tokens, words
from memory_facts import TRUST_ORDER, fact_trust
from fluxibri.task_profile import intent_text, local_lookup_scope

_SYMBOL_TOKEN_RE = re.compile(r"[^\s,;!?()\[\]{}\"\'<>]+")
_INFLECTION_SUFFIXES = ("innen", "ungen", "ern", "ten", "nen", "en", "er", "es", "em", "te", "st", "e", "n", "s")

RECENCY_HALF_LIFE_S = 14 * 86400.0  # two weeks until an episode is half as interesting
_MAX_TIMESTAMP = 253402300800  # exclusive, beginning of year 10000 (UTC)
_STOP_WORDS = frozenset({
    "a", "about", "am", "an", "and", "answer", "are", "as", "at", "be", "been", "being", "but",
    "by", "can", "could", "did", "do", "does", "for", "from", "had", "has", "have", "how", "i",
    "if", "in", "is", "it", "its", "me", "my", "of", "on", "or", "our", "please", "that", "the",
    "their", "them", "then", "there", "these", "they", "this", "to", "request", "was", "we", "were",
    "what", "when", "where", "which", "who", "will", "with", "would", "you", "your",
    "aber", "alles", "als", "anfrage", "antwort", "auch", "auf", "aus", "bei", "bin", "bis", "bitte",
    "da", "damit", "danke", "darueber", "darüber", "das", "dass", "davon", "dazu", "dein", "deine",
    "dem", "den", "der", "des", "dich", "die", "dies", "diese", "diesem", "diesen", "dieser", "dieses",
    "dir", "doch", "du", "ein", "eine", "einem", "einen", "einer", "einfach", "er", "es", "etwas",
    "fuer", "für", "gern", "gerne", "hallo", "hat", "hatte", "habe", "haben", "hey", "hi", "ich",
    "ihr", "im", "ist", "ja", "jetzt", "kann", "kannst", "koenntest", "könntest", "kurz", "mal",
    "mehr", "mein", "meine", "mir", "mit", "moin", "nach", "nein", "noch", "nun", "ob", "oder",
    "ohne", "ok", "okay", "sich", "sie", "sind", "so", "um", "und", "uns", "unser", "von", "vor",
    "war", "was", "welche", "welchem", "welchen", "welcher", "wann", "werde", "wer", "wie", "wir",
    "wo", "wuerdest", "würdest", "wurde", "zu", "zum", "zur", "über", "ueber",
})


def tfidf_rank(query, docs):
    """Cosine-ish TF-IDF score of docs against query terms.

    ``docs`` is a list of token lists; the result is aligned with it.
    """
    terms = set(words(query))
    if not terms or not docs:
        return [0.0] * len(docs)
    n = len(docs)
    df = {}
    for tokens in docs:
        for token in set(tokens):
            df[token] = df.get(token, 0) + 1
    scores = []
    for tokens in docs:
        if not tokens:
            scores.append(0.0)
            continue
        tf = {}
        for token in tokens:
            tf[token] = tf.get(token, 0) + 1
        score = 0.0
        for token in terms:
            if token in tf:
                score += ((1.0 + math.log(tf[token]))
                          * math.log((n + 1.0) / (df.get(token, 0) + 1.0) + 1.0))
        # length-normalized: no free riding for long docs
        scores.append(score / math.sqrt(len(tokens)))
    return scores


def recall_lines(rows, query, k=4, max_tokens=512, now=None):
    """Top-k episodes by TF-IDF x recency decay, rendered within the budget."""
    now = now or time.time()
    docs = [words(episode_text(row)) for row in rows]
    scores = tfidf_rank(query, docs)
    ranked = []
    for row, score in zip(rows, scores):
        age = max(0.0, now - row.get("ts", now))
        decay = 0.5 ** (age / RECENCY_HALF_LIFE_S)
        ranked.append((score * decay, row))
    ranked.sort(key=lambda pair: pair[0], reverse=True)
    used, picked = 0, []
    for score, row in ranked:
        if score <= 0 or len(picked) >= k:
            continue
        line = "- %s (%s)" % (
            episode_text(row),
            time.strftime("%Y-%m-%d", time.localtime(row.get("ts", now))))
        cost = est_tokens(line)
        if used + cost > max_tokens:
            break
        picked.append(line)
        used += cost
    return picked


@dataclass(frozen=True)
class Evidence:
    reference: str
    text: str
    kind: str
    ts: float | None = None
    trust: str = "unverified"
    source: str = ""

    def render(self) -> str:
        date = "" if self.ts is None else " " + datetime.fromtimestamp(
            self.ts, timezone.utc).strftime("%Y-%m-%dT%H:%MZ")
        line = " ".join("".join(char if char.isprintable() else " " for char in self.text).split())
        source = " ".join("".join(c if c.isprintable() and c not in "[]" else " "
                                  for c in self.source).split())[:100]
        origin = " source=" + json.dumps(source, ensure_ascii=False) if source else ""
        value = json.dumps(line, ensure_ascii=False).replace("[", "\\u005b").replace("]", "\\u005d")
        return f"- [{self.reference}{date} trust={self.trust}{origin}] {value}"

    @property
    def cost(self) -> int:
        return max(1, (len((self.render() + "\n").encode("utf-8")) + CHARS_PER_TOKEN - 1) // CHARS_PER_TOKEN)


def evidence_timestamp(value):
    if type(value) in (int, float) and 0 <= value < _MAX_TIMESTAMP:
        return float(value)
    return None


def fact_is_active(fact, now, historical=False):
    if not isinstance(fact, dict) or (cutoff := evidence_timestamp(now)) is None:
        return False
    if fact.get("valid_to") is not None:
        end = evidence_timestamp(fact["valid_to"])
        if end is None or cutoff >= end:
            return False
    if "valid_from" not in fact:
        return not historical
    start = evidence_timestamp(fact["valid_from"])
    return start is not None and start <= cutoff


def reference(prefix, *fields):
    """Stable evidence reference. Kept public for the topic index, which
    builds the same identifiers the rankers use."""
    encoded = json.dumps(fields, ensure_ascii=True, separators=(",", ":")).encode("ascii")
    return prefix + "-" + hashlib.sha256(encoded).hexdigest()[:16]


def _text(value):
    return value.strip() if isinstance(value, str) else ""


def _fold_umlauts(text):
    folded = unicodedata.normalize("NFC", _text(text)).casefold()
    for src, dst in (("ä", "ae"), ("ö", "oe"), ("ü", "ue"), ("ß", "ss")):
        folded = folded.replace(src, dst)
    return folded


def _strip_diacritics(text):
    decomposed = unicodedata.normalize("NFD", _text(text)).casefold().replace("ß", "ss")
    return "".join(ch for ch in decomposed if unicodedata.category(ch) != "Mn")


def _symbol_tokens(text):
    tokens = set()
    for raw in _SYMBOL_TOKEN_RE.findall(_text(text)):
        cleaned = raw.rstrip(".,;:!?")
        if cleaned.startswith("~/") and len(cleaned) > 2:
            cleaned = cleaned[2:]
        if any(ch in cleaned for ch in "._-:/") or cleaned.isdigit():
            tokens.add(cleaned.casefold())
    return tokens


def _keywords(text):
    return set(words(_text(text).casefold())) - _STOP_WORDS


def _folded_keywords(text):
    raw_words = _keywords(text)
    folded = set()
    for tok in raw_words:
        folded.add(tok)
        folded.add(_fold_umlauts(tok))
        folded.add(_strip_diacritics(tok))
    return folded - _STOP_WORDS


def _stem(token):
    if not token.isalpha() or len(token) < 4:
        return token
    for suffix in _INFLECTION_SUFFIXES:
        if token.endswith(suffix) and len(token) - len(suffix) >= 3:
            return token[:-len(suffix)]
    return token


def _compound_match_count(query_words, evidence_words):
    """Count query terms that match an evidence term via compound substring or inflection stem."""
    matches = 0
    ev_list = [tok for tok in evidence_words if len(tok) >= 4]
    ev_stems = {_stem(tok) for tok in ev_list}
    for q in query_words:
        if len(q) < 4 or q in evidence_words:
            continue
        q_stem = _stem(q)
        if (q_stem in ev_stems
                or any(q in ev or (len(ev) >= 4 and ev in q) for ev in ev_list)):
            matches += 1
    return matches


def _rank_evidence(items, query):
    query_words = _keywords(query)
    query_folded = _folded_keywords(query)
    query_symbols = _symbol_tokens(query)
    if not query_words and not query_symbols:
        return []
    ranked = {}
    for item in items:
        evidence_words = _keywords(item.text)
        evidence_folded = _folded_keywords(item.text)
        evidence_symbols = _symbol_tokens(item.text)
        exact_overlap = len(query_words & evidence_words) + len(query_symbols & evidence_symbols)
        folded_overlap = len(query_folded & evidence_folded)
        compound_overlap = _compound_match_count(query_folded, evidence_folded)
        if exact_overlap or folded_overlap or compound_overlap:
            score = (
                -TRUST_ORDER.get(item.trust, 0),
                -exact_overlap,
                -folded_overlap,
                -compound_overlap,
                len(evidence_words),
                -(item.ts or 0),
                item.reference,
            )
            ranked[item.reference] = (score, item)
    return [item for _, item in sorted(ranked.values(), key=lambda row: row[0])]


def rank_facts(facts, query, *, now, historical=False):
    """Rank live facts that match the query at the selected point in time."""
    def eligible():
        for fact in facts:
            if not fact_is_active(fact, now, historical=historical):
                continue
            text = _text(fact.get("text"))
            if text:
                stamp = evidence_timestamp(fact.get("valid_from"))
                source = fact.get("source")
                evidence = fact.get("evidence")
                if not source and isinstance(evidence, dict):
                    source = evidence.get("ref")
                yield Evidence(reference("f", stamp, text), text, "fact", stamp,
                               fact_trust(fact), source if isinstance(source, str) else "")

    return _rank_evidence(eligible(), query)


def rank_episodes(rows, query, *, now):
    """Rank observable episodes by matching their input and output text."""
    cutoff = evidence_timestamp(now)
    if cutoff is None:
        return []

    def eligible():
        for row in rows:
            if not isinstance(row, dict) or row.get("kind") == "reflect":
                continue
            stamp = evidence_timestamp(row.get("ts"))
            if stamp is None or stamp > cutoff:
                continue
            prompt = _text(row.get("prompt"))
            if row.get("kind") == "ask" and local_lookup_scope(intent_text(prompt)) == "memory":
                # Older releases recorded these model answers as new episodes.
                continue
            output = _text(row.get("summary")) or _text(row.get("answer"))
            if prompt and prompt not in ("(gesprochen)", "(ask)") and output and prompt != output:
                text = f"Anfrage: {prompt} | Antwort: {output}"
            else:
                text = _text(episode_text(row)) or output
            if text:
                source = row.get("task") or row.get("kind") or "journal"
                yield Evidence(reference("e", stamp, text), text, "episode", stamp,
                               "unverified", source if isinstance(source, str) else "journal")

    return _rank_evidence(eligible(), query)


def select_evidence(items, max_items, max_tokens):
    """Pack whole matching records in priority order, skipping oversized items."""
    selected = []
    if max_items <= 0 or max_tokens <= 0:
        return selected
    for item in items:
        cost = item.cost
        if 0 < cost <= max_tokens:
            selected.append(item)
            max_tokens -= cost
            if len(selected) == max_items or not max_tokens:
                break
    return selected


def expand_query(query, topic_index, *, hops=1):
    """Add one-hop topic neighbors to ``query``.

    ``topic_index`` maps a term to the term neighbors that appear together
    with it in the same evidence item. With ``hops=1``, a query term pulls in
    its neighbors, and those neighbors' own neighbors are not added (no
    recursive expansion). This is the shared-context hook: a query about
    "batterie" also pulls in facts that co-occur with "wechselrichter" or
    "garage" because they were recorded together.
    """
    if hops <= 0:
        return query
    terms = set(_keywords(query))
    # Find all terms that appear in evidence with a query term
    neighbors = set()
    for term in terms:
        for neighbor in topic_index.get(term, set()):
            if neighbor not in terms:
                neighbors.add(neighbor)
    return query + " " + " ".join(sorted(neighbors))
