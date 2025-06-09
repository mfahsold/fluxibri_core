"""Helpers for NodeRegistry integration.

This module provides small utilities used by workers to register
 themselves with the orchestrator via gRPC. It will later handle
 active heartbeats as well.
"""

from __future__ import annotations

import grpc
import logging
import socket
import uuid
import threading
import time


from fluxibri.common.settings import Settings
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc

_LOG = logging.getLogger(__name__)


def _detect_ip() -> str:
    """Return the default outbound IP address."""
    try:
        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
            s.connect(("8.8.8.8", 80))
            return s.getsockname()[0]
    except Exception as exc:  # pragma: no cover - network optional
        _LOG.debug("ip detection failed: %s", exc)
        return "127.0.0.1"


def _detect_mac() -> str:
    """Return the MAC address of the first network interface."""
    try:
        mac = uuid.getnode()
        return ":".join(f"{(mac >> i) & 0xFF:02X}" for i in range(40, -8, -8))
    except Exception as exc:  # pragma: no cover - platform quirks
        _LOG.debug("mac detection failed: %s", exc)
        return "00:00:00:00:00:00"


def register_node(name: str) -> None:
    """Register ``name`` with the orchestrator NodeRegistry."""
    cfg = Settings()
    channel = grpc.insecure_channel(f"{cfg.ORCHESTRATOR_HOST}:{cfg.ORCHESTRATOR_GRPC_PORT}")
    stub = grpc_api_pb2_grpc.NodeRegistryStub(channel)
    req = grpc_api_pb2.RegisterNodeRequest(name=name, ip=_detect_ip(), mac=_detect_mac())
    try:
        stub.RegisterNode(req)
    except Exception as exc:  # pragma: no cover - network errors
        _LOG.warning("node registration failed: %s", exc)
    finally:
        channel.close()



def start_heartbeat(name: str, interval: int = 30) -> None:
    """Send periodic heartbeats for ``name`` via gRPC."""
    cfg = Settings()
    channel = grpc.insecure_channel(
        f"{cfg.ORCHESTRATOR_HOST}:{cfg.ORCHESTRATOR_GRPC_PORT}"
    )
    stub = grpc_api_pb2_grpc.NodeRegistryStub(channel)

    def _loop() -> None:
        while True:
            try:
                stub.Heartbeat(
                    grpc_api_pb2.NodeHeartbeatRequest(name=name)
                )
            except Exception as exc:  # pragma: no cover - optional
                _LOG.debug("node heartbeat failed: %s", exc)
            time.sleep(interval)

    threading.Thread(target=_loop, daemon=True).start()


def init_registration(name: str, *, interval: int = 30) -> None:
    """Register ``name`` and immediately start the heartbeat."""

    register_node(name)
    start_heartbeat(name, interval)

