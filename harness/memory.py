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

    Facts are read-modify-written and the journal is periodically rewritten
    by consolidation: without this, two reflections, or a reflection and a
    voice turn, can drop each other's words.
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
# Consolidation: raw episodes stay hot this long, then one digest per day
# replaces them in the active journal while the originals move to the archive.
JOURNAL_KEEP_DAYS = 30
DIGEST_MAX_CHARS = 600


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
        self.archive_path = os.path.join(root, "journal-archive.jsonl")

    # ---------------------------------------------------------------- write

    def append(self, entry):
        entry = dict(entry)
        entry.setdefault("ts", time.time())
        # The same lock as consolidation: an append that lands between its
        # read and its atomic replace would otherwise be dropped.
        with _exclusive(self.root):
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

    def _atomic_lines(self, path, rows):
        """Replace one JSONL file atomically: a crash leaves the old one.

        Rows may be objects or raw lines (the journal keeps unparsable lines
        exactly as they were written).
        """
        handle = tempfile.NamedTemporaryFile(
            "w", dir=self.root, prefix=".tmp-", suffix=".jsonl",
            delete=False, encoding="utf-8")
        try:
            with handle:
                for row in rows:
                    handle.write(row if isinstance(row, str)
                                 else json.dumps(row, ensure_ascii=False))
                    handle.write("\n")
            os.replace(handle.name, path)
        except BaseException:
            try:
                os.unlink(handle.name)
            except OSError:
                pass
            raise

    def _write_facts(self, facts):
        self._atomic_lines(self.facts_path, facts)

    # --------------------------------------------------------- consolidate

    @staticmethod
    def _fact_key(text):
        """Exact-duplicate key: case, whitespace and trailing punctuation.

        Word order is kept on purpose - "Hund beißt Mann" and "Mann beißt
        Hund" are different facts with the same words.
        """
        return " ".join(str(text or "").casefold().split()).rstrip(" .!?;:")

    def _consolidate_facts(self, now):
        with _exclusive(self.root):
            facts = self._load_facts()
            seen = {}
            changed = 0
            for index, fact in enumerate(facts):
                if fact.get("valid_to") is not None:
                    continue
                key = self._fact_key(fact.get("text"))
                if not key:
                    continue
                if key in seen:
                    keeper = facts[seen[key]]
                    # superseded_by points at the surviving claim's
                    # valid_from: facts have no ids, and a timestamp is the
                    # one stable reference they already carry.
                    facts[index] = dict(fact, valid_to=now,
                                        superseded_by=keeper.get("valid_from"))
                    changed += 1
                else:
                    seen[key] = index
            if changed:
                self._write_facts(facts)
            return changed

    def _compact_journal(self, now, keep_days):
        cutoff = now - keep_days * 86400
        with _exclusive(self.root):
            kept, archived = [], []
            if os.path.exists(self.journal_path):
                with open(self.journal_path, encoding="utf-8") as handle:
                    for line in handle:
                        line = line.rstrip("\n")
                        if not line.strip():
                            continue
                        try:
                            row = json.loads(line)
                        except ValueError:
                            kept.append(line)  # a broken line is evidence
                            continue
                        # A digest is already the compacted form; its ts is
                        # old by construction and must not be re-archived.
                        if (isinstance(row, dict) and not row.get("digest")
                                and row.get("ts", now) < cutoff):
                            archived.append(line)
                        else:
                            kept.append(line)
            if not archived:
                return {"episodes": 0, "digests": 0}
            days = {}
            for line in archived:
                row = json.loads(line)
                day = time.strftime("%Y-%m-%d",
                                    time.localtime(row.get("ts", now)))
                bucket = days.setdefault(day, {"count": 0, "ts": 0, "texts": []})
                bucket["count"] += 1
                bucket["ts"] = max(bucket["ts"], row.get("ts", 0))
                summary = (row.get("summary") or row.get("prompt") or "").strip()
                if summary:
                    bucket["texts"].append(summary)
            digests = [{
                "ts": bucket["ts"], "kind": "digest", "digest": True,
                "day": day, "episodes": bucket["count"],
                "summary": ("Tagesdigest %s: %s" % (
                    day, " · ".join(bucket["texts"])[:DIGEST_MAX_CHARS])).rstrip(),
                "archive": os.path.basename(self.archive_path),
            } for day, bucket in sorted(days.items())]
            # Archive first, journal second: a crash in between duplicates
            # lines on the next run, it can never lose them.
            with open(self.archive_path, "a", encoding="utf-8") as handle:
                for line in archived:
                    handle.write(line + "\n")
            self._atomic_lines(self.journal_path, digests + kept)
            return {"episodes": len(archived), "digests": len(digests)}

    def consolidate(self, now=None, keep_days=JOURNAL_KEEP_DAYS):
        """The dream pass: merge exact duplicate facts, compact old episodes.

        No model runs here, so it needs no grant and spends no watts.  The
        properties are the point, and each one has a test:

        I1 conservation - the multiset of fact texts is unchanged, and
           archive + journal still contains every original journal line;
        I2 history - a retired fact keeps its row with valid_to set;
        I3 idempotence - with the same ``now`` a second run writes nothing;
        I4 reachability - each compacted day leaves one digest in the hot
           journal, so recall still sees the first DIGEST_MAX_CHARS of it,
           and the whole text stays in the archive;
        I5 crash safety - the archive is appended before the journal is
           replaced, so an interrupted run can duplicate, never lose.
        """
        now = now or time.time()
        merged = self._consolidate_facts(now)
        compacted = self._compact_journal(now, keep_days)
        return {"facts_merged": merged,
                "episodes_archived": compacted["episodes"],
                "digests": compacted["digests"]}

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
