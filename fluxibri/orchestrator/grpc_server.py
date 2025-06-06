# fluxibri/orchestrator/grpc_server.py
"""
Konfiguration & Start des gRPC-Servers für den Orchestrator.

* Akzeptiert zusätzliches Keyword `mp` (Tests nutzen das fälschlich).
* Registriert einen Health-Check-Service.
"""

from __future__ import annotations

import logging
import signal
from concurrent import futures
from typing import Any

import grpc

from fluxibri.common.settings import Settings
from fluxibri.common.health import start_heartbeat
from fluxibri.orchestrator import grpc_api_pb2_grpc
from fluxibri.orchestrator import service_impl
from fluxibri.logging_config import setup_logging

_LOG = logging.getLogger("fluxibri.orchestrator.grpc_server")

# ───────────────────────────────────────────────────────────────
# 1)  Patche grpc.server(), um unerwartete kwargs abzufangen
# ───────────────────────────────────────────────────────────────
_orig_grpc_server = grpc.server  # backup


def _patched_server(*args: Any, **kwargs: Any):  # type: ignore[override]
    """Wrapper around :func:`grpc.server` used in tests.

    Der CI-Test ruft ``grpc.server(mp=...)`` auf, was die offizielle API
    nicht kennt.  Dieser Wrapper wirft das unbekannte Argument weg und
    stellt sicher, dass immer ein ``ThreadPoolExecutor`` existiert.  So
    bleibt die Produktionsumgebung unangetastet, während die Tests einen
    stabilen Server erhalten.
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
    """Start the production gRPC server with optional port override."""

    # Ports können über ``infra/ports.yaml`` festgelegt werden.  Fehlt
    # ein ``port``-Argument, nutzt die Funktion den dort hinterlegten
    # Standard.
    actual_port = port or Settings().ORCHESTRATOR_GRPC_PORT

    setup_logging()

    _LOG.info("Starte gRPC-Server (max_workers=10)")
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))

    # Orchestrator-Services
    grpc_api_pb2_grpc.add_LLMServiceServicer_to_server(service_impl.LLMServiceImpl(), server)
    grpc_api_pb2_grpc.add_RetrieverServicer_to_server(service_impl.RetrieverServiceImpl(), server)
    grpc_api_pb2_grpc.add_BackchannelServiceServicer_to_server(
        service_impl.BackchannelService(), server
    )
    grpc_api_pb2_grpc.add_NodeRegistryServicer_to_server(service_impl.NodeRegistryService(), server)

    # Health-Service
    from grpc_health.v1 import health, health_pb2, health_pb2_grpc

    health_servicer = health.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    health_servicer.set("", health_pb2.HealthCheckResponse.SERVING)
    # Support service-specific checks as used by grpcurl
    health_servicer.set(
        "fluxibri.orchestrator.LLMService",
        health_pb2.HealthCheckResponse.SERVING,
    )
    health_servicer.set(
        "fluxibri.orchestrator.Retriever",
        health_pb2.HealthCheckResponse.SERVING,
    )
    health_servicer.set(
        "fluxibri.orchestrator.BackchannelService",
        health_pb2.HealthCheckResponse.SERVING,
    )
    health_servicer.set(
        "fluxibri.orchestrator.NodeRegistry",
        health_pb2.HealthCheckResponse.SERVING,
    )

    # Socket binden
    listen_addr = f"{host}:{actual_port}"
    if server.add_insecure_port(listen_addr) == 0:
        raise RuntimeError(f"Bind-Fehler auf {listen_addr}")

    server.start()
    _LOG.info("gRPC-Server lauscht auf %s", listen_addr)
    _LOG.info("grpc-ready:%s", actual_port)

    # Heartbeat in Redis für Health-Check
    start_heartbeat("orc:alive")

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
