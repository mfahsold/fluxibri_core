"""
Kleiner LLM-Worker

* versucht zunächst, ein llama_cpp-Modell zu laden
* fällt andernfalls auf einen sehr schnellen Echo-Dummy zurück
* betreibt eine robuste Redis-Schleife (jobs.small → result:<job_id>)
"""

from __future__ import annotations

import json
import os
import time
import signal
from typing import Any
import threading
import grpc
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc

import logging
import redis
from fluxibri.common.settings import Settings
from fluxibri.common.health import start_heartbeat

from fluxibri import init_logging_and_metrics


_LOG = logging.getLogger("worker.small")

_CFG = Settings()
SMALL_MODEL_PATH = _CFG.SMALL_MODEL_PATH


# ------------------------------------------------------------------ #
# 1)  Modell-Lade-Pfad
# ------------------------------------------------------------------ #
try:
    from llama_cpp import Llama
except ImportError:  # pragma: no cover
    Llama = None  # type: ignore


class _DummySmallModel:
    """Predictable fallback used when the real model cannot be loaded."""

    def generate(self, prompt: str, *, max_tokens: int = 100, temperature: float = 0.7) -> str:
        return f"DUMMY: {prompt[:32]}..."

    def stream(self, prompt: str, *, max_tokens: int = 100, temperature: float = 0.7):
        for tok in self.generate(prompt, max_tokens=max_tokens, temperature=temperature).split():
            yield tok


def _load_llama_model(n_threads: int | None = None) -> Any:
    """Return a ``Llama`` instance or a predictable dummy model.

    Die Funktion prüft zunächst, ob ``llama_cpp`` importiert wurde und
    ob die konfigurierte Modelldatei existiert.  Schlägt einer dieser
    Schritte fehl, liefern wir einen Dummy zurück, damit Tests und
    Fallback-Pfade deterministisch bleiben.  Auch Ladefehler beim
    Initialisieren des Modells führen zum Dummy.  ``n_threads`` wird an
    :class:`llama_cpp.Llama` weitergereicht und kann ``None`` sein.
    """
    if Llama is None or not os.path.isfile(SMALL_MODEL_PATH):
        return _DummySmallModel()
    try:
        kwargs = {"model_path": SMALL_MODEL_PATH}
        if n_threads is not None:
            kwargs["n_threads"] = n_threads
        return Llama(**kwargs)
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
            yield from _MODEL.stream(prompt, max_tokens=max_tokens, temperature=temperature)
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


def _start_backchannel(redis_client: redis.Redis) -> threading.Event:
    """Open the optional gRPC backchannel and store results in Redis."""

    cfg = Settings()
    channel = grpc.insecure_channel(f"{cfg.ORCHESTRATOR_HOST}:{cfg.ORCHESTRATOR_GRPC_PORT}")
    stub = grpc_api_pb2_grpc.BackchannelServiceStub(channel)
    stop_evt = threading.Event()

    def _req_iter():
        # initial handshake, no further payload needed
        yield grpc_api_pb2.BackchannelRequest(job_id="init")
        while not stop_evt.is_set():
            stop_evt.wait(3600)

    def _listen(stream):
        for resp in stream:
            if stop_evt.is_set():
                stream.cancel()
                break
            redis_client.set(
                f"ctx:{resp.job_id}",
                json.dumps([d.content for d in resp.results]),
            )

    stream = stub.Backchannel(_req_iter())
    t = threading.Thread(target=_listen, args=(stream,), daemon=True)
    t.start()
    return stop_evt


def worker_small_main(
    stream_name: str = "jobs.small",
    *,
    group_name: str = "wrk-small",
    consumer_name: str | None = None,
    threads: int | None = None,
) -> None:  # pragma: no cover
    """Start the small worker loop.

    Opens a Redis connection and then waits on ``stream_name`` to process
    jobs, streaming tokens and storing the final result. The caller is
    responsible for configuring logging beforehand.
    """
    cfg = Settings()
    if threads is not None:
        global _MODEL  # noqa: PLW0603 - reinitialise shared model
        _MODEL = _load_llama_model(threads)
    redis_client = redis.Redis(
        host=cfg.REDIS_HOST,
        port=cfg.REDIS_PORT,
        decode_responses=True,
    )
    stop_event: threading.Event | None = None
    if cfg.ENABLE_BACKCHANNEL:
        stop_event = _start_backchannel(redis_client)

    def _graceful_shutdown(signum, _frame):  # noqa: D401 - simple signal handler
        _LOG.info("Signal %s empfangen – Worker fährt herunter …", signum)
        if stop_event is not None:
            stop_event.set()

    signal.signal(signal.SIGTERM, _graceful_shutdown)
    signal.signal(signal.SIGINT, _graceful_shutdown)
    consumer_name = consumer_name or f"{os.getpid()}"
    try:
        redis_client.xgroup_create(stream_name, group_name, id="0", mkstream=True)
    except redis.ResponseError as exc:  # group exists
        if "BUSYGROUP" not in str(exc):
            raise
    start_heartbeat("worker_small:alive")
    _LOG.info("bereit – wartet auf Jobs …")

    try:
        while stop_event is None or not stop_event.is_set():
            entries = redis_client.xreadgroup(
                group_name,
                consumer_name,
                {stream_name: ">"},
                count=1,
                block=1000,
            )
            if not entries:
                continue
            _, messages = entries[0]
            msg_id, fields = messages[0]
            payload = fields.get("data", "{}")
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
            redis_client.set(f"result:{job_id}", json.dumps({"output": answer}))
            redis_client.xack(stream_name, group_name, msg_id)
            time.sleep(0.05)
    finally:
        if stop_event is not None:
            stop_event.set()


# ------------------------------------------------------------------ #
# 4)  CLI-Stub (für manuelle Aufrufe)
# ------------------------------------------------------------------ #
def main(argv: list[str] | None = None) -> None:  # pragma: no cover
    """Minimal entry point for tests and manual invocation.

    Running ``python -m fluxibri.llm_service.worker_small`` only sets up the
    logging format and announces that the worker is waiting for gRPC calls. The
    real Redis worker loop lives in :func:`worker_small_main`.
    """
    import argparse

    parser = argparse.ArgumentParser("fluxibri.worker_small")
    parser.add_argument("--threads", type=int, default=None)
    args = parser.parse_args(argv)

    init_logging_and_metrics()
    if args.threads is not None:
        global _MODEL  # noqa: PLW0603 - reinitialise shared model
        _MODEL = _load_llama_model(args.threads)
    _LOG.info("bereit – wartet auf gRPC-Calls (Stub).")


if __name__ == "__main__":
    main()
