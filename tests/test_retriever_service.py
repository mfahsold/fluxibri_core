import types
import pytest
import fakeredis

from fluxibri.orchestrator import grpc_api_pb2
from fluxibri.orchestrator import service_impl


class DummyRetriever:
    def search(self, *_a, **_kw):
        return [types.SimpleNamespace(text="dummy", metadata={"score": 1.0})]


def test_retriever_service_returns_docs(monkeypatch):
    monkeypatch.setattr(
        "fluxibri.retriever.builder.get_retriever",
        lambda: DummyRetriever(),
    )

    svc = service_impl.RetrieverServiceImpl()
    req = grpc_api_pb2.RetrievalRequest(query_text="hi", top_k=1)
    resp = svc.Retrieve(req)
    assert resp.results
    assert resp.results[0].content == "dummy"


class FailoverRetriever:
    """Fallback to a secondary Redis instance when the primary fails."""

    def __init__(self, primary, secondary):
        self._client = primary
        self._secondary = secondary

    def search(self, *_a, **_kw):
        import redis

        try:
            docs = self._client.lrange("docs", 0, 0)
        except redis.ConnectionError:
            self._client = self._secondary
            docs = self._client.lrange("docs", 0, 0)

        return [types.SimpleNamespace(text=docs[0], metadata={"score": 1.0})]


@pytest.fixture()
def failover_setup(monkeypatch):
    primary_server = fakeredis.FakeServer()
    secondary_server = fakeredis.FakeServer()

    primary = fakeredis.FakeRedis(server=primary_server, decode_responses=True)
    secondary = fakeredis.FakeRedis(
        server=secondary_server, decode_responses=True
    )

    primary.rpush("docs", "dummy")
    secondary.rpush("docs", "dummy")

    retriever = FailoverRetriever(primary, secondary)
    monkeypatch.setattr(
        "fluxibri.retriever.builder.get_retriever",
        lambda: retriever,
    )

    return primary, retriever


def test_retriever_service_failover(failover_setup):
    primary, _ = failover_setup

    svc = service_impl.RetrieverServiceImpl()
    req = grpc_api_pb2.RetrievalRequest(query_text="hi", top_k=1)

    first = svc.Retrieve(req)
    assert first.results
    assert first.results[0].content == "dummy"

    def _fail(*_a, **_kw):
        import redis

        raise redis.ConnectionError("boom")

    primary.lrange = _fail

    second = svc.Retrieve(req)
    assert second.results
    assert second.results[0].content == "dummy"

