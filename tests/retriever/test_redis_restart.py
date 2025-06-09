import os
import time
import redis
import pytest

from fluxibri.retriever.embedding_cache import RedisEmbeddingCache


def test_reconnect_after_redis_restart(redis_server, monkeypatch):
    proc = redis_server()
    if proc is None:
        pytest.skip("Redis binary not available")

    host = os.environ.get("REDIS_HOST", "127.0.0.1")
    port = int(os.environ.get("REDIS_PORT", "6379"))
    client = redis.Redis(host=host, port=port, decode_responses=True)
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)

    cache = RedisEmbeddingCache()
    cache.set("pre", [1.0])
    assert cache.get("pre") == [1.0]

    # Simulate Redis restart
    proc.terminate()
    proc.wait()
    time.sleep(0.2)

    # Server down: commands fail
    with pytest.raises(redis.ConnectionError):
        client.ping()

    # Restart and ensure reconnect works
    proc = redis_server()
    assert proc is not None

    deadline = time.time() + 5
    while True:
        try:
            client.ping()
            break
        except redis.ConnectionError:
            if time.time() > deadline:
                pytest.fail("Redis did not come back online")
            time.sleep(0.1)

    cache.set("post", [2.0])
    assert cache.get("post") == [2.0]
