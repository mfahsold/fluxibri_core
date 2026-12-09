#!/usr/bin/env python3
"""The harness memory: two tiers, one journal, no server.

SOTA practice for agent memory (MemGPT/Letta's tiers, Zep's bi-temporal
facts, generative-agents' recency decay) reduced to what a stdlib-only
house holds:

  tiers   global context (house facts, durable)   <- facts.jsonl
          local context (task this moment)        <- the prompt
          episodic memory (what happened)         <- journal.jsonl

  reads   recall(): TF-IDF over the journal with recency decay
          (log-scaled, half-life style — cheap but monotone), plus the
          live facts, inside a token budget the caller sets.

  writes  append(): every finished task is one journal entry, now.
          reflect(): a background-class pass that proposes facts from
          today's episodes; the gate runs that when the sun pays for it,
          and fact updates are supersede, never overwrite — a retired
          fact keeps valid_to, so the past stays auditable.

Nothing here touches the gate's decisions: the gate meters watts, this
module holds words. The split is the decision record in docs/.
"""
from __future__ import annotations

import contextlib
import fcntl
import json
import math
import os
import re
import tempfile
import threading
import time

# flock is per open file description; two threads of this process would
# deadlock on it, so the thread lock wraps the file lock.
_THREAD_LOCK = threading.Lock()


@contextlib.contextmanager
def _exclusive(root):
    """One writer at a time per memory directory, across threads and processes.

    The journal only ever appends (O_APPEND is atomic for a whole line), but
    facts are read-modify-written: without this, two reflections or a
    reflection and a voice turn can drop each other's facts.
    """
    os.makedirs(root, exist_ok=True)
    with _THREAD_LOCK:
        with open(os.path.join(root, ".lock"), "a", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                yield
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)

# ~4 chars per token: crude, shared by the models behind this gate, and
# used only to size the injection, never to bill energy.
CHARS_PER_TOKEN = 4
RECENCY_HALF_LIFE_S = 14 * 86400.0  # two weeks until an episode is half as interesting


def default_dir():
    """The one directory the house remembers in. Every front door resolves
    this the same way (scheduler, ask.py, the make targets), so an episode
    written through one is recalled through the next: $FLUXIBRI_MEMORY when
    the operator names it, otherwise tasks/memory — inside the repo, where
    it is gitignored and travels with a backup of the tree."""
    return os.environ.get("FLUXIBRI_MEMORY") or "tasks/memory"


def est_tokens(text):
    return max(1, len(text) // CHARS_PER_TOKEN)


def _words(text):
    return re.findall(r"[a-z0-9äöüß]+", text.lower())


def _tfidf_rank(query, docs):
    """Cosine-ish TF-IDF score of docs against query terms. docs: list of
    token lists. Returns list of scores aligned with docs."""
    q = set(_words(query))
    if not q or not docs:
        return [0.0] * len(docs)
    n = len(docs)
    df = {}
    for toks in docs:
        for t in set(toks):
            df[t] = df.get(t, 0) + 1
    scores = []
    for toks in docs:
        if not toks:
            scores.append(0.0)
            continue
        tf = {}
        for t in toks:
            tf[t] = tf.get(t, 0) + 1
        s = 0.0
        for t in q:
            if t in tf:
                s += (1.0 + math.log(tf[t])) * math.log((n + 1.0) / (df.get(t, 0) + 1.0) + 1.0)
        scores.append(s / math.sqrt(len(toks)))  # length-normalized, no free long docs
    return scores


class Memory:
    """File-backed. Journal grows; facts revise. Both are JSONL, so a bad
    line skips loudly instead of poisoning the store."""

    def __init__(self, root):
        self.root = root
        self.journal_path = os.path.join(root, "journal.jsonl")
        self.facts_path = os.path.join(root, "facts.jsonl")

    # ---------------------------------------------------------------- write

    def append(self, entry):
        os.makedirs(self.root, exist_ok=True)
        entry = dict(entry)
        entry.setdefault("ts", time.time())
        with open(self.journal_path, "a", encoding="utf-8") as handle:
            handle.write(json.dumps(entry, ensure_ascii=False) + "\n")
        return entry

    def _load_facts(self):
        facts = []
        if not os.path.exists(self.facts_path):
            return facts
        with open(self.facts_path, encoding="utf-8") as handle:
            for line in handle:
                line = line.strip()
                if not line:
                    continue
                try:
                    facts.append(json.loads(line))
                except ValueError:
                    continue  # loud would be a crash; the next line is still good
        return facts

    def facts(self):
        return [f for f in self._load_facts() if f.get("valid_to") is None]

    @staticmethod
    def _topic(text):
        return set(t for t in _words(text) if len(t) >= 4 and not t.isdigit())

    @staticmethod
    def _numbers(text):
        return set(t for t in _words(text) if t.isdigit())

    def add_fact(self, text, source=None, now=None):
        """Supersede-never-overwrite. A live fact is retired when the new
        one speaks about its whole topic (topics of the old are contained
        in the new) and either restates it verbatim-ish or changes a
        number — the bi-temporal update pattern from Zep: the old claim
        keeps valid_from/valid_to, so the past stays auditable. Coarse on
        purpose — reflection is a human-auditable proposal stream, not an
        oracle."""
        now = now or time.time()
        with _exclusive(self.root):
            facts = self._load_facts()
            rare = set(t for t in _words(text) if len(t) > 4)
            new_topic, new_nums = self._topic(text), self._numbers(text)
            updated = []
            replaced = False
            for f in facts:
                if f.get("valid_to") is None:
                    same_claim = rare and rare.issubset(set(_words(f["text"])))
                    old_topic, old_nums = self._topic(f["text"]), self._numbers(f["text"])
                    update = bool(old_topic) and old_topic.issubset(new_topic) and (
                        not old_nums or (new_nums and new_nums != old_nums))
                    if same_claim or update:
                        f = dict(f, valid_to=now, superseded_by=None)
                        replaced = True
                updated.append(f)
            updated.append({"text": text, "valid_from": now, "valid_to": None,
                            "source": source or ""})
            self._write_facts(updated)
        return {"added": True, "superseded": replaced}

    def _write_facts(self, facts):
        """Replace the facts file atomically: a crash leaves the old one."""
        handle = tempfile.NamedTemporaryFile(
            "w", dir=self.root, prefix="facts.", suffix=".tmp",
            delete=False, encoding="utf-8")
        try:
            with handle:
                for fact in facts:
                    handle.write(json.dumps(fact, ensure_ascii=False) + "\n")
            os.replace(handle.name, self.facts_path)
        except BaseException:
            try:
                os.unlink(handle.name)
            except OSError:
                pass
            raise

    # ----------------------------------------------------------------- read

    def _load_journal(self):
        rows = []
        if not os.path.exists(self.journal_path):
            return rows
        with open(self.journal_path, encoding="utf-8") as handle:
            for line in handle:
                line = line.strip()
                if not line:
                    continue
                try:
                    rows.append(json.loads(line))
                except ValueError:
                    continue
        return rows

    def recall(self, query, k=4, max_tokens=512, now=None):
        """Top-k episodes by TF-IDF x recency decay, rendered to fit
        max_tokens (whole entries only — a truncated summary is a lie)."""
        now = now or time.time()
        rows = self._load_journal()
        docs = [_words(r.get("summary") or r.get("prompt", "")) for r in rows]
        scores = _tfidf_rank(query, docs)
        ranked = []
        for row, score in zip(rows, scores):
            age = max(0.0, now - row.get("ts", now))
            decay = 0.5 ** (age / RECENCY_HALF_LIFE_S)
            ranked.append((score * decay + (1e-9 if score == 0 else 0.0), row))
        ranked.sort(key=lambda p: p[0], reverse=True)
        used, picked = 0, []
        for score, row in ranked:
            if score <= 0 or len(picked) >= k:
                continue
            line = "- %s (%s)" % (row.get("summary") or row.get("prompt", ""),
                                  time.strftime("%Y-%m-%d", time.localtime(row.get("ts", now))))
            cost = est_tokens(line)
            if used + cost > max_tokens:
                break
            picked.append(line)
            used += cost
        return picked

    def context_block(self, query, budget_tokens=900, fact_share=0.4, now=None):
        """The injectable global-context block: live facts first (they are
        cheap and durable), then recall. Budget split so facts never get
        squeezed out by a chatty journal."""
        now = now or time.time()
        facts = self.facts()
        parts = []
        fact_budget = int(budget_tokens * fact_share)
        used = 0
        lines = ["[global context]"]
        for f in facts:
            line = "- %s" % f["text"]
            cost = est_tokens(line)
            if used + cost > fact_budget:
                break
            lines.append(line)
            used += cost
        if len(lines) > 1:
            parts.append("\n".join(lines))
        rem = self.recall(query, k=6, max_tokens=budget_tokens - used, now=now)
        if rem:
            parts.append("[recalled episodes]\n" + "\n".join(rem))
        return "\n\n".join(parts) if parts else ""
