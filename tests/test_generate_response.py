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


def test_generate_response_forwards_context(monkeypatch):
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

    captured = {}

    def fake_generate(self, request, context=None):
        captured["context"] = context
        from llm_local.orchestrator import grpc_api_pb2
        return grpc_api_pb2.GenerateResponse(output_text="CTX", eos=True)

    monkeypatch.setattr(
        "llm_local.orchestrator.service_impl.LLMServiceImpl.Generate",
        fake_generate,
    )

    from llm_local.orchestrator.core import generate_response
    result = generate_response("frage", context="special")

    assert result == "CTX"
    assert captured["context"] == "special"
