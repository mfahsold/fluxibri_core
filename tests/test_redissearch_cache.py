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
