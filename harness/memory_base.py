"""Shared primitives of the harness memory store: one lock, one atomic write.

The memory is a few JSONL files in one directory, written by several front
doors (scheduler, ask, voice) and compacted in the background.  Two rules keep
that honest: every writer takes the directory lock, and every rewrite is an
atomic replace.
"""

from __future__ import annotations

import contextlib
import fcntl
import json
import os
import re
import tempfile
import threading

# flock is per open file description; two threads of this process would
# deadlock on it, so the thread lock wraps the file lock.
_THREAD_LOCK = threading.Lock()

# ~4 chars per token: crude, shared by the models behind this gate, and used
# only to size the injection, never to bill energy.
CHARS_PER_TOKEN = 4


def episode_text(row):
    """Text to recall, including older episodes saved explicitly by a tool."""
    prompt = row.get("prompt") or ""
    if prompt in ("(gesprochen)", "(ask)"):
        return row.get("summary") or row.get("answer") or ""
    return row.get("summary") or prompt


@contextlib.contextmanager
def exclusive(root):
    """One writer at a time per memory directory, across threads and processes."""
    os.makedirs(root, exist_ok=True)
    with _THREAD_LOCK:
        with open(os.path.join(root, ".lock"), "a", encoding="utf-8") as handle:
            fcntl.flock(handle.fileno(), fcntl.LOCK_EX)
            try:
                yield
            finally:
                fcntl.flock(handle.fileno(), fcntl.LOCK_UN)


def atomic_lines(root, path, rows):
    """Replace one JSONL file atomically: a crash leaves the old one.

    Rows may be objects or raw lines (the journal keeps unparsable lines
    exactly as they were written).
    """
    handle = tempfile.NamedTemporaryFile(
        "w", dir=root, prefix=".tmp-", suffix=".jsonl", delete=False,
        encoding="utf-8")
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


def words(text):
    return re.findall(r"[a-z0-9äöüß]+", str(text).lower())


def est_tokens(text):
    return max(1, len(text) // CHARS_PER_TOKEN)
