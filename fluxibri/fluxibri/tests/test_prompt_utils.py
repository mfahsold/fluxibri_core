from fluxibri.orchestrator.core import sanitize_text, assemble_prompt


def test_sanitize_text_removes_braces():
    assert sanitize_text("{foo}") == "foo"


def test_assemble_prompt_no_braces(monkeypatch):
    class DummyRetriever:
        def search(self, prompt: str, *, top_k: int):
            assert top_k == 0
            return []

    dummy = DummyRetriever()
    monkeypatch.setattr("fluxibri.retriever.builder.get_retriever", lambda: dummy)
    monkeypatch.setattr("fluxibri.orchestrator.core.get_retriever", lambda: dummy, raising=False)
    monkeypatch.setattr("fluxibri.retriever.builder._retriever_instance", None, raising=False)

    result = assemble_prompt("hi", top_k=0)

    expected = "Answer precisely based on the documents.\n\n[CONTEXT]\n\n\n[QUESTION]\nhi"
    assert result == expected
    assert "{" not in result and "}" not in result
