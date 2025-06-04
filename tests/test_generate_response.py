class DummyRetriever:
    def search(self, *_, **__):
        return ["doc1", "doc2"]

def test_generate_response_with_dummy_retriever(monkeypatch):
    dummy = DummyRetriever()
    monkeypatch.setattr(
        "llm_local.orchestrator.core.get_retriever",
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
    
    