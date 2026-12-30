"""Bi-temporal facts: a fact is superseded, never overwritten.

A retired fact keeps its row with ``valid_to`` set, so the past stays
auditable.  ``superseded_by`` points at the surviving claim's
``valid_from``: facts have no ids, and a timestamp is the one stable
reference they already carry.
"""

from __future__ import annotations

import hashlib
import json
import os
import time

from memory_base import atomic_lines, exclusive, words

TRUST_ORDER = {"unverified": 0, "legacy": 1, "reviewed": 2, "user": 3, "operator": 3}
SOURCE_KIND_ORDER = {"inferred": 1, "observed": 2, "user_explicit": 3, "user_correction": 4}


def fact_trust(fact):
    """Unknown and older records stay protected but are not called verified."""
    value = fact.get("trust") if isinstance(fact, dict) else None
    if isinstance(value, str) and value in TRUST_ORDER:
        return value
    source = fact.get("source") if isinstance(fact, dict) else ""
    if isinstance(source, str) and source.startswith(("swarm:", "harness-adjust:")):
        return "unverified"
    return "legacy"


def fact_source_kind(fact):
    """Resolve the M3 provenance authority tier for a legacy or store fact dict."""
    value = fact.get("source_kind") if isinstance(fact, dict) else None
    if isinstance(value, str) and value in SOURCE_KIND_ORDER:
        return value
    trust = fact_trust(fact)
    if trust in ("user", "operator"):
        return "user_explicit"
    if trust in ("reviewed", "legacy"):
        return "observed"
    return "inferred"


class Facts:
    def __init__(self, root):
        self.root = root
        self.path = os.path.join(root, "facts.jsonl")

    def load(self):
        facts = []
        if not os.path.exists(self.path):
            return facts
        with open(self.path, encoding="utf-8") as handle:
            for line in handle:
                line = line.strip()
                if not line:
                    continue
                try:
                    fact = json.loads(line)
                except ValueError:
                    continue  # loud would be a crash; the next line is still good
                if isinstance(fact, dict) and isinstance(fact.get("text"), str):
                    facts.append(fact)
        return facts

    def live(self):
        return [fact for fact in self.load() if fact.get("valid_to") is None]

    @staticmethod
    def topic(text):
        return set(token for token in words(text)
                   if len(token) >= 4 and not token.isdigit())

    @staticmethod
    def numbers(text):
        return set(token for token in words(text) if token.isdigit())

    @staticmethod
    def key(text):
        """Exact-duplicate key: case, whitespace and trailing punctuation.

        Word order is kept on purpose - "Hund beißt Mann" and "Mann beißt
        Hund" are different facts with the same words.
        """
        return " ".join(str(text or "").casefold().split()).rstrip(" .!?;:")

    @staticmethod
    def fingerprint(fact):
        """Identify one fact version across a preview and a later approval."""
        value = json.dumps([fact.get("valid_from"), fact.get("text")], ensure_ascii=True)
        return hashlib.sha256(value.encode("ascii")).hexdigest()

    def accept_review(self, text, evidence, target=None, now=None):
        """Write a reviewed version, retiring only the approved target."""
        now = time.time() if now is None else now
        key = self.key(text)
        with exclusive(self.root):
            facts = self.load()
            live = [index for index, fact in enumerate(facts) if fact.get("valid_to") is None]
            if any(self.key(facts[index]["text"]) == key
                   and TRUST_ORDER[fact_trust(facts[index])] >= TRUST_ORDER["reviewed"]
                   for index in live):
                return False
            if target is not None:
                matches = [index for index in live if facts[index]["text"] == target["text"]
                           and self.fingerprint(facts[index]) == target["id"]]
                if len(matches) != 1:
                    raise ValueError("The fact changed since this proposal was prepared")
                index = matches[0]
                facts[index] = dict(facts[index], valid_to=now, superseded_by=now)
            for index in live:
                if (facts[index].get("valid_to") is None
                        and self.key(facts[index]["text"]) == key
                        and fact_trust(facts[index]) == "unverified"):
                    facts[index] = dict(facts[index], valid_to=now, superseded_by=now)
            facts.append({"text": text, "valid_from": now, "valid_to": None,
                          "source": evidence["ref"], "evidence": dict(evidence),
                          "trust": "reviewed"})
            atomic_lines(self.root, self.path, facts)
        return True

    @staticmethod
    def _ordered_topic(text):
        seen = set()
        ordered = []
        for token in words(text):
            if len(token) >= 4 and not token.isdigit() and token not in seen:
                seen.add(token)
                ordered.append(token)
        return ordered

    @classmethod
    def _supersedes(cls, old_text, new_text, *, new_key="", new_words=None,
                    new_topic=None, new_topic_order=None, new_nums=None):
        """Return True when ``new_text`` legitimately supersedes ``old_text``.

        Matches three bounded patterns:
        1. Exact normalized duplicate (e.g. higher-trust confirmation).
        2. Numeric update on the same topic (both facts carry numbers that
           differ, and the old topic is contained in the new with at least
           two topic tokens or an exact single-token topic match).
        3. Verbatim-ish restatement (identical number sets, at least two
           topic tokens on each side, topic subset in either direction,
           >= 75% whole-word Jaccard overlap, and preserved relative order
           of shared topic words so reversed facts stay distinct).
        """
        key = new_key or cls.key(new_text)
        if key and cls.key(old_text) == key:
            return True
        old_topic_order = cls._ordered_topic(old_text)
        old_topic = set(old_topic_order)
        if not old_topic:
            return False
        new_topic_order = (
            cls._ordered_topic(new_text) if new_topic_order is None else new_topic_order
        )
        new_topic = set(new_topic_order) if new_topic is None else new_topic
        old_nums = cls.numbers(old_text)
        new_nums = cls.numbers(new_text) if new_nums is None else new_nums

        if (old_nums and new_nums and new_nums != old_nums
                and old_topic.issubset(new_topic)
                and (len(old_topic) >= 2 or old_topic == new_topic)):
            return True

        if (old_nums == new_nums and len(old_topic) >= 2 and len(new_topic) >= 2
                and (old_topic.issubset(new_topic) or new_topic.issubset(old_topic))):
            old_words = set(words(old_text))
            new_words = set(words(new_text)) if new_words is None else new_words
            union = old_words | new_words
            if union and (len(old_words & new_words) / len(union)) >= 0.75:
                shared_topic = old_topic & new_topic
                old_seq = [token for token in old_topic_order if token in shared_topic]
                new_seq = [token for token in new_topic_order if token in shared_topic]
                if old_seq == new_seq:
                    return True
        return False

    def add(self, text, source=None, now=None, trust=None):
        """Supersede-never-overwrite. A live fact is retired when the new
        one speaks about its whole topic (topics of the old are contained
        in the new) and either restates it verbatim-ish or changes a
        number - the bi-temporal update pattern from Zep. Coarse on
        purpose: reflection is a human-auditable proposal stream, not an
        oracle."""
        now = time.time() if now is None else now
        trust = trust if trust is not None else ("unverified" if source else "operator")
        if trust not in ("unverified", "user", "operator"):
            raise ValueError("Invalid fact trust")
        key = self.key(text)
        with exclusive(self.root):
            facts = self.load()
            if key and any(fact.get("valid_to") is None
                           and self.key(fact.get("text")) == key
                           and TRUST_ORDER[fact_trust(fact)] >= TRUST_ORDER[trust]
                           for fact in facts):
                # A repeated write (a resumed tool call) must not duplicate
                # the fact: the live row already says exactly this.
                return {"added": False, "superseded": False}
            new_words = set(words(text))
            new_topic_order = self._ordered_topic(text)
            new_topic = set(new_topic_order)
            new_nums = self.numbers(text)
            updated = []
            replaced = False
            for fact in facts:
                if (fact.get("valid_to") is None
                        and trust != "unverified"
                        and TRUST_ORDER[trust] >= TRUST_ORDER[fact_trust(fact)]
                        and self._supersedes(
                            fact["text"],
                            text,
                            new_key=key,
                            new_words=new_words,
                            new_topic=new_topic,
                            new_topic_order=new_topic_order,
                            new_nums=new_nums,
                        )):
                    fact = dict(fact, valid_to=now, superseded_by=now)
                    replaced = True
                updated.append(fact)
            updated.append({"text": text, "valid_from": now, "valid_to": None,
                            "source": source or "", "trust": trust})
            atomic_lines(self.root, self.path, updated)
        return {"added": True, "superseded": replaced}

    def merge_duplicates(self, now):
        """Retire exact duplicates among the live facts, keeping the oldest.

        Returns how many rows were retired.  The multiset of texts is
        unchanged (I1) and every retired row keeps its place (I2).
        """
        with exclusive(self.root):
            facts = self.load()
            seen = {}
            changed = 0
            for index, fact in enumerate(facts):
                if fact.get("valid_to") is not None:
                    continue
                key = self.key(fact.get("text"))
                if not key:
                    continue
                if key in seen:
                    previous = seen[key]
                    if TRUST_ORDER[fact_trust(fact)] > TRUST_ORDER[fact_trust(facts[previous])]:
                        loser, keeper = previous, index
                        seen[key] = index
                    else:
                        loser, keeper = index, previous
                    facts[loser] = dict(facts[loser], valid_to=now,
                                        superseded_by=facts[keeper].get("valid_from"))
                    changed += 1
                else:
                    seen[key] = index
            if changed:
                atomic_lines(self.root, self.path, facts)
            return changed
