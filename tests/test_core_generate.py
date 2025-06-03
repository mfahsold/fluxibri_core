# tests/orchestrator/test_core_generate.py

import pytest

import llm_local.orchestrator.core as core

class DummyRetriever:
    def search(self, query, top_k):
        return []  # Gibt immer leere Liste zurück

class DummyLLMService:
    def Generate(self, request, context):
        # Simuliere eine Antwort: gib Prompt-Text in Uppercase zurück
        class Resp:
            def __init__(self, text):
                self.output_text = text.upper()
        return Resp(request.prompt)

@pytest.fixture(autouse=True)
def patch_retriever(monkeypatch):
    """
    Patch get_retriever() und LLMServiceImpl, um Dummy-Objekte zu verwenden.
    """
    # get_retriever liefert DummyRetriever
    monkeypatch.setattr("llm_local.orchestrator.core.get_retriever", lambda: DummyRetriever())
    # LLMServiceImpl durch DummyLLMService ersetzen
    monkeypatch.setattr("llm_local.orchestrator.core.LLMServiceImpl", lambda *args, **kwargs: DummyLLMService())

def test_generate_response_empty_context():
    """
    Wenn der Retriever keine Dokumente liefert, soll generate_response()
    einen String zurückliefern, der den Prompt in Uppercase enthält.
    """
    prompt = "Hallo Welt"
    resp = core.generate_response(prompt, use_big_model=False)
    assert isinstance(resp, str)
    # Uppercase des Prompts enthalten
    assert "HALLO WELT" in resp

def test_generate_response_includes_context_count():
    """
    Der kombinierte Prompt im DummyLLM soll '[CONTEXT: 0 docs]' enthalten,
    weil DummyRetriever.search() immer [] zurückgibt.
    """
    prompt = "test"
    resp = core.generate_response(prompt)
    assert "[CONTEXT: 0 docs]" in resp
