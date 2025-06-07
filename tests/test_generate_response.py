from hypothesis import given, strategies as st, settings, HealthCheck

from fluxibri.orchestrator.core import generate_response


class DummyRetriever:
    def __init__(self, docs=None):
        self.docs = docs or ["doc1", "doc2"]

    def search(self, *_, **__):
        return self.docs


def test_generate_response_with_dummy_retriever(monkeypatch):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "fluxibri.retriever.builder.get_retriever",
        lambda: dummy,
    )
    monkeypatch.setattr(
        "fluxibri.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    monkeypatch.setattr("fluxibri.retriever.builder._retriever_instance", None, raising=False)
    result = generate_response("frage")
    assert "FRAGE" in result
    assert "doc1" in result and "doc2" in result


@given(st.text())
@settings(suppress_health_check=[HealthCheck.function_scoped_fixture])
def test_generate_response_never_raises(monkeypatch, prompt: str):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "fluxibri.retriever.builder.get_retriever",
        lambda: dummy,
    )
    monkeypatch.setattr(
        "fluxibri.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    monkeypatch.setattr("fluxibri.retriever.builder._retriever_instance", None, raising=False)
    result = generate_response(prompt)
    assert isinstance(result, str)


def test_big_worker_on_performance(monkeypatch):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "fluxibri.retriever.builder.get_retriever",
        lambda: dummy,
    )
    monkeypatch.setattr(
        "fluxibri.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    monkeypatch.setattr("fluxibri.retriever.builder._retriever_instance", None, raising=False)
    monkeypatch.setattr("fluxibri.energy.manager.get_energy_status", lambda: "performance")

    called = {}

    def _fake_big(prompt):
        called["p"] = prompt
        return f"BIG::{prompt}"

    monkeypatch.setattr("fluxibri.llm_service.worker_big.generate", _fake_big)

    class DummyService:
        def Generate(self, _req):  # pragma: no cover - should not be called
            raise AssertionError("small worker path used")

    monkeypatch.setattr("fluxibri.orchestrator.core.LLMServiceImpl", lambda: DummyService())

    result = generate_response("frage", _use_big_model=False)
    assert result.startswith("BIG::")
    assert "doc1" in called["p"] and "FRAGE" in called["p"]
