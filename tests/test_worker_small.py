# tests/llm_service/test_worker_small.py

import pytest
import builtins

# Wir gehen davon aus, dass worker_small.py eine Funktion `generate(prompt)` bereitstellt.
from llm_local.llm_service.worker_small import generate

@pytest.fixture(autouse=True)
def patch_llama(monkeypatch):
    """
    Patcht die Llama(...)-Klasse, damit kein echtes Model-Datei benötigt wird.
    """
    class DummyLlama:
        def __init__(self, model_path):
            pass
        def generate(self, prompt, **kwargs):
            return "DUMMY_SMALL_RESPONSE"
    monkeypatch.setattr("llama_cpp.llama.Llama", DummyLlama)

def test_worker_small_generate_basic():
    """
    Prüft, dass generate("hello") einen String zurückliefert.
    """
    out = generate("hello")
    assert isinstance(out, str)
    assert "DUMMY" in out
