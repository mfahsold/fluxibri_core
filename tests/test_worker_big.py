# tests/llm_service/test_worker_big.py

import pytest

# Annahme: worker_big.py hat eine Funktion `generate(prompt)` oder `main()`
from llm_local.llm_service.worker_big import generate

@pytest.fixture(autouse=True)
def patch_dependencies(monkeypatch):
    """
    Patcht WOL-Funktion und Llama(...) im worker_big, damit kein echtes
    Wake-on-LAN oder Model-Laden passiert.
    """
    # Dummy WOL: return True
    monkeypatch.setattr("llm_local.common.wol.send_wol_packet", lambda mac, ip, port: True)
    # Dummy Llama
    class DummyLlama:
        def __init__(self, model_path):
            pass
        def generate(self, prompt, **kwargs):
            return "DUMMY_BIG_RESPONSE"
    monkeypatch.setattr("llama_cpp.llama.Llama", DummyLlama)

def test_worker_big_generate_basic():
    """
    Prüft, dass generate("abc") in worker_big einen String zurückgibt.
    """
    out = generate("abc")
    assert isinstance(out, str)
    assert "DUMMY_BIG_RESPONSE" in out
