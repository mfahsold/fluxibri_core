from hypothesis import given, strategies as st, settings, HealthCheck

from llm_local.orchestrator.core import generate_response


class DummyRetriever:
    def __init__(self, docs=None):
        self.docs = docs or ["doc1", "doc2"]

    def search(self, *_, **__):
        return self.docs


def test_generate_response_with_dummy_retriever(monkeypatch):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "llm_local.retriever.builder.get_retriever",
        lambda: dummy,
    )
    monkeypatch.setattr(
        "llm_local.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    monkeypatch.setattr("llm_local.retriever.builder._retriever_instance", None, raising=False)
    result = generate_response("frage")
    assert "FRAGE" in result
    assert "doc1" in result and "doc2" in result


@given(st.text())
@settings(deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
def test_generate_response_never_raises(monkeypatch, prompt: str):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "llm_local.retriever.builder.get_retriever",
        lambda: dummy,
    )
    monkeypatch.setattr(
        "llm_local.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    monkeypatch.setattr("llm_local.retriever.builder._retriever_instance", None, raising=False)
    result = generate_response(prompt)
    assert isinstance(result, str)
