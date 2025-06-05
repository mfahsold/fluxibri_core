class DummyRetriever:
    def search(self, *_, **__):
        return ["doc1", "doc2"]

def test_generate_response_with_dummy_retriever(monkeypatch):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "llm_local.retriever.builder.get_retriever",
        lambda: dummy,
    )
        # Core module may have imported the symbol already → patch there as well
    monkeypatch.setattr(
        "llm_local.orchestrator.core.get_retriever",
        lambda: dummy,
        raising=False,
    )
    # Reset any cached singleton from previous tests
    monkeypatch.setattr("llm_local.retriever.builder._retriever_instance", None, raising=False)
    from llm_local.orchestrator.core import generate_response
    result = generate_response("frage")
    assert "FRAGE" in result
    assert "[CONTEXT: 2 docs]" in result


from hypothesis import given, strategies as st


@given(st.text())
def test_generate_response_never_raises(monkeypatch, prompt: str):
    """`generate_response` should return a string for arbitrary prompts."""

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

    from llm_local.orchestrator.core import generate_response

    result = generate_response(prompt)
    assert isinstance(result, str)
