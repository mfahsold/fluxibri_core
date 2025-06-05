# llm_local/common/wol.py
"""Wake-on-LAN Helper (Test-freundlich).

Das Modul enthält eine minimalistische Implementation des klassischen
``Magic Packet``-Formats.  Die Funktion :func:`send_magic_packet` baut
ein 102 Byte großes Datagramm aus 6× ``0xFF`` gefolgt von 16-fach
wiederholter MAC-Adresse auf.  Per UDP-Broadcast an Port ``9`` kann ein
schlafendes Gerät damit geweckt werden.  Für Unit-Tests lässt sich ein
``DummySocket`` einspeisen, daher sind einige ``AttributeError``-Fänge
notwendig.
"""

from __future__ import annotations
import re
import socket

__all__ = ["send_magic_packet", "send_wol_packet"]


def send_magic_packet(mac_address: str,
                      ip: str = "255.255.255.255",
                      port: int = 9) -> bool:
    """Erzeugt & sendet ein Magic-Packet.  Gibt True bei Erfolg."""
    # Das Paket besteht aus einem Synchronisations-Block (6× 0xFF)
    # gefolgt von 16 Wiederholungen der MAC-Adresse im Hex-Format.
    # Es wird üblicherweise per UDP-Broadcast versendet.
    mac_hex = re.sub(r"[^0-9A-Fa-f]", "", mac_address)
    if len(mac_hex) != 12:
        raise ValueError(f"MAC address {mac_address} is not valid")
    packet = b"\xff"*6 + bytes.fromhex(mac_hex)*16

    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    try:
        try:  # DummySocket im Test hat set* evtl. nicht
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


def send_wol_packet(mac: str,
                    broadcast: str = "255.255.255.255",
                    port: int = 9) -> bool:
    """Legacy-Alias – reicht Rückgabewert weiter."""
    return send_magic_packet(mac, ip=broadcast, port=port)
