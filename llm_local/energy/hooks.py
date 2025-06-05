"""Einfache Energie-Hooks als Platzhalter."""

from __future__ import annotations

from llm_local.common.wol import send_magic_packet

__all__ = ["current_mode", "wake_worker"]


def current_mode() -> str:
    """Aktueller Energie-Modus (Stub)."""
    return "balanced"


def wake_worker(ip: str, mac: str, port: int = 9) -> bool:
    """Weckt den großen Worker via Magic-Packet (Stub)."""
    try:
        return send_magic_packet(mac, ip=ip, port=port)
    except Exception:
        return False
