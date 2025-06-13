"""Simple energy hooks used as placeholders."""

from __future__ import annotations

from fluxibri.common.wol import send_magic_packet
from fluxibri.energy.manager import get_energy_status

__all__ = ["current_mode", "wake_worker", "get_energy_status"]


def current_mode() -> str:
    """Return cached energy mode via :func:`get_energy_status`."""
    return get_energy_status()


def wake_worker(ip: str, mac: str, port: int = 9) -> bool:
    """Wake up the big worker via magic packet (stub)."""
    try:
        return send_magic_packet(mac, ip=ip, port=port)
    except Exception:
        return False
