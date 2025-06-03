# tests/retriever/test_builder_factory.py

import pytest
from llm_local.retriever.builder import get_retriever

def test_get_retriever_returns_instance():
    """
    Prüft, dass get_retriever() eine LlamaIndexRetriever-Instanz liefert
    und dass search(...) auf diesem Objekt existiert.
    """
    retr = get_retriever()
    assert retr is not None
    assert hasattr(retr, "search")

def test_get_retriever_singleton():
    """
    Mehrfache Aufrufe von get_retriever() geben dieselbe Instanz zurück.
    """
    retr1 = get_retriever()
    retr2 = get_retriever()
    assert retr1 is retr2
