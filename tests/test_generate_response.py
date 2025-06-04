class DummyRetriever:
    def search(self, *_, **__):
        return ["doc1", "doc2"]

def test_generate_response_with_dummy_retriever(monkeypatch):
    monkeypatch.setattr(
        "llm_local.retriever.builder.get_retriever",
        lambda: DummyRetriever(),
    )
    from llm_local.orchestrator.core import generate_response
    result = generate_response("frage")
    assert "FRAGE" in result
    assert "[CONTEXT: 2 docs]" in result