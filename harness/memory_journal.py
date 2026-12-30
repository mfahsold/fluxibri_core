"""The episodic journal: append-only, compacted into daily digests.

Raw episodes stay hot for a while; older lines move to
``journal-archive.jsonl`` and one digest per day replaces them in the active
journal.  The archive is written first, so a crash can duplicate lines but
never lose them.
"""

from __future__ import annotations

import json
import os
import time

from memory_base import atomic_lines, episode_text, exclusive


def _read_rows(path):
    rows = []
    with open(path, encoding="utf-8") as handle:
        for line in handle:
            line = line.strip()
            if not line:
                continue
            try:
                rows.append(json.loads(line))
            except (ValueError, RecursionError):
                continue
    return rows


def _read_optional(path):
    try:
        return _read_rows(path)
    except FileNotFoundError:
        return []


def _episode_day(row):
    stamp = row.get("ts")
    if type(stamp) not in (int, float):
        return None
    try:
        return time.strftime("%Y-%m-%d", time.localtime(stamp))
    except (ValueError, OverflowError, OSError):
        return None


class Journal:
    def __init__(self, root):
        self.root = root
        self.path = os.path.join(root, "journal.jsonl")
        self.archive_path = os.path.join(root, "journal-archive.jsonl")

    def append(self, entry):
        entry = dict(entry)
        entry.setdefault("ts", time.time())
        # A journal row may mix user input, tool output and a model answer.
        # It is evidence for review, not a confirmed fact.
        entry["trust"] = "unverified"
        # The same lock as compaction: an append that lands between its read
        # and its atomic replace would otherwise be dropped.
        with exclusive(self.root):
            with open(self.path, "a", encoding="utf-8") as handle:
                handle.write(json.dumps(entry, ensure_ascii=False) + "\n")
        return entry

    def load(self):
        if not os.path.exists(self.path):
            return []
        return _read_rows(self.path)

    def evidence_rows(self):
        """Snapshot the journal and archive without changing either source."""
        try:
            os.stat(self.root)
        except FileNotFoundError:
            return []
        with exclusive(self.root):
            archived = _read_optional(self.archive_path)
            hot = _read_optional(self.path)
        original_days = {
            day for row in archived if isinstance(row, dict) and not row.get("digest")
            if (day := _episode_day(row)) is not None
        }
        unique = {}
        for row in archived + hot:
            if not isinstance(row, dict):
                continue
            day = row.get("day")
            if (row.get("digest") and isinstance(day, str) and day in original_days):
                continue
            key = json.dumps(row, sort_keys=True, ensure_ascii=True, separators=(",", ":"))
            unique.setdefault(key, row)
        return list(unique.values())

    def compact(self, now, keep_days, digest_max_chars):
        """Archive episodes older than the cutoff, leave one digest per day.

        Returns ``{"episodes": n, "digests": m}``; a second run with the same
        clock archives nothing (the digests themselves are never re-archived).
        """
        cutoff = now - keep_days * 86400
        with exclusive(self.root):
            kept, archived = [], []
            if os.path.exists(self.path):
                with open(self.path, encoding="utf-8") as handle:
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
                        raw_ts = row.get("ts") if isinstance(row, dict) else None
                        ts = (
                            float(raw_ts)
                            if isinstance(raw_ts, (int, float))
                            and not isinstance(raw_ts, bool)
                            and raw_ts == raw_ts
                            else now
                        )
                        if (isinstance(row, dict) and not row.get("digest")
                                and ts < cutoff):
                            archived.append(line)
                        else:
                            kept.append(line)
            if not archived:
                return {"episodes": 0, "digests": 0}
            days = {}
            for line in archived:
                row = json.loads(line)
                raw_ts = row.get("ts")
                ts = (
                    float(raw_ts)
                    if isinstance(raw_ts, (int, float))
                    and not isinstance(raw_ts, bool)
                    and raw_ts == raw_ts
                    else now
                )
                day = time.strftime("%Y-%m-%d", time.localtime(ts))
                bucket = days.setdefault(day, {"count": 0, "ts": 0, "texts": []})
                bucket["count"] += 1
                bucket["ts"] = max(bucket["ts"], ts)
                summary = episode_text(row).strip()
                if summary:
                    bucket["texts"].append(summary)
            digests = [{
                "ts": bucket["ts"], "kind": "digest", "digest": True,
                "day": day, "episodes": bucket["count"],
                "summary": ("Tagesdigest %s: %s" % (
                    day, " · ".join(bucket["texts"])[:digest_max_chars])).rstrip(),
                "archive": os.path.basename(self.archive_path),
            } for day, bucket in sorted(days.items())]
            # Archive first, journal second: a crash in between duplicates
            # lines on the next run, it can never lose them.
            with open(self.archive_path, "a", encoding="utf-8") as handle:
                for line in archived:
                    handle.write(line + "\n")
            atomic_lines(self.root, self.path, digests + kept)
            return {"episodes": len(archived), "digests": len(digests)}
