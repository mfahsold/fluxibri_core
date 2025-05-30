import importlib, inspect, logging
import worker.small_llm.prompts as p
from worker.small_llm import Worker

def test_prompt_constant_exists():
    logging.debug("SYSTEM_PROMPT = %s", getattr(p, "SYSTEM_PROMPT", "<missing>")[:40])
    assert hasattr(p, "SYSTEM_PROMPT") and isinstance(p.SYSTEM_PROMPT, str)

def test_worker_generate_signature():
    sig = inspect.signature(Worker.generate)
    logging.debug("Worker.generate signature = %s", sig)
    assert "prompt" in sig.parameters

def test_worker_generate_works():
    out = Worker().generate("unit")
    logging.debug("Worker.generate output = %s", out)
    assert out == "[Phi-3 stub] unit"
