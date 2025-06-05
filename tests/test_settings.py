from llm_local.common.settings import Settings


def test_redis_server_bin_env(monkeypatch):
    monkeypatch.setenv("REDIS_SERVER_BIN", "/tmp/redis-custom")
    assert Settings().REDIS_SERVER_BIN == "/tmp/redis-custom"

