import types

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
