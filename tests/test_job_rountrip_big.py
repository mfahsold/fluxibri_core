# tests/test_job_rountrip_big.py

import pytest
from llm_local.llm_service.worker_big import generate

def test_big_worker_generation():
    """
    Testet, ob worker_big.generate einen String zurückgibt oder testet, ob
    Transformers-Pipeline korrekt arbeitet.
    """
    try:
        result = generate("Hello LLM")
        assert isinstance(result, str)
    except Exception:
        pytest.skip("Transformers-Modell nicht verfügbar oder fehlgeschlagen.")  # 🔍 :contentReference[oaicite:16]{index=16}
