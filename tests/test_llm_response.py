# tests/test_llm_response.py

from llm_local.llm_service.worker_small import generate

def test_llm_response_format():
    """
    Test, dass die Antwort von 'generate' ein String ist 
    (Dummy oder echtes Model).
    """
    out = generate("Another prompt", max_tokens=3, temperature=0.2)
    assert isinstance(out, str)
