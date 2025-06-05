"""Simple heartbeat helper shared across services."""

from __future__ import annotations

import logging
import threading
import time

import redis

from llm_local.common.settings import Settings

_LOG = logging.getLogger("health")


def start_heartbeat(key: str, *, ttl: int = 10, interval: int = 5) -> None:
    """Periodically update ``key`` in Redis to signal liveness."""

    cfg = Settings()

    try:
        r = redis.Redis(
            host=cfg.REDIS_HOST,
            port=cfg.REDIS_PORT,
            decode_responses=True,
        )
        r.ping()
        r.setex(key, ttl, "1")
    except Exception as exc:  # pragma: no cover - optional during tests
        _LOG.warning("Heartbeat init failed: %s", exc)
        return

    def _loop() -> None:
        while True:
            try:
                r.setex(key, ttl, "1")
            except Exception as exc:  # pragma: no cover - optional
                _LOG.debug("Heartbeat update failed: %s", exc)
            time.sleep(interval)

    threading.Thread(target=_loop, daemon=True).start()
