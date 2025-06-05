"""Einfache Energie-Hooks als Platzhalter."""

from __future__ import annotations

from llm_local.common.wol import send_magic_packet
from llm_local.energy.manager import get_energy_status

__all__ = ["current_mode", "wake_worker", "get_energy_status"]


def current_mode() -> str:
    """Return cached energy mode via :func:`get_energy_status`."""
    return get_energy_status()


def wake_worker(ip: str, mac: str, port: int = 9) -> bool:
    """Weckt den großen Worker via Magic-Packet (Stub)."""
    try:
        return send_magic_packet(mac, ip=ip, port=port)
    except Exception:
        return False
