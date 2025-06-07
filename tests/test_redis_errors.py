import logging
import time

import fakeredis
import redis

from fluxibri.common import health


def test_heartbeat_logs_on_init_error(monkeypatch, caplog):
    """Heartbeat should log a warning when Redis ping fails."""
    client = fakeredis.FakeRedis(decode_responses=True)
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)
    monkeypatch.setattr(
        client, "ping", lambda: (_ for _ in ()).throw(redis.ResponseError("boom"))
    )

    with caplog.at_level(logging.WARNING):
        health.start_heartbeat("hb:test", ttl=1, interval=0.01)
        time.sleep(0.05)

    assert any("Heartbeat init failed" in r.message for r in caplog.records)

def test_heartbeat_refreshes_ttl(monkeypatch):
    """Heartbeat should keep TTL stable when running."""
    client = fakeredis.FakeRedis(decode_responses=True)
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)

    health.start_heartbeat("hb:test", ttl=1, interval=0.1)
    time.sleep(0.35)

    ttl = client.ttl("hb:test")
    assert 0 <= ttl <= 1
