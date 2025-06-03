# llm_local/llm_service/worker_small.py
"""
Kleiner LLM-Worker:  nutzt nach Möglichkeit llama_cpp,
fällt sonst auf einen simplen Echo-Dummy zurück.

Enthält einen Mini-Redis-Loop, den die Round-Trip-Tests nutzen.
"""

from __future__ import annotations

import json
import os
import time
from typing import Any

import redis

from llm_local.common.settings import SMALL_MODEL_PATH

try:
    from llama_cpp import Llama
except ImportError:  # pragma: no cover
    Llama = None  # type: ignore


class _DummySmallModel:
    """Fallback-Generator."""

    def generate(self, prompt: str, max_tokens: int = 100, temperature: float = 0.7) -> str:  # noqa: D401
        return f"DUMMY: {prompt[:32]}..."


# ––– Modell laden ––––––––––––––––––––––––––––––––––––––––––––
def _load_llama_model() -> Any:
    if Llama is None or not os.path.isfile(SMALL_MODEL_PATH):
        return _DummySmallModel()
    try:
        return Llama(model_path=SMALL_MODEL_PATH)
    except Exception:  # pragma: no cover
        return _DummySmallModel()


_MODEL = _load_llama_model()

# ––– Öffentliche API –––––––––––––––––––––––––––––––––––––––––
def generate(prompt: str, max_tokens: int = 100, temperature: float = 0.7) -> str:
    """
    Generiert Text via llama_cpp oder Echo-Fallback.
    """
    try:
        out = _MODEL.generate(prompt=prompt, max_tokens=max_tokens, temperature=temperature)
        if isinstance(out, dict) and "choices" in out:  # llama_cpp JSON-Format
            return out["choices"][0]["text"]
        return str(out)
    except Exception:  # pragma: no cover
        return _DummySmallModel().generate(prompt)


# ––– Redis-Worker-Loop ––––––––––––––––––––––––––––––––––––––––––––––
def worker_small_main(queue_name: str = "job_queue_small"):
    """
    Blockiert auf *queue_name* und legt das Resultat in
        response_queue:{job_id}
    """
    r = redis.Redis(
        host=os.getenv("REDIS_HOST", "localhost"),
        port=int(os.getenv("REDIS_PORT", "6379")),
        decode_responses=True,
    )
    print("[worker_small] bereit – wartet auf Jobs …", flush=True)

    while True:
        entry = r.blpop(queue_name, timeout=1)          # ← links-pop ≈ push-side
        if not entry:
            continue
        _, payload = entry
        try:
            job = json.loads(payload)
            answer = generate(job.get("prompt", ""))
            r.set(
                f"response_queue:{job['job_id']}",
                json.dumps({"output": answer}),        # Key heisst 'output'
            )
        except Exception:
            continue
        time.sleep(0.05)


def main() -> None:  # pragma: no cover
    print("[worker_small] bereit – wartet auf gRPC-Calls (Stub).")


if __name__ == "__main__":
    main()
