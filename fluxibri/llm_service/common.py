from __future__ import annotations

"""Shared worker utilities for Redis-based job processing.

The module exposes :func:`run_worker_loop`, a convenience loop that reads jobs
from a Redis stream, dispatches them to a callback and maintains a heartbeat for
health checks.
"""

import json
import logging
import os
import time
from typing import Any, Callable
import threading

import redis

from fluxibri.common.health import start_heartbeat

from fluxibri.common.settings import Settings

_LOG = logging.getLogger(__name__)


def run_worker_loop(
    handle_job: Callable[[dict[str, Any], redis.Redis], None],
    *,
    stream_name: str,
    group_name: str,
    consumer_name: str | None = None,
    stop_event: threading.Event | None = None,
    redis_client: redis.Redis | None = None,
    worker_name: str | None = None,
) -> None:
    """Generic Redis job loop used by both workers.

    Parameters
    ----------
    consumer_name:
        Name of the Redis consumer. If ``None`` (default) the current
        process ID is used.
    worker_name:
        Identifier used for the heartbeat key. Falls back to ``stream_name``
        if not provided.
    """

    cfg = Settings()
    if redis_client is None:
        redis_client = redis.Redis(
            host=cfg.REDIS_HOST,
            port=cfg.REDIS_PORT,
            decode_responses=True,
        )
    consumer_name = consumer_name or f"{os.getpid()}"

    try:
        redis_client.xgroup_create(stream_name, group_name, id="0", mkstream=True)
    except redis.ResponseError as exc:  # group exists
        if "BUSYGROUP" not in str(exc):
            raise

    start_heartbeat(f"{worker_name or stream_name}:alive")

    _LOG.info("bereit – wartet auf Jobs …")

    while stop_event is None or not stop_event.is_set():
        entries = redis_client.xreadgroup(
            group_name,
            consumer_name,
            {stream_name: ">"},
            count=1,
            block=1000,
        )
        if not entries:
            continue
        _, messages = entries[0]
        msg_id, fields = messages[0]
        payload = fields.get("data", "{}")
        try:
            job = json.loads(payload)
        except json.JSONDecodeError:  # malformed message
            _LOG.exception("Failed to decode job JSON: %s", payload)
            redis_client.xack(stream_name, group_name, msg_id)
            continue

        job_id = job.get("job_id")
        if not isinstance(job_id, str) or not job_id:
            _LOG.warning("Ignoring job without valid job_id: %s", job)
            redis_client.xack(stream_name, group_name, msg_id)
            continue

            redis_client.xack(stream_name, group_name, msg_id)
            continue

        try:
            handle_job(job, redis_client)
            redis_client.xack(stream_name, group_name, msg_id)
        except Exception:  # pragma: no cover - job failure
            _LOG.exception("Job handling failed")
        time.sleep(0.05)
