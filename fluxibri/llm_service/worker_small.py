"""
Lightweight LLM worker.

* first tries to load a ``llama_cpp`` model
* falls back to a very fast echo dummy otherwise
* runs a robust Redis loop (``jobs.small`` → ``result:<job_id>``)
"""

from __future__ import annotations

import json
import os
import signal
from typing import Any
import threading
import grpc
from fluxibri.orchestrator import grpc_api_pb2, grpc_api_pb2_grpc

import logging
import redis
from fluxibri.common.settings import Settings
from fluxibri.llm_service.common import run_worker_loop

from fluxibri.llm_service.node_registration import register_node, start_heartbeat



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

    The function first checks whether ``llama_cpp`` was imported and
    whether the configured model file exists.  If either step fails we
    return a dummy so that tests and fallback paths behave deterministically.
    Loading errors during initialization also trigger the dummy. ``n_threads``
    is passed to :class:`llama_cpp.Llama` and may be ``None``.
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
    Attempt ``llama_cpp`` first, then fall back to an echo dummy.
    Always returns a string.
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


_SEND_BACKCHANNEL: callable | None = None
_BACKCHANNEL_READY = threading.Event()


def _start_backchannel(redis_client: redis.Redis) -> threading.Event:
    """Open the optional gRPC backchannel and store results in Redis.

    The function exposes a ``send_backchannel_request`` helper and
    sets ``_BACKCHANNEL_READY`` once the listener thread is running so
    other parts of the worker can safely send additional context requests
    after the ``init`` message.
    """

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

    def _send_request(job_id: str, query_text: str, top_k: int | None = None) -> None:
        payload = {"job_id": job_id, "query_text": query_text}
        if top_k is not None:
            payload["top_k"] = top_k
        redis_client.publish("backchannel.requests", json.dumps(payload))

    global _SEND_BACKCHANNEL
    _SEND_BACKCHANNEL = _send_request

    try:
        stream = stub.Backchannel(_req_iter())
    except Exception:  # pragma: no cover - network failure
        _LOG.warning("Could not open backchannel – disabling.", exc_info=True)
        _SEND_BACKCHANNEL = None
        _BACKCHANNEL_READY.set()
        return stop_evt

    t = threading.Thread(target=_listen, args=(stream,), daemon=True)
    t.start()
    _BACKCHANNEL_READY.set()
    return stop_evt


def send_backchannel_request(job_id: str, query_text: str, top_k: int | None = None) -> None:
    """Publish a backchannel request if the background client is active."""
    if _SEND_BACKCHANNEL is not None:
        _SEND_BACKCHANNEL(job_id, query_text, top_k)


def wait_for_backchannel(timeout: float = 5.0) -> bool:
    """Return ``True`` once the background backchannel is ready."""
    return _BACKCHANNEL_READY.wait(timeout)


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
    register_node("worker_small")
    start_heartbeat("worker_small")

    if threads is None:
        env_val = os.environ.get("WORKER_THREADS")
        if env_val:
            try:
                threads = int(env_val)
            except ValueError:
                _LOG.warning("Invalid WORKER_THREADS=%s", env_val)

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
        _LOG.info("Signal %s received – shutting down worker …", signum)
        if stop_event is not None:
            stop_event.set()

    signal.signal(signal.SIGTERM, _graceful_shutdown)
    signal.signal(signal.SIGINT, _graceful_shutdown)
    consumer_name = consumer_name or f"{os.getpid()}"

    def _handle(job: dict[str, Any], client: redis.Redis) -> None:
        job_id = job.get("job_id", "unknown")
        prompt = job.get("prompt", "")
        parts: list[str] = []
        for tok in generate_stream(prompt):
            parts.append(tok)
            client.publish(f"stream:{job_id}", tok)
        answer = "".join(parts)
        client.rpush(f"result:{job_id}", json.dumps({"output": answer}))

    try:
        run_worker_loop(
            _handle,
            stream_name=stream_name,
            group_name=group_name,
            consumer_name=consumer_name,
            stop_event=stop_event,
            redis_client=redis_client,
            worker_name="worker_small",
        )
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
    threads = args.threads
    if threads is None:
        env_val = os.environ.get("WORKER_THREADS")
        if env_val:
            try:
                threads = int(env_val)
            except ValueError:
                _LOG.warning("Invalid WORKER_THREADS=%s", env_val)
    if threads is not None:
        global _MODEL  # noqa: PLW0603 - reinitialise shared model
        _MODEL = _load_llama_model(threads)
    _LOG.info("ready – waiting for gRPC calls (stub).")


if __name__ == "__main__":
    main()
