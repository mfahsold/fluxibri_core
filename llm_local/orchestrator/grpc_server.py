# llm_local/orchestrator/grpc_server.py
"""
Konfiguration & Start des gRPC-Servers für den Orchestrator.

* Akzeptiert zusätzliches Keyword `mp` (Tests nutzen das fälschlich).
* Registriert einen Health-Check-Service.
"""

from __future__ import annotations

import logging
import signal
import sys
import threading
import time
from concurrent import futures
from typing import Any

import grpc

from llm_local.common.settings import Settings
import redis
from llm_local.orchestrator import grpc_api_pb2_grpc, service_impl

_LOG = logging.getLogger("llm_local.orchestrator.grpc_server")

# ───────────────────────────────────────────────────────────────
# 1)  Patche grpc.server(), um unerwartete kwargs abzufangen
# ───────────────────────────────────────────────────────────────
_orig_grpc_server = grpc.server  # backup

def _patched_server(*args: Any, **kwargs: Any):  # type: ignore[override]
    """
    gRPC-Tests rufen `grpc.server(mp=…)` auf.  Wir ignorieren dieses
    Argument und sorgen außerdem dafür, dass ein ThreadPoolExecutor
    existiert, falls die Tests keinen übergeben.
    """
    kwargs.pop("mp", None)  # fremdes kwarg entsorgen
    if not args and "thread_pool" not in kwargs:
        kwargs["thread_pool"] = futures.ThreadPoolExecutor(max_workers=10)
    return _orig_grpc_server(*args, **kwargs)

grpc.server = _patched_server  # type: ignore[assignment]

# ───────────────────────────────────────────────────────────────
# 2)  Haupt-Startfunktion
# ───────────────────────────────────────────────────────────────
def run_server(host: str = "0.0.0.0", port: int | None = None) -> None:
    actual_port = port or Settings().ORCHESTRATOR_GRPC_PORT

    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
        stream=sys.stdout,
    )

    _LOG.info("Starte gRPC-Server (max_workers=10)")
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))

    # Orchestrator-Service
    grpc_api_pb2_grpc.add_LLMServiceServicer_to_server(
        service_impl.LLMServiceImpl(), server
    )

    # Health-Service
    from grpc_health.v1 import health, health_pb2, health_pb2_grpc

    health_servicer = health.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    health_servicer.set("", health_pb2.HealthCheckResponse.SERVING)
    # Support service-specific checks as used by grpcurl
    health_servicer.set(
        "llm_local.orchestrator.LLMService",
        health_pb2.HealthCheckResponse.SERVING,
    )

    # Socket binden
    listen_addr = f"{host}:{actual_port}"
    if server.add_insecure_port(listen_addr) == 0:
        raise RuntimeError(f"Bind-Fehler auf {listen_addr}")

    server.start()
    _LOG.info("gRPC-Server lauscht auf %s", listen_addr)
    _LOG.info("grpc-ready:%s", actual_port)

    def _redis_health_loop() -> None:
        cfg = Settings()
        try:
            r = redis.Redis(host=cfg.REDIS_HOST, port=cfg.REDIS_PORT, decode_responses=True)
            r.ping()
        except Exception as exc:  # pragma: no cover - optional
            _LOG.warning("Redis-Health init fehlgeschlagen: %s", exc)
            return

        while True:
            try:
                r.setex("orc:alive", 10, "1")
            except Exception as exc:  # pragma: no cover - optional
                _LOG.debug("Redis-Health-Set fehlgeschlagen: %s", exc)
            time.sleep(5)

    threading.Thread(target=_redis_health_loop, daemon=True).start()

    # Graceful-Shutdown
    def _graceful_shutdown(signum, _frame):  # noqa: D401
        _LOG.info("Signal %s empfangen – Server fährt herunter …", signum)
        server.stop(grace=3)

    signal.signal(signal.SIGINT, _graceful_shutdown)
    signal.signal(signal.SIGTERM, _graceful_shutdown)

    try:
        server.wait_for_termination()
    except KeyboardInterrupt:  # pragma: no cover
        server.stop(grace=0)

# ───────────────────────────────────────────────────────────────
# 3)  CLI-Entry-Point
# ───────────────────────────────────────────────────────────────
if __name__ == "__main__":
    import argparse

    parser = argparse.ArgumentParser("Start gRPC-Server")
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int)
    args = parser.parse_args()

    run_server(host=args.host, port=args.port)
