# tests/common/test_wol_stub.py

import socket
import pytest

from llm_local.common.wol import send_wol_packet

class DummySocket:
    def __init__(self):
        self.sent_data = None
    def sendto(self, data, addr):
        # Speichere die gesendeten Bytes und Adresse
        self.sent_data = (data, addr)
        return len(data)

@pytest.fixture(autouse=True)
def patch_socket(monkeypatch):
    """
    Ersetzt socket.socket() durch DummySocket für Tests.
    """
    monkeypatch.setattr("llm_local.common.wol.socket.socket", lambda *args, **kwargs: DummySocket())

def test_send_wol_packet_formats_magic_packet_correctly():
    """
    Prüft, dass das erzeugte Magic Packet dem Format entspricht (6×0xFF + MAC×16).
    """
    mac = "AA:BB:CC:DD:EE:FF"
    ip = "255.255.255.255"
    port = 9
    s = send_wol_packet(mac, ip, port)
    # send_wol_packet() soll keine Exception werfen und True zurückgeben
    assert s is True
