# fluxibri/common/wol.py
"""Wake-on-LAN helper (test-friendly).

This module contains a minimal implementation of the classic ``Magic Packet``
format. The :func:`send_magic_packet` function builds a 102 byte datagram from
6× ``0xFF`` followed by the MAC address repeated 16 times. Sending this packet
via UDP broadcast on port ``9`` can wake a sleeping device. For unit tests a
``DummySocket`` can be injected, hence the extra ``AttributeError`` catches.
"""

from __future__ import annotations
import re
import socket

__all__ = ["send_magic_packet", "send_wol_packet"]


def send_magic_packet(
    mac_address: str, ip: str = "255.255.255.255", port: int = 9
) -> bool:
    """Create and send a magic packet. Returns ``True`` on success."""
    # The packet contains a sync block (6× 0xFF) followed by the MAC address
    # repeated 16 times in hexadecimal. It is usually sent via UDP broadcast.
    mac_hex = re.sub(r"[^0-9A-Fa-f]", "", mac_address)
    if len(mac_hex) != 12:
        raise ValueError(f"MAC address {mac_address} is not valid")
    packet = b"\xff" * 6 + bytes.fromhex(mac_hex) * 16

    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    try:
        try:  # DummySocket in tests may lack ``set*``
            sock.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
        except AttributeError:
            pass
        sock.sendto(packet, (ip, port))
    finally:
        try:
            sock.close()
        except AttributeError:
            pass
    return True


def send_wol_packet(
    mac: str, broadcast: str = "255.255.255.255", port: int = 9
) -> bool:
    """Legacy alias that simply forwards the return value."""
    return send_magic_packet(mac, ip=broadcast, port=port)
