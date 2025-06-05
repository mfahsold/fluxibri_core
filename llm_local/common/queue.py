"""Minimal Redis Stream queue helper used for tests."""
from __future__ import annotations

from typing import Any, Dict, Iterable, Tuple

import redis

__all__ = [
    "enqueue_job",
    "dequeue_job",
    "acknowledge_job",
    "reschedule_pending",
    "reschedule_if_dead",
]


def enqueue_job(r: redis.Redis, stream: str, data: Dict[str, Any]) -> str:
    """Add ``data`` to ``stream`` and return the entry id."""
    return r.xadd(stream, data)


def dequeue_job(
    r: redis.Redis,
    stream: str,
    group: str,
    consumer: str,
    *,
    block_ms: int | None = None,
) -> Tuple[str, Dict[str, Any]] | None:
    """Pop a job from ``stream`` for ``consumer``."""
    kwargs = {"block": block_ms} if block_ms is not None else {}
    result = r.xreadgroup(group, consumer, {stream: ">"}, count=1, **kwargs)
    if result:
        _, entries = result[0]
        msg_id, data = entries[0]
        return msg_id, data
    return None


def acknowledge_job(r: redis.Redis, stream: str, group: str, msg_id: str) -> None:
    """Acknowledge ``msg_id`` for ``group``."""
    r.xack(stream, group, msg_id)


def reschedule_pending(
    r: redis.Redis,
    stream: str,
    group: str,
    consumer: str,
    *,
    min_idle_time: int = 0,
) -> Iterable[Tuple[str, Dict[str, Any]]]:
    """Claim all pending messages for ``consumer`` and return them."""
    info = r.xpending(stream, group)
    if info["pending"] == 0:
        return []
    start = info["min"]
    end = info["max"]
    pending_entries = r.xrange(stream, start, end)
    claimed = []
    for msg_id, _ in pending_entries:
        msgs = r.xclaim(stream, group, consumer, min_idle_time, [msg_id])
        if msgs:
            claimed.append(msgs[0])
    return claimed


def reschedule_if_dead(
    r: redis.Redis,
    stream: str,
    group: str,
    worker_key: str,
    *,
    consumer: str,
    min_idle_time: int = 0,
) -> Iterable[Tuple[str, Dict[str, Any]]]:
    """Reschedule pending jobs if ``worker_key`` heartbeat is missing."""
    if not r.exists(worker_key):
        return reschedule_pending(r, stream, group, consumer, min_idle_time=min_idle_time)
    return []
