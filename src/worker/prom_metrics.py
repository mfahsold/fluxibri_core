# ──────────────────────────────────────────────────────────────
# worker/prom_metrics.py
# Prometheus-Helper – jeder Worker liefert genau *einen* Counter
#     llm_jobs_total{worker="<slug>"}
#
# Läuft der Thread auf einem Port bereits, teilen wir uns die
# Registry (kein Crash mehr bei »Address already in use«).
#
# ©2025  v1.1  (safe-port startup + lazy registry)
# ──────────────────────────────────────────────────────────────
from __future__ import annotations

import os
import socket
import typing as _t
from prometheus_client import Counter, start_http_server, CollectorRegistry

# Basis-Port via ENV – wird pro Worker von run_all übergeben
_PORT_BASE = int(os.getenv("PROM_PORT_BASE", "9190"))

# Geteilte Registry, falls mehrere Worker im selben Prozess laufen
_REGISTRY: CollectorRegistry | None = None


def _start_server(port: int) -> None:
    """
    Startet *einmalig* den HTTP-Server.  Bei Port-Konflikt wird davon
    ausgegangen, dass bereits ein Prozess für diesen Port läuft –
    wir nutzen dann einfach die Default-Registry ohne eigenen Server.
    """
    global _REGISTRY
    try:
        start_http_server(port)   # spawnt internen Thread
    except OSError as exc:
        if exc.errno == socket.errno.EADDRINUSE:
            # Silent-Fallback: jemand anderes horcht bereits
            import warnings

            warnings.warn(
                f"[prom_metrics] Port {port} busy – sharing existing server",
                RuntimeWarning,
            )
        else:
            raise
    _REGISTRY = CollectorRegistry(auto_describe=True)


def init_prometheus(worker_slug: str, port: int | None = None):
    """
    Einmal pro Prozess aufrufen.  Gibt einen gelabelten Counter zurück,
    den der Worker einfach per `.inc()` hochzählt.
    """
    p = port or _PORT_BASE
    if _REGISTRY is None:
        _start_server(p)

    counter = Counter(
        "llm_jobs_total",
        "Successfully processed jobs",
        labelnames=["worker"],
        registry=_REGISTRY,   # type: ignore[arg-type]
    )
    return counter.labels(worker=worker_slug)
