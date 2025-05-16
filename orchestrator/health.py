#!/usr/bin/env python
# llama_local/orchestrator/health.py
"""
Lightweight health helpers for Redis and model servers.
Can be used as CLI (`python -m orchestrator.health`) or imported.
"""

from __future__ import annotations

import logging
import socket
import sys
import time
from typing import Dict

import requests

from orchestrator.settings import CFG

LOG = logging.getLogger("orchestrator.health")


# ── Low-level helpers ─────────────────────────────────────────────────────────
def _ping_tcp(host: str, port: int, timeout: float) -> bool:
    try:
        with socket.create_connection((host, port), timeout):
            return True
    except Exception as exc:  # noqa: BLE001
        LOG.debug("TCP ping %s:%s failed: %s", host, port, exc)
        return False


def _ping_http(url: str, timeout: float) -> bool:
    try:
        requests.get(url, timeout=timeout)
        return True
    except Exception as exc:  # noqa: BLE001
        LOG.debug("HTTP ping %s failed: %s", url, exc)
        return False


# ── Public helpers ────────────────────────────────────────────────────────────
def ping_redis(url: str, timeout: float | None = None) -> bool:
    """Ping a Redis instance via TCP (`redis://host:port[/db]`)."""
    timeout = timeout or CFG.health_timeout
    host, port = url.split("://", 1)[1].split("/", 1)[0].split(":")
    return _ping_tcp(host, int(port), timeout)


def ping_host(name: str, url: str, timeout: float | None = None) -> bool:
    """Ping a single host (HTTP or TCP)."""
    timeout = timeout or CFG.health_timeout
    if url.startswith("tcp://"):
        host, port = url[6:].split(":")
        ok = _ping_tcp(host, int(port), timeout)
    else:
        ok = _ping_http(url, timeout)
    LOG.info("%-7s %s", name, "✅ reachable" if ok else "❌ unreachable")
    return ok


def ping_hosts(hosts: Dict[str, str], timeout: float | None = None) -> Dict[str, bool]:
    """Ping a set of hosts, return mapping {name: ok}."""
    return {n: ping_host(n, u, timeout) for n, u in hosts.items()}


def health_report() -> None:  # CLI helper
    targets = {
        "mistral": f"http://127.0.0.1:{CFG.models['mistral']['port']}/v1/models",
        "phi3":    f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/models",
        "redis":   f"tcp://{CFG.redis_url.split('://',1)[1].split('/',1)[0]}",
    }
    ping_hosts(targets, CFG.health_timeout)


# ── CLI entrypoint ────────────────────────────────────────────────────────────
if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO, format="%(message)s")
    health_report()
    sys.exit(0)
