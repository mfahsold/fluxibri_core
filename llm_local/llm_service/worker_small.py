"""
Kleiner LLM-Worker

* versucht zunächst, ein llama_cpp-Modell zu laden
* fällt andernfalls auf einen sehr schnellen Echo-Dummy zurück
* betreibt eine robuste Redis-Schleife (job_queue_small → response_queue)
"""

from __future__ import annotations

import json
import os
import sys
import time
from typing import Any

import logging
import redis
from llm_local.common.settings import Settings
from llm_local.common.health import start_heartbeat

_LOG = logging.getLogger("worker.small")

_CFG = Settings()
SMALL_MODEL_PATH = _CFG.SMALL_MODEL_PATH


def _configure_logging() -> None:
    """Initialize a basic stdout logger used by manual runs."""
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
        stream=sys.stdout,
    )


# ------------------------------------------------------------------ #
# 1)  Modell-Lade-Pfad
# ------------------------------------------------------------------ #
try:
    from llama_cpp import Llama
except ImportError:  # pragma: no cover
    Llama = None  # type: ignore


class _DummySmallModel:
    """Predictable fallback used when the real model cannot be loaded."""

    def generate(
        self, prompt: str, *, max_tokens: int = 100, temperature: float = 0.7
    ) -> str:
        return f"DUMMY: {prompt[:32]}..."

    def stream(self, prompt: str, *, max_tokens: int = 100, temperature: float = 0.7):
        for tok in self.generate(
            prompt, max_tokens=max_tokens, temperature=temperature
        ).split():
            yield tok


def _load_llama_model() -> Any:
    """Return a ``Llama`` instance or a predictable dummy model.

    Die Funktion prüft zunächst, ob ``llama_cpp`` importiert wurde und
    ob die konfigurierte Modelldatei existiert.  Schlägt einer dieser
    Schritte fehl, liefern wir einen Dummy zurück, damit Tests und
    Fallback-Pfade deterministisch bleiben.  Auch Ladefehler beim
    Initialisieren des Modells führen zum Dummy.
    """
    if Llama is None or not os.path.isfile(SMALL_MODEL_PATH):
        return _DummySmallModel()
    try:
        return Llama(model_path=SMALL_MODEL_PATH)
    except Exception:  # pragma: no cover
        return _DummySmallModel()


_MODEL = _load_llama_model()


# ------------------------------------------------------------------ #
# 2)  Öffentliche API – wird von Tests importiert
# ------------------------------------------------------------------ #
def generate(prompt: str, *, max_tokens: int = 100, temperature: float = 0.7) -> str:
    """
    Versucht llama_cpp → Echo-Fallback.
    Gibt **immer** einen String zurück.
    """
    try:
        out = _MODEL.generate(
            prompt=prompt,
            max_tokens=max_tokens,
            temperature=temperature,
        )
        # llama_cpp liefert ein Dict-Format; Dummy gibt String zurück
        if isinstance(out, dict) and "choices" in out:
            return out["choices"][0]["text"]
        return str(out)
    except Exception:
        return _DummySmallModel().generate(prompt)


def generate_stream(prompt: str, *, max_tokens: int = 100, temperature: float = 0.7):
    """Yield tokens from the underlying model or a dummy fallback."""
    try:
        if hasattr(_MODEL, "create_completion"):
            for out in _MODEL.create_completion(
                prompt=prompt,
                max_tokens=max_tokens,
                temperature=temperature,
                stream=True,
            ):
                text = out.get("choices", [{}])[0].get("text", "")
                if text:
                    yield text
            return
        if hasattr(_MODEL, "stream"):
            yield from _MODEL.stream(
                prompt, max_tokens=max_tokens, temperature=temperature
            )
            return
    except Exception:
        pass

    for tok in generate(prompt, max_tokens=max_tokens, temperature=temperature).split():
        yield tok


# ------------------------------------------------------------------ #
# 3)  Redis-Worker-Loop
# ------------------------------------------------------------------ #
def _next_job(redis_client: redis.Redis, queue_name: str) -> str | None:
    """Erst non-blocking LPOP, dann kurzer BRPOP-Fallback."""
    job = redis_client.lpop(queue_name)
    if job is None:
        blocking_entry = redis_client.brpop(queue_name, timeout=0.5)
        if blocking_entry:
            _, job = blocking_entry
    return job


def worker_small_main(queue_name: str = "job_queue_small") -> None:  # pragma: no cover
    """Start the small worker loop.

    Initializes logging, opens a Redis connection and then waits on
    ``queue_name`` to process jobs, streaming tokens and storing the final
    result.
    """
    _configure_logging()
    cfg = Settings()
    redis_client = redis.Redis(
        host=cfg.REDIS_HOST,
        port=cfg.REDIS_PORT,
        decode_responses=True,
    )
    start_heartbeat("worker_small:alive")
    _LOG.info("bereit – wartet auf Jobs …")

    while True:
        queue_entry = redis_client.brpop(
            queue_name, timeout=1
        )  # ← bewährter Blocking-Call
        if not queue_entry:
            continue

        _, payload = queue_entry
        try:
            job = json.loads(payload)
            job_id = job.get("job_id", "unknown")
            prompt = job.get("prompt", "")
        except Exception:
            job_id, prompt = "unknown", ""

        parts = []
        for tok in generate_stream(prompt):
            parts.append(tok)
            redis_client.publish(f"stream:{job_id}", tok)
        answer = "".join(parts)
        # Tests erwarten JSON-Key »output«
        redis_client.set(f"response_queue:{job_id}", json.dumps({"output": answer}))
        time.sleep(0.05)


# ------------------------------------------------------------------ #
# 4)  CLI-Stub (für manuelle Aufrufe)
# ------------------------------------------------------------------ #
def main() -> None:  # pragma: no cover
    """Minimal entry point for tests and manual invocation.

    Running ``python -m llm_local.llm_service.worker_small`` only sets up the
    logging format and announces that the worker is waiting for gRPC calls. The
    real Redis worker loop lives in :func:`worker_small_main`.
    """
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s %(levelname)-8s %(name)s: %(message)s",
        stream=sys.stdout,
    )
    _LOG.info("bereit – wartet auf gRPC-Calls (Stub).")


if __name__ == "__main__":
    main()
