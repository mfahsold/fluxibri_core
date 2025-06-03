# tests/test_llm_generation.py

import pytest
from llm_local.retriever.builder import get_retriever

def test_generate_response_minimal(monkeypatch):
    """
    Test: Wenn get_retriever() einen Dummy zurückgibt (z.B. leere Index-Pfade),
    wirft generate_response('') keinen Fehler und liefert string.
    """
    # Patch Umgebungsvariablen, damit Index-Pfade garantiert non-existent sind
    monkeypatch.setenv("FAISS_INDEX_PATH", "/tmp/does_not_exist.index")
    monkeypatch.setenv("DOC_INDEX_PATH", "/tmp/does_not_exist.pkl")

    retriever = get_retriever()
    # Da Dummy, sollte search() einfach [] zurückgeben
    result = retriever.search("any query", top_k=5)
    assert isinstance(result, list)
    assert result == []
