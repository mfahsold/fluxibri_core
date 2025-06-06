import types

import fakeredis
import redis

from fluxibri.retriever.redissearch_cache import RedisSearchEmbeddingCache


class DummySearch:
    def info(self):
        pass

    def create_index(self, *_, **__):
        pass

    def search(self, *_, **__):
        return types.SimpleNamespace(docs=[])


class DummyRedis(fakeredis.FakeRedis):
    def ft(self, _name):
        return DummySearch()


def test_store_and_retrieve_embedding(monkeypatch):
    client = DummyRedis()
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)
    cache = RedisSearchEmbeddingCache(index_name="idx")
    vec = [0.1, 0.2, 0.3]
    cache.set("hello", vec)
    assert cache.get("hello") == vec


def test_cache_hits(monkeypatch):
    client = DummyRedis()
    monkeypatch.setattr(redis, "Redis", lambda *a, **kw: client)
    cache = RedisSearchEmbeddingCache(index_name="idx")

    class DummyEmbed:
        def __init__(self):
            self.calls = 0

        def embed(self, text):
            self.calls += 1
            return [0.5, 0.5]

    embed = DummyEmbed()

    def wrapper(text: str):
        cached = cache.get(text)
        if cached is not None:
            return cached
        vec = embed.embed(text)
        cache.set(text, vec)
        return vec

    wrapper("foo")
    wrapper("foo")
    assert embed.calls == 1
