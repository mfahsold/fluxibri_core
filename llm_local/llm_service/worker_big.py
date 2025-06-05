# llm_local/llm_service/worker_big.py
"""
Großer Worker: versucht Transformers-Pipeline, fällt sonst
auf vorhersehbaren Dummy-Generator zurück (liefert immer
'DUMMY_BIG_RESPONSE :: <prompt>').
"""

from __future__ import annotations

import json
import sys
import time
from typing import Any, Callable

import logging
import redis
from llm_local.common.settings import Settings

_LOG = logging.getLogger("worker.big")

_CFG = Settings()
_MODEL_NAME = _CFG.BIG_MODEL_NAME
_MAX_NEW_TOKENS = _CFG.MAX_NEW_TOKENS


def _dummy_generator() -> Callable[[str], list[dict[str, str]]]:
    """Build a fallback generator returning 'DUMMY_BIG_RESPONSE :: <prompt>'."""

    def _gen(prompt: str, **_kw):
        return [{"generated_text": f"DUMMY_BIG_RESPONSE :: {prompt}"}]

    return _gen


try:
    from transformers import pipeline
except Exception:  # pragma: no cover
    pipeline = None  # type: ignore

if pipeline is None:
    _generator: Callable[..., Any] = _dummy_generator()
else:
    try:
        _generator = pipeline("text-generation", model=_MODEL_NAME, device=0)
    except Exception:
        try:
            _generator = pipeline("text-generation", model=_MODEL_NAME, device=-1)
        except Exception:
            _generator = _dummy_generator()


def generate(prompt: str) -> str:  # noqa: D401
    """Nutzt ``_generator``; Fehler → ``_dummy_generator``.

    Das Objekt ``_generator`` wird beim Import entweder mit
    ``transformers.pipeline`` oder mit ``_dummy_generator`` belegt. Sollte
    während der Textgenerierung ein Fehler auftreten, wird ein neuer
    ``_dummy_generator`` aufgerufen, sodass immer ein String zurückgegeben
    wird.
    """

    try:
        out = _generator(prompt, max_new_tokens=_MAX_NEW_TOKENS, do_sample=True)
        return out[0]["generated_text"]
    except Exception:
        return _dummy_generator()(prompt)[0]["generated_text"]


def worker_big_main(queue_name: str = "job_queue_big"):
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
        stream=sys.stdout,
    )
    cfg = Settings()
    redis_client = redis.Redis(
        host=cfg.REDIS_HOST,
        port=cfg.REDIS_PORT,
        decode_responses=True,
    )
    _LOG.info("bereit – wartet auf Jobs …")

    while True:
        queue_entry = redis_client.brpop(queue_name, timeout=1)
        if not queue_entry:
            continue
        _, payload = queue_entry
        try:
            job = json.loads(payload)
            answer = generate(job.get("prompt", ""))
            redis_client.set(
                f"response_queue:{job['job_id']}",
                json.dumps({"output": answer}),
            )
        except Exception:
            continue
        time.sleep(0.05)


def main() -> None:  # pragma: no cover
    """Minimal CLI entry point used by tests.

    ``python -m llm_local.llm_service.worker_big`` only initializes logging
    and logs a stub message. The production loop is implemented in
    :func:`worker_big_main`.
    """
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
        stream=sys.stdout,
    )
    _LOG.info("bereit – wartet auf gRPC-Calls (Stub).")


if __name__ == "__main__":
    main()
