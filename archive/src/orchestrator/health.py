#!/usr/bin/env python
# llama_local/orchestrator/health.py
"""
Lightweight health helpers for Redis and model servers.
Can be used as CLI (`python -m orchestrator.health`) or imported.

Public API:
    - ping(host, port, timeout=None)  -> bool
    - ping_redis(url, timeout=None)   -> bool
    - ping_host(name, url, timeout=None) -> bool
    - ping_hosts(mapping, timeout=None)  -> dict[str,bool]
    - health_report()  -> None  (CLI)
"""
from __future__ import annotations

import logging
import socket
import sys
from typing import Dict

import requests

from orchestrator.settings import CFG

LOG = logging.getLogger("orchestrator.health")

# ── Low‑level helpers ─────────────────────────────────────────────────────────

def _ping_tcp(host: str, port: int, timeout: float) -> bool:
    """Try to open a TCP connection to host:port within *timeout* seconds."""
    try:
        with socket.create_connection((host, port), timeout):
            return True
    except Exception as exc:  # noqa: BLE001
        LOG.debug("TCP ping %s:%s failed: %s", host, port, exc)
        return False


def _ping_http(url: str, timeout: float) -> bool:
    """Send a simple GET request and return *True* if we get any response."""
    try:
        requests.get(url, timeout=timeout)
        return True
    except Exception as exc:  # noqa: BLE001
        LOG.debug("HTTP ping %s failed: %s", url, exc)
        return False


# ── Public helpers ────────────────────────────────────────────────────────────

def ping(host: str, port: int, timeout: float | None = None) -> bool:
    """High‑level convenience wrapper expected by *orchestrator.main*.

    Equivalent to a raw TCP ping.

    Example
    -------
    >>> ping("127.0.0.1", 8001)
    """
    timeout = timeout or CFG.health_timeout
    return _ping_tcp(host, port, timeout)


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
    """Emit a reachability report for internal components."""
    targets = {
        "mistral": f"http://127.0.0.1:{CFG.models['mistral']['port']}/v1/models",
        "phi3":    f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/models",
        "redis":   f"tcp://{CFG.redis_url.split('://',1)[1].split('/',1)[0]}",
    }
    ping_hosts(targets, CFG.health_timeout)


__all__ = [
    "ping",
    "ping_redis",
    "ping_host",
    "ping_hosts",
    "health_report",
]

# ── CLI entrypoint ────────────────────────────────────────────────────────────
if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO, format="%(message)s")
    health_report()
    sys.exit(0)
