"""Recall: TF-IDF over the journal, shaped by recency, fitted to a budget.

Cheap but monotone (the score only grows with term overlap and recency), so
the ranking is explainable.  Whole entries only - half a summary is a lie.
"""

from __future__ import annotations

import math
import time

from memory_base import est_tokens, words

RECENCY_HALF_LIFE_S = 14 * 86400.0  # two weeks until an episode is half as interesting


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
    docs = [words(row.get("summary") or row.get("prompt", "")) for row in rows]
    scores = tfidf_rank(query, docs)
    ranked = []
    for row, score in zip(rows, scores):
        age = max(0.0, now - row.get("ts", now))
        decay = 0.5 ** (age / RECENCY_HALF_LIFE_S)
        ranked.append((score * decay + (1e-9 if score == 0 else 0.0), row))
    ranked.sort(key=lambda pair: pair[0], reverse=True)
    used, picked = 0, []
    for score, row in ranked:
        if score <= 0 or len(picked) >= k:
            continue
        line = "- %s (%s)" % (
            row.get("summary") or row.get("prompt", ""),
            time.strftime("%Y-%m-%d", time.localtime(row.get("ts", now))))
        cost = est_tokens(line)
        if used + cost > max_tokens:
            break
        picked.append(line)
        used += cost
    return picked
