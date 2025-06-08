import pytest
import socket
from fluxibri.energy import hooks
from fluxibri.common import wol


class DummySocket:
    def __init__(self, *args, **kwargs):
        self.sent = []
        self.closed = False

    def setsockopt(self, *args, **kwargs):
        pass

    def sendto(self, packet, addr):
        self.sent.append((packet, addr))

    def close(self):
        self.closed = True


def test_wake_worker_sends_magic_packet(monkeypatch):
    dummy = DummySocket()
    monkeypatch.setattr(socket, "socket", lambda *a, **kw: dummy)
    result = hooks.wake_worker("192.0.2.1", "aa:bb:cc:dd:ee:ff")
    assert result is True
    assert dummy.sent
    packet, dest = dummy.sent[0]
    assert len(packet) == 102
    assert dest == ("192.0.2.1", 9)


def test_invalid_mac_raises():
    for mac in ["aa:bb:cc", "gg:hh:ii:jj:kk:ll"]:
        with pytest.raises(ValueError):
            wol.send_magic_packet(mac)


def test_send_wol_packet_forwards_params(monkeypatch):
    """send_wol_packet should delegate to send_magic_packet."""

    recorded = {}

    def fake_send_magic_packet(mac, ip="255.255.255.255", port=9):
        recorded["params"] = (mac, ip, port)
        return "ok"

    monkeypatch.setattr(wol, "send_magic_packet", fake_send_magic_packet)

    result = wol.send_wol_packet(
        "aa:bb:cc:dd:ee:ff", broadcast="192.0.2.5", port=7
    )

    assert result == "ok"
    assert recorded["params"] == (
        "aa:bb:cc:dd:ee:ff",
        "192.0.2.5",
        7,
    )
